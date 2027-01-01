package references

import (
	"context"
	"path"
	"strconv"
	"strings"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

const protectedBranchesKey = "references.protectedBranches"

// Service is the frontend facade of references.
type Service struct {
	git      Git
	settings Settings
	safety   Safety
}

// NewService returns the references service.
func NewService(git Git, settings Settings, safety Safety) *Service {
	return &Service{git: git, settings: settings, safety: safety}
}

func gitFailure(message string, err error) error {
	if commandError, ok := gitcommand.AsCommandError(err); ok {
		return failures.Wrap(failures.KindGitFailed, message+": "+commandError.Reason(), err)
	}
	return failures.Wrap(failures.KindGitFailed, message, err)
}

// IsProtected reports whether a branch matches a protected pattern.
func (service *Service) IsProtected(repositoryID string, branch string) bool {
	return MatchesProtected(service.settings.List(repositoryID, protectedBranchesKey), branch)
}

// MatchesProtected reports whether a branch matches one of the patterns.
func MatchesProtected(patterns []string, branch string) bool {
	for _, pattern := range patterns {
		if matched, _ := path.Match(pattern, branch); matched {
			return true
		}
	}
	return false
}

func validName(ctx context.Context, runner *gitcommand.Runner, name string) error {
	if strings.TrimSpace(name) == "" {
		return failures.New(failures.KindInvalidInput, "the name must not be empty")
	}
	if _, err := runner.Run(ctx, "check-ref-format", "--branch", name); err != nil {
		return failures.New(failures.KindInvalidInput, "\""+name+"\" is not a valid branch name")
	}
	return nil
}

// CreateBranchOptions describes a new branch.
type CreateBranchOptions struct {
	Name       string `json:"name"`
	StartPoint string `json:"startPoint"`
	Checkout   bool   `json:"checkout"`
	Track      bool   `json:"track"`
}

// CreateBranch makes a branch from HEAD, a commit, a branch or a tag.
func (service *Service) CreateBranch(ctx context.Context, repositoryID string, options CreateBranchOptions, preview bool) (domain.Outcome, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	if err := validName(ctx, runner, options.Name); err != nil {
		return domain.Outcome{}, err
	}
	var arguments []string
	if options.Checkout {
		arguments = []string{"switch", "--create", options.Name}
	} else {
		arguments = []string{"branch", options.Name}
	}
	if options.Track {
		arguments = append(arguments, "--track")
	} else {
		arguments = append(arguments, "--no-track")
	}
	if options.StartPoint != "" {
		arguments = append(arguments, options.StartPoint)
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "branch", Title: "Create branch " + options.Name,
		Commands: []domain.PlannedCommand{{Arguments: arguments}},
	}, preview)
}

// CheckoutOptions tells what to do with local changes a checkout would
// overwrite: nothing (fail), stash and reapply, or discard.
type CheckoutOptions struct {
	Reference    string `json:"reference"`
	LocalChanges string `json:"localChanges"`
	// Track creates a local branch that tracks a remote branch.
	Track bool `json:"track"`
}

