// Package synchronization fetches, pulls and pushes, with options, progress,
// credential prompts, the pre-flight check that spots a rejected push before
// it runs, and the background fetch (F-SYNC).
package synchronization

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"slophaus/src/domain"
	"slophaus/src/shared/eventbus"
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
	Int(repositoryID string, key string) int
	List(repositoryID string, key string) []string
	ForRepository(repositoryID string, key string) string
}

// OpenRepositories lists the repositories open in tabs, which the
// background fetch keeps current.
type OpenRepositories func() []string

// Service is the frontend facade of synchronization.
type Service struct {
	git       Git
	settings  Settings
	publisher eventbus.Publisher
	open      OpenRepositories

	mutex     sync.Mutex
	lastFetch map[string]time.Time
	stop      context.CancelFunc
}

// NewService returns the synchronization service.
func NewService(git Git, settings Settings, publisher eventbus.Publisher, open OpenRepositories) *Service {
	return &Service{git: git, settings: settings, publisher: publisher, open: open, lastFetch: map[string]time.Time{}}
}

// FetchOptions are the options of the fetch dialog.
type FetchOptions struct {
	// Remote is one remote; empty fetches all of them.
	Remote string `json:"remote"`
	Prune  bool   `json:"prune"`
	Tags   bool   `json:"tags"`
}

// FetchArguments builds the fetch command.
func FetchArguments(options FetchOptions) []string {
	arguments := []string{"fetch", "--progress"}
	if options.Prune {
		arguments = append(arguments, "--prune")
	}
	if options.Tags {
		arguments = append(arguments, "--tags")
	}
	if options.Remote == "" {
		return append(arguments, "--all")
	}
	return append(arguments, options.Remote)
}

// Fetch downloads from one remote or all. It never touches the working copy.
func (service *Service) Fetch(ctx context.Context, repositoryID string, options FetchOptions, preview bool) (domain.Outcome, error) {
	title := "Fetch all remotes"
	if options.Remote != "" {
		title = "Fetch " + options.Remote
	}
	outcome, err := service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "fetch", Title: title,
		Commands: []domain.PlannedCommand{{Arguments: FetchArguments(options), Network: true}},
		Changes:  []string{domain.PartReferences},
	}, preview)
	if err == nil && !preview {
		service.recordFetch(repositoryID)
	}
	return outcome, err
}

func (service *Service) recordFetch(repositoryID string) {
	service.mutex.Lock()
	service.lastFetch[repositoryID] = time.Now()
	service.mutex.Unlock()
}

// LastFetch returns when a repository was last fetched, from FETCH_HEAD, in
// Unix seconds; zero when never.
func (service *Service) LastFetch(ctx context.Context, repositoryID string) int64 {
	service.mutex.Lock()
	last := service.lastFetch[repositoryID]
	service.mutex.Unlock()
	if !last.IsZero() {
		return last.Unix()
	}
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return 0
	}
	output, err := runner.Run(ctx, "rev-parse", "--git-path", "FETCH_HEAD")
	if err != nil {
		return 0
	}
	file := strings.TrimSpace(output)
	if !filepath.IsAbs(file) {
		file = filepath.Join(runner.WorkingDirectory(), file)
	}
	if information, err := os.Stat(file); err == nil {
		return information.ModTime().Unix()
	}
	return 0
}

// PullOptions are the options of the pull dialog.
type PullOptions struct {
	Remote string `json:"remote"`
	Branch string `json:"branch"`
	// Mode is merge, rebase or fastForward.
	Mode          string `json:"mode"`
	Autostash     bool   `json:"autostash"`
	NoFastForward bool   `json:"noFastForward"`
	Submodules    bool   `json:"submodules"`
	Prune         bool   `json:"prune"`
}

