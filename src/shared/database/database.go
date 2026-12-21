// Package database opens the sqlite database and applies the embedded schema
// migrations in order.
package database

import (
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	// The pure Go sqlite driver keeps the build free of cgo.
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

const connectionOptions = "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"

// Open opens the database file, creating it when missing, and migrates it to
// the latest schema.
func Open(path string) (*sql.DB, error) {
	connection, err := sql.Open("sqlite", path+connectionOptions)
	if err != nil {
		return nil, fmt.Errorf("opening database %s: %w", path, err)
	}
	// sqlite serialises writers; a single connection avoids busy errors.
	connection.SetMaxOpenConns(1)

	if err := migrate(connection); err != nil {
		connection.Close()
		return nil, err
	}
	return connection, nil
}

// OpenInMemory opens a migrated database that lives only in memory, used by
// tests.
func OpenInMemory() (*sql.DB, error) {
	return Open("file::memory:")
}

func migrate(connection *sql.DB) error {
	if _, err := connection.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT PRIMARY KEY)`); err != nil {
		return fmt.Errorf("creating the migrations table: %w", err)
	}

	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		return fmt.Errorf("listing migrations: %w", err)
	}
	sort.Strings(names)

	for _, name := range names {
		if err := applyMigration(connection, name); err != nil {
			return err
		}
	}
	return nil
}

func applyMigration(connection *sql.DB, name string) error {
	migrationName := strings.TrimPrefix(name, "migrations/")

	var alreadyApplied int
	if err := connection.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE name = ?`, migrationName).Scan(&alreadyApplied); err != nil {
		return fmt.Errorf("checking migration %s: %w", migrationName, err)
	}
	if alreadyApplied > 0 {
		return nil
	}

	statements, err := migrationFiles.ReadFile(name)
	if err != nil {
		return fmt.Errorf("reading migration %s: %w", migrationName, err)
	}

	transaction, err := connection.Begin()
	if err != nil {
		return fmt.Errorf("starting migration %s: %w", migrationName, err)
	}
	defer transaction.Rollback()

	if _, err := transaction.Exec(string(statements)); err != nil {
		return fmt.Errorf("applying migration %s: %w", migrationName, err)
	}
	if _, err := transaction.Exec(`INSERT INTO schema_migrations (name) VALUES (?)`, migrationName); err != nil {
		return fmt.Errorf("recording migration %s: %w", migrationName, err)
	}
	return transaction.Commit()
}
