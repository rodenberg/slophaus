package workingcopy

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"slophaus/src/domain"
	"slophaus/src/shared/database"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

// Git is the part of the operations queue this feature uses.
type Git interface {
	Reader(repositoryID string) (*gitcommand.Runner, error)
	Submit(ctx context.Context, request domain.OperationRequest, preview bool) (domain.Outcome, error)
}

// Settings gives the preferences this feature reads.
type Settings interface {
	Int(repositoryID string, key string) int
	Bool(repositoryID string, key string) bool
}

// Safety keeps what a discard removes. Snapshot comes before the action and
// Seal after it, with the entry Snapshot returned.
type Safety interface {
	Snapshot(ctx context.Context, repositoryID string, title string, untracked ...string) (string, error)
	Seal(ctx context.Context, id string)
}

// Service is the frontend facade of the working copy.
type Service struct {
	git      Git
	settings Settings
	safety   Safety
	database *sql.DB
}

// NewService returns the working copy service.
func NewService(git Git, settings Settings, safety Safety, connection *sql.DB) *Service {
	return &Service{git: git, settings: settings, safety: safety, database: connection}
}

func gitFailure(message string, err error) error {
	if commandError, ok := gitcommand.AsCommandError(err); ok {
		return failures.Wrap(failures.KindGitFailed, message+": "+commandError.Reason(), err)
	}
	return failures.Wrap(failures.KindGitFailed, message, err)
}

func (service *Service) submit(ctx context.Context, repositoryID string, title string, commands ...domain.PlannedCommand) error {
	_, err := service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "stage", Title: title, Commands: commands, Changes: []string{domain.PartWorkingCopy},
	}, false)
	return err
}

func pathArguments(command []string, paths []string) []string {
	return append(append(command, "--"), gitcommand.LiteralPaths(paths)...)
}

// StageFiles adds files to the index, deletions and untracked files included.
func (service *Service) StageFiles(ctx context.Context, repositoryID string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	return service.submit(ctx, repositoryID, describe("Stage", paths), domain.PlannedCommand{Arguments: pathArguments([]string{"add", "--all"}, paths)})
}

// UnstageFiles takes files out of the index, keeping their changes.
func (service *Service) UnstageFiles(ctx context.Context, repositoryID string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return err
	}
	if _, err := runner.Run(ctx, "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return service.submit(ctx, repositoryID, describe("Unstage", paths), domain.PlannedCommand{Arguments: pathArguments([]string{"rm", "--cached", "-r", "--quiet"}, paths)})
	}
	return service.submit(ctx, repositoryID, describe("Unstage", paths), domain.PlannedCommand{Arguments: pathArguments([]string{"restore", "--staged"}, paths)})
}

// StageAll stages every change.
func (service *Service) StageAll(ctx context.Context, repositoryID string) error {
	return service.submit(ctx, repositoryID, "Stage all", domain.PlannedCommand{Arguments: []string{"add", "--all"}})
}

// UnstageAll empties the index of changes.
func (service *Service) UnstageAll(ctx context.Context, repositoryID string) error {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return err
	}
	if _, err := runner.Run(ctx, "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return service.submit(ctx, repositoryID, "Unstage all", domain.PlannedCommand{Arguments: []string{"rm", "--cached", "-r", "--quiet", "."}})
	}
	return service.submit(ctx, repositoryID, "Unstage all", domain.PlannedCommand{Arguments: []string{"reset", "--quiet"}})
}

func describe(verb string, paths []string) string {
	if len(paths) == 1 {
		return verb + " " + paths[0]
	}
	return fmt.Sprintf("%s %d files", verb, len(paths))
}

// LinePatch names a hunk of a file and, optionally, lines of it.
type LinePatch struct {
	Path   string      `json:"path"`
	Hunk   domain.Hunk `json:"hunk"`
	Lines  []int       `json:"lines"`
	Status string      `json:"status"`
}

