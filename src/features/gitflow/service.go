// Package gitflow implements git flow with plain git commands, reading and
// writing the same gitflow.* keys as the git-flow extension, so a
// repository set up in another client keeps working (F-FLOW, section 10.11).
package gitflow

import (
	"context"
	"strings"
	"sync"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
	"slophaus/src/shared/gitconfiguration"
	"slophaus/src/shared/gitsequence"
)

// Kinds of git flow branches.
const (
	KindFeature = "feature"
	KindRelease = "release"
	KindHotfix  = "hotfix"
)

// Git is the part of the operations queue this feature uses.
type Git interface {
	Reader(repositoryID string) (*gitcommand.Runner, error)
	Submit(ctx context.Context, request domain.OperationRequest, preview bool) (domain.Outcome, error)
}

// Service is the frontend facade of git flow.
type Service struct {
	git Git

	mutex   sync.Mutex
	pending map[string]pendingFinish
}

// pendingFinish is the rest of a finish that stopped on a conflict. Once the
// stopped merge or rebase is concluded, the commit contained is part of the
// branch container; after an abort it is not, and the rest must not run, as
// it deletes the branch. Both are empty for a squash, whose next command is
// the commit itself.
type pendingFinish struct {
	title     string
	commands  []domain.PlannedCommand
	contained string
	container string
}

// NewService returns the git flow service.
func NewService(git Git) *Service {
	return &Service{git: git, pending: map[string]pendingFinish{}}
}

// Defaults are the names a new repository gets.
func Defaults() domain.GitFlowConfiguration {
	return domain.GitFlowConfiguration{Production: "main", Development: "develop", Feature: "feature/", Release: "release/",
		Hotfix: "hotfix/", Support: "support/", VersionTag: ""}
}

// Configuration reads the gitflow.* keys.
func (service *Service) Configuration(ctx context.Context, repositoryID string) (domain.GitFlowConfiguration, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.GitFlowConfiguration{}, err
	}
	return read(ctx, runner), nil
}

func read(ctx context.Context, runner *gitcommand.Runner) domain.GitFlowConfiguration {
	values := gitconfiguration.GetAll(ctx, runner, gitconfiguration.ScopeAny, `^gitflow\.`)
	configuration := domain.GitFlowConfiguration{
		Production:  first(values["gitflow.branch.master"], values["gitflow.branch.main"]),
		Development: values["gitflow.branch.develop"],
		Feature:     values["gitflow.prefix.feature"],
		Release:     values["gitflow.prefix.release"],
		Hotfix:      values["gitflow.prefix.hotfix"],
		Support:     values["gitflow.prefix.support"],
		VersionTag:  values["gitflow.prefix.versiontag"],
	}
	configuration.Initialized = configuration.Production != "" && configuration.Development != ""
	if !configuration.Initialized {
		defaults := Defaults()
		defaults.Production = defaultProduction(ctx, runner)
		return defaults
	}
	return configuration
}

func first(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func defaultProduction(ctx context.Context, runner *gitcommand.Runner) string {
	for _, name := range []string{"main", "master"} {
		if _, err := runner.Run(ctx, "rev-parse", "--verify", "--quiet", "refs/heads/"+name); err == nil {
			return name
		}
	}
	return "main"
}

func branchExists(ctx context.Context, runner *gitcommand.Runner, name string) bool {
	_, err := runner.Run(ctx, "rev-parse", "--verify", "--quiet", "refs/heads/"+name)
	return err == nil
}

// Initialize writes the gitflow.* keys and creates the development branch
// from the production branch when it is missing.
func (service *Service) Initialize(ctx context.Context, repositoryID string, configuration domain.GitFlowConfiguration, preview bool) (domain.Outcome, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	if configuration.Production == "" || configuration.Development == "" || configuration.Production == configuration.Development {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "the production and development branches must be two different names")
	}
	if !branchExists(ctx, runner, configuration.Production) {
		return domain.Outcome{}, failures.New(failures.KindNotFound, "there is no branch "+configuration.Production+" yet: commit once first")
	}
	set := func(key string, value string) domain.PlannedCommand {
		return domain.PlannedCommand{Arguments: gitconfiguration.SetArguments(gitconfiguration.ScopeRepository, key, value)}
	}
	commands := []domain.PlannedCommand{
		set("gitflow.branch.master", configuration.Production),
		set("gitflow.branch.develop", configuration.Development),
		set("gitflow.prefix.feature", configuration.Feature),
		set("gitflow.prefix.release", configuration.Release),
		set("gitflow.prefix.hotfix", configuration.Hotfix),
		set("gitflow.prefix.support", configuration.Support),
		set("gitflow.prefix.versiontag", configuration.VersionTag),
	}
	if !branchExists(ctx, runner, configuration.Development) {
		commands = append(commands, domain.PlannedCommand{Arguments: []string{"branch", "--no-track", configuration.Development, configuration.Production}})
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "gitflow", Title: "Initialize git flow", Commands: commands,
		Changes: []string{domain.PartConfiguration, domain.PartReferences},
	}, preview)
}

