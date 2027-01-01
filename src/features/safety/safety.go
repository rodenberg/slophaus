// Package safety records what a destructive action removes, so it can be
// undone: a safety stash of the working copy kept under a private reference,
// or the hash of a deleted branch, tag or stash (F-SAFE, section 6.20).
package safety

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"slophaus/src/domain"
	"slophaus/src/shared/database"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

// referencePrefix keeps safety stashes out of the normal stash list.
// afterPrefix keeps what the action left behind: the difference between the
// two is what the action removed, and all that Undo brings back.
const (
	referencePrefix = "refs/slophaus/safety/"
	afterPrefix     = "refs/slophaus/after/"
)

// Git is the part of the operations queue this feature uses.
type Git interface {
	Path(repositoryID string) (string, error)
	Submit(ctx context.Context, request domain.OperationRequest, preview bool) (domain.Outcome, error)
}

// Settings gives the preferences this feature reads.
type Settings interface {
	Int(repositoryID string, key string) int
	Bool(repositoryID string, key string) bool
}

// Service records and undoes destructive actions.
type Service struct {
	database *sql.DB
	git      Git
	settings Settings

	mutex sync.Mutex
	// untracked names the untracked files in a snapshot until it is sealed.
	untracked map[string][]string
}

// NewService returns the safety service.
func NewService(connection *sql.DB, git Git, settings Settings) *Service {
	return &Service{database: connection, git: git, settings: settings, untracked: map[string][]string{}}
}

func (service *Service) keepDays(repositoryID string) time.Duration {
	return time.Duration(service.settings.Int(repositoryID, "safety.keepDays")) * 24 * time.Hour
}