// Checkout switches to a branch, a remote branch (making a local tracking
// branch), a tag or a commit (detached).
func (service *Service) Checkout(ctx context.Context, repositoryID string, options CheckoutOptions, preview bool) (domain.Outcome, error) {
	references, err := service.List(ctx, repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	target := options.Reference
	var switchArguments []string
	kind := kindOf(references, target)
	switch {
	case kind == domain.ReferenceKindLocal:
		switchArguments = []string{"switch", target}
	case kind == domain.ReferenceKindRemote && options.Track:
		_, local, _ := strings.Cut(target, "/")
		if kindOf(references, local) == domain.ReferenceKindLocal {
			switchArguments = []string{"switch", local}
		} else {
			switchArguments = []string{"switch", "--create", local, "--track", target}
		}
	default:
		switchArguments = []string{"switch", "--detach", target}
	}
	commands := []domain.PlannedCommand{}
	destructive := false
	switch options.LocalChanges {
	case "stash":
		commands = append(commands,
			domain.PlannedCommand{Arguments: []string{"stash", "push", "--include-untracked", "--message", "Slophaus: before checkout of " + target}, Note: "Put local changes aside"},
			domain.PlannedCommand{Arguments: switchArguments},
			domain.PlannedCommand{Arguments: []string{"stash", "pop"}, Note: "Reapply the local changes"})
	case "discard":
		destructive = true
		switchArguments = append(switchArguments, "--discard-changes")
		commands = append(commands, domain.PlannedCommand{Arguments: switchArguments, Destructive: true, Note: "Local changes are discarded (a safety stash is kept)"})
	default:
		commands = append(commands, domain.PlannedCommand{Arguments: switchArguments})
	}
	request := domain.OperationRequest{RepositoryID: repositoryID, Kind: "checkout", Title: "Check out " + target, Commands: commands}
	if destructive && !preview {
		if _, err := service.safety.Snapshot(ctx, repositoryID, "Before checkout of "+target); err != nil {
			return domain.Outcome{}, err
		}
	}
	return service.git.Submit(ctx, request, preview)
}

func kindOf(references domain.References, name string) domain.ReferenceKind {
	for _, reference := range references.References {
		if reference.Name == name {
			return reference.Kind
		}
	}
	return ""
}

func find(references domain.References, kind domain.ReferenceKind, name string) (domain.Reference, bool) {
	for _, reference := range references.References {
		if reference.Kind == kind && reference.Name == name {
			return reference, true
		}
	}
	return domain.Reference{}, false
}

// RenameBranch renames a local branch, and when asked its remote branch:
// push the new name, set it as upstream and delete the old one.
func (service *Service) RenameBranch(ctx context.Context, repositoryID string, oldName string, newName string, onRemote bool, preview bool) (domain.Outcome, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	if err := validName(ctx, runner, newName); err != nil {
		return domain.Outcome{}, err
	}
	if newName == oldName {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "the branch is already named "+newName)
	}
	references, err := service.List(ctx, repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	branch, found := find(references, domain.ReferenceKindLocal, oldName)
	if !found {
		return domain.Outcome{}, failures.New(failures.KindNotFound, "no branch named "+oldName)
	}
	commands := []domain.PlannedCommand{{Arguments: []string{"branch", "--move", oldName, newName}}}
	if onRemote && branch.Upstream != "" {
		remote, remoteBranch, _ := strings.Cut(branch.Upstream, "/")
		// A remote branch that already has the new name stays as it is: to
		// push and then delete it would remove it from the remote.
		if remoteBranch != newName {
			if service.IsProtected(repositoryID, remoteBranch) {
				return domain.Outcome{}, failures.New(failures.KindProtectedBranch, remoteBranch+" is protected and cannot be deleted on "+remote)
			}
			commands = append(commands,
				domain.PlannedCommand{Arguments: []string{"push", "--set-upstream", remote, newName}, Network: true},
				domain.PlannedCommand{Arguments: []string{"push", remote, "--delete", remoteBranch}, Network: true, Destructive: true})
		}
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "branch", Title: "Rename " + oldName + " to " + newName, Commands: commands,
	}, preview)
}

// DeleteBranchOptions says which copies of a branch to delete.
type DeleteBranchOptions struct {
	Name   string `json:"name"`
	Local  bool   `json:"local"`
	Remote bool   `json:"remote"`
	Force  bool   `json:"force"`
}

// UnmergedCommits lists the commits of a branch no other branch contains:
// what becomes unreachable if it is deleted.
func (service *Service) UnmergedCommits(ctx context.Context, repositoryID string, name string) ([]string, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return nil, err
	}
	output, err := runner.Run(ctx, "log", "--format=%h %s", "--max-count=50", "refs/heads/"+name, "--not", "--exclude="+name, "--branches", "--remotes", "--tags")
	if err != nil {
		return nil, gitFailure("could not read the branch", err)
	}
	commits := []string{}
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line != "" {
			commits = append(commits, line)
		}
	}
	return commits, nil
}

