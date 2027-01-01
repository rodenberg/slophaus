// Package diffs reads every diff the views show: working copy, index,
// commit, two commits and stash, with context and whitespace options, image
// versions, and the watcher that notices changes made outside Slophaus
// (F-DIFF, F-WATCH).
package diffs

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitchanges"
	"slophaus/src/shared/gitcommand"
)

const (
	wholeFileContext     = 1000000
	maximumContextLines  = 50
	largeFilePointerHead = "version https://git-lfs.github.com/spec/v1"
)

// Git is the part of the operations queue this feature uses.
type Git interface {
	Reader(repositoryID string) (*gitcommand.Runner, error)
}

// Settings gives the preferences this feature reads.
type Settings interface {
	Int(repositoryID string, key string) int
}

// Source names one file of one diff.
type Source struct {
	// Kind is unstaged, staged, untracked, commit, between, stashStaged,
	// stashUnstaged or stashUntracked.
	Kind         string `json:"kind"`
	From         string `json:"from"`
	To           string `json:"to"`
	Path         string `json:"path"`
	PreviousPath string `json:"previousPath"`
	// Force computes the diff of a file above the large file limit.
	Force bool `json:"force"`
}

// Options are the diff options of section 6.9.
type Options struct {
	// ContextLines is 0 to 50; a negative value shows the whole file.
	ContextLines     int  `json:"contextLines"`
	IgnoreWhitespace bool `json:"ignoreWhitespace"`
}

// Service reads diffs.
type Service struct {
	git      Git
	settings Settings
	watcher  *ChangeWatcher
}

// NewService returns the diff service.
func NewService(git Git, settings Settings, watcher *ChangeWatcher) *Service {
	return &Service{git: git, settings: settings, watcher: watcher}
}

func (options Options) arguments() []string {
	context := options.ContextLines
	switch {
	case context < 0:
		context = wholeFileContext
	case context > maximumContextLines:
		context = maximumContextLines
	}
	arguments := []string{"--no-ext-diff", "--no-textconv", "--no-color", "-M", "-U" + strconv.Itoa(context)}
	if options.IgnoreWhitespace {
		arguments = append(arguments, "--ignore-all-space")
	}
	return arguments
}

// File returns the diff of one file with its hunks.
func (service *Service) File(ctx context.Context, repositoryID string, source Source, options Options) (domain.FileChange, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.FileChange{}, err
	}
	limit := int64(service.settings.Int(repositoryID, "diffs.largeFileKilobytes")) * 1024
	if !source.Force && limit > 0 {
		if size := service.size(ctx, runner, source); size > limit {
			return domain.FileChange{Path: source.Path, PreviousPath: source.PreviousPath, Status: domain.FileChangeStatusModified,
				TooLarge: true, Size: size, Hunks: []domain.Hunk{}}, nil
		}
	}
	arguments, allowExitOne := diffArguments(source, options)
	if arguments == nil {
		return domain.FileChange{}, failures.New(failures.KindInvalidInput, "unknown diff kind "+source.Kind)
	}
	result, err := runner.Execute(ctx, gitcommand.Invocation{Arguments: arguments})
	if err != nil && !(allowExitOne && result.ExitCode == 1) {
		return domain.FileChange{}, gitFailure("could not read the diff of "+source.Path, err)
	}
	changes := ParseUnifiedDiff(result.Output)
	change := domain.FileChange{Path: source.Path, PreviousPath: source.PreviousPath, Status: domain.FileChangeStatusModified, Hunks: []domain.Hunk{}}
	if len(changes) > 0 {
		change = changes[0]
		if source.Kind == "untracked" || source.Kind == "stashUntracked" {
			change.Path = source.Path
			change.PreviousPath = ""
			change.Status = domain.FileChangeStatusUntracked
		}
	}
	markLargeFilePointer(&change)
	if len(change.Hunks) == 0 && !change.Binary && change.Summary == "" && change.Status == domain.FileChangeStatusModified {
		change.Summary = "Only whitespace or line endings changed"
	}
	return change, nil
}

// diffArguments builds the git command of a source. The second result is
// true for commands that exit with 1 when there are differences.
func diffArguments(source Source, options Options) ([]string, bool) {
	paths := []string{"--", gitcommand.LiteralPath(source.Path)}
	if source.PreviousPath != "" && source.PreviousPath != source.Path {
		paths = append(paths, gitcommand.LiteralPath(source.PreviousPath))
	}
	base := append([]string{"diff"}, options.arguments()...)
	switch source.Kind {
	case "unstaged":
		return append(base, paths...), false
	case "staged":
		return append(append(base, "--cached"), paths...), false
	case "untracked":
		return append(base, "--no-index", "--", "/dev/null", source.Path), true
	case "commit", "between":
		from := source.From
		if from == "" {
			from = gitchanges.EmptyTree
		}
		return append(append(base, from, source.To), paths...), false
	case "stashStaged":
		return append(append(base, source.From+"^1", source.From+"^2"), paths...), false
	case "stashUnstaged":
		return append(append(base, source.From+"^2", source.From), paths...), false
	case "stashUntracked":
		return append(append(base, gitchanges.EmptyTree, source.From+"^3"), paths...), false
	}
	return nil, false
}

