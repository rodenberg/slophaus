package integration

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

// Arguments the binary is run with as git's editors (section 10.6). Git
// runs editors through the shell, so the role travels as an argument.
const (
	SequenceEditorArgument = "--slophaus-sequence-editor"
	MessageEditorArgument  = "--slophaus-message-editor"
)

// Environment variables the editors read.
const (
	rebaseDirectoryVariable = "SLOPHAUS_REBASE_DIRECTORY"
	gitDirectoryVariable    = "SLOPHAUS_GIT_DIRECTORY"
	todoFileName            = "todo"
	messagesFolderName      = "messages"
	privateFileMode         = 0o600
	privateFolderMode       = 0o700
)

// rebaseDirectory is where the todo list and messages of a repository's
// interactive rebase are kept; it is found again by Continue.
func rebaseDirectory(gitDirectory string) string {
	sum := sha256.Sum256([]byte(gitDirectory))
	return filepath.Join(os.TempDir(), "slophaus", "rebase-"+hex.EncodeToString(sum[:8]))
}

// IsEditorRole reports whether the binary was started as one of git's
// editors.
func IsEditorRole(argument string) bool {
	return argument == SequenceEditorArgument || argument == MessageEditorArgument
}

// RunEditor does the job of the editor git asked for and returns the exit
// code. The sequence editor replaces git's todo list with the one the
// dialog built. The message editor writes the message typed in the dialog
// for the commit being reworded or squashed, and leaves git's message
// otherwise.
func RunEditor(role string, arguments []string) int {
	if len(arguments) == 0 {
		return 1
	}
	target := arguments[len(arguments)-1]
	directory := os.Getenv(rebaseDirectoryVariable)
	if directory == "" {
		return 0
	}
	switch role {
	case SequenceEditorArgument:
		todo, err := os.ReadFile(filepath.Join(directory, todoFileName))
		if err != nil {
			return 1
		}
		if err := os.WriteFile(target, todo, privateFileMode); err != nil {
			return 1
		}
	case MessageEditorArgument:
		hash := currentStep(os.Getenv(gitDirectoryVariable))
		if hash == "" {
			return 0
		}
		message, err := os.ReadFile(filepath.Join(directory, messagesFolderName, hash))
		if err != nil {
			return 0
		}
		if err := os.WriteFile(target, message, privateFileMode); err != nil {
			return 1
		}
	}
	return 0
}

// currentStep returns the hash of the last done line of the rebase, the
// commit git is asking a message for.
func currentStep(gitDirectory string) string {
	file, err := os.Open(filepath.Join(gitDirectory, "rebase-merge", "done"))
	if err != nil {
		return ""
	}
	defer file.Close()
	last := ""
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" && !strings.HasPrefix(line, "#") {
			last = line
		}
	}
	fields := strings.Fields(last)
	if len(fields) < 2 {
		return ""
	}
	return fields[1]
}