// DeleteBranch deletes a branch locally, on its remote, or both. A protected
// branch is never deleted. The hash is recorded so the delete can be undone.
func (service *Service) DeleteBranch(ctx context.Context, repositoryID string, options DeleteBranchOptions, preview bool) (domain.Outcome, error) {
	if service.IsProtected(repositoryID, options.Name) {
		return domain.Outcome{}, failures.New(failures.KindProtectedBranch, options.Name+" is a protected branch")
	}
	references, err := service.List(ctx, repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	branch, found := find(references, domain.ReferenceKindLocal, options.Name)
	commands := []domain.PlannedCommand{}
	if options.Local && found {
		if branch.Current {
			return domain.Outcome{}, failures.New(failures.KindInvalidInput, "check out another branch before deleting "+options.Name)
		}
		flag := "--delete"
		if options.Force {
			flag = "--delete --force"
		}
		commands = append(commands, domain.PlannedCommand{Arguments: append([]string{"branch"}, append(strings.Fields(flag), options.Name)...), Destructive: true})
	}
	if options.Remote {
		upstream := branch.Upstream
		if !found {
			upstream = options.Name
		}
		if remote, remoteBranch, ok := strings.Cut(upstream, "/"); ok {
			if service.IsProtected(repositoryID, remoteBranch) {
				return domain.Outcome{}, failures.New(failures.KindProtectedBranch, remoteBranch+" is a protected branch")
			}
			commands = append(commands, domain.PlannedCommand{Arguments: []string{"push", remote, "--delete", remoteBranch}, Network: true, Destructive: true})
		}
	}
	if len(commands) == 0 {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "nothing to delete")
	}
	outcome, err := service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "branch", Title: "Delete " + options.Name, Commands: commands,
		Changes: []string{domain.PartReferences},
	}, preview)
	if !preview {
		// Only what is really gone can be undone: git may have refused.
		name, kind := "refs/heads/"+options.Name, domain.ReferenceKindLocal
		if !found {
			name, kind = "refs/remotes/"+options.Name, domain.ReferenceKindRemote
		}
		if deleted, ok := find(references, kind, options.Name); ok && !service.exists(ctx, repositoryID, name) {
			_ = service.safety.Record(repositoryID, domain.SafetyBranch, options.Name, deleted.Commit)
		}
	}
	return outcome, err
}

func (service *Service) exists(ctx context.Context, repositoryID string, reference string) bool {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return true
	}
	_, err = runner.Run(ctx, "show-ref", "--verify", "--quiet", reference)
	return err == nil
}

// SetUpstream makes a local branch track a remote branch; empty removes it.
func (service *Service) SetUpstream(ctx context.Context, repositoryID string, branch string, upstream string) (domain.Outcome, error) {
	arguments := []string{"branch", "--set-upstream-to=" + upstream, branch}
	if upstream == "" {
		arguments = []string{"branch", "--unset-upstream", branch}
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "branch", Title: "Set the upstream of " + branch,
		Commands: []domain.PlannedCommand{{Arguments: arguments}}, Changes: []string{domain.PartReferences},
	}, false)
}

// Comparison is what two branches have that the other has not.
type Comparison struct {
	OnlyInFirst  int    `json:"onlyInFirst"`
	OnlyInSecond int    `json:"onlyInSecond"`
	MergeBase    string `json:"mergeBase"`
}

// Compare counts the commits on each side of two references.
func (service *Service) Compare(ctx context.Context, repositoryID string, first string, second string) (Comparison, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return Comparison{}, err
	}
	output, err := runner.Run(ctx, "rev-list", "--left-right", "--count", first+"..."+second)
	if err != nil {
		return Comparison{}, gitFailure("could not compare", err)
	}
	fields := strings.Fields(output)
	comparison := Comparison{}
	if len(fields) == 2 {
		comparison.OnlyInFirst, _ = strconv.Atoi(fields[0])
		comparison.OnlyInSecond, _ = strconv.Atoi(fields[1])
	}
	if base, err := runner.Run(ctx, "merge-base", first, second); err == nil {
		comparison.MergeBase = strings.TrimSpace(base)
	}
	return comparison, nil
}

