// Package gitchanges reads the file lists of `git diff --name-status -z`
// and `git diff --numstat -z` into file changes without hunks.
package gitchanges

import (
	"context"
	"strconv"
	"strings"

	"slophaus/src/domain"
	"slophaus/src/shared/gitcommand"
)

// ParseNameStatus reads "M\0path\0R100\0old\0new\0...".
func ParseNameStatus(output string) []domain.FileChange {
	fields := strings.Split(output, "\x00")
	changes := []domain.FileChange{}
	for index := 0; index < len(fields); index++ {
		code := fields[index]
		if code == "" {
			continue
		}
		change := domain.FileChange{Hunks: []domain.Hunk{}}
		switch code[0] {
		case 'A':
			change.Status = domain.FileChangeStatusAdded
		case 'D':
			change.Status = domain.FileChangeStatusDeleted
		case 'R', 'C':
			change.Status = domain.FileChangeStatusRenamed
			if code[0] == 'C' {
				change.Status = domain.FileChangeStatusAdded
			}
			if index+2 >= len(fields) {
				return changes
			}
			change.PreviousPath = fields[index+1]
			change.Path = fields[index+2]
			index += 2
			changes = append(changes, change)
			continue
		default:
			change.Status = domain.FileChangeStatusModified
		}
		if index+1 >= len(fields) {
			return changes
		}
		change.Path = fields[index+1]
		index++
		changes = append(changes, change)
	}
	return changes
}

// LineCounts is the additions and deletions of a file; Binary when git
// could not count lines.
type LineCounts struct {
	Additions int
	Deletions int
	Binary    bool
}

// ParseNumstat reads "added\tdeleted\tpath\0" and the rename form
// "added\tdeleted\t\0old\0new\0", keyed by the new path.
func ParseNumstat(output string) map[string]LineCounts {
	fields := strings.Split(output, "\x00")
	counts := map[string]LineCounts{}
	for index := 0; index < len(fields); index++ {
		parts := strings.SplitN(fields[index], "\t", 3)
		if len(parts) != 3 {
			continue
		}
		path := parts[2]
		if path == "" && index+2 < len(fields) {
			path = fields[index+2]
			index += 2
		}
		count := LineCounts{}
		if parts[0] == "-" {
			count.Binary = true
		} else {
			count.Additions, _ = strconv.Atoi(parts[0])
			count.Deletions, _ = strconv.Atoi(parts[1])
		}
		counts[path] = count
	}
	return counts
}

// Read lists the files changed by a diff (the arguments after "diff", such
// as "--cached" or "a b"), with their line counts.
func Read(ctx context.Context, runner *gitcommand.Runner, diffArguments ...string) ([]domain.FileChange, error) {
	base := []string{"diff", "--no-ext-diff", "--no-textconv", "-M", "-z"}
	nameStatus, err := runner.Run(ctx, append(append(append([]string{}, base...), "--name-status"), diffArguments...)...)
	if err != nil {
		return nil, err
	}
	numstat, err := runner.Run(ctx, append(append(append([]string{}, base...), "--numstat"), diffArguments...)...)
	if err != nil {
		return nil, err
	}
	changes := ParseNameStatus(nameStatus)
	Apply(changes, ParseNumstat(numstat))
	return changes, nil
}

// Apply copies the line counts onto the changes.
func Apply(changes []domain.FileChange, counts map[string]LineCounts) {
	for index := range changes {
		if count, found := counts[changes[index].Path]; found {
			changes[index].Additions = count.Additions
			changes[index].Deletions = count.Deletions
			changes[index].Binary = count.Binary
		}
	}
}

// EmptyTree is the hash of the tree with nothing in it, the base of a root
// commit's diff.
const EmptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
