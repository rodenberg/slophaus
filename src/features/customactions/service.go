// Package customactions keeps the user's scripts that run on the selected
// repository, commit, branch, tag, file or stash, and the actions a
// repository ships, which stay disabled until approved (F-ACTION).
package customactions

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"slophaus/src/domain"
	"slophaus/src/shared/database"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/process"
)

const (
	repositoryActionsFile = ".slophaus/actions.json"
	actionTimeout         = 10 * time.Minute
	maximumOutput         = 256 * 1024
	fileMode              = 0o600
)

var askPattern = regexp.MustCompile(`\{ask:([^}]+)\}`)

// Locator finds the folder of a registered repository.
type Locator interface {
	Locate(repositoryID string) (path string, trusted bool, err error)
}

// Service stores and runs custom actions.
type Service struct {
	file     string
	database *sql.DB
	locator  Locator
}

// NewService returns the custom actions service, keeping the user's
// actions in file.
func NewService(file string, connection *sql.DB, locator Locator) *Service {
	return &Service{file: file, database: connection, locator: locator}
}

// ListedAction is an action with where it comes from and whether it may run.
type ListedAction struct {
	domain.CustomAction
	FromRepository bool     `json:"fromRepository"`
	Approved       bool     `json:"approved"`
	Questions      []string `json:"questions"`
}

func (service *Service) read() ([]domain.CustomAction, error) {
	content, err := os.ReadFile(service.file)
	if errors.Is(err, os.ErrNotExist) {
		return []domain.CustomAction{}, nil
	}
	if err != nil {
		return nil, err
	}
	actions := []domain.CustomAction{}
	if err := json.Unmarshal(content, &actions); err != nil {
		return nil, failures.Wrap(failures.KindInvalidInput, service.file+" is not valid JSON", err)
	}
	return actions, nil
}

