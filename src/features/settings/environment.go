package settings

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"slophaus/src/domain"
	"slophaus/src/shared/executablelookup"
	"slophaus/src/shared/gitcommand"
)

// minimumGitVersion is the oldest git Slophaus supports fully: it is the
// first with `rebase --update-refs` (section 10.3).
var minimumGitVersion = []int{2, 38}

var versionPattern = regexp.MustCompile(`(\d+)\.(\d+)(?:\.(\d+))?`)

func homeDirectory() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return os.TempDir()
	}
	return home
}

// GitInformation tells which git runs, its version, whether it is recent
// enough, whether git-lfs is installed and the global identity.
func (service *Service) GitInformation(ctx context.Context) domain.GitInformation {
	information := domain.GitInformation{Path: gitcommand.Executable()}
	if found, err := executablelookup.Find(information.Path); err == nil {
		information.Path = found
	}
	runner := gitcommand.NewRunner(homeDirectory())
	output, err := runner.Run(ctx, "version")
	if err != nil {
		return information
	}
	information.Version = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(output), "git version "))
	information.Supported = supported(information.Version)
	if _, err := runner.Run(ctx, "lfs", "version"); err == nil {
		information.LargeFiles = true
	}
	name, _ := runner.Run(ctx, "config", "--global", "user.name")
	email, _ := runner.Run(ctx, "config", "--global", "user.email")
	information.Name = strings.TrimSpace(name)
	information.Email = strings.TrimSpace(email)
	return information
}

func supported(version string) bool {
	match := versionPattern.FindStringSubmatch(version)
	if match == nil {
		return false
	}
	major, minor := atoi(match[1]), atoi(match[2])
	return major > minimumGitVersion[0] || major == minimumGitVersion[0] && minor >= minimumGitVersion[1]
}

func atoi(text string) int {
	value := 0
	for _, digit := range text {
		value = value*10 + int(digit-'0')
	}
	return value
}

// gitDirectories are where git is usually installed, beyond the PATH.
func gitDirectories() []string {
	if runtime.GOOS != "windows" {
		return []string{"/usr/bin", "/usr/local/bin", "/opt/homebrew/bin"}
	}
	directories := []string{}
	for _, variable := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
		if root := os.Getenv(variable); root != "" {
			directories = append(directories, filepath.Join(root, "Git", "cmd"), filepath.Join(root, "Programs", "Git", "cmd"))
		}
	}
	return directories
}

func gitFileName() string {
	if runtime.GOOS == "windows" {
		return "git.exe"
	}
	return "git"
}

// GitPrograms lists the git programs installed in the usual places, for the
// picker when several are present.
func (service *Service) GitPrograms() []string {
	programs := []string{}
	seen := map[string]bool{}
	directories := append(filepath.SplitList(os.Getenv("PATH")), executablelookup.Directories()...)
	for _, directory := range append(directories, gitDirectories()...) {
		if directory == "" {
			continue
		}
		path := filepath.Join(directory, gitFileName())
		if information, err := os.Stat(path); err == nil && !information.IsDir() && !seen[path] {
			seen[path] = true
			programs = append(programs, path)
		}
	}
	return programs
}

// ApplyExecutable makes the stored git program the one commands run. With
// none stored, git is looked up on the PATH, then in the usual installation
// folders, which a program started from the Start menu or the Dock may not
// have on its PATH.
func (store *Store) ApplyExecutable() {
	chosen := store.Get("git.executable")
	if chosen == "" {
		if _, err := exec.LookPath("git"); err != nil {
			for _, directory := range gitDirectories() {
				path := filepath.Join(directory, gitFileName())
				if information, err := os.Stat(path); err == nil && !information.IsDir() {
					chosen = path
					break
				}
			}
		}
	}
	gitcommand.SetExecutable(chosen)
}
