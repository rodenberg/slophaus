// Package gitstatus parses `git status --porcelain=v2 -z --branch`, the one
// status format git promises to keep stable.
package gitstatus

import (
	"strconv"
	"strings"
)

// Arguments are the status arguments the parser expects. Untracked folders
// are listed as folders (normal mode), so a tree of thousands of untracked
// files costs one line.
var Arguments = []string{"status", "--porcelain=v2", "-z", "--branch", "--show-stash", "--untracked-files=normal"}

// EntryKind tells what kind of status line an entry came from.
type EntryKind string

// Entry kinds.
const (
	KindOrdinary  EntryKind = "ordinary"
	KindRenamed   EntryKind = "renamed"
	KindUnmerged  EntryKind = "unmerged"
	KindUntracked EntryKind = "untracked"
	KindIgnored   EntryKind = "ignored"
)

// Entry is one file of the status.
type Entry struct {
	Kind EntryKind
	// Index and Worktree are the X and Y letters: '.', M, T, A, D, R, C, U.
	Index        byte
	Worktree     byte
	Submodule    bool
	Path         string
	OriginalPath string
	// ConflictKind names an unmerged entry: bothModified, bothAdded, ...
	ConflictKind string
}

// Status is the parsed output.
type Status struct {
	Head        string
	Branch      string
	Detached    bool
	Unborn      bool
	Upstream    string
	HasCounts   bool
	Ahead       int
	Behind      int
	StashCount  int
	Entries     []Entry
	Untracked   int
	Conflicts   int
	ChangeCount int
}

var conflictKinds = map[string]string{
	"DD": "bothDeleted",
	"AU": "addedByUs",
	"UD": "deletedByThem",
	"UA": "addedByThem",
	"DU": "deletedByUs",
	"AA": "bothAdded",
	"UU": "bothModified",
}

// Parse reads the NUL separated output.
func Parse(output string) Status {
	status := Status{}
	fields := strings.Split(output, "\x00")
	for index := 0; index < len(fields); index++ {
		field := fields[index]
		if field == "" {
			continue
		}
		switch field[0] {
		case '#':
			readHeader(&status, field)
		case '1':
			if entry, ok := readOrdinary(field, 8); ok {
				status.Entries = append(status.Entries, entry)
			}
		case '2':
			if entry, ok := readOrdinary(field, 9); ok {
				entry.Kind = KindRenamed
				if index+1 < len(fields) {
					index++
					entry.OriginalPath = fields[index]
				}
				status.Entries = append(status.Entries, entry)
			}
		case 'u':
			if entry, ok := readUnmerged(field); ok {
				status.Entries = append(status.Entries, entry)
				status.Conflicts++
			}
		case '?':
			status.Entries = append(status.Entries, Entry{Kind: KindUntracked, Index: '?', Worktree: '?', Path: field[2:]})
			status.Untracked++
		case '!':
			status.Entries = append(status.Entries, Entry{Kind: KindIgnored, Index: '!', Worktree: '!', Path: field[2:]})
		}
	}
	for _, entry := range status.Entries {
		if entry.Kind != KindIgnored {
			status.ChangeCount++
		}
	}
	return status
}

func readHeader(status *Status, line string) {
	parts := strings.SplitN(line, " ", 3)
	if len(parts) < 3 {
		return
	}
	value := parts[2]
	switch parts[1] {
	case "branch.oid":
		if value == "(initial)" {
			status.Unborn = true
		} else {
			status.Head = value
		}
	case "branch.head":
		if value == "(detached)" {
			status.Detached = true
		} else {
			status.Branch = value
		}
	case "branch.upstream":
		status.Upstream = value
	case "branch.ab":
		counts := strings.Fields(value)
		if len(counts) == 2 {
			status.HasCounts = true
			status.Ahead, _ = strconv.Atoi(strings.TrimPrefix(counts[0], "+"))
			status.Behind, _ = strconv.Atoi(strings.TrimPrefix(counts[1], "-"))
		}
	case "stash":
		status.StashCount, _ = strconv.Atoi(value)
	}
}

// readOrdinary reads "1 XY sub mH mI mW hH hI path" (and the renamed form,
// which has one more field before the path).
func readOrdinary(line string, fieldsBeforePath int) (Entry, bool) {
	parts := strings.SplitN(line, " ", fieldsBeforePath+1)
	if len(parts) != fieldsBeforePath+1 || len(parts[1]) != 2 {
		return Entry{}, false
	}
	return Entry{
		Kind:      KindOrdinary,
		Index:     parts[1][0],
		Worktree:  parts[1][1],
		Submodule: strings.HasPrefix(parts[2], "S"),
		Path:      parts[fieldsBeforePath],
	}, true
}

// readUnmerged reads "u XY sub m1 m2 m3 mW h1 h2 h3 path".
func readUnmerged(line string) (Entry, bool) {
	const fieldsBeforePath = 10
	parts := strings.SplitN(line, " ", fieldsBeforePath+1)
	if len(parts) != fieldsBeforePath+1 || len(parts[1]) != 2 {
		return Entry{}, false
	}
	return Entry{
		Kind:         KindUnmerged,
		Index:        parts[1][0],
		Worktree:     parts[1][1],
		Submodule:    strings.HasPrefix(parts[2], "S"),
		Path:         parts[fieldsBeforePath],
		ConflictKind: conflictKinds[parts[1]],
	}, true
}