func (service *Service) write(actions []domain.CustomAction) error {
	content, err := json.MarshalIndent(actions, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(service.file, content, fileMode)
}

// List returns the user's actions and, for a repository, the ones it ships.
func (service *Service) List(repositoryID string) ([]ListedAction, error) {
	actions, err := service.read()
	if err != nil {
		return nil, err
	}
	listed := []ListedAction{}
	for _, action := range actions {
		listed = append(listed, ListedAction{CustomAction: action, Approved: true, Questions: questions(action.Script)})
	}
	if repositoryID != "" {
		shipped, hash, err := service.repositoryActions(repositoryID)
		if err == nil && len(shipped) > 0 {
			approved := service.approved(repositoryID, hash)
			for _, action := range shipped {
				action.ID = "repository:" + action.ID
				listed = append(listed, ListedAction{CustomAction: action, FromRepository: true, Approved: approved, Questions: questions(action.Script)})
			}
		}
	}
	return listed, nil
}

func questions(script string) []string {
	found := []string{}
	for _, match := range askPattern.FindAllStringSubmatch(script, -1) {
		found = append(found, match[1])
	}
	return found
}

func (service *Service) repositoryActions(repositoryID string) ([]domain.CustomAction, string, error) {
	path, _, err := service.locator.Locate(repositoryID)
	if err != nil {
		return nil, "", err
	}
	content, err := os.ReadFile(filepath.Join(path, repositoryActionsFile))
	if err != nil {
		return nil, "", err
	}
	actions := []domain.CustomAction{}
	if err := json.Unmarshal(content, &actions); err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(content)
	return actions, hex.EncodeToString(sum[:]), nil
}

func (service *Service) approved(repositoryID string, hash string) bool {
	var count int
	_ = service.database.QueryRow(`SELECT COUNT(*) FROM action_file_approvals WHERE repository_id = ? AND content_hash = ?`, repositoryID, hash).Scan(&count)
	return count > 0
}

// ApproveRepositoryActions allows the actions a repository ships, as they
// are now. A change to the file needs a new approval.
func (service *Service) ApproveRepositoryActions(repositoryID string) error {
	_, hash, err := service.repositoryActions(repositoryID)
	if err != nil {
		return failures.Wrap(failures.KindNotFound, "the repository has no "+repositoryActionsFile, err)
	}
	_, err = service.database.Exec(`INSERT OR REPLACE INTO action_file_approvals (repository_id, content_hash, approved_at) VALUES (?, ?, ?)`,
		repositoryID, hash, database.FormatTime(time.Now()))
	return err
}

// Save adds or replaces a user action.
func (service *Service) Save(action domain.CustomAction) (domain.CustomAction, error) {
	if strings.TrimSpace(action.Name) == "" || strings.TrimSpace(action.Script) == "" {
		return domain.CustomAction{}, failures.New(failures.KindInvalidInput, "an action needs a name and a script")
	}
	actions, err := service.read()
	if err != nil {
		return domain.CustomAction{}, err
	}
	if action.ID == "" {
		action.ID = uuid.NewString()
	}
	replaced := false
	for index := range actions {
		if actions[index].ID == action.ID {
			actions[index] = action
			replaced = true
		}
	}
	if !replaced {
		actions = append(actions, action)
	}
	sort.SliceStable(actions, func(first, second int) bool { return actions[first].Name < actions[second].Name })
	return action, service.write(actions)
}

// Delete removes a user action.
func (service *Service) Delete(id string) error {
	actions, err := service.read()
	if err != nil {
		return err
	}
	kept := []domain.CustomAction{}
	for _, action := range actions {
		if action.ID != id {
			kept = append(kept, action)
		}
	}
	return service.write(kept)
}

// Run runs an action on a selection and returns its output. Variables are
// given to the script as environment variables, and also replace $NAME in
// the script; {ask:Label} placeholders take the answers given.
func (service *Service) Run(ctx context.Context, actionID string, selection domain.CustomActionContext) (domain.CustomActionResult, error) {
	listed, err := service.List(selection.RepositoryID)
	if err != nil {
		return domain.CustomActionResult{}, err
	}
	var action *ListedAction
	for index := range listed {
		if listed[index].ID == actionID {
			action = &listed[index]
		}
	}
	if action == nil {
		return domain.CustomActionResult{}, failures.New(failures.KindNotFound, "this action no longer exists")
	}
	if !action.Approved {
		return domain.CustomActionResult{}, failures.New(failures.KindDenied, "approve the actions of this repository before running them")
	}
	path, _, err := service.locator.Locate(selection.RepositoryID)
	if err != nil {
		return domain.CustomActionResult{}, err
	}
	temporary, err := os.MkdirTemp("", "slophaus-action-")
	if err != nil {
		return domain.CustomActionResult{}, err
	}
	defer os.RemoveAll(temporary)
	variables := map[string]string{
		"REPO": path, "SHA": selection.Commit, "BRANCH": selection.Branch, "TAG": selection.Tag,
		"FILE": selection.File, "REMOTE": selection.Remote, "SLOPHAUS_TEMP": temporary,
	}
	if selection.Remote != "" {
		if output, err := exec.CommandContext(ctx, "git", "-C", path, "remote", "get-url", selection.Remote).Output(); err == nil {
			variables["REMOTE_URL"] = strings.TrimSpace(string(output))
		}
	}
	script := askPattern.ReplaceAllStringFunc(action.Script, func(match string) string {
		label := askPattern.FindStringSubmatch(match)[1]
		return shellQuote(selection.Answers[label])
	})
	ctx, cancel := context.WithTimeout(ctx, actionTimeout)
	defer cancel()
	interpreter, arguments := shellCommand(action.Interpreter, script)
	command := exec.CommandContext(ctx, interpreter, arguments...)
	process.HideConsoleWindow(command)
	command.Dir = path
	command.Env = os.Environ()
	for name, value := range variables {
		command.Env = append(command.Env, name+"="+value)
	}
	output, runErr := command.CombinedOutput()
	if len(output) > maximumOutput {
		output = append(output[:maximumOutput], []byte("\n[output cut]")...)
	}
	result := domain.CustomActionResult{Output: string(output)}
	if command.ProcessState != nil {
		result.ExitCode = command.ProcessState.ExitCode()
	}
	if runErr != nil && command.ProcessState == nil {
		return result, failures.Wrap(failures.KindExecutableMissing, "could not run "+interpreter, runErr)
	}
	return result, nil
}

// shellCommand returns the program and arguments that run a script: the
// chosen interpreter, else sh on macOS and Linux and PowerShell on Windows.
// Variables are passed in the environment on every system.
func shellCommand(interpreter string, script string) (string, []string) {
	if interpreter == "" {
		if runtime.GOOS == "windows" {
			interpreter = "powershell.exe"
		} else {
			interpreter = "/bin/sh"
		}
	}
	base := strings.ToLower(filepath.Base(interpreter))
	switch {
	case strings.HasPrefix(base, "powershell") || strings.HasPrefix(base, "pwsh"):
		return interpreter, []string{"-NoProfile", "-NonInteractive", "-Command", script}
	case base == "cmd" || base == "cmd.exe":
		return interpreter, []string{"/C", script}
	}
	return interpreter, []string{"-c", script}
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
