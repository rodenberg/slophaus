package executablelookup

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// loginShellTimeout bounds the start of the user's shell, whose profile may be
// slow or wait for input.
const loginShellTimeout = 5 * time.Second

// pathMarker surrounds the printed PATH so profile output around it is ignored.
const pathMarker = "__SLOPHAUS_PATH__"

var (
	loginShellMutex       sync.RWMutex
	loginShellDirectories []string
)

// LoadLoginShellPath reads the PATH the user's interactive login shell builds,
// which includes directories set up by version managers such as nvm, and adds
// it to the directories Find and SearchPath look in. It does nothing on
// Windows, where graphical applications receive the full PATH.
func LoadLoginShellPath(ctx context.Context) {
	if runtime.GOOS == "windows" {
		return
	}

	operationContext, cancel := context.WithTimeout(ctx, loginShellTimeout)
	defer cancel()

	command := exec.CommandContext(operationContext, DefaultShell(), "-l", "-i", "-c",
		"printf '"+pathMarker+"%s"+pathMarker+"' \"$PATH\"")
	command.Stdin = nil
	output, err := command.Output()
	if err != nil {
		return
	}

	directories := parseMarkedPath(string(output))
	loginShellMutex.Lock()
	loginShellDirectories = directories
	loginShellMutex.Unlock()
}

func parseMarkedPath(output string) []string {
	start := strings.Index(output, pathMarker)
	if start < 0 {
		return nil
	}
	rest := output[start+len(pathMarker):]
	end := strings.Index(rest, pathMarker)
	if end < 0 {
		return nil
	}
	return filepath.SplitList(rest[:end])
}

func loadedLoginShellDirectories() []string {
	loginShellMutex.RLock()
	defer loginShellMutex.RUnlock()
	return append([]string{}, loginShellDirectories...)
}

// DefaultShell returns the user's shell.
func DefaultShell() string {
	if runtime.GOOS == "windows" {
		return "powershell.exe"
	}
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	if runtime.GOOS == "darwin" {
		return "/bin/zsh"
	}
	return "/bin/sh"
}