// PullArguments builds the pull command.
func PullArguments(options PullOptions) []string {
	arguments := []string{"pull", "--progress"}
	switch options.Mode {
	case "rebase":
		arguments = append(arguments, "--rebase")
	case "fastForward":
		arguments = append(arguments, "--ff-only")
	default:
		arguments = append(arguments, "--no-rebase")
		if options.NoFastForward {
			arguments = append(arguments, "--no-ff")
		}
	}
	if options.Autostash {
		arguments = append(arguments, "--autostash")
	}
	if options.Submodules {
		arguments = append(arguments, "--recurse-submodules")
	}
	if options.Prune {
		arguments = append(arguments, "--prune")
	}
	if options.Remote != "" {
		arguments = append(arguments, options.Remote)
		if options.Branch != "" {
			arguments = append(arguments, options.Branch)
		}
	}
	return arguments
}

// PullDefaults returns the pull options Git's configuration implies
// (pull.rebase, pull.ff, rebase.autoStash) for the current branch.
func (service *Service) PullDefaults(ctx context.Context, repositoryID string) (PullOptions, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return PullOptions{}, err
	}
	read := func(key string) string {
		output, _ := runner.Run(ctx, "config", "--get", key)
		return strings.TrimSpace(output)
	}
	options := PullOptions{Mode: "merge"}
	switch {
	case read("pull.rebase") == "true" || read("pull.rebase") == "merges":
		options.Mode = "rebase"
	case read("pull.ff") == "only":
		options.Mode = "fastForward"
	case read("pull.ff") == "false":
		options.NoFastForward = true
	}
	options.Autostash = read("rebase.autoStash") == "true" || read("merge.autoStash") == "true"
	options.Prune = read("fetch.prune") == "true"
	if upstream, err := runner.Run(ctx, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err == nil {
		remote, branch, _ := strings.Cut(strings.TrimSpace(upstream), "/")
		options.Remote, options.Branch = remote, branch
	}
	return options, nil
}

// Pull fetches and integrates a remote branch into the current one.
func (service *Service) Pull(ctx context.Context, repositoryID string, options PullOptions, preview bool) (domain.Outcome, error) {
	title := "Pull"
	if options.Remote != "" && options.Branch != "" {
		title = "Pull " + options.Remote + "/" + options.Branch
	}
	outcome, err := service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "pull", Title: title,
		Commands: []domain.PlannedCommand{{Arguments: PullArguments(options), Network: true}},
	}, preview)
	if !preview {
		service.recordFetch(repositoryID)
	}
	return outcome, err
}

// PushBranch is one row of the push dialog's table.
type PushBranch struct {
	Local        string `json:"local"`
	Remote       string `json:"remote"`
	Upstream     string `json:"upstream"`
	Ahead        int    `json:"ahead"`
	Behind       int    `json:"behind"`
	Current      bool   `json:"current"`
	New          bool   `json:"new"`
	WouldReject  bool   `json:"wouldReject"`
	Protected    bool   `json:"protected"`
	Selected     bool   `json:"selected"`
	UpstreamGone bool   `json:"upstreamGone"`
}

// PushPlan is what the push dialog shows before anything runs.
type PushPlan struct {
	Remotes   []string     `json:"remotes"`
	Remote    string       `json:"remote"`
	Branches  []PushBranch `json:"branches"`
	ForcePush string       `json:"forcePush"`
}

