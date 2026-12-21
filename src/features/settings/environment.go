package settings

import (
	"context"
	"os"
	"regexp"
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

// GitPrograms lists the git programs installed in the usual places, for the
// picker when several are present.
func (service *Service) GitPrograms() []string {
	programs := []string{}
	seen := map[string]bool{}
	for _, directory := range append(executablelookup.Directories(), "/usr/bin", "/usr/local/bin", "/opt/homebrew/bin") {
		path := directory + "/git"
		if information, err := os.Stat(path); err == nil && !information.IsDir() && !seen[path] {
			seen[path] = true
			programs = append(programs, path)
		}
	}
	return programs
}

// ApplyExecutable makes the stored git program the one commands run.
func (store *Store) ApplyExecutable() {
	gitcommand.SetExecutable(store.Get("git.executable"))
}
