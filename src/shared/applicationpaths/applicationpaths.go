// Package applicationpaths locates the files Slophaus keeps on this computer:
// the database, user themes, icon sets, plugins, custom actions, logs and the
// helper channel (section 8.1 of the plan).
package applicationpaths

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	applicationDirectoryName = "slophaus"
	privateDirectoryMode     = 0o700
)

// Paths holds the absolute locations of the application files.
type Paths struct {
	Root string
}

// dataDirectoryVariable names another folder for the data, such as a fresh
// one to try a first launch without touching the real data.
const dataDirectoryVariable = "SLOPHAUS_DATA_DIRECTORY"

// Resolve returns the paths under the user configuration directory, or under
// the folder SLOPHAUS_DATA_DIRECTORY names, and creates the directories that
// must exist.
func Resolve() (Paths, error) {
	if directory := os.Getenv(dataDirectoryVariable); directory != "" {
		return ResolveAt(directory)
	}
	configurationDirectory, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, fmt.Errorf("locating the configuration directory: %w", err)
	}
	return ResolveAt(filepath.Join(configurationDirectory, applicationDirectoryName))
}

// ResolveAt returns the paths under an explicit root, used by tests.
func ResolveAt(root string) (Paths, error) {
	paths := Paths{Root: root}
	for _, directory := range []string{root, paths.ThemesDirectory(), paths.IconsDirectory(), paths.PluginsDirectory(), paths.LogsDirectory(), paths.HelperDirectory()} {
		if err := os.MkdirAll(directory, privateDirectoryMode); err != nil {
			return Paths{}, fmt.Errorf("creating %s: %w", directory, err)
		}
	}
	return paths, nil
}

// DatabaseFile is the SQLite database.
func (paths Paths) DatabaseFile() string {
	return filepath.Join(paths.Root, "slophaus.db")
}

// ThemesDirectory holds user themes, one JSON file per theme.
func (paths Paths) ThemesDirectory() string {
	return filepath.Join(paths.Root, "themes")
}

// IconsDirectory holds user icon sets, one folder per set.
func (paths Paths) IconsDirectory() string {
	return filepath.Join(paths.Root, "icons")
}

// PluginsDirectory holds plugins, one directory per plugin.
func (paths Paths) PluginsDirectory() string {
	return filepath.Join(paths.Root, "plugins")
}

// CustomActionsFile holds the user's custom actions.
func (paths Paths) CustomActionsFile() string {
	return filepath.Join(paths.Root, "custom-actions.json")
}

// CommitTemplateFile is the global commit template, when not using Git's.
func (paths Paths) CommitTemplateFile() string {
	return filepath.Join(paths.Root, "commit-template.txt")
}

// LogsDirectory holds the application logs.
func (paths Paths) LogsDirectory() string {
	return filepath.Join(paths.Root, "logs")
}

// HelperDirectory holds the socket and token the helper subcommands use to
// reach the running application.
func (paths Paths) HelperDirectory() string {
	return filepath.Join(paths.Root, "helper")
}

// TemporaryDirectory holds files made for one operation, such as the todo
// list of an interactive rebase.
func (paths Paths) TemporaryDirectory() string {
	return filepath.Join(os.TempDir(), "slophaus")
}
