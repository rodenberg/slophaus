// Package conflicts lists conflicted files, reads their three versions,
// takes a side, saves an edited result and marks files resolved
// (F-CONFLICT, section 10.9).
package conflicts

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

const fileMode = 0o644

// Git is the part of the operations queue this feature uses.
type Git interface {
	Reader(repositoryID string) (*gitcommand.Runner, error)
	Submit(ctx context.Context, request domain.OperationRequest, preview bool) (domain.Outcome, error)
}

// Service is the frontend facade of conflicts.
type Service struct {
	git Git
}

// NewService returns the conflicts service.
func NewService(git Git) *Service {
	return &Service{git: git}
}

func (service *Service) safePath(runner *gitcommand.Runner, path string) (string, error) {
	root := filepath.Clean(runner.WorkingDirectory())
	full := filepath.Clean(filepath.Join(root, path))
	if !strings.HasPrefix(full, root+string(filepath.Separator)) {
		return "", failures.New(failures.KindInvalidInput, path+" is outside the repository")
	}
	return full, nil
}

// Versions returns base, ours and theirs from index stages 1, 2 and 3, and
// the file as git left it on disk.
func (service *Service) Versions(ctx context.Context, repositoryID string, path string) (domain.ConflictVersions, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.ConflictVersions{}, err
	}
	full, err := service.safePath(runner, path)
	if err != nil {
		return domain.ConflictVersions{}, err
	}
	stage := func(number string) string {
		output, _ := runner.Run(ctx, "show", ":"+number+":"+path)
		return output
	}
	versions := domain.ConflictVersions{Path: path, Base: stage("1"), Ours: stage("2"), Theirs: stage("3")}
	if content, err := os.ReadFile(full); err == nil {
		versions.Working = string(content)
		versions.Binary = strings.ContainsRune(versions.Working, 0)
	}
	return versions, nil
}

// SaveResult writes the edited file and returns how many conflict blocks
// are left in it.
func (service *Service) SaveResult(repositoryID string, path string, content string) (int, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return 0, err
	}
	full, err := service.safePath(runner, path)
	if err != nil {
		return 0, err
	}
	if err := os.WriteFile(full, []byte(content), fileMode); err != nil {
		return 0, failures.Wrap(failures.KindInvalidInput, "could not save "+path, err)
	}
	return countMarkers(content), nil
}

func countMarkers(content string) int {
	count := 0
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "<<<<<<< ") {
			count++
		}
	}
	return count
}

// TakeSide resolves whole files with our or their version. A file deleted
// on the chosen side is removed.
func (service *Service) TakeSide(ctx context.Context, repositoryID string, paths []string, side string) (domain.Outcome, error) {
	if side != "ours" && side != "theirs" {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "choose ours or theirs")
	}
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	stage := "2"
	if side == "theirs" {
		stage = "3"
	}
	commands := []domain.PlannedCommand{}
	for _, path := range paths {
		if _, err := runner.Run(ctx, "cat-file", "-e", ":"+stage+":"+path); err != nil {
			commands = append(commands, domain.PlannedCommand{Arguments: []string{"rm", "--quiet", "--", gitcommand.LiteralPath(path)}, Note: "Deleted on that side"})
			continue
		}
		commands = append(commands,
			domain.PlannedCommand{Arguments: []string{"checkout", "--" + side, "--", gitcommand.LiteralPath(path)}},
			domain.PlannedCommand{Arguments: []string{"add", "--", gitcommand.LiteralPath(path)}})
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "conflict", Title: "Take " + side + " for " + describe(paths), Commands: commands,
		Changes: []string{domain.PartWorkingCopy},
	}, false)
}

func describe(paths []string) string {
	if len(paths) == 1 {
		return paths[0]
	}
	return "the selected files"
}

// MarkResolved stages files as resolved. Files that still hold conflict
// markers are refused unless force is set.
func (service *Service) MarkResolved(ctx context.Context, repositoryID string, paths []string, force bool) (domain.Outcome, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	commands := []domain.PlannedCommand{}
	for _, path := range paths {
		full, err := service.safePath(runner, path)
		if err != nil {
			return domain.Outcome{}, err
		}
		content, err := os.ReadFile(full)
		if os.IsNotExist(err) {
			commands = append(commands, domain.PlannedCommand{Arguments: []string{"rm", "--quiet", "--cached", "--", gitcommand.LiteralPath(path)}})
			continue
		}
		if !force && countMarkers(string(content)) > 0 {
			return domain.Outcome{}, failures.New(failures.KindConflicts, path+" still has conflict markers")
		}
		commands = append(commands, domain.PlannedCommand{Arguments: []string{"add", "--", gitcommand.LiteralPath(path)}})
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "conflict", Title: "Mark " + describe(paths) + " resolved", Commands: commands,
		Changes: []string{domain.PartWorkingCopy},
	}, false)
}

// MarkUnresolved puts the conflict back in a file that was resolved.
func (service *Service) MarkUnresolved(ctx context.Context, repositoryID string, path string) (domain.Outcome, error) {
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "conflict", Title: "Reopen " + path,
		Commands: []domain.PlannedCommand{{Arguments: []string{"checkout", "--merge", "--", gitcommand.LiteralPath(path)}, Destructive: true}},
		Changes:  []string{domain.PartWorkingCopy},
	}, false)
}

// OpenMergeTool runs the configured external merge tool on one file.
func (service *Service) OpenMergeTool(ctx context.Context, repositoryID string, path string, tool string) (domain.Outcome, error) {
	arguments := []string{"mergetool", "--no-prompt"}
	if tool != "" {
		arguments = append(arguments, "--tool="+tool)
	}
	arguments = append(arguments, "--", path)
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "conflict", Title: "Open the merge tool for " + path,
		Commands: []domain.PlannedCommand{{Arguments: arguments}}, Changes: []string{domain.PartWorkingCopy},
	}, false)
}

// EnableRerere turns Git's remembered resolutions on or off for a
// repository (off unless the user asks).
func (service *Service) EnableRerere(ctx context.Context, repositoryID string, enabled bool) error {
	value := "false"
	if enabled {
		value = "true"
	}
	_, err := service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "configuration", Title: "Remembered resolutions",
		Commands: []domain.PlannedCommand{{Arguments: []string{"config", "rerere.enabled", value}}}, Changes: []string{domain.PartConfiguration},
	}, false)
	return err
}
