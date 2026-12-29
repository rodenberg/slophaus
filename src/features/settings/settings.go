// Package settings stores the preferences of section 9.2 as key and value
// pairs with defaults, per repository overrides, and reads and writes Git's
// own configuration for the settings Git already has (section 9.1).
package settings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
	"slophaus/src/shared/gitconfiguration"
)

// Defaults are the preferences of section 9.2. Keys missing here cannot be
// set, so a typo shows at once.
var Defaults = map[string]string{
	"general.restoreTabs":                   "true",
	"general.cloneFolder":                   "",
	"general.openIn":                        "tabs",
	"general.language":                      "en",
	"git.executable":                        "",
	"sourceControl.fetchIntervalMinutes":    "10",
	"synchronization.networkTimeoutSeconds": "60",
	"synchronization.forcePush":             "lease",
	"synchronization.pushAfterCommit":       "false",
	"references.protectedBranches":          "main, master, develop, release/*",
	"safety.previewCommands":                "true",
	"safety.stashBeforeDestructive":         "true",
	"safety.keepDays":                       "14",
	"workingCopy.untrackedToTrash":          "true",
	"workingCopy.stagingMode":               "split",
	"commit.recentMessageCount":             "20",
	"commit.subjectGuide":                   "50",
	"commit.bodyGuide":                      "72",
	"commit.spellCheck":                     "true",
	"commit.scanForSecrets":                 "true",
	"commit.autoGenerateMessage":            "false",
	"assistant.provider":                    "delphi",
	"assistant.address":                     "",
	"assistant.model":                       "",
	"diffs.contextLines":                    "3",
	"diffs.ignoreWhitespace":                "false",
	"diffs.tabWidth":                        "4",
	"diffs.wordHighlights":                  "true",
	"diffs.largeFileKilobytes":              "512",
	"history.order":                         "date",
	"history.topologyLimit":                 "200000",
	"history.showStashes":                   "false",
	"links.patterns":                        "[]",
	"worktrees.folder":                      "../{name}.worktrees",
	"watching.intervalMilliseconds":         "1500",
	"notifications.operationFinished":       "true",
	"notifications.operationFailed":         "true",
	"notifications.newCommits":              "true",
	"avatars.source":                        "initials",
	"updates.automatic":                     "true",
	"tools.editor":                          "",
	"tools.terminal":                        "",
	"tools.diffTool":                        "",
	"tools.mergeTool":                       "",
	"conflicts.rerere":                      "false",
}

// RepositoryOverridable are the keys marked R in section 9.2.
var RepositoryOverridable = map[string]bool{
	"sourceControl.fetchIntervalMinutes": true,
	"synchronization.pushAfterCommit":    true,
	"references.protectedBranches":       true,
	"safety.keepDays":                    true,
	"workingCopy.stagingMode":            true,
	"diffs.tabWidth":                     true,
	"history.order":                      true,
	"links.patterns":                     true,
	"worktrees.folder":                   true,
}

// GitKeys are the Git configuration keys the settings pages show (9.1).
var GitKeys = []string{
	"user.name", "user.email", "init.defaultBranch", "pull.rebase", "pull.ff", "rebase.autoStash", "merge.autoStash",
	"fetch.prune", "rebase.autoSquash", "commit.gpgSign", "tag.gpgSign", "gpg.format", "user.signingKey",
	"commit.template", "rerere.enabled", "diff.tool", "merge.tool", "submodule.recurse", "push.autoSetupRemote",
}

// Locator finds the folder of a registered repository.
type Locator interface {
	Locate(repositoryID string) (path string, trusted bool, err error)
}

// Store keeps preferences in the database.
type Store struct {
	database *sql.DB
	locator  Locator
}

// NewStore returns a store backed by the database.
func NewStore(connection *sql.DB, locator Locator) *Store {
	return &Store{database: connection, locator: locator}
}

// Get returns the value of a preference, or its default.
func (store *Store) Get(key string) string {
	var value string
	err := store.database.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if err != nil {
		return Defaults[key]
	}
	return value
}

// ForRepository returns a preference with the repository's override.
func (store *Store) ForRepository(repositoryID string, key string) string {
	if repositoryID != "" && RepositoryOverridable[key] {
		var value string
		err := store.database.QueryRow(`SELECT value FROM repository_settings WHERE repository_id = ? AND key = ?`, repositoryID, key).Scan(&value)
		if err == nil {
			return value
		}
	}
	return store.Get(key)
}

// Bool reads a boolean preference.
func (store *Store) Bool(repositoryID string, key string) bool {
	return store.ForRepository(repositoryID, key) == "true"
}