func (patch LinePatch) build(reverse bool) (string, error) {
	if len(patch.Lines) == 0 {
		return patch.Hunk.Patch(patch.Path), nil
	}
	text, ok := patch.Hunk.PatchOfLines(patch.Path, patch.Lines, reverse)
	if !ok {
		return "", failures.New(failures.KindInvalidInput, "the selected lines hold no change")
	}
	return text, nil
}

// Stage stages a hunk, or the selected lines of it, of the unstaged diff.
// An untracked file is first added with intent to add, so its lines can be
// staged one by one.
func (service *Service) Stage(ctx context.Context, repositoryID string, patch LinePatch) error {
	text, err := patch.build(false)
	if err != nil {
		return err
	}
	commands := []domain.PlannedCommand{}
	if patch.Status == string(domain.FileChangeStatusUntracked) {
		commands = append(commands, domain.PlannedCommand{Arguments: []string{"add", "--intent-to-add", "--", gitcommand.LiteralPath(patch.Path)}})
	}
	commands = append(commands, domain.PlannedCommand{Arguments: []string{"apply", "--cached", "--recount", "--whitespace=nowarn", "-"}, Input: text})
	return service.submit(ctx, repositoryID, "Stage lines of "+patch.Path, commands...)
}

// Unstage takes a hunk, or lines of it, of the staged diff out of the index.
func (service *Service) Unstage(ctx context.Context, repositoryID string, patch LinePatch) error {
	text, err := patch.build(true)
	if err != nil {
		return err
	}
	return service.submit(ctx, repositoryID, "Unstage lines of "+patch.Path,
		domain.PlannedCommand{Arguments: []string{"apply", "--cached", "--reverse", "--recount", "--whitespace=nowarn", "-"}, Input: text})
}

// Discard removes a hunk, or lines of it, of the unstaged diff from the
// file on disk, after a safety stash. The one hunk of an untracked file is
// the whole file, so it is discarded as a file.
func (service *Service) Discard(ctx context.Context, repositoryID string, patch LinePatch) error {
	text, err := patch.build(true)
	if err != nil {
		return err
	}
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return err
	}
	tracked, err := runner.Run(ctx, "ls-files", "--", gitcommand.LiteralPath(patch.Path))
	if err != nil {
		return gitFailure("could not look up "+patch.Path, err)
	}
	untracked := []string{}
	if tracked == "" {
		if len(patch.Lines) == 0 {
			_, err := service.DiscardFiles(ctx, repositoryID, []string{patch.Path}, false)
			return err
		}
		// A safety stash leaves untracked files out unless they are named.
		untracked = append(untracked, patch.Path)
	}
	entry, err := service.safety.Snapshot(ctx, repositoryID, "Discard lines of "+patch.Path, untracked...)
	if err != nil {
		return err
	}
	defer service.safety.Seal(ctx, entry)
	return service.submit(ctx, repositoryID, "Discard lines of "+patch.Path,
		domain.PlannedCommand{Arguments: []string{"apply", "--reverse", "--recount", "--whitespace=nowarn", "-"}, Input: text, Destructive: true})
}

// Reverse applies the opposite of a hunk, or lines of it, of a past commit
// to the working copy.
func (service *Service) Reverse(ctx context.Context, repositoryID string, patch LinePatch) error {
	text, err := patch.build(true)
	if err != nil {
		return err
	}
	return service.submit(ctx, repositoryID, "Reverse lines of "+patch.Path,
		domain.PlannedCommand{Arguments: []string{"apply", "--reverse", "--recount", "--3way", "--whitespace=nowarn", "-"}, Input: text})
}

