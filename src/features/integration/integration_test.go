package integration

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gittest"
)

// editorShim stands in for the Slophaus binary as git's editor: it runs
// this test binary's TestHelperProcess with the editor role.
func editorShim(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "editor")
	script := "#!/bin/sh\nSLOPHAUS_EDITOR_TEST=1 exec " + os.Args[0] + " -test.run=TestHelperProcess -- \"$@\"\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestHelperProcess(t *testing.T) {
	if os.Getenv("SLOPHAUS_EDITOR_TEST") != "1" {
		return
	}
	for index, argument := range os.Args {
		if argument == "--" && index+1 < len(os.Args) {
			os.Exit(RunEditor(os.Args[index+1], os.Args[index+2:]))
		}
	}
	os.Exit(2)
}

func log(t *testing.T, directory string) string {
	return strings.TrimSpace(gittest.Run(t, directory, "log", "--format=%s", "--reverse"))
}

func TestInteractiveRebaseRewordsSquashesAndDrops(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.Commit(t, directory, "one", map[string]string{"1.txt": "1"})
	gittest.Commit(t, directory, "two", map[string]string{"2.txt": "2"})
	gittest.Commit(t, directory, "three", map[string]string{"3.txt": "3"})
	gittest.Commit(t, directory, "four", map[string]string{"4.txt": "4"})
	service := NewService(&gittest.Queue{Directory: directory}, &gittest.NoSafety{}, editorShim(t))
	ctx := context.Background()
	base := strings.TrimSpace(gittest.Run(t, directory, "rev-parse", "HEAD~4"))

	steps, err := service.Steps(ctx, "r", base, false)
	if err != nil || len(steps) != 4 || steps[0].Subject != "one" {
		t.Fatalf("steps = %+v, %v", steps, err)
	}
	steps[0].Action, steps[0].Message = "reword", "ONE renamed"
	steps[1].Action = "squash"
	steps[1].Message = "ONE and two together"
	steps[2].Action = "drop"
	if _, err := service.RebaseInteractively(ctx, "r", InteractiveOptions{Base: base}, steps, false); err != nil {
		t.Fatal(err)
	}
	if got := log(t, directory); got != "initial commit\nONE and two together\nfour" {
		t.Fatalf("log = %q", got)
	}
	if _, err := os.Stat(filepath.Join(directory, "3.txt")); err == nil {
		t.Fatal("the dropped commit's file is still there")
	}
}

func TestInteractiveRebaseStopsToEditAndContinues(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.Commit(t, directory, "one", map[string]string{"1.txt": "1"})
	gittest.Commit(t, directory, "two", map[string]string{"2.txt": "2"})
	service := NewService(&gittest.Queue{Directory: directory}, &gittest.NoSafety{}, editorShim(t))
	ctx := context.Background()
	steps, _ := service.Steps(ctx, "r", "HEAD~2", false)
	steps[0].Action = "edit"
	if _, err := service.RebaseInteractively(ctx, "r", InteractiveOptions{Base: "HEAD~2"}, steps, false); err != nil {
		t.Fatal(err)
	}
	sequence, _ := service.Sequence(ctx, "r")
	if sequence == nil || sequence.Kind != domain.SequenceRebase || sequence.Stopped != "edit" {
		t.Fatalf("sequence = %+v", sequence)
	}
	if _, err := service.Continue(ctx, "r"); err != nil {
		t.Fatal(err)
	}
	if sequence, _ := service.Sequence(ctx, "r"); sequence != nil {
		t.Fatalf("still in progress: %+v", sequence)
	}
}

func TestMergeConflictThenAbort(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.Commit(t, directory, "base", map[string]string{"c.txt": "a\n"})
	gittest.Run(t, directory, "checkout", "-b", "other")
	gittest.Commit(t, directory, "theirs", map[string]string{"c.txt": "theirs\n"})
	gittest.Run(t, directory, "checkout", "main")
	gittest.Commit(t, directory, "ours", map[string]string{"c.txt": "ours\n"})
	service := NewService(&gittest.Queue{Directory: directory}, &gittest.NoSafety{}, "")
	ctx := context.Background()

	plan, err := service.PlanMerge(ctx, "r", "other")
	if err != nil || plan.Commits != 1 || plan.CanFastForward || len(plan.Files) != 1 {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	if _, err := service.Merge(ctx, "r", MergeOptions{Source: "other"}, false); err == nil {
		t.Fatal("the merge should stop on the conflict")
	}
	sequence, _ := service.Sequence(ctx, "r")
	if sequence == nil || sequence.Kind != domain.SequenceMerge || sequence.Source != "other" {
		t.Fatalf("sequence = %+v", sequence)
	}
	if _, err := service.Skip(ctx, "r"); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("skip of a merge: %v", err)
	}
	if _, err := service.Abort(ctx, "r"); err != nil {
		t.Fatal(err)
	}
	if sequence, _ := service.Sequence(ctx, "r"); sequence != nil {
		t.Fatalf("after abort: %+v", sequence)
	}
}

func TestFoldIntoAnOlderCommit(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	target := gittest.Commit(t, directory, "add a", map[string]string{"a.txt": "a\n"})
	gittest.Commit(t, directory, "add b", map[string]string{"b.txt": "b\n"})
	gittest.WriteFile(t, directory, "a.txt", "a fixed\n")
	gittest.Run(t, directory, "add", "a.txt")
	service := NewService(&gittest.Queue{Directory: directory}, &gittest.NoSafety{}, "")
	if _, err := service.FoldInto(context.Background(), "r", target, false); err != nil {
		t.Fatal(err)
	}
	if got := log(t, directory); got != "initial commit\nadd a\nadd b" {
		t.Fatalf("log = %q", got)
	}
	if content := gittest.Run(t, directory, "show", "HEAD~1:a.txt"); content != "a fixed\n" {
		t.Fatalf("a.txt in the folded commit = %q", content)
	}
}

func TestResetHardMakesASafetyStash(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.Commit(t, directory, "two", map[string]string{"2.txt": "2"})
	safety := &gittest.NoSafety{}
	service := NewService(&gittest.Queue{Directory: directory}, safety, "")
	plan, _ := service.PlanReset(context.Background(), "r", "HEAD~1")
	if len(plan.LostCommits) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	if _, err := service.Reset(context.Background(), "r", "HEAD~1", "hard", false); err != nil {
		t.Fatal(err)
	}
	if safety.Snapshots != 1 {
		t.Fatal("no safety stash before the hard reset")
	}
}

func TestAutosquash(t *testing.T) {
	steps := Autosquash([]domain.RebaseStep{
		{Hash: "1", Subject: "a"}, {Hash: "2", Subject: "b"}, {Hash: "3", Subject: "fixup! a"}, {Hash: "4", Subject: "squash! b"},
	})
	order := ""
	for _, step := range steps {
		order += step.Hash + step.Action + " "
	}
	if order != "1 3fixup 2 4squash " {
		t.Fatalf("order = %q", order)
	}
}
