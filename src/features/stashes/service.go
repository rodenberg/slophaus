// Package stashes saves, applies, pops, drops, renames and branches from
// stashes, lists their files in three groups and tells in advance whether
// one would apply cleanly (F-STASH).
package stashes

import (
	"context"
	"strconv"
	"strings"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitchanges"
	"slophaus/src/shared/gitcommand"
)

// Git is the part of the operations queue this feature uses.
type Git interface {
	Reader(repositoryID string) (*gitcommand.Runner, error)
	Submit(ctx context.Context, request domain.OperationRequest, preview bool) (domain.Outcome, error)
}

// Safety keeps the hash of a dropped stash.
type Safety interface {
	Record(repositoryID string, kind string, name string, object string) error
}

// Service is the frontend facade of stashes.
type Service struct {
	git    Git
	safety Safety
}

// NewService returns the stashes service.
func NewService(git Git, safety Safety) *Service {
	return &Service{git: git, safety: safety}
}

func gitFailure(message string, err error) error {
	if commandError, ok := gitcommand.AsCommandError(err); ok {
		return failures.Wrap(failures.KindGitFailed, message+": "+commandError.Reason(), err)
	}
	return failures.Wrap(failures.KindGitFailed, message, err)
}

// ParseList reads `git stash list --format=%gd%x00%H%x00%gs%x00%ct`.
func ParseList(output string) []domain.Stash {
	stashes := []domain.Stash{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Split(line, "\x00")
		if len(fields) != 4 {
			continue
		}
		stash := domain.Stash{Name: fields[0], Commit: fields[1]}
		index := strings.TrimSuffix(strings.TrimPrefix(fields[0], "stash@{"), "}")
		stash.Index, _ = strconv.Atoi(index)
		stash.CreatedAt, _ = strconv.ParseInt(fields[3], 10, 64)
		// Subjects read "On branch: message" or "WIP on branch: hash subject".
		subject := fields[2]
		if prefix, rest, found := strings.Cut(subject, ": "); found {
			stash.Branch = strings.TrimPrefix(strings.TrimPrefix(prefix, "WIP on "), "On ")
			stash.Message = rest
		} else {
			stash.Message = subject
		}
		stashes = append(stashes, stash)
	}
	return stashes
}

// List returns the stashes, newest first.
func (service *Service) List(ctx context.Context, repositoryID string) ([]domain.Stash, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return nil, err
	}
	output, err := runner.Run(ctx, "stash", "list", "--format=%gd%x00%H%x00%gs%x00%ct")
	if err != nil {
		return nil, gitFailure("could not list the stashes", err)
	}
	return ParseList(output), nil
}

// SaveOptions are the options of the stash dialog.
type SaveOptions struct {
	Message          string   `json:"message"`
	KeepIndex        bool     `json:"keepIndex"`
	IncludeUntracked bool     `json:"includeUntracked"`
	StagedOnly       bool     `json:"stagedOnly"`
	Paths            []string `json:"paths"`
}

// SaveArguments builds the stash push command.
func SaveArguments(options SaveOptions) []string {
	arguments := []string{"stash", "push"}
	if options.KeepIndex {
		arguments = append(arguments, "--keep-index")
	}
	if options.IncludeUntracked {
		arguments = append(arguments, "--include-untracked")
	}
	if options.StagedOnly {
		arguments = append(arguments, "--staged")
	}
	if message := strings.TrimSpace(options.Message); message != "" {
		arguments = append(arguments, "--message", message)
	}
	if len(options.Paths) > 0 {
		arguments = append(append(arguments, "--"), gitcommand.LiteralPaths(options.Paths)...)
	}
	return arguments
}

// Save puts changes aside: everything, only the staged changes, or chosen
// files.
func (service *Service) Save(ctx context.Context, repositoryID string, options SaveOptions, preview bool) (domain.Outcome, error) {
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "stash", Title: "Stash changes",
		Commands: []domain.PlannedCommand{{Arguments: SaveArguments(options)}},
		Changes:  []string{domain.PartWorkingCopy, domain.PartStashes},
	}, preview)
}

func name(index int) string {
	return "stash@{" + strconv.Itoa(index) + "}"
}

// Apply reapplies a stash; restoreIndex also restores what was staged.
func (service *Service) Apply(ctx context.Context, repositoryID string, index int, restoreIndex bool) (domain.Outcome, error) {
	arguments := []string{"stash", "apply"}
	if restoreIndex {
		arguments = append(arguments, "--index")
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "stash", Title: "Apply " + name(index),
		Commands: []domain.PlannedCommand{{Arguments: append(arguments, name(index))}}, Changes: []string{domain.PartWorkingCopy},
	}, false)
}

