// Package gittest creates throwaway git repositories for tests.
package gittest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// NewRepository creates a repository on branch main with one commit holding
// README.md, and returns its path.
func NewRepository(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	// macOS temporary directories are reached through a symbolic link; git
	// reports the resolved path.
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		t.Fatal(err)
	}
	Run(t, resolved, "init", "--initial-branch=main")
	WriteFile(t, resolved, "README.md", "# test\n")
	Run(t, resolved, "add", "README.md")
	Run(t, resolved, "commit", "--message", "initial commit")
	return resolved
}

// Run executes git in the directory and fails the test on error.
func Run(t *testing.T, directory string, arguments ...string) string {
	t.Helper()
	command := exec.Command("git", arguments...)
	command.Dir = directory
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
	)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", arguments, err, output)
	}
	return string(output)
}

// WriteFile writes a file relative to the directory, creating parents.
func WriteFile(t *testing.T, directory string, relativePath string, content string) {
	t.Helper()
	path := filepath.Join(directory, relativePath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Isolate makes every git command of the test, including the ones the code
// under test runs, ignore the user's configuration and commit as Test.
func Isolate(t *testing.T) {
	t.Helper()
	for name, value := range map[string]string{
		"GIT_AUTHOR_NAME": "Test", "GIT_AUTHOR_EMAIL": "test@example.com",
		"GIT_COMMITTER_NAME": "Test", "GIT_COMMITTER_EMAIL": "test@example.com",
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
	} {
		t.Setenv(name, value)
	}
}

// Commit writes the files and commits them with the message.
func Commit(t *testing.T, directory string, message string, files map[string]string) string {
	t.Helper()
	for path, content := range files {
		WriteFile(t, directory, path, content)
		Run(t, directory, "add", "--", path)
	}
	Run(t, directory, "commit", "--allow-empty", "--message", message)
	return Head(t, directory)
}

// Head returns the hash HEAD points at.
func Head(t *testing.T, directory string) string {
	t.Helper()
	output := Run(t, directory, "rev-parse", "HEAD")
	return output[:len(output)-1]
}

// NewConflict leaves the repository in a merge of branch "other" into main
// that conflicts on conflict.txt.
func NewConflict(t *testing.T) string {
	t.Helper()
	directory := NewRepository(t)
	Commit(t, directory, "base", map[string]string{"conflict.txt": "one\ntwo\nthree\n"})
	Run(t, directory, "checkout", "-b", "other")
	Commit(t, directory, "theirs", map[string]string{"conflict.txt": "one\nTHEIRS\nthree\n"})
	Run(t, directory, "checkout", "main")
	Commit(t, directory, "ours", map[string]string{"conflict.txt": "one\nOURS\nthree\n"})
	command := exec.Command("git", "merge", "other")
	command.Dir = directory
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com")
	_ = command.Run()
	return directory
}

// NewRemotePair returns a bare repository and a clone of it with one commit
// pushed, for synchronization tests.
func NewRemotePair(t *testing.T) (remote string, clone string) {
	t.Helper()
	source := NewRepository(t)
	remote = filepath.Join(t.TempDir(), "remote.git")
	Run(t, source, "clone", "--bare", source, remote)
	parent := t.TempDir()
	resolved, err := filepath.EvalSymlinks(parent)
	if err != nil {
		t.Fatal(err)
	}
	clone = filepath.Join(resolved, "clone")
	Run(t, resolved, "clone", remote, clone)
	return remote, clone
}

// RunWithInput executes git with standard input and fails the test on error.
func RunWithInput(t *testing.T, directory string, input string, arguments ...string) string {
	t.Helper()
	command := exec.Command("git", arguments...)
	command.Dir = directory
	command.Stdin = strings.NewReader(input)
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s\ninput:\n%s", arguments, err, output, input)
	}
	return string(output)
}
