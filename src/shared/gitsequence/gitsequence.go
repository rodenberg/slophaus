// Package gitsequence reads the state of an unfinished merge, rebase,
// cherry-pick, revert, bisect or mailbox application from the files git
// leaves in its directory (section 10.7). A sequence started in a terminal
// is read the same way.
package gitsequence

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"slophaus/src/domain"
)

// Read returns the sequence in progress in a git directory, or nil. Stopped
// is "edit" for an edit stop of a rebase and "conflict" otherwise; callers
// that know there are no conflicts left turn it into "resolved".
func Read(gitDirectory string) *domain.Sequence {
	path := func(name string) string { return filepath.Join(gitDirectory, name) }
	exists := func(name string) bool {
		_, err := os.Stat(path(name))
		return err == nil
	}
	text := func(name string) string {
		content, _ := os.ReadFile(path(name))
		return strings.TrimSpace(string(content))
	}
	number := func(name string) int {
		value, _ := strconv.Atoi(text(name))
		return value
	}

	switch {
	case exists("rebase-merge"):
		sequence := &domain.Sequence{
			Kind:    domain.SequenceRebase,
			Source:  shortBranch(text("rebase-merge/head-name")),
			Onto:    text("rebase-merge/onto"),
			Step:    number("rebase-merge/msgnum"),
			Steps:   number("rebase-merge/end"),
			Current: text("rebase-merge/stopped-sha"),
			CanSkip: true,
			Message: text("rebase-merge/message"),
		}
		if exists("rebase-merge/amend") {
			sequence.Stopped = "edit"
		} else {
			sequence.Stopped = "conflict"
		}
		return sequence
	case exists("rebase-apply"):
		kind := domain.SequenceApplyMailbox
		if exists("rebase-apply/rebasing") {
			kind = domain.SequenceRebase
		}
		return &domain.Sequence{
			Kind:    kind,
			Source:  shortBranch(text("rebase-apply/head-name")),
			Onto:    text("rebase-apply/onto"),
			Step:    number("rebase-apply/next"),
			Steps:   number("rebase-apply/last"),
			Stopped: "conflict",
			CanSkip: true,
		}
	case exists("MERGE_HEAD"):
		return &domain.Sequence{
			Kind:    domain.SequenceMerge,
			Source:  mergeSource(text("MERGE_MSG"), text("MERGE_HEAD")),
			Current: text("MERGE_HEAD"),
			Stopped: "conflict",
			Message: text("MERGE_MSG"),
		}
	case exists("CHERRY_PICK_HEAD"):
		step, steps := todoProgress(gitDirectory)
		return &domain.Sequence{Kind: domain.SequenceCherryPick, Current: text("CHERRY_PICK_HEAD"), Step: step, Steps: steps,
			Stopped: "conflict", CanSkip: true, Message: text("MERGE_MSG")}
	case exists("REVERT_HEAD"):
		step, steps := todoProgress(gitDirectory)
		return &domain.Sequence{Kind: domain.SequenceRevert, Current: text("REVERT_HEAD"), Step: step, Steps: steps,
			Stopped: "conflict", CanSkip: true, Message: text("MERGE_MSG")}
	case exists("BISECT_LOG"):
		return &domain.Sequence{Kind: domain.SequenceBisect, Source: text("BISECT_START")}
	}
	return nil
}

func todoProgress(gitDirectory string) (int, int) {
	done := countLines(filepath.Join(gitDirectory, "sequencer", "done"))
	todo := countLines(filepath.Join(gitDirectory, "sequencer", "todo"))
	if done+todo == 0 {
		return 0, 0
	}
	return done, done + todo
}

func countLines(path string) int {
	content, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	count := 0
	for _, line := range strings.Split(string(content), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			count++
		}
	}
	return count
}

func shortBranch(reference string) string {
	return strings.TrimPrefix(reference, "refs/heads/")
}

// mergeSource reads "Merge branch 'x' into y" from the merge message.
func mergeSource(message string, head string) string {
	firstLine, _, _ := strings.Cut(message, "\n")
	for _, prefix := range []string{"Merge branch '", "Merge remote-tracking branch '", "Merge tag '"} {
		if strings.HasPrefix(firstLine, prefix) {
			rest := strings.TrimPrefix(firstLine, prefix)
			if name, _, found := strings.Cut(rest, "'"); found {
				return name
			}
		}
	}
	if len(head) > 7 {
		return head[:7]
	}
	return head
}