func prefixOf(configuration domain.GitFlowConfiguration, kind string) (string, error) {
	switch kind {
	case KindFeature:
		return configuration.Feature, nil
	case KindRelease:
		return configuration.Release, nil
	case KindHotfix:
		return configuration.Hotfix, nil
	}
	return "", failures.New(failures.KindInvalidInput, "unknown git flow kind "+kind)
}

// StartOptions describe a new feature, release or hotfix.
type StartOptions struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Base overrides the branch it starts from.
	Base string `json:"base"`
}

// Start creates and checks out the branch of a feature, release or hotfix.
func (service *Service) Start(ctx context.Context, repositoryID string, options StartOptions, preview bool) (domain.Outcome, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	configuration := read(ctx, runner)
	if !configuration.Initialized {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "initialize git flow first")
	}
	prefix, err := prefixOf(configuration, options.Kind)
	if err != nil {
		return domain.Outcome{}, err
	}
	name := strings.TrimSpace(options.Name)
	if name == "" {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "the name must not be empty")
	}
	branch := prefix + name
	if _, err := runner.Run(ctx, "check-ref-format", "--branch", branch); err != nil {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "\""+branch+"\" is not a valid branch name")
	}
	if branchExists(ctx, runner, branch) {
		return domain.Outcome{}, failures.New(failures.KindConflict, branch+" already exists")
	}
	base := options.Base
	if base == "" {
		base = configuration.Development
		if options.Kind == KindHotfix {
			base = configuration.Production
		}
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "gitflow", Title: "Start " + options.Kind + " " + name,
		Commands: []domain.PlannedCommand{{Arguments: []string{"switch", "--create", branch, "--no-track", base}}},
	}, preview)
}

// FinishOptions are the options of finishing (mockup 12).
type FinishOptions struct {
	Kind          string `json:"kind"`
	Name          string `json:"name"`
	Rebase        bool   `json:"rebase"`
	Squash        bool   `json:"squash"`
	NoFastForward bool   `json:"noFastForward"`
	DeleteBranch  bool   `json:"deleteBranch"`
	DeleteRemote  bool   `json:"deleteRemote"`
	Tag           string `json:"tag"`
	TagMessage    string `json:"tagMessage"`
	Push          bool   `json:"push"`
	Remote        string `json:"remote"`
}

func mergeCommands(branch string, options FinishOptions) []domain.PlannedCommand {
	if options.Squash {
		return []domain.PlannedCommand{
			{Arguments: []string{"merge", "--squash", branch}},
			{Arguments: []string{"commit", "--no-edit", "--message=Squashed " + branch}},
		}
	}
	arguments := []string{"merge", "--no-edit"}
	if options.NoFastForward {
		arguments = append(arguments, "--no-ff")
	}
	return []domain.PlannedCommand{{Arguments: append(arguments, branch), Environment: []string{"GIT_EDITOR=true"}}}
}

