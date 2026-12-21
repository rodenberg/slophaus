//go:build !windows

package workingcopy

import (
	"os"
	"path/filepath"
	"runtime"
)

// moveToTrash moves a file or folder to the Trash of macOS, or to the
// freedesktop trash elsewhere.
func moveToTrash(path string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		return moveIntoFolder(path, filepath.Join(home, ".Trash"))
	}
	trash := filepath.Join(home, ".local", "share", "Trash", "files")
	if err := os.MkdirAll(trash, 0o700); err != nil {
		return err
	}
	return moveIntoFolder(path, trash)
}