// DiscardFiles throws away the changes of files: tracked files return to
// their state in HEAD (after a safety stash) and untracked files go to the
// Trash, or are deleted when the setting says so.
func (service *Service) DiscardFiles(ctx context.Context, repositoryID string, paths []string, preview bool) (domain.Outcome, error) {
	workingCopy, err := service.Status(ctx, repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	untracked := map[string]bool{}
	staged := map[string]bool{}
	for _, entry := range workingCopy.Unstaged {
		if entry.Status == domain.FileChangeStatusUntracked {
			untracked[entry.Path] = true
		}
	}
	for _, entry := range workingCopy.Staged {
		staged[entry.Path] = true
	}
	tracked, newFiles, loose := []string{}, []string{}, []string{}
	for _, path := range paths {
		switch {
		case untracked[path]:
			loose = append(loose, path)
		case staged[path] && isAdded(workingCopy.Staged, path):
			newFiles = append(newFiles, path)
		default:
			tracked = append(tracked, path)
		}
	}
	commands := []domain.PlannedCommand{}
	if len(newFiles) > 0 {
		commands = append(commands, domain.PlannedCommand{Arguments: pathArguments([]string{"rm", "--cached", "--force", "--quiet"}, newFiles), Note: "Unstage the new files"})
		loose = append(loose, newFiles...)
	}
	if len(tracked) > 0 {
		arguments := []string{"restore", "--staged", "--worktree", "--source=HEAD"}
		if workingCopy.Head == "" {
			arguments = []string{"restore", "--worktree"}
		}
		commands = append(commands, domain.PlannedCommand{Arguments: pathArguments(arguments, tracked), Destructive: true})
	}
	toTrash := service.settings.Bool(repositoryID, "workingCopy.untrackedToTrash")
	for _, path := range loose {
		note := "Move to the Trash"
		if !toTrash {
			note = "Delete"
		}
		commands = append(commands, domain.PlannedCommand{Arguments: []string{"(file)", path}, Note: note, Destructive: !toTrash})
	}
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	request := domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "discard", Title: describe("Discard", paths), Commands: commands,
		Changes: []string{domain.PartWorkingCopy},
		Perform: func(run func(domain.PlannedCommand) (string, error)) error {
			for _, command := range commands {
				if command.Arguments[0] == "(file)" {
					if err := removeFile(runner.WorkingDirectory(), command.Arguments[1], toTrash); err != nil {
						return err
					}
					continue
				}
				if _, err := run(command); err != nil {
					return err
				}
			}
			return nil
		},
	}
	if kept := append(append([]string{}, tracked...), newFiles...); !preview && len(kept) > 0 {
		entry, err := service.safety.Snapshot(ctx, repositoryID, describe("Discard", kept))
		if err != nil {
			return domain.Outcome{}, err
		}
		defer service.safety.Seal(ctx, entry)
	}
	return service.git.Submit(ctx, request, preview)
}

func isAdded(entries []domain.StatusEntry, path string) bool {
	for _, entry := range entries {
		if entry.Path == path {
			return entry.Status == domain.FileChangeStatusAdded
		}
	}
	return false
}

// removeFile moves an untracked file or folder to the Trash, or deletes it.
func removeFile(root string, relative string, toTrash bool) error {
	path := filepath.Join(root, relative)
	if !strings.HasPrefix(filepath.Clean(path), filepath.Clean(root)+string(filepath.Separator)) {
		return failures.New(failures.KindInvalidInput, relative+" is outside the repository")
	}
	if !toTrash {
		return os.RemoveAll(path)
	}
	if err := moveToTrash(path); err != nil {
		return failures.Wrap(failures.KindInUse, "could not move "+relative+" to the Trash", err)
	}
	return nil
}

// moveIntoFolder moves a file or folder into a trash folder, renaming it
// when the name is taken there.
func moveIntoFolder(path string, trash string) error {
	if information, err := os.Stat(trash); err != nil || !information.IsDir() {
		return fmt.Errorf("no trash folder at %s", trash)
	}
	name := filepath.Base(path)
	target := filepath.Join(trash, name)
	if _, err := os.Stat(target); err == nil {
		extension := filepath.Ext(name)
		target = filepath.Join(trash, fmt.Sprintf("%s %s%s", strings.TrimSuffix(name, extension), time.Now().Format("15.04.05.000"), extension))
	}
	return os.Rename(path, target)
}