// Pop applies a stash and deletes it when it applied cleanly.
func (service *Service) Pop(ctx context.Context, repositoryID string, index int, restoreIndex bool) (domain.Outcome, error) {
	stash, err := service.find(ctx, repositoryID, index)
	if err != nil {
		return domain.Outcome{}, err
	}
	arguments := []string{"stash", "pop"}
	if restoreIndex {
		arguments = append(arguments, "--index")
	}
	_ = service.safety.Record(repositoryID, domain.SafetyStashDrop, stash.Message, stash.Commit)
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "stash", Title: "Pop " + name(index),
		Commands: []domain.PlannedCommand{{Arguments: append(arguments, name(index))}},
		Changes:  []string{domain.PartWorkingCopy, domain.PartStashes},
	}, false)
}

func (service *Service) find(ctx context.Context, repositoryID string, index int) (domain.Stash, error) {
	stashes, err := service.List(ctx, repositoryID)
	if err != nil {
		return domain.Stash{}, err
	}
	for _, stash := range stashes {
		if stash.Index == index {
			return stash, nil
		}
	}
	return domain.Stash{}, failures.New(failures.KindNotFound, name(index)+" does not exist")
}

// Drop deletes a stash. Its hash is kept so it can be recovered for the
// safety period.
func (service *Service) Drop(ctx context.Context, repositoryID string, index int) (domain.Outcome, error) {
	stash, err := service.find(ctx, repositoryID, index)
	if err != nil {
		return domain.Outcome{}, err
	}
	if err := service.safety.Record(repositoryID, domain.SafetyStashDrop, stash.Message, stash.Commit); err != nil {
		return domain.Outcome{}, err
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "stash", Title: "Delete " + name(index),
		Commands: []domain.PlannedCommand{{Arguments: []string{"stash", "drop", name(index)}, Destructive: true}},
		Changes:  []string{domain.PartStashes},
	}, false)
}

// Branch creates a branch at the stash's base, applies the stash there and
// deletes it.
func (service *Service) Branch(ctx context.Context, repositoryID string, index int, branch string) (domain.Outcome, error) {
	if strings.TrimSpace(branch) == "" {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "the branch name must not be empty")
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "stash", Title: "Branch " + branch + " from " + name(index),
		Commands: []domain.PlannedCommand{{Arguments: []string{"stash", "branch", branch, name(index)}}},
	}, false)
}

// Rename changes a stash's message: it is dropped and stored again.
func (service *Service) Rename(ctx context.Context, repositoryID string, index int, message string) (domain.Outcome, error) {
	stash, err := service.find(ctx, repositoryID, index)
	if err != nil {
		return domain.Outcome{}, err
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "stash", Title: "Rename " + name(index),
		Commands: []domain.PlannedCommand{
			{Arguments: []string{"stash", "drop", name(index)}},
			{Arguments: []string{"stash", "store", "--message", message, stash.Commit}},
		},
		Changes: []string{domain.PartStashes},
	}, false)
}

// ApplyFile restores one file from a stash into the working copy.
func (service *Service) ApplyFile(ctx context.Context, repositoryID string, index int, path string, untracked bool) (domain.Outcome, error) {
	source := name(index)
	if untracked {
		source += "^3"
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "stash", Title: "Apply " + path + " from " + name(index),
		Commands: []domain.PlannedCommand{{Arguments: []string{"restore", "--source=" + source, "--worktree", "--", gitcommand.LiteralPath(path)}}},
		Changes:  []string{domain.PartWorkingCopy},
	}, false)
}

// Contents lists the staged, unstaged and untracked files of a stash, and
// whether applying it now would touch files that are changed locally.
func (service *Service) Contents(ctx context.Context, repositoryID string, index int) (domain.StashContents, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.StashContents{}, err
	}
	stash := name(index)
	contents := domain.StashContents{Staged: []domain.FileChange{}, Unstaged: []domain.FileChange{}, Untracked: []domain.FileChange{}}
	if contents.Staged, err = gitchanges.Read(ctx, runner, stash+"^1", stash+"^2"); err != nil {
		return contents, gitFailure("could not read "+stash, err)
	}
	if contents.Unstaged, err = gitchanges.Read(ctx, runner, stash+"^2", stash); err != nil {
		return contents, gitFailure("could not read "+stash, err)
	}
	if _, err := runner.Run(ctx, "rev-parse", "--verify", "--quiet", stash+"^3"); err == nil {
		contents.Untracked, _ = gitchanges.Read(ctx, runner, gitchanges.EmptyTree, stash+"^3")
	}
	changed := map[string]bool{}
	if output, err := runner.Run(ctx, "status", "--porcelain=v1", "-z"); err == nil {
		for _, entry := range strings.Split(output, "\x00") {
			if len(entry) > 3 {
				changed[entry[3:]] = true
			}
		}
	}
	contents.AppliesClean = true
	for _, group := range [][]domain.FileChange{contents.Staged, contents.Unstaged, contents.Untracked} {
		for _, change := range group {
			if changed[change.Path] {
				contents.AppliesClean = false
			}
		}
	}
	return contents, nil
}
