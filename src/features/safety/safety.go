// Package safety records what a destructive action removes, so it can be
// undone: a safety stash of the working copy kept under a private reference,
// or the hash of a deleted branch, tag or stash (F-SAFE, section 6.20).
package safety

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"slophaus/src/domain"
	"slophaus/src/shared/database"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

// referencePrefix keeps safety stashes out of the normal stash list.
const referencePrefix = "refs/slophaus/safety/"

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
}

// NewService returns the safety service.
func NewService(connection *sql.DB, git Git, settings Settings) *Service {
	return &Service{database: connection, git: git, settings: settings}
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
// `git stash create`, kept under a private reference. A clean working copy
// gives no stash and no error. When the stash cannot be made the action must
// stop, so the error is returned.
func (service *Service) Snapshot(ctx context.Context, repositoryID string, title string) (string, error) {
	if !service.settings.Bool(repositoryID, "safety.stashBeforeDestructive") {
		return "", nil
	}
	path, err := service.git.Path(repositoryID)
	if err != nil {
		return "", err
	}
	runner := gitcommand.NewRunner(path)
	output, err := runner.Run(ctx, "stash", "create", "Slophaus safety: "+title)
	if err != nil {
		if commandError, ok := gitcommand.AsCommandError(err); ok && strings.Contains(commandError.Output, "You do not have the initial commit yet") {
			return "", nil
		}
		return "", failures.Wrap(failures.KindGitFailed, "could not make a safety stash, so nothing was changed", err)
	}
	hash := strings.TrimSpace(output)
	if hash == "" {
		return "", nil
	}
	id := uuid.NewString()
	if _, err := runner.Run(ctx, "update-ref", referencePrefix+id, hash); err != nil {
		return "", failures.Wrap(failures.KindGitFailed, "could not keep the safety stash, so nothing was changed", err)
	}
	now := time.Now()
	_, err = service.database.Exec(`INSERT INTO safety_entries (id, repository_id, kind, name, object, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, repositoryID, domain.SafetyStash, title, hash, database.FormatTime(now), database.FormatTime(now.Add(service.keepDays(repositoryID))))
	return hash, err
}

// Entries returns what can be undone in a repository, newest first.
func (service *Service) Entries(repositoryID string) ([]domain.SafetyEntry, error) {
	rows, err := service.database.Query(`SELECT id, repository_id, COALESCE(operation_id, ''), kind, name, object, created_at, expires_at
		FROM safety_entries WHERE repository_id = ? ORDER BY created_at DESC`, repositoryID)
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

// Undo restores an entry: reapplies a safety stash, recreates a branch or a
// tag, or stores a dropped stash again.
func (service *Service) Undo(ctx context.Context, id string) (domain.Outcome, error) {
	entry, err := service.find(id)
	if err != nil {
		return domain.Outcome{}, err
	}
	var arguments []string
	switch entry.Kind {
	case domain.SafetyStash:
		arguments = []string{"stash", "apply", "--index", entry.Object}
	case domain.SafetyBranch:
		arguments = []string{"branch", entry.Name, entry.Object}
	case domain.SafetyTag:
		arguments = []string{"tag", entry.Name, entry.Object}
	case domain.SafetyStashDrop:
		arguments = []string{"stash", "store", "--message", entry.Name, entry.Object}
	default:
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "unknown safety entry")
	}
	outcome, err := service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: entry.RepositoryID, Kind: "undo", Title: "Undo: " + entry.Name,
		Commands: []domain.PlannedCommand{{Arguments: arguments}},
	}, false)
	if err == nil && entry.Kind != domain.SafetyStash {
		_ = service.Discard(ctx, id)
	}
	return outcome, err
}

// Discard forgets an entry and its private reference.
func (service *Service) Discard(ctx context.Context, id string) error {
	entry, err := service.find(id)
	if err != nil {
		return err
	}
	if entry.Kind == domain.SafetyStash {
		if path, err := service.git.Path(entry.RepositoryID); err == nil {
			_, _ = gitcommand.NewRunner(path).Run(ctx, "update-ref", "-d", referencePrefix+entry.ID)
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
