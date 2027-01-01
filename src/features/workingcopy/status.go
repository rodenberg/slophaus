// Package workingcopy reads the state of the files against the index and
// HEAD, stages, unstages and discards by file, hunk or line, ignores files and
// commits (F-STATUS, F-STAGE, F-COMMIT).
package workingcopy

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"slophaus/src/domain"
	"slophaus/src/features/operations"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitchanges"
	"slophaus/src/shared/gitcommand"
	"slophaus/src/shared/gitsequence"
	"slophaus/src/shared/gitstatus"
)

const (
	conflictMarker        = "<<<<<<< "
	maximumCountedFile    = 2 * 1024 * 1024
	binaryProbeLength     = 8000
	maximumCountedEntries = 5000
)

// Status returns the staged and unstaged files, the conflicts and any
// unfinished operation.
func (service *Service) Status(ctx context.Context, repositoryID string) (domain.WorkingCopy, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.WorkingCopy{}, err
	}
	output, err := runner.Run(ctx, gitstatus.Arguments...)
	if err != nil {
		return domain.WorkingCopy{}, statusFailure(err)
	}
	status := gitstatus.Parse(output)
	workingCopy := domain.WorkingCopy{
		Branch: status.Branch, Head: status.Head, Upstream: status.Upstream, Ahead: status.Ahead, Behind: status.Behind,
		Staged: []domain.StatusEntry{}, Unstaged: []domain.StatusEntry{}, Conflicts: []domain.Conflict{},
	}
	for _, entry := range status.Entries {
		switch entry.Kind {
		case gitstatus.KindIgnored:
			continue
		case gitstatus.KindUnmerged:
			workingCopy.Conflicts = append(workingCopy.Conflicts, readConflict(runner.WorkingDirectory(), entry))
			continue
		case gitstatus.KindUntracked:
			workingCopy.Unstaged = append(workingCopy.Unstaged, domain.StatusEntry{Path: entry.Path, Status: domain.FileChangeStatusUntracked})
			continue
		}
		if entry.Index != '.' {
			workingCopy.Staged = append(workingCopy.Staged, domain.StatusEntry{
				Path: entry.Path, PreviousPath: entry.OriginalPath, Status: statusOf(entry.Index), Submodule: entry.Submodule,
			})
		}
		if entry.Worktree != '.' {
			unstaged := domain.StatusEntry{Path: entry.Path, Status: statusOf(entry.Worktree), Submodule: entry.Submodule}
			if entry.Index == '.' {
				unstaged.PreviousPath = entry.OriginalPath
			}
			workingCopy.Unstaged = append(workingCopy.Unstaged, unstaged)
		}
	}
	if len(workingCopy.Staged)+len(workingCopy.Unstaged) <= maximumCountedEntries {
		countLines(ctx, runner, &workingCopy)
	}
	if gitDirectory, err := runner.Run(ctx, "rev-parse", "--absolute-git-dir"); err == nil {
		workingCopy.Sequence = gitsequence.Read(strings.TrimSpace(gitDirectory))
		if sequence := workingCopy.Sequence; sequence != nil && sequence.Stopped == "conflict" && len(workingCopy.Conflicts) == 0 {
			sequence.Stopped = "resolved"
		}
	}
	return workingCopy, nil
}

// statusFailure says why git could not read the status. A repository that uses
// Git LFS needs git-lfs for it, and git's own message hides that.
func statusFailure(err error) error {
	if commandError, ok := gitcommand.AsCommandError(err); ok {
		if message := operations.Describe(commandError.Output); message != "" {
			return failures.Wrap(failures.KindGitFailed, message, err)
		}
	}
	return gitFailure("could not read the status", err)
}

func statusOf(letter byte) domain.FileChangeStatus {
	switch letter {
	case 'A':
		return domain.FileChangeStatusAdded
	case 'D':
		return domain.FileChangeStatusDeleted
	case 'R', 'C':
		return domain.FileChangeStatusRenamed
	case '?':
		return domain.FileChangeStatusUntracked
	}
	return domain.FileChangeStatusModified
}

func readConflict(root string, entry gitstatus.Entry) domain.Conflict {
	conflict := domain.Conflict{Path: entry.Path, Kind: entry.ConflictKind}
	content, err := os.ReadFile(filepath.Join(root, entry.Path))
	if err != nil {
		return conflict
	}
	if isBinary(content) {
		conflict.Binary = true
		return conflict
	}
	conflict.Markers = CountMarkers(string(content))
	return conflict
}

// CountMarkers counts the conflict blocks left in a file.
func CountMarkers(content string) int {
	count := 0
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, conflictMarker) {
			count++
		}
	}
	return count
}

func isBinary(content []byte) bool {
	probe := content
	if len(probe) > binaryProbeLength {
		probe = probe[:binaryProbeLength]
	}
	for _, character := range probe {
		if character == 0 {
			return true
		}
	}
	return false
}

// countLines fills the line counts of the staged and unstaged files.
func countLines(ctx context.Context, runner *gitcommand.Runner, workingCopy *domain.WorkingCopy) {
	staged, _ := runner.Run(ctx, "diff", "--cached", "--no-ext-diff", "--no-textconv", "-M", "--numstat", "-z")
	unstaged, _ := runner.Run(ctx, "diff", "--no-ext-diff", "--no-textconv", "--numstat", "-z")
	apply := func(entries []domain.StatusEntry, counts map[string]gitchanges.LineCounts) {
		for index := range entries {
			if count, found := counts[entries[index].Path]; found {
				entries[index].Additions = count.Additions
				entries[index].Deletions = count.Deletions
				entries[index].Binary = count.Binary
			}
		}
	}
	apply(workingCopy.Staged, gitchanges.ParseNumstat(staged))
	apply(workingCopy.Unstaged, gitchanges.ParseNumstat(unstaged))
	for index := range workingCopy.Unstaged {
		entry := &workingCopy.Unstaged[index]
		if entry.Status != domain.FileChangeStatusUntracked {
			continue
		}
		path := filepath.Join(runner.WorkingDirectory(), entry.Path)
		information, err := os.Stat(path)
		if err != nil || information.IsDir() || information.Size() > maximumCountedFile {
			continue
		}
		content, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if isBinary(content) {
			entry.Binary = true
			continue
		}
		entry.Additions = strings.Count(string(content), "\n")
		if len(content) > 0 && content[len(content)-1] != '\n' {
			entry.Additions++
		}
	}
}
