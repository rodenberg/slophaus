package operations

import (
	"database/sql"
	"encoding/json"
	"fmt"

	"slophaus/src/domain"
	"slophaus/src/shared/database"
)

// keptOperations is how many operations the log keeps per repository.
const keptOperations = 500

// Store keeps the activity log.
type Store struct {
	database *sql.DB
}

// NewStore returns a store backed by the database.
func NewStore(connection *sql.DB) *Store {
	return &Store{database: connection}
}

func (store *Store) insert(operation domain.Operation) error {
	_, err := store.database.Exec(`INSERT INTO operations (id, repository_id, kind, title, started_at, result) VALUES (?, ?, ?, ?, ?, ?)`,
		operation.ID, operation.RepositoryID, operation.Kind, operation.Title, database.FormatTime(operation.StartedAt), operation.Result)
	return err
}

func (store *Store) finish(operation domain.Operation) error {
	commands, err := json.Marshal(operation.Commands)
	if err != nil {
		return err
	}
	if _, err := store.database.Exec(`UPDATE operations SET finished_at = ?, result = ?, message = ?, commands = ? WHERE id = ?`,
		database.FormatTime(operation.FinishedAt), operation.Result, operation.Message, string(commands), operation.ID); err != nil {
		return fmt.Errorf("saving operation: %w", err)
	}
	_, err = store.database.Exec(`DELETE FROM operations WHERE repository_id = ? AND id NOT IN (
		SELECT id FROM operations WHERE repository_id = ? ORDER BY started_at DESC LIMIT ?)`, operation.RepositoryID, operation.RepositoryID, keptOperations)
	return err
}

// List returns the latest operations of a repository, newest first.
func (store *Store) List(repositoryID string, limit int) ([]domain.Operation, error) {
	rows, err := store.database.Query(`SELECT id, repository_id, kind, title, started_at, COALESCE(finished_at, ''), result, message, commands
		FROM operations WHERE repository_id = ? ORDER BY started_at DESC LIMIT ?`, repositoryID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	operations := []domain.Operation{}
	for rows.Next() {
		var operation domain.Operation
		var started, finished, commands string
		if err := rows.Scan(&operation.ID, &operation.RepositoryID, &operation.Kind, &operation.Title, &started, &finished,
			&operation.Result, &operation.Message, &commands); err != nil {
			return nil, err
		}
		operation.StartedAt = database.ParseTime(started)
		if finished != "" {
			operation.FinishedAt = database.ParseTime(finished)
		}
		_ = json.Unmarshal([]byte(commands), &operation.Commands)
		if operation.Commands == nil {
			operation.Commands = []domain.CommandRecord{}
		}
		operations = append(operations, operation)
	}
	return operations, rows.Err()
}

// Clear empties the log of a repository.
func (store *Store) Clear(repositoryID string) error {
	_, err := store.database.Exec(`DELETE FROM operations WHERE repository_id = ? AND result != 'running'`, repositoryID)
	return err
}

// markInterrupted closes operations left running by a previous launch.
func (store *Store) markInterrupted() {
	_, _ = store.database.Exec(`UPDATE operations SET result = 'cancelled', message = 'Slophaus quit while it ran' WHERE result = 'running'`)
}