// PlanFinish builds the commands of a finish, for the preview and the run.
func PlanFinish(configuration domain.GitFlowConfiguration, options FinishOptions) ([]domain.PlannedCommand, error) {
	prefix, err := prefixOf(configuration, options.Kind)
	if err != nil {
		return nil, err
	}
	branch := prefix + strings.TrimSpace(options.Name)
	remote := options.Remote
	if remote == "" {
		remote = "origin"
	}
	commands := []domain.PlannedCommand{}
	switch options.Kind {
	case KindFeature:
		if options.Rebase {
			commands = append(commands, domain.PlannedCommand{Arguments: []string{"rebase", configuration.Development, branch}, Environment: []string{"GIT_EDITOR=true"}})
		}
		commands = append(commands, domain.PlannedCommand{Arguments: []string{"switch", configuration.Development}})
		commands = append(commands, mergeCommands(branch, options)...)
	default:
		commands = append(commands, domain.PlannedCommand{Arguments: []string{"switch", configuration.Production}})
		commands = append(commands, mergeCommands(branch, options)...)
		if tag := strings.TrimSpace(options.Tag); tag != "" {
			message := options.TagMessage
			if strings.TrimSpace(message) == "" {
				message = "Version " + tag
			}
			commands = append(commands, domain.PlannedCommand{Arguments: []string{"tag", "--annotate", "--file=-", tag}, Input: message})
		}
		commands = append(commands, domain.PlannedCommand{Arguments: []string{"switch", configuration.Development}})
		commands = append(commands, mergeCommands(branch, options)...)
	}
	if options.DeleteBranch {
		commands = append(commands, domain.PlannedCommand{Arguments: []string{"branch", "--delete", "--force", branch}, Destructive: true, Note: "Its commits are merged"})
	}
	if options.Push {
		pushed := []string{"push", remote, configuration.Development}
		if options.Kind != KindFeature {
			pushed = append(pushed, configuration.Production)
			if strings.TrimSpace(options.Tag) != "" {
				pushed = append(pushed, "refs/tags/"+strings.TrimSpace(options.Tag))
			}
		}
		commands = append(commands, domain.PlannedCommand{Arguments: pushed, Network: true})
	}
	if options.DeleteRemote {
		commands = append(commands, domain.PlannedCommand{Arguments: []string{"push", remote, "--delete", branch}, Network: true, Destructive: true})
	}
	return commands, nil
}

// Finish merges a feature into development, or a release or hotfix into
// production and development with a tag, then cleans up. A conflict stops
// it; the rest is kept for Resume once the merge is concluded.
func (service *Service) Finish(ctx context.Context, repositoryID string, options FinishOptions, preview bool) (domain.Outcome, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	configuration := read(ctx, runner)
	if !configuration.Initialized {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "initialize git flow first")
	}
	commands, err := PlanFinish(configuration, options)
	if err != nil {
		return domain.Outcome{}, err
	}
	if !preview {
		prefix, _ := prefixOf(configuration, options.Kind)
		if !branchExists(ctx, runner, prefix+options.Name) {
			return domain.Outcome{}, failures.New(failures.KindNotFound, "there is no branch "+prefix+options.Name)
		}
	}
	return service.run(ctx, repositoryID, "Finish "+options.Kind+" "+options.Name, commands, preview)
}

func (service *Service) run(ctx context.Context, repositoryID string, title string, commands []domain.PlannedCommand, preview bool) (domain.Outcome, error) {
	done := 0
	outcome, err := service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "gitflow", Title: title, Commands: commands,
		Perform: func(runCommand func(domain.PlannedCommand) (string, error)) error {
			for _, command := range commands {
				if _, err := runCommand(command); err != nil {
					return err
				}
				done++
			}
			return nil
		},
	}, preview)
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if err != nil && !preview && failures.Is(err, failures.KindConflicts) && done+1 < len(commands) {
		contained, container := service.conclusion(ctx, repositoryID, commands[done])
		service.pending[repositoryID] = pendingFinish{title: title, commands: commands[done+1:], contained: contained, container: container}
	} else if !preview {
		delete(service.pending, repositoryID)
	}
	return outcome, err
}

