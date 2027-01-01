// Package executablelookup finds command line tools for a graphical
// application. On macOS an application started from the Finder or the Dock
// receives a minimal PATH, so tools installed by npm, bun, Homebrew or their
// own installers are not found by exec.LookPath alone.
package executablelookup

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrNotFound is returned when an executable is neither on the PATH nor in a
// known installation directory.
var ErrNotFound = errors.New("executable not found")

// knownDirectories lists installation directories that are commonly missing
// from the PATH of a graphical application, relative to the home directory
// when they do not start with a slash.
var knownDirectories = []string{
	".local/bin",
	".claude/local",
	".opencode/bin",
	".pi/agent/bin",
	".bun/bin",
	".npm-global/bin",
	".cargo/bin",
	"go/bin",
	"/opt/homebrew/bin",
	"/usr/local/bin",
}

// Directories returns the directories of the login shell PATH, once loaded,
// followed by the known installation directories, as absolute paths.
func Directories() []string {
	homeDirectory, _ := os.UserHomeDir()
	directories := loadedLoginShellDirectories()
	for _, directory := range knownDirectories {
		if filepath.IsAbs(directory) {
			directories = append(directories, directory)
			continue
		}
		if homeDirectory != "" {
			directories = append(directories, filepath.Join(homeDirectory, directory))
		}
	}
	if runtime.GOOS == "windows" {
		if applicationData := os.Getenv("APPDATA"); applicationData != "" {
			directories = append(directories, filepath.Join(applicationData, "npm"))
		}
	}
	return directories
}

// SearchPath returns the current PATH followed by the known installation
// directories that are not already on it. Child processes such as terminals
// receive this value so they find the same tools as the application.
func SearchPath() string {
	current := os.Getenv("PATH")
	entries := filepath.SplitList(current)
	present := make(map[string]bool, len(entries))
	for _, entry := range entries {
		present[entry] = true
	}
	for _, directory := range Directories() {
		if !present[directory] {
			entries = append(entries, directory)
			present[directory] = true
		}
	}
	return strings.Join(entries, string(os.PathListSeparator))
}

// ApplySearchPath makes SearchPath the PATH of this process, so the programs it
// starts find the same tools: git runs hooks and filters, such as git-lfs, by
// name.
func ApplySearchPath() error {
	return os.Setenv("PATH", SearchPath())
}

// Find returns the absolute path of the named executable.
func Find(name string) (string, error) {
	if filepath.IsAbs(name) {
		if information, err := os.Stat(name); err == nil && !information.IsDir() {
			return name, nil
		}
		return "", ErrNotFound
	}
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	for _, directory := range Directories() {
		for _, candidate := range candidateNames(name) {
			path := filepath.Join(directory, candidate)
			if information, err := os.Stat(path); err == nil && !information.IsDir() {
				return path, nil
			}
		}
	}
	return "", ErrNotFound
}

func candidateNames(name string) []string {
	if runtime.GOOS != "windows" {
		return []string{name}
	}
	return []string{name + ".exe", name + ".cmd", name}
}
