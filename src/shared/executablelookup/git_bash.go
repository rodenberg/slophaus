package executablelookup

import (
	"os"
	"path/filepath"
)

// GitBash finds the bash of Git for Windows, next to git or in its usual
// installation folders.
func GitBash() (string, bool) {
	candidates := []string{}
	if git, err := Find("git"); err == nil {
		// git.exe lives in Git\cmd or Git\bin; bash.exe in Git\bin.
		candidates = append(candidates, filepath.Join(filepath.Dir(filepath.Dir(git)), "bin", "bash.exe"))
	}
	for _, variable := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
		if root := os.Getenv(variable); root != "" {
			candidates = append(candidates,
				filepath.Join(root, "Git", "bin", "bash.exe"),
				filepath.Join(root, "Programs", "Git", "bin", "bash.exe"))
		}
	}
	for _, candidate := range candidates {
		if information, err := os.Stat(candidate); err == nil && !information.IsDir() {
			return candidate, true
		}
	}
	return "", false
}
