// Package repositories keeps the list of repositories Slophaus knows, in
// groups, and adds, creates, scans and clones them (F-REPO, F-CLONE).
package repositories

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"slophaus/src/domain"
	"slophaus/src/shared/database"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/pathidentity"
)

const repositoryColumns = "id, name, path, COALESCE(group_id, ''), position, pinned, hidden, avatar_color, avatar_letter, trusted, COALESCE(last_opened_at, '')"

// Store keeps repositories and groups in the database.
type Store struct {
	database *sql.DB
}

// NewStore returns a store backed by the database.
func NewStore(connection *sql.DB) *Store {
	return &Store{database: connection}
}

type scanner interface {
	Scan(destinations ...any) error
}

func scanRepository(row scanner) (domain.Repository, error) {
	var repository domain.Repository
	var lastOpened string
	err := row.Scan(&repository.ID, &repository.Name, &repository.Path, &repository.GroupID, &repository.Position,
		&repository.Pinned, &repository.Hidden, &repository.AvatarColor, &repository.AvatarLetter, &repository.Trusted, &lastOpened)
	if lastOpened != "" {
		repository.LastOpenedAt = database.ParseTime(lastOpened)
	}
	return repository, err
}

// List returns every repository in list order.
func (store *Store) List() ([]domain.Repository, error) {
	rows, err := store.database.Query(`SELECT ` + repositoryColumns + ` FROM repositories ORDER BY pinned DESC, position, name COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("listing repositories: %w", err)
	}
	defer rows.Close()
	repositories := []domain.Repository{}
	for rows.Next() {
		repository, err := scanRepository(rows)
		if err != nil {
			return nil, err
		}
		repositories = append(repositories, repository)
	}
	return repositories, rows.Err()
}

// Find returns one repository.
func (store *Store) Find(id string) (domain.Repository, error) {
	repository, err := scanRepository(store.database.QueryRow(`SELECT `+repositoryColumns+` FROM repositories WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Repository{}, failures.New(failures.KindNotFound, "repository not found")
	}
	return repository, err
}

// FindByPath returns the repository registered at the path, however it is
// written.
func (store *Store) FindByPath(path string) (domain.Repository, bool, error) {
	repositories, err := store.List()
	if err != nil {
		return domain.Repository{}, false, err
	}
	for _, repository := range repositories {
		if pathidentity.Same(repository.Path, path) {
			return repository, true, nil
		}
	}
	return domain.Repository{}, false, nil
}

// Save inserts or updates a repository.
func (store *Store) Save(repository domain.Repository) error {
	var lastOpened any
	if !repository.LastOpenedAt.IsZero() {
		lastOpened = database.FormatTime(repository.LastOpenedAt)
	}
	_, err := store.database.Exec(`
		INSERT INTO repositories (id, name, path, group_id, position, pinned, hidden, avatar_color, avatar_letter, trusted, last_opened_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, path = excluded.path, group_id = excluded.group_id,
			position = excluded.position, pinned = excluded.pinned, hidden = excluded.hidden,
			avatar_color = excluded.avatar_color, avatar_letter = excluded.avatar_letter,
			trusted = excluded.trusted, last_opened_at = excluded.last_opened_at`,
		repository.ID, repository.Name, repository.Path, nullIfEmpty(repository.GroupID), repository.Position,
		repository.Pinned, repository.Hidden, repository.AvatarColor, repository.AvatarLetter, repository.Trusted,
		lastOpened, database.FormatTime(time.Now()))
	if err != nil {
		return fmt.Errorf("saving repository %s: %w", repository.Name, err)
	}
	return nil
}

// Delete removes a repository from the list; its folder is untouched.
func (store *Store) Delete(id string) error {
	_, err := store.database.Exec(`DELETE FROM repositories WHERE id = ?`, id)
	return err
}

// NextPosition returns the position after the last repository or group.
func (store *Store) NextPosition() (int, error) {
	var position int
	err := store.database.QueryRow(`SELECT COALESCE(MAX(position), -1) + 1 FROM (SELECT position FROM repositories UNION ALL SELECT position FROM repository_groups)`).Scan(&position)
	return position, err
}

// Reorder gives repositories and groups the positions of their order.
func (store *Store) Reorder(identifiers []string) error {
	transaction, err := store.database.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	for position, identifier := range identifiers {
		if _, err := transaction.Exec(`UPDATE repositories SET position = ? WHERE id = ?`, position, identifier); err != nil {
			return err
		}
		if _, err := transaction.Exec(`UPDATE repository_groups SET position = ? WHERE id = ?`, position, identifier); err != nil {
			return err
		}
	}
	return transaction.Commit()
}

// Groups returns every group in order.
func (store *Store) Groups() ([]domain.RepositoryGroup, error) {
	rows, err := store.database.Query(`SELECT id, name, color, position, pinned FROM repository_groups ORDER BY pinned DESC, position`)
	if err != nil {
		return nil, fmt.Errorf("listing groups: %w", err)
	}
	defer rows.Close()
	groups := []domain.RepositoryGroup{}
	for rows.Next() {
		var group domain.RepositoryGroup
		if err := rows.Scan(&group.ID, &group.Name, &group.Color, &group.Position, &group.Pinned); err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, rows.Err()
}

// SaveGroup inserts or updates a group.
func (store *Store) SaveGroup(group domain.RepositoryGroup) error {
	_, err := store.database.Exec(`
		INSERT INTO repository_groups (id, name, color, position, pinned, created_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, color = excluded.color, position = excluded.position, pinned = excluded.pinned`,
		group.ID, group.Name, group.Color, group.Position, group.Pinned, database.FormatTime(time.Now()))
	return err
}

// DeleteGroup removes a group; its repositories leave it.
func (store *Store) DeleteGroup(id string) error {
	_, err := store.database.Exec(`DELETE FROM repository_groups WHERE id = ?`, id)
	return err
}

func nullIfEmpty(value string) any {
	if value == "" {
		return nil
	}
	return value
}
