package stashes

import (
	"context"
	"testing"

	"slophaus/src/shared/gittest"
)

func TestStashRoundTrip(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.Commit(t, directory, "add", map[string]string{"a.txt": "a\n"})
	gittest.WriteFile(t, directory, "a.txt", "staged\n")
	gittest.Run(t, directory, "add", "a.txt")
	gittest.WriteFile(t, directory, "README.md", "unstaged\n")
	gittest.WriteFile(t, directory, "new.txt", "untracked\n")
	service := NewService(&gittest.Queue{Directory: directory}, &gittest.NoSafety{})
	ctx := context.Background()

	if _, err := service.Save(ctx, "r", SaveOptions{Message: "work in progress", IncludeUntracked: true}, false); err != nil {
		t.Fatal(err)
	}
	stashes, err := service.List(ctx, "r")
	if err != nil || len(stashes) != 1 || stashes[0].Message != "work in progress" || stashes[0].Branch != "main" {
		t.Fatalf("stashes = %+v, %v", stashes, err)
	}
	contents, err := service.Contents(ctx, "r", 0)
	if err != nil || len(contents.Staged) != 1 || len(contents.Unstaged) != 1 || len(contents.Untracked) != 1 || !contents.AppliesClean {
		t.Fatalf("contents = %+v, %v", contents, err)
	}
	if _, err := service.Rename(ctx, "r", 0, "renamed"); err != nil {
		t.Fatal(err)
	}
	if stashes, _ := service.List(ctx, "r"); stashes[0].Message != "renamed" {
		t.Fatalf("after rename = %+v", stashes)
	}
	if _, err := service.Pop(ctx, "r", 0, true); err != nil {
		t.Fatal(err)
	}
	if staged := gittest.Run(t, directory, "diff", "--cached", "--name-only"); staged != "a.txt\n" {
		t.Fatalf("staged after pop = %q", staged)
	}
}
