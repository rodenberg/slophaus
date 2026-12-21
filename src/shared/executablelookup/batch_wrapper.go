package executablelookup

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// wrapperCommand is the line of a batch wrapper made by npm that starts the
// program: the variable holding node and its options for a script, then the
// file beside the wrapper, then the arguments.
var wrapperCommand = regexp.MustCompile(`(?m)(?:^|& )\s*("%_prog%"\s+([^"\r\n]*))?"%dp0%\\([^"%\r\n]+)"\s+%\*\s*$`)

// nodeProgram tells that the variable of a wrapper holds node.
var nodeProgram = regexp.MustCompile(`(?mi)^\s*SET "_prog=node"\s*$`)

// WithoutBatchWrapper returns the program to start, and its first arguments,
// in place of a batch wrapper that npm made, such as claude.cmd. Windows runs a
// batch file through cmd.exe, which reads the | or & of an argument as its own
// syntax and stops at a line break: the settings given to an agent would be
// run as commands. Any other program is returned as it is.
func WithoutBatchWrapper(path string) (string, []string) {
	if !strings.EqualFold(filepath.Ext(path), ".cmd") {
		return path, nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return path, nil
	}
	found := wrapperCommand.FindStringSubmatch(string(content))
	if found == nil {
		return path, nil
	}
	directory := filepath.Dir(path)
	target := filepath.Join(directory, filepath.FromSlash(strings.ReplaceAll(found[3], `\`, "/")))
	if information, err := os.Stat(target); err != nil || information.IsDir() {
		return path, nil
	}
	if found[1] == "" {
		if !strings.EqualFold(filepath.Ext(target), ".exe") {
			return path, nil
		}
		return target, nil
	}
	if !nodeProgram.Match(content) {
		return path, nil
	}
	node := filepath.Join(directory, "node.exe")
	if _, err := os.Stat(node); err != nil {
		if node, err = Find("node"); err != nil {
			return path, nil
		}
	}
	return node, append(strings.Fields(found[2]), target)
}