// PlanPush checks each local branch against its remote, so a push that
// would be rejected is reported in the dialog instead of after the click.
func (service *Service) PlanPush(ctx context.Context, repositoryID string) (PushPlan, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return PushPlan{}, err
	}
	plan := PushPlan{Remotes: []string{}, Branches: []PushBranch{}, ForcePush: service.settings.ForRepository(repositoryID, "synchronization.forcePush")}
	remotes, _ := runner.Run(ctx, "remote")
	for _, remote := range strings.Fields(remotes) {
		plan.Remotes = append(plan.Remotes, remote)
	}
	if len(plan.Remotes) > 0 {
		plan.Remote = plan.Remotes[0]
		for _, remote := range plan.Remotes {
			if remote == "origin" {
				plan.Remote = remote
			}
		}
	}
	output, err := runner.Run(ctx, "for-each-ref", "--format=%(refname:short)%00%(upstream:short)%00%(upstream:track,nobracket)%00%(HEAD)", "refs/heads")
	if err != nil {
		return PushPlan{}, gitFailure("could not read the branches", err)
	}
	protected := service.settings.List(repositoryID, "references.protectedBranches")
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Split(line, "\x00")
		if len(fields) != 4 {
			continue
		}
		branch := PushBranch{Local: fields[0], Upstream: fields[1], Current: fields[3] == "*"}
		branch.Remote = branch.Local
		if branch.Upstream != "" {
			if remote, name, found := strings.Cut(branch.Upstream, "/"); found {
				_ = remote
				branch.Remote = name
			}
		} else if counts, err := runner.Run(ctx, "rev-list", "--left-right", "--count", "refs/heads/"+branch.Local+"..."+"refs/remotes/"+plan.Remote+"/"+branch.Local); err == nil {
			// No upstream, but the remote has a branch of that name.
			fields := strings.Fields(counts)
			if len(fields) == 2 {
				branch.Ahead, branch.Behind = atoi(fields[0]), atoi(fields[1])
			}
			branch.WouldReject = branch.Behind > 0
		} else {
			branch.New = true
		}
		branch.UpstreamGone = fields[2] == "gone"
		for _, part := range strings.Split(fields[2], ",") {
			words := strings.Fields(part)
			if len(words) == 2 {
				count := atoi(words[1])
				if words[0] == "ahead" {
					branch.Ahead = count
				} else if words[0] == "behind" {
					branch.Behind = count
				}
			}
		}
		if branch.Upstream != "" {
			branch.WouldReject = branch.Behind > 0
		}
		for _, pattern := range protected {
			if matched, _ := path.Match(pattern, branch.Remote); matched {
				branch.Protected = true
			}
		}
		branch.Selected = branch.Current
		plan.Branches = append(plan.Branches, branch)
	}
	return plan, nil
}

func atoi(text string) int {
	value := 0
	for _, digit := range text {
		if digit < '0' || digit > '9' {
			break
		}
		value = value*10 + int(digit-'0')
	}
	return value
}

// PushOptions are the choices of the push dialog.
type PushOptions struct {
	Remote         string       `json:"remote"`
	Branches       []PushBranch `json:"branches"`
	SetUpstream    bool         `json:"setUpstream"`
	Tags           bool         `json:"tags"`
	ForceWithLease bool         `json:"forceWithLease"`
	SkipHooks      bool         `json:"skipHooks"`
}

// Push uploads branches. Force is only with lease, only when the settings
// allow it, and never to a protected branch.
func (service *Service) Push(ctx context.Context, repositoryID string, options PushOptions, preview bool) (domain.Outcome, error) {
	if options.Remote == "" {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "this repository has no remote to push to")
	}
	if len(options.Branches) == 0 && !options.Tags {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "choose at least one branch")
	}
	arguments := []string{"push", "--progress", "--porcelain"}
	if options.SetUpstream {
		arguments = append(arguments, "--set-upstream")
	}
	if options.ForceWithLease {
		policy := service.settings.ForRepository(repositoryID, "synchronization.forcePush")
		if policy == "never" {
			return domain.Outcome{}, failures.New(failures.KindProtectedBranch, "force pushing is turned off in the settings")
		}
		protected := service.settings.List(repositoryID, "references.protectedBranches")
		for _, branch := range options.Branches {
			for _, pattern := range protected {
				if matched, _ := path.Match(pattern, branch.Remote); matched {
					return domain.Outcome{}, failures.New(failures.KindProtectedBranch, branch.Remote+" is protected: it is never force pushed")
				}
			}
		}
		arguments = append(arguments, "--force-with-lease")
	}
	if options.SkipHooks {
		arguments = append(arguments, "--no-verify")
	}
	if options.Tags {
		arguments = append(arguments, "--follow-tags")
	}
	arguments = append(arguments, options.Remote)
	for _, branch := range options.Branches {
		target := branch.Remote
		if target == "" {
			target = branch.Local
		}
		arguments = append(arguments, "refs/heads/"+branch.Local+":refs/heads/"+target)
	}
	if len(options.Branches) == 0 && options.Tags {
		arguments = append(arguments, "--tags")
	}
	title := "Push to " + options.Remote
	if len(options.Branches) == 1 {
		title = "Push " + options.Branches[0].Local + " to " + options.Remote
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "push", Title: title,
		Commands: []domain.PlannedCommand{{Arguments: arguments, Network: true, Destructive: options.ForceWithLease}},
		Changes:  []string{domain.PartReferences},
	}, preview)
}