// Ignore adds a pattern to .gitignore or to .git/info/exclude.
func (service *Service) Ignore(ctx context.Context, repositoryID string, pattern string, private bool) error {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return failures.New(failures.KindInvalidInput, "the pattern must not be empty")
	}
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return err
	}
	file := filepath.Join(runner.WorkingDirectory(), ".gitignore")
	if private {
		output, err := runner.Run(ctx, "rev-parse", "--git-path", "info/exclude")
		if err != nil {
			return gitFailure("could not find .git/info/exclude", err)
		}
		file = strings.TrimSpace(output)
		if !filepath.IsAbs(file) {
			file = filepath.Join(runner.WorkingDirectory(), file)
		}
		_ = os.MkdirAll(filepath.Dir(file), 0o755)
	}
	existing, _ := os.ReadFile(file)
	text := string(existing)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if err := os.WriteFile(file, []byte(text+pattern+"\n"), 0o644); err != nil {
		return failures.Wrap(failures.KindInvalidInput, "could not write "+file, err)
	}
	return service.submit(ctx, repositoryID, "Ignore "+pattern, domain.PlannedCommand{Arguments: []string{"rm", "--cached", "-r", "--quiet", "--ignore-unmatch", "--", pattern}})
}

// StopTracking removes files from the index but keeps them on disk.
func (service *Service) StopTracking(ctx context.Context, repositoryID string, paths []string) error {
	return service.submit(ctx, repositoryID, describe("Stop tracking", paths), domain.PlannedCommand{Arguments: pathArguments([]string{"rm", "--cached", "-r"}, paths)})
}

// RemoveFiles deletes tracked files and stages the deletion.
func (service *Service) RemoveFiles(ctx context.Context, repositoryID string, paths []string) error {
	return service.submit(ctx, repositoryID, describe("Remove", paths), domain.PlannedCommand{Arguments: pathArguments([]string{"rm", "-r"}, paths), Destructive: true})
}

// ResetFile puts a file back to its state in a commit, after a safety stash.
func (service *Service) ResetFile(ctx context.Context, repositoryID string, path string, commit string, preview bool) (domain.Outcome, error) {
	request := domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "reset", Title: "Reset " + path + " to " + short(commit),
		Commands: []domain.PlannedCommand{{Arguments: []string{"checkout", commit, "--", gitcommand.LiteralPath(path)}, Destructive: true}},
		Changes:  []string{domain.PartWorkingCopy},
	}
	if !preview {
		entry, err := service.safety.Snapshot(ctx, repositoryID, request.Title)
		if err != nil {
			return domain.Outcome{}, err
		}
		defer service.safety.Seal(ctx, entry)
	}
	return service.git.Submit(ctx, request, preview)
}

func short(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}

// RecentMessages returns the latest commit messages of a repository.
func (service *Service) RecentMessages(repositoryID string) ([]string, error) {
	limit := service.settings.Int(repositoryID, "commit.recentMessageCount")
	rows, err := service.database.Query(`SELECT message FROM commit_messages WHERE repository_id = ? ORDER BY used_at DESC LIMIT ?`, repositoryID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	messages := []string{}
	for rows.Next() {
		var message string
		if err := rows.Scan(&message); err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	return messages, rows.Err()
}

func (service *Service) rememberMessage(repositoryID string, message string) {
	_, _ = service.database.Exec(`DELETE FROM commit_messages WHERE repository_id = ? AND message = ?`, repositoryID, message)
	_, _ = service.database.Exec(`INSERT INTO commit_messages (repository_id, message, used_at) VALUES (?, ?, ?)`, repositoryID, message, database.FormatTime(time.Now()))
	_, _ = service.database.Exec(`DELETE FROM commit_messages WHERE repository_id = ? AND id NOT IN (
		SELECT id FROM commit_messages WHERE repository_id = ? ORDER BY used_at DESC LIMIT 100)`, repositoryID, repositoryID)
}