// Int reads a number preference; an unreadable value gives the default.
func (store *Store) Int(repositoryID string, key string) int {
	value, err := strconv.Atoi(strings.TrimSpace(store.ForRepository(repositoryID, key)))
	if err != nil {
		value, _ = strconv.Atoi(Defaults[key])
	}
	return value
}

// List reads a comma separated preference.
func (store *Store) List(repositoryID string, key string) []string {
	items := []string{}
	for _, item := range strings.Split(store.ForRepository(repositoryID, key), ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

// NetworkTimeout is the inactivity limit of network commands.
func (store *Store) NetworkTimeout() time.Duration {
	return time.Duration(store.Int("", "synchronization.networkTimeoutSeconds")) * time.Second
}

func (store *Store) set(key string, value string) error {
	if _, known := Defaults[key]; !known {
		return failures.New(failures.KindInvalidInput, "unknown setting "+key)
	}
	_, err := store.database.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	if err != nil {
		return fmt.Errorf("saving setting %s: %w", key, err)
	}
	if key == "git.executable" {
		gitcommand.SetExecutable(value)
	}
	return nil
}

// Service lets the frontend read and change preferences.
type Service struct {
	store *Store
}

// NewService returns the settings service.
func NewService(store *Store) *Service {
	return &Service{store: store}
}

// All returns every preference with its current value.
func (service *Service) All() map[string]string {
	values := map[string]string{}
	for key := range Defaults {
		values[key] = service.store.Get(key)
	}
	return values
}

// Set changes a preference. It applies at once; there is no Save button.
func (service *Service) Set(key string, value string) error {
	return service.store.set(key, value)
}

// Reset returns a preference to its default.
func (service *Service) Reset(key string) error {
	_, err := service.store.database.Exec(`DELETE FROM settings WHERE key = ?`, key)
	return err
}

// RepositoryValues returns the overrides of one repository.
func (service *Service) RepositoryValues(repositoryID string) (map[string]string, error) {
	rows, err := service.store.database.Query(`SELECT key, value FROM repository_settings WHERE repository_id = ?`, repositoryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		values[key] = value
	}
	return values, rows.Err()
}

// SetRepository overrides a preference for one repository; an empty value
// removes the override.
func (service *Service) SetRepository(repositoryID string, key string, value string) error {
	if !RepositoryOverridable[key] {
		return failures.New(failures.KindInvalidInput, key+" cannot be set per repository")
	}
	if value == "" {
		_, err := service.store.database.Exec(`DELETE FROM repository_settings WHERE repository_id = ? AND key = ?`, repositoryID, key)
		return err
	}
	_, err := service.store.database.Exec(`INSERT INTO repository_settings (repository_id, key, value) VALUES (?, ?, ?)
		ON CONFLICT (repository_id, key) DO UPDATE SET value = excluded.value`, repositoryID, key, value)
	return err
}

func (service *Service) runner(repositoryID string) (*gitcommand.Runner, error) {
	if repositoryID == "" {
		return gitcommand.NewRunner(homeDirectory()), nil
	}
	path, _, err := service.store.locator.Locate(repositoryID)
	if err != nil {
		return nil, err
	}
	return gitcommand.NewRunner(path), nil
}

// GitConfiguration returns the Git settings of section 9.1 and where each
// comes from. Without a repository only the global values are read.
func (service *Service) GitConfiguration(ctx context.Context, repositoryID string) ([]gitconfiguration.Value, error) {
	runner, err := service.runner(repositoryID)
	if err != nil {
		return nil, err
	}
	scope := gitconfiguration.ScopeAny
	if repositoryID == "" {
		scope = gitconfiguration.ScopeGlobal
	}
	values := make([]gitconfiguration.Value, 0, len(GitKeys))
	for _, key := range GitKeys {
		values = append(values, gitconfiguration.Get(ctx, runner, scope, key))
	}
	return values, nil
}

// SetGitConfiguration writes a Git setting to the global configuration or
// the repository's; an empty value removes it.
func (service *Service) SetGitConfiguration(ctx context.Context, repositoryID string, global bool, key string, value string) error {
	runner, err := service.runner(repositoryID)
	if err != nil {
		return err
	}
	scope := gitconfiguration.ScopeRepository
	if global || repositoryID == "" {
		scope = gitconfiguration.ScopeGlobal
	}
	if value == "" {
		err = gitconfiguration.Unset(ctx, runner, scope, key)
	} else {
		err = gitconfiguration.Set(ctx, runner, scope, key, value)
	}
	if err != nil {
		var commandError *gitcommand.CommandError
		if errors.As(err, &commandError) {
			return failures.Wrap(failures.KindGitFailed, commandError.Reason(), err)
		}
	}
	return err
}
