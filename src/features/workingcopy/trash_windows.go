//go:build windows

package workingcopy

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"slophaus/src/shared/process"
)

// moveToTrash sends a file or folder to the Recycle Bin through the .NET
// file system API, which PowerShell reaches on every Windows.
func moveToTrash(path string) error {
	information, err := os.Stat(path)
	if err != nil {
		return err
	}
	method := "DeleteFile"
	if information.IsDir() {
		method = "DeleteDirectory"
	}
	quoted := "'" + strings.ReplaceAll(path, "'", "''") + "'"
	script := "Add-Type -AssemblyName Microsoft.VisualBasic; [Microsoft.VisualBasic.FileIO.FileSystem]::" + method +
		"(" + quoted + ", 'OnlyErrorDialogs', 'SendToRecycleBin')"
	command := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	process.HideConsoleWindow(command)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