// Record keeps the hash of something about to be removed.
func (service *Service) Record(repositoryID string, kind string, name string, object string) error {
	if object == "" {
		return nil
	}
	now := time.Now()
	_, err := service.database.Exec(`INSERT INTO safety_entries (id, repository_id, kind, name, object, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), repositoryID, kind, name, object, database.FormatTime(now), database.FormatTime(now.Add(service.keepDays(repositoryID))))
	if err != nil {
		return fmt.Errorf("recording a safety entry: %w", err)
	}
	return nil
}

// Snapshot makes a safety stash of the working copy and the index with
// `git stash create`, kept under a private reference, and returns the
// identifier of its entry. Untracked files are only in it when named. A clean
// working copy gives no entry and no error. When the stash cannot be made the
// action must stop, so the error is returned.
func (service *Service) Snapshot(ctx context.Context, repositoryID string, title string, untracked ...string) (string, error) {
	if !service.settings.Bool(repositoryID, "safety.stashBeforeDestructive") {
		return "", nil
	}
	path, err := service.git.Path(repositoryID)
	if err != nil {
		return "", err
	}
	runner := gitcommand.NewRunner(path)
	hash, err := capture(ctx, runner, title, untracked)
	if err != nil {
		return "", failures.Wrap(failures.KindGitFailed, "could not make a safety stash, so nothing was changed", err)
	}
	if hash == "" {
		return "", nil
	}
	id, err := service.keep(ctx, runner, domain.SafetyEntry{RepositoryID: repositoryID, Kind: domain.SafetyStash, Name: title, Object: hash}, hash, "")
	if err == nil && len(untracked) > 0 {
		service.mutex.Lock()
		service.untracked[id] = untracked
		service.mutex.Unlock()
	}
	return id, err
}

// SnapshotReset records where the current branch is before a hard reset,
// with a safety stash of the working copy when there is something in it.
func (service *Service) SnapshotReset(ctx context.Context, repositoryID string, title string) (string, error) {
	path, err := service.git.Path(repositoryID)
	if err != nil {
		return "", err
	}
	runner := gitcommand.NewRunner(path)
	head, err := output(ctx, runner, nil, "rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		return "", nil
	}
	kept := head
	if service.settings.Bool(repositoryID, "safety.stashBeforeDestructive") {
		hash, err := capture(ctx, runner, title, nil)
		if err != nil {
			return "", failures.Wrap(failures.KindGitFailed, "could not make a safety stash, so nothing was changed", err)
		}
		if hash != "" {
			kept = hash
		}
	}
	return service.keep(ctx, runner, domain.SafetyEntry{RepositoryID: repositoryID, Kind: domain.SafetyReset, Name: title, Object: head}, kept, currentBranch(ctx, runner))
}

func currentBranch(ctx context.Context, runner *gitcommand.Runner) string {
	branch, _ := output(ctx, runner, nil, "symbolic-ref", "--quiet", "--short", "HEAD")
	return branch
}

// keep stores an entry whose commit stays alive under a private reference.
func (service *Service) keep(ctx context.Context, runner *gitcommand.Runner, entry domain.SafetyEntry, commit string, branch string) (string, error) {
	id := uuid.NewString()
	if _, err := runner.Run(ctx, "update-ref", referencePrefix+id, commit); err != nil {
		return "", failures.Wrap(failures.KindGitFailed, "could not keep the safety stash, so nothing was changed", err)
	}
	now := time.Now()
	_, err := service.database.Exec(`INSERT INTO safety_entries (id, repository_id, kind, name, object, branch, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, entry.RepositoryID, entry.Kind, entry.Name, entry.Object, branch, database.FormatTime(now), database.FormatTime(now.Add(service.keepDays(entry.RepositoryID))))
	return id, err
}

// Seal records what the action after a snapshot left behind. An action that
// changed nothing, such as one git refused, leaves nothing to undo, so its
// entry is dropped.
func (service *Service) Seal(ctx context.Context, id string) {
	if id == "" {
		return
	}
	ctx = context.WithoutCancel(ctx)
	service.mutex.Lock()
	untracked := service.untracked[id]
	delete(service.untracked, id)
	service.mutex.Unlock()
	entry, err := service.find(id)
	if err != nil {
		return
	}
	path, err := service.git.Path(entry.RepositoryID)
	if err != nil {
		return
	}
	runner := gitcommand.NewRunner(path)
	kept, err := output(ctx, runner, nil, "rev-parse", "--verify", referencePrefix+id)
	if err != nil {
		return
	}
	if entry.Kind == domain.SafetyReset && kept == entry.Object {
		kept = ""
	}
	left, err := capture(ctx, runner, entry.Name, untracked)
	if err != nil {
		return
	}
	after, err := read(ctx, runner, left)
	if err != nil {
		return
	}
	head, _ := output(ctx, runner, nil, "rev-parse", "--verify", "--quiet", "HEAD")
	moved := entry.Kind == domain.SafetyReset && head != entry.Object
	if before, err := read(ctx, runner, kept); err == nil && before == after && !moved {
		_ = service.Discard(ctx, id)
		return
	}
	if entry.Kind != domain.SafetyReset {
		if head, err = commit(ctx, runner, entry.Name, after); err != nil {
			return
		}
	}
	_, _ = runner.Run(ctx, "update-ref", afterPrefix+id, head)
}

// Entries returns what can be undone in a repository, newest first.
func (service *Service) Entries(repositoryID string) ([]domain.SafetyEntry, error) {
	rows, err := service.database.Query(`SELECT id, repository_id, COALESCE(operation_id, ''), kind, name, object, created_at, expires_at
		FROM safety_entries WHERE repository_id = ? ORDER BY rowid DESC`, repositoryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []domain.SafetyEntry{}
	for rows.Next() {
		var entry domain.SafetyEntry
		var created, expires string
		if err := rows.Scan(&entry.ID, &entry.RepositoryID, &entry.OperationID, &entry.Kind, &entry.Name, &entry.Object, &created, &expires); err != nil {
			return nil, err
		}
		entry.CreatedAt = database.ParseTime(created)
		entry.ExpiresAt = database.ParseTime(expires)
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (service *Service) find(id string) (domain.SafetyEntry, error) {
	var entry domain.SafetyEntry
	err := service.database.QueryRow(`SELECT id, repository_id, kind, name, object FROM safety_entries WHERE id = ?`, id).
		Scan(&entry.ID, &entry.RepositoryID, &entry.Kind, &entry.Name, &entry.Object)
	if err == sql.ErrNoRows {
		return entry, failures.New(failures.KindNotFound, "this entry has expired")
	}
	return entry, err
}

// Latest returns the newest entry of a repository, for the Undo button of
// the toast after a destructive action.
func (service *Service) Latest(repositoryID string) (domain.SafetyEntry, error) {
	entries, err := service.Entries(repositoryID)
	if err != nil || len(entries) == 0 {
		return domain.SafetyEntry{}, err
	}
	return entries[0], nil
}

// Undo restores an entry: brings back what a discard removed, moves a branch
// back after a hard reset, recreates a branch or a tag, or stores a dropped
// stash again. It never overwrites newer changes.
func (service *Service) Undo(ctx context.Context, id string) (domain.Outcome, error) {
	entry, err := service.find(id)
	if err != nil {
		return domain.Outcome{}, err
	}
	var commands []domain.PlannedCommand
	switch entry.Kind {
	case domain.SafetyStash:
		commands, err = service.planRestore(ctx, entry)
	case domain.SafetyReset:
		commands, err = service.planResetBack(ctx, entry)
	case domain.SafetyBranch:
		commands = []domain.PlannedCommand{{Arguments: []string{"branch", entry.Name, entry.Object}}}
	case domain.SafetyTag:
		commands = []domain.PlannedCommand{{Arguments: []string{"tag", entry.Name, entry.Object}}}
	case domain.SafetyStashDrop:
		commands = []domain.PlannedCommand{{Arguments: []string{"stash", "store", "--message", entry.Name, entry.Object}}}
	default:
		err = failures.New(failures.KindInvalidInput, "unknown safety entry")
	}
	if err != nil {
		return domain.Outcome{}, err
	}
	outcome, err := service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: entry.RepositoryID, Kind: "undo", Title: "Undo: " + entry.Name, Commands: commands,
	}, false)
	if err == nil {
		_ = service.Discard(ctx, id)
	}
	return outcome, err
}

// planRestore brings back what the action removed as a patch, so other files
// and newer edits stay as they are. An entry without a record of what the
// action left (a checkout that discarded changes) is applied as a stash.
func (service *Service) planRestore(ctx context.Context, entry domain.SafetyEntry) ([]domain.PlannedCommand, error) {
	path, err := service.git.Path(entry.RepositoryID)
	if err != nil {
		return nil, err
	}
	runner := gitcommand.NewRunner(path)
	left, err := output(ctx, runner, nil, "rev-parse", "--verify", "--quiet", afterPrefix+entry.ID)
	if err != nil {
		return []domain.PlannedCommand{{Arguments: []string{"stash", "apply", "--index", entry.Object}}}, nil
	}
	before, err := read(ctx, runner, entry.Object)
	if err != nil {
		return nil, failures.Wrap(failures.KindGitFailed, "could not read the safety copy", err)
	}
	after, err := read(ctx, runner, left)
	if err != nil {
		return nil, failures.Wrap(failures.KindGitFailed, "could not read the safety copy", err)
	}
	commands := []domain.PlannedCommand{}
	for _, part := range []struct {
		from, to  string
		arguments []string
	}{
		{after.index, before.index, []string{"apply", "--cached", "--whitespace=nowarn"}},
		{after.workingCopy, before.workingCopy, []string{"apply", "--whitespace=nowarn"}},
	} {
		patch, err := difference(ctx, runner, part.from, part.to)
		if err != nil {
			return nil, failures.Wrap(failures.KindGitFailed, "could not read the safety copy", err)
		}
		if patch == "" {
			continue
		}
		// Checked first, so a refusal changes neither the index nor the files.
		if _, err := runner.RunWithInput(ctx, strings.NewReader(patch), append(part.arguments, "--check", "-")...); err != nil {
			return nil, failures.Wrap(failures.KindWouldOverwrite, "the same lines changed since, so nothing was restored. The safety copy is still kept", err)
		}
		commands = append(commands, domain.PlannedCommand{Arguments: append(part.arguments, "-"), Input: patch})
	}
	return commands, nil
}

// planResetBack moves the branch back to where it was before a hard reset,
// then reapplies the changes that were in the working copy.
func (service *Service) planResetBack(ctx context.Context, entry domain.SafetyEntry) ([]domain.PlannedCommand, error) {
	path, err := service.git.Path(entry.RepositoryID)
	if err != nil {
		return nil, err
	}
	runner := gitcommand.NewRunner(path)
	var branch string
	if err := service.database.QueryRow(`SELECT branch FROM safety_entries WHERE id = ?`, entry.ID).Scan(&branch); err != nil {
		return nil, err
	}
	if currentBranch(ctx, runner) != branch {
		if branch == "" {
			return nil, failures.New(failures.KindInvalidInput, "the reset was made without a branch checked out; check out "+entry.Object[:7]+" to get back to it")
		}
		return nil, failures.New(failures.KindInvalidInput, "check out "+branch+" first: that is the branch the reset moved")
	}
	head, _ := output(ctx, runner, nil, "rev-parse", "--verify", "--quiet", "HEAD")
	left, err := output(ctx, runner, nil, "rev-parse", "--verify", "--quiet", afterPrefix+entry.ID)
	if err != nil || head != left {
		return nil, failures.New(failures.KindInvalidInput, "the branch has moved since the reset, so nothing was changed. The commit before it was "+entry.Object[:7])
	}
	commands := []domain.PlannedCommand{{Arguments: []string{"reset", "--keep", entry.Object}}}
	kept, err := output(ctx, runner, nil, "rev-parse", "--verify", referencePrefix+entry.ID)
	if err != nil {
		return nil, failures.Wrap(failures.KindGitFailed, "could not read the safety copy", err)
	}
	if kept != entry.Object {
		if changes, err := output(ctx, runner, nil, "status", "--porcelain", "--untracked-files=no"); err != nil || changes != "" {
			return nil, failures.New(failures.KindWouldOverwrite, "commit or stash your current changes first, then undo the reset")
		}
		commands = append(commands, domain.PlannedCommand{Arguments: []string{"stash", "apply", "--index", kept}})
	}
	return commands, nil
}

// Discard forgets an entry and its private references.
func (service *Service) Discard(ctx context.Context, id string) error {
	entry, err := service.find(id)
	if err != nil {
		return err
	}
	if entry.Kind == domain.SafetyStash || entry.Kind == domain.SafetyReset {
		if path, err := service.git.Path(entry.RepositoryID); err == nil {
			runner := gitcommand.NewRunner(path)
			_, _ = runner.Run(ctx, "update-ref", "-d", referencePrefix+entry.ID)
			_, _ = runner.Run(ctx, "update-ref", "-d", afterPrefix+entry.ID)
		}
	}
	_, err = service.database.Exec(`DELETE FROM safety_entries WHERE id = ?`, id)
	return err
}

// Expire removes entries past their date. It runs at launch.
func (service *Service) Expire(ctx context.Context) {
	rows, err := service.database.Query(`SELECT id FROM safety_entries WHERE expires_at < ?`, database.FormatTime(time.Now()))
	if err != nil {
		return
	}
	identifiers := []string{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			identifiers = append(identifiers, id)
		}
	}
	rows.Close()
	for _, id := range identifiers {
		_ = service.Discard(ctx, id)
	}
}