// conclusion returns what tells that a stopped merge or rebase went through:
// the first commit is then an ancestor of the second branch.
func (service *Service) conclusion(ctx context.Context, repositoryID string, stopped domain.PlannedCommand) (string, string) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return "", ""
	}
	arguments := stopped.Arguments
	last := arguments[len(arguments)-1]
	switch {
	case arguments[0] == "rebase":
		return resolve(ctx, runner, arguments[len(arguments)-2]), last
	case arguments[0] == "merge" && arguments[1] != "--squash":
		output, _ := runner.Run(ctx, "symbolic-ref", "--quiet", "--short", "HEAD")
		return resolve(ctx, runner, last), strings.TrimSpace(output)
	}
	return "", ""
}

func resolve(ctx context.Context, runner *gitcommand.Runner, branch string) string {
	output, _ := runner.Run(ctx, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	return strings.TrimSpace(output)
}

// concluded tells whether the merge or rebase a finish stopped on went
// through. It did not after an abort, nor while it is still in progress.
func (pending pendingFinish) concluded(ctx context.Context, runner *gitcommand.Runner) bool {
	if pending.contained == "" && pending.container == "" {
		return true
	}
	_, err := runner.Run(ctx, "merge-base", "--is-ancestor", pending.contained, "refs/heads/"+pending.container)
	return err == nil
}

// inProgress tells whether a merge, rebase or conflict still waits.
func inProgress(ctx context.Context, runner *gitcommand.Runner) bool {
	if output, _ := runner.Run(ctx, "ls-files", "--unmerged"); output != "" {
		return true
	}
	output, err := runner.Run(ctx, "rev-parse", "--absolute-git-dir")
	return err == nil && gitsequence.Read(strings.TrimSpace(output)) != nil
}

// Pending returns the title of a finish that waits for Resume, or "". A
// finish whose merge was aborted is forgotten.
func (service *Service) Pending(ctx context.Context, repositoryID string) string {
	service.mutex.Lock()
	pending, found := service.pending[repositoryID]
	service.mutex.Unlock()
	if !found {
		return ""
	}
	runner, err := service.git.Reader(repositoryID)
	if err != nil || inProgress(ctx, runner) {
		return pending.title
	}
	if !pending.concluded(ctx, runner) {
		service.forget(repositoryID)
		return ""
	}
	return pending.title
}

func (service *Service) forget(repositoryID string) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	delete(service.pending, repositoryID)
}

// Resume runs the rest of a finish that stopped on a conflict, once the
// merge has been concluded.
func (service *Service) Resume(ctx context.Context, repositoryID string) (domain.Outcome, error) {
	service.mutex.Lock()
	pending, found := service.pending[repositoryID]
	service.mutex.Unlock()
	if !found {
		return domain.Outcome{}, failures.New(failures.KindNotFound, "no git flow finish is waiting")
	}
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	if inProgress(ctx, runner) {
		return domain.Outcome{}, failures.New(failures.KindSequenceInProgress, "resolve the conflicts and continue first")
	}
	if !pending.concluded(ctx, runner) {
		service.forget(repositoryID)
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "the merge was aborted, so nothing more was done and the branch was kept")
	}
	return service.run(ctx, repositoryID, pending.title, pending.commands, false)
}

// Suggestion returns the likely next step from the current branch, for the
// toolbar button.
func (service *Service) Suggestion(ctx context.Context, repositoryID string) (domain.GitFlowSuggestion, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.GitFlowSuggestion{}, err
	}
	configuration := read(ctx, runner)
	if !configuration.Initialized {
		return domain.GitFlowSuggestion{Action: "initialize", Title: "Initialize git flow"}, nil
	}
	output, _ := runner.Run(ctx, "symbolic-ref", "--quiet", "--short", "HEAD")
	branch := strings.TrimSpace(output)
	for _, kind := range []string{KindFeature, KindRelease, KindHotfix} {
		prefix, _ := prefixOf(configuration, kind)
		if prefix != "" && strings.HasPrefix(branch, prefix) {
			name := strings.TrimPrefix(branch, prefix)
			return domain.GitFlowSuggestion{Action: "finish", Kind: kind, Name: name, Title: "Finish " + kind + " " + name}, nil
		}
	}
	if branch == configuration.Production {
		return domain.GitFlowSuggestion{Action: "start", Kind: KindHotfix, Title: "Start hotfix"}, nil
	}
	return domain.GitFlowSuggestion{Action: "start", Kind: KindFeature, Title: "Start feature"}, nil
}