// size returns the size of the newer side of a source, or zero.
func (service *Service) size(ctx context.Context, runner *gitcommand.Runner, source Source) int64 {
	var object string
	switch source.Kind {
	case "unstaged", "untracked":
		if information, err := os.Stat(filepath.Join(runner.WorkingDirectory(), source.Path)); err == nil && !information.IsDir() {
			return information.Size()
		}
		return 0
	case "staged":
		object = ":" + source.Path
	case "commit", "between":
		object = source.To + ":" + source.Path
	case "stashStaged":
		object = source.From + "^2:" + source.Path
	case "stashUnstaged":
		object = source.From + ":" + source.Path
	case "stashUntracked":
		object = source.From + "^3:" + source.Path
	default:
		return 0
	}
	output, err := runner.Run(ctx, "cat-file", "-s", object)
	if err != nil {
		return 0
	}
	size, _ := strconv.ParseInt(strings.TrimSpace(output), 10, 64)
	return size
}

// markLargeFilePointer turns the diff of an LFS pointer into one line.
func markLargeFilePointer(change *domain.FileChange) {
	for _, hunk := range change.Hunks {
		for _, line := range hunk.Lines {
			if line.Content == largeFilePointerHead {
				change.LargeFilePointer = true
			}
			if change.LargeFilePointer && strings.HasPrefix(line.Content, "size ") && line.Kind != domain.DiffLineKindDeletion {
				change.Size, _ = strconv.ParseInt(strings.TrimPrefix(line.Content, "size "), 10, 64)
			}
		}
	}
}

// Changes lists the files a diff changes, without hunks: between two
// commits, or in one part of a stash.
func (service *Service) Changes(ctx context.Context, repositoryID string, source Source) ([]domain.FileChange, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return nil, err
	}
	var arguments []string
	switch source.Kind {
	case "between", "commit":
		from := source.From
		if from == "" {
			from = gitchanges.EmptyTree
		}
		arguments = []string{from, source.To}
	case "stashStaged":
		arguments = []string{source.From + "^1", source.From + "^2"}
	case "stashUnstaged":
		arguments = []string{source.From + "^2", source.From}
	case "stashUntracked":
		if _, err := runner.Run(ctx, "rev-parse", "--verify", "--quiet", source.From+"^3"); err != nil {
			return []domain.FileChange{}, nil
		}
		arguments = []string{gitchanges.EmptyTree, source.From + "^3"}
	default:
		return nil, failures.New(failures.KindInvalidInput, "unknown diff kind "+source.Kind)
	}
	changes, err := gitchanges.Read(ctx, runner, arguments...)
	if err != nil {
		return nil, gitFailure("could not list the changes", err)
	}
	return changes, nil
}

// Images returns both versions of a changed image as data URLs.
func (service *Service) Images(ctx context.Context, repositoryID string, source Source) (ImageVersions, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return ImageVersions{}, err
	}
	switch source.Kind {
	case "unstaged", "untracked":
		return ReadImageVersions(ctx, runner.WorkingDirectory(), source.Path, source.PreviousPath, false)
	case "staged":
		return ReadImageVersions(ctx, runner.WorkingDirectory(), source.Path, source.PreviousPath, true)
	}
	mediaType, err := imageMediaType(source.Path)
	if err != nil {
		return ImageVersions{}, err
	}
	previous := source.PreviousPath
	if previous == "" {
		previous = source.Path
	}
	before, after := "", ""
	switch source.Kind {
	case "commit", "between":
		before, after = source.From+":"+previous, source.To+":"+source.Path
	case "stashStaged":
		before, after = source.From+"^1:"+previous, source.From+"^2:"+source.Path
	case "stashUnstaged":
		before, after = source.From+"^2:"+previous, source.From+":"+source.Path
	case "stashUntracked":
		after = source.From + "^3:" + source.Path
	}
	versions := ImageVersions{After: dataURL(mediaType, readRevision(ctx, runner, after))}
	if before != "" && source.From != "" {
		versions.Before = dataURL(mediaType, readRevision(ctx, runner, before))
	}
	return versions, nil
}

// Watch checks a repository for changes made outside Slophaus: often when it
// is in front, rarely when it is in a background tab.
func (service *Service) Watch(repositoryID string, foreground bool) error {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return err
	}
	service.watcher.Watch(repositoryID, runner, foreground)
	return nil
}

// Unwatch stops watching a repository.
func (service *Service) Unwatch(repositoryID string) {
	service.watcher.Unwatch(repositoryID)
}

// CheckNow checks a watched repository at once, when the window gets focus.
func (service *Service) CheckNow(repositoryID string) {
	service.watcher.CheckNow(repositoryID)
}

func gitFailure(message string, err error) error {
	if commandError, ok := gitcommand.AsCommandError(err); ok {
		return failures.Wrap(failures.KindGitFailed, message+": "+commandError.Reason(), err)
	}
	return failures.Wrap(failures.KindGitFailed, message, err)
}