// PushCurrent pushes the current branch to its upstream, or publishes it
// to origin; the Option-click of the toolbar.
func (service *Service) PushCurrent(ctx context.Context, repositoryID string) (domain.Outcome, error) {
	plan, err := service.PlanPush(ctx, repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	for _, branch := range plan.Branches {
		if branch.Current {
			remote := plan.Remote
			if branch.Upstream != "" {
				remote, _, _ = strings.Cut(branch.Upstream, "/")
			}
			return service.Push(ctx, repositoryID, PushOptions{Remote: remote, Branches: []PushBranch{branch}, SetUpstream: branch.New}, false)
		}
	}
	return domain.Outcome{}, failures.New(failures.KindDetachedHead, "check out a branch to push it")
}

// Start runs the background fetch until Stop. It never touches the
// working copy and does not show prompts: a repository that needs a
// password is skipped.
func (service *Service) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	service.stop = cancel
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				service.fetchDue(ctx)
			}
		}
	}()
}

// Stop ends the background fetch.
func (service *Service) Stop() {
	if service.stop != nil {
		service.stop()
	}
}

func (service *Service) fetchDue(ctx context.Context) {
	for _, repositoryID := range service.open() {
		minutes := service.settings.Int(repositoryID, "sourceControl.fetchIntervalMinutes")
		if minutes <= 0 {
			continue
		}
		last := time.Unix(service.LastFetch(ctx, repositoryID), 0)
		if time.Since(last) < time.Duration(minutes)*time.Minute {
			continue
		}
		service.backgroundFetch(ctx, repositoryID)
	}
}

func (service *Service) backgroundFetch(ctx context.Context, repositoryID string) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return
	}
	before, _ := runner.Run(ctx, "for-each-ref", "--format=%(refname) %(objectname)", "refs/remotes")
	fetchRunner := gitcommand.NewRunner(runner.WorkingDirectory())
	_, fetchErr := fetchRunner.Execute(ctx, gitcommand.Invocation{
		Arguments: []string{"fetch", "--all", "--quiet"}, InactivityTimeout: time.Minute,
		Environment: []string{"GIT_SSH_COMMAND=ssh -o BatchMode=yes"},
	})
	service.recordFetch(repositoryID)
	event := domain.FetchFinishedEvent{RepositoryID: repositoryID, NewCommits: map[string]int{}, FetchedAt: time.Now().Unix()}
	if fetchErr != nil {
		event.Error = "the background fetch failed"
		if commandError, ok := gitcommand.AsCommandError(fetchErr); ok {
			event.Error = commandError.Reason()
		}
	}
	after, _ := runner.Run(ctx, "for-each-ref", "--format=%(refname) %(objectname)", "refs/remotes")
	if before != after {
		for _, line := range strings.Split(after, "\n") {
			if line != "" && !strings.Contains(before, line) {
				name, hash, _ := strings.Cut(line, " ")
				count := 1
				if output, err := runner.Run(ctx, "rev-list", "--count", hash, "--not", "--branches"); err == nil {
					count = atoi(strings.TrimSpace(output))
				}
				event.NewCommits[strings.TrimPrefix(name, "refs/remotes/")] = count
			}
		}
		service.publisher.Publish(domain.EventRepositoryChanged, domain.RepositoryChangedEvent{RepositoryID: repositoryID, Parts: []string{domain.PartReferences}})
	}
	service.publisher.Publish(domain.EventFetchFinished, event)
}

func gitFailure(message string, err error) error {
	if commandError, ok := gitcommand.AsCommandError(err); ok {
		return failures.Wrap(failures.KindGitFailed, message+": "+commandError.Reason(), err)
	}
	return failures.Wrap(failures.KindGitFailed, message, err)
}
