package diffs

import (
	"context"
	"strings"
	"testing"
	"time"

	"slophaus/src/domain"
	"slophaus/src/shared/eventbus"
	"slophaus/src/shared/gitcommand"
	"slophaus/src/shared/gittest"
)

type fixedGit struct{ path string }

func (git fixedGit) Reader(string) (*gitcommand.Runner, error) {
	return gitcommand.NewReader(git.path, true), nil
}

type limitSettings struct{ kilobytes int }

func (settings limitSettings) Int(string, string) int { return settings.kilobytes }

func newService(path string, kilobytes int) *Service {
	return NewService(fixedGit{path: path}, limitSettings{kilobytes: kilobytes}, NewChangeWatcher(eventbus.New(), func() time.Duration { return 0 }))
}

func TestFileDiffs(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.Commit(t, directory, "add", map[string]string{"a.txt": "one\ntwo\nthree\n"})
	gittest.WriteFile(t, directory, "a.txt", "one\nTWO\nthree\n")
	gittest.WriteFile(t, directory, "new.txt", "fresh\n")
	service := newService(directory, 512)
	ctx := context.Background()

	unstaged, err := service.File(ctx, "r", Source{Kind: "unstaged", Path: "a.txt"}, Options{ContextLines: 3})
	if err != nil || len(unstaged.Hunks) != 1 || unstaged.Additions != 1 || unstaged.Deletions != 1 {
		t.Fatalf("unstaged = %+v, %v", unstaged, err)
	}
	untracked, err := service.File(ctx, "r", Source{Kind: "untracked", Path: "new.txt"}, Options{ContextLines: 3})
	if err != nil || untracked.Status != domain.FileChangeStatusUntracked || untracked.Additions != 1 || untracked.Path != "new.txt" {
		t.Fatalf("untracked = %+v, %v", untracked, err)
	}
	head := gittest.Head(t, directory)
	commit, err := service.File(ctx, "r", Source{Kind: "commit", From: head + "^", To: head, Path: "a.txt"}, Options{ContextLines: 3})
	if err != nil || commit.Status != domain.FileChangeStatusAdded || commit.Additions != 3 {
		t.Fatalf("commit = %+v, %v", commit, err)
	}
}

func TestLargeFilesWaitUntilAsked(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.WriteFile(t, directory, "big.txt", strings.Repeat("line\n", 400))
	service := newService(directory, 1)
	change, err := service.File(context.Background(), "r", Source{Kind: "untracked", Path: "big.txt"}, Options{})
	if err != nil || !change.TooLarge || change.Size != 2000 {
		t.Fatalf("change = %+v, %v", change, err)
	}
	forced, err := service.File(context.Background(), "r", Source{Kind: "untracked", Path: "big.txt", Force: true}, Options{})
	if err != nil || forced.TooLarge || forced.Additions != 400 {
		t.Fatalf("forced = %+v, %v", forced.TooLarge, err)
	}
}

func TestFingerprintNoticesEachPart(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	runner := gitcommand.NewReader(directory, true)
	ctx := context.Background()
	before := Fingerprint(ctx, runner)
	gittest.Run(t, directory, "branch", "topic")
	afterBranch := Fingerprint(ctx, runner)
	if afterBranch[domain.PartReferences] == before[domain.PartReferences] || afterBranch[domain.PartWorkingCopy] != before[domain.PartWorkingCopy] {
		t.Fatal("a new branch should change the references only")
	}
	gittest.WriteFile(t, directory, "README.md", "edited\n")
	if Fingerprint(ctx, runner)[domain.PartWorkingCopy] == afterBranch[domain.PartWorkingCopy] {
		t.Fatal("an edit should change the working copy")
	}
}

func TestPatchOfLinesStagesOnlyTheSelection(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.Commit(t, directory, "add", map[string]string{"a.txt": "one\ntwo\nthree\n"})
	gittest.WriteFile(t, directory, "a.txt", "zero\none\nTWO\nthree\nfour\n")
	service := newService(directory, 512)
	ctx := context.Background()
	change, err := service.File(ctx, "r", Source{Kind: "unstaged", Path: "a.txt"}, Options{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	hunk := change.Hunks[0]
	// Lines: +zero, one, -two, +TWO, three, +four. Stage "-two" and "+TWO".
	selected := []int{}
	for index, line := range hunk.Lines {
		if line.Content == "two" || line.Content == "TWO" {
			selected = append(selected, index)
		}
	}
	patch, ok := hunk.PatchOfLines("a.txt", selected, false)
	if !ok {
		t.Fatal("no patch")
	}
	gittest.RunWithInput(t, directory, patch, "apply", "--cached", "--recount", "-")
	if staged := gittest.Run(t, directory, "show", ":a.txt"); staged != "one\nTWO\nthree\n" {
		t.Fatalf("index = %q", staged)
	}

	staged, _ := service.File(ctx, "r", Source{Kind: "staged", Path: "a.txt"}, Options{ContextLines: 3})
	undo := []int{}
	for index, line := range staged.Hunks[0].Lines {
		if line.Content == "TWO" {
			undo = append(undo, index)
		}
	}
	reverse, _ := staged.Hunks[0].PatchOfLines("a.txt", undo, true)
	gittest.RunWithInput(t, directory, reverse, "apply", "--cached", "--recount", "--reverse", "-")
	if index := gittest.Run(t, directory, "show", ":a.txt"); index != "one\nthree\n" {
		t.Fatalf("index after unstaging the addition only = %q", index)
	}
}
