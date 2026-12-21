// Package worktrees lists, adds, removes, locks and prunes the worktrees of
// a repository, after showing what a removal would lose (F-WORKTREE).
package worktrees

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

// Git is the part of the operations queue this feature uses.
type Git interface {
	Reader(repositoryID string) (*gitcommand.Runner, error)
	Submit(ctx context.Context, request domain.OperationRequest, preview bool) (domain.Outcome, error)
}

// Settings gives the preferences this feature reads.
type Settings interface {
	ForRepository(repositoryID string, key string) string
}

// Service is the frontend facade of worktrees.
type Service struct {
	git      Git
	settings Settings
}

// NewService returns the worktrees service.
func NewService(git Git, settings Settings) *Service {
	return &Service{git: git, settings: settings}
}

// Parse reads `git worktree list --porcelain`.
func Parse(output string) []domain.Worktree {
	worktrees := []domain.Worktree{}
	var current *domain.Worktree
	for _, line := range strings.Split(output, "\n") {
		key, value, _ := strings.Cut(line, " ")
		switch key {
		case "worktree":
			worktrees = append(worktrees, domain.Worktree{Path: value})
			current = &worktrees[len(worktrees)-1]
			current.Main = len(worktrees) == 1
		case "HEAD":
			if current != nil {
				current.Head = value
			}
		case "branch":
			if current != nil {
				current.Branch = strings.TrimPrefix(value, "refs/heads/")
			}
		case "detached":
			if current != nil {
				current.Detached = true
			}
		case "bare":
			if current != nil {
				current.Bare = true
			}
		case "locked":
			if current != nil {
				current.Locked = true
			}
		case "prunable":
			if current != nil {
				current.Prunable = true
			}
		}
	}
	return worktrees
}

// List returns the worktrees, the main one first.
func (service *Service) List(ctx context.Context, repositoryID string) ([]domain.Worktree, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return nil, err
	}
	output, err := runner.Run(ctx, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, failures.Wrap(failures.KindGitFailed, "could not list the worktrees", err)
	}
	return Parse(output), nil
}

// DefaultPath returns where a new worktree for a branch goes:
// <repository>.worktrees/<branch> beside the repository by default.
func (service *Service) DefaultPath(repositoryID string, branch string) (string, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return "", err
	}
	root := runner.WorkingDirectory()
	folder := strings.ReplaceAll(service.settings.ForRepository(repositoryID, "worktrees.folder"), "{name}", filepath.Base(root))
	if folder == "" {
		folder = "../" + filepath.Base(root) + ".worktrees"
	}
	if !filepath.IsAbs(folder) {
		folder = filepath.Join(root, folder)
	}
	return filepath.Join(folder, strings.ReplaceAll(branch, "/", "-")), nil
}

// AddOptions describe a new worktree.
type AddOptions struct {
	Path      string `json:"path"`
	Branch    string `json:"branch"`
	NewBranch bool   `json:"newBranch"`
	Base      string `json:"base"`
}

// Add creates a worktree for an existing or a new branch.
func (service *Service) Add(ctx context.Context, repositoryID string, options AddOptions, preview bool) (domain.Outcome, error) {
	if strings.TrimSpace(options.Branch) == "" {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "choose a branch")
	}
	path := options.Path
	if path == "" {
		var err error
		if path, err = service.DefaultPath(repositoryID, options.Branch); err != nil {
			return domain.Outcome{}, err
		}
	}
	arguments := []string{"worktree", "add"}
	if options.NewBranch {
		arguments = append(arguments, "-b", options.Branch, path)
		if options.Base != "" {
			arguments = append(arguments, options.Base)
		}
	} else {
		arguments = append(arguments, path, options.Branch)
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "worktree", Title: "Add a worktree for " + options.Branch,
		Commands: []domain.PlannedCommand{{Arguments: arguments}}, Changes: []string{domain.PartReferences},
	}, preview)
}

// RemovalRisks is what removing a worktree would lose.
type RemovalRisks struct {
	ChangedFiles    int      `json:"changedFiles"`
	UnmergedCommits []string `json:"unmergedCommits"`
}

// Risks counts the uncommitted files of a worktree and the commits of its
// branch that no other branch has.
func (service *Service) Risks(ctx context.Context, repositoryID string, path string) (RemovalRisks, error) {
	risks := RemovalRisks{UnmergedCommits: []string{}}
	worktree := gitcommand.NewReader(path, false)
	if output, err := worktree.Run(ctx, "status", "--porcelain=v1", "-z"); err == nil {
		risks.ChangedFiles = strings.Count(output, "\x00")
	}
	worktrees, err := service.List(ctx, repositoryID)
	if err != nil {
		return risks, err
	}
	for _, candidate := range worktrees {
		if filepath.Clean(candidate.Path) == filepath.Clean(path) && candidate.Branch != "" {
			output, err := worktree.Run(ctx, "log", "--format=%h %s", "--max-count=50", "refs/heads/"+candidate.Branch, "--not", "--exclude="+candidate.Branch, "--branches", "--remotes")
			if err == nil {
				for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
					if line != "" {
						risks.UnmergedCommits = append(risks.UnmergedCommits, line)
					}
				}
			}
		}
	}
	return risks, nil
}

// Remove deletes a worktree's folder and its registration. Force removes
// one with uncommitted changes.
func (service *Service) Remove(ctx context.Context, repositoryID string, path string, force bool) (domain.Outcome, error) {
	arguments := []string{"worktree", "remove"}
	if force {
		arguments = append(arguments, "--force")
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "worktree", Title: "Remove the worktree " + filepath.Base(path),
		Commands: []domain.PlannedCommand{{Arguments: append(arguments, path), Destructive: true}}, Changes: []string{domain.PartReferences},
	}, false)
}

// SetLocked locks or unlocks a worktree against pruning.
func (service *Service) SetLocked(ctx context.Context, repositoryID string, path string, locked bool) (domain.Outcome, error) {
	action := "unlock"
	if locked {
		action = "lock"
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "worktree", Title: strings.ToUpper(action[:1]) + action[1:] + " " + filepath.Base(path),
		Commands: []domain.PlannedCommand{{Arguments: []string{"worktree", action, path}}},
	}, false)
}

// Prune forgets the worktrees whose folders are gone.
func (service *Service) Prune(ctx context.Context, repositoryID string) (domain.Outcome, error) {
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "worktree", Title: "Prune worktrees",
		Commands: []domain.PlannedCommand{{Arguments: []string{"worktree", "prune", "--verbose"}}},
	}, false)
}

// count is kept for symmetry with the other parsers.
var _ = strconv.Itoa