// TagOptions describes a tag to create or move.
type TagOptions struct {
	Name    string `json:"name"`
	Commit  string `json:"commit"`
	Message string `json:"message"`
	Sign    bool   `json:"sign"`
	Move    bool   `json:"move"`
	Push    bool   `json:"push"`
	Remote  string `json:"remote"`
}

// CreateTag makes a lightweight, annotated or signed tag on a commit, moves
// an existing one, and pushes it when asked.
func (service *Service) CreateTag(ctx context.Context, repositoryID string, options TagOptions, preview bool) (domain.Outcome, error) {
	name := strings.TrimSpace(options.Name)
	if name == "" {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "the tag name must not be empty")
	}
	arguments := []string{"tag"}
	command := domain.PlannedCommand{}
	switch {
	case options.Sign:
		arguments = append(arguments, "--sign", "--file=-")
		command.Input = options.Message
	case strings.TrimSpace(options.Message) != "":
		arguments = append(arguments, "--annotate", "--file=-")
		command.Input = options.Message
	}
	if options.Move {
		arguments = append(arguments, "--force")
		command.Destructive = true
	}
	arguments = append(arguments, name)
	if options.Commit != "" {
		arguments = append(arguments, options.Commit)
	}
	command.Arguments = arguments
	commands := []domain.PlannedCommand{command}
	if options.Push {
		remote := options.Remote
		if remote == "" {
			remote = "origin"
		}
		push := []string{"push", remote, "refs/tags/" + name}
		if options.Move {
			push = []string{"push", "--force", remote, "refs/tags/" + name}
		}
		commands = append(commands, domain.PlannedCommand{Arguments: push, Network: true, Destructive: options.Move})
	}
	title := "Create tag " + name
	if options.Move {
		title = "Move tag " + name
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "tag", Title: title, Commands: commands, Changes: []string{domain.PartReferences},
	}, preview)
}

// DeleteTag deletes a tag locally and, when asked, on a remote.
func (service *Service) DeleteTag(ctx context.Context, repositoryID string, name string, remote string, preview bool) (domain.Outcome, error) {
	references, err := service.List(ctx, repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	tag, found := find(references, domain.ReferenceKindTag, name)
	commands := []domain.PlannedCommand{}
	if found {
		commands = append(commands, domain.PlannedCommand{Arguments: []string{"tag", "--delete", name}, Destructive: true})
	}
	if remote != "" {
		commands = append(commands, domain.PlannedCommand{Arguments: []string{"push", remote, "--delete", "refs/tags/" + name}, Network: true, Destructive: true})
	}
	object := tag.Commit
	if runner, err := service.git.Reader(repositoryID); err == nil && found {
		// The object of an annotated tag holds its message; the commit does not.
		if output, err := runner.Run(ctx, "rev-parse", "--verify", "--quiet", "refs/tags/"+name); err == nil {
			object = strings.TrimSpace(output)
		}
	}
	outcome, err := service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "tag", Title: "Delete tag " + name, Commands: commands, Changes: []string{domain.PartReferences},
	}, preview)
	if found && !preview && !service.exists(ctx, repositoryID, "refs/tags/"+name) {
		_ = service.safety.Record(repositoryID, domain.SafetyTag, name, object)
	}
	return outcome, err
}

// PushTags pushes one tag, or all tags when name is empty.
func (service *Service) PushTags(ctx context.Context, repositoryID string, remote string, name string) (domain.Outcome, error) {
	arguments := []string{"push", remote, "--tags"}
	if name != "" {
		arguments = []string{"push", remote, "refs/tags/" + name}
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "tag", Title: "Push tags to " + remote,
		Commands: []domain.PlannedCommand{{Arguments: arguments, Network: true}}, Changes: []string{domain.PartReferences},
	}, false)
}
