package worktrees

import (
	"context"
	"path/filepath"
	"testing"

	"slophaus/src/shared/gittest"
)

func TestAddListRemove(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	service := NewService(&gittest.Queue{Directory: directory}, gittest.Settings{})
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "hotfix")
	if _, err := service.Add(ctx, "r", AddOptions{Path: path, Branch: "hotfix/1", NewBranch: true}, false); err != nil {
		t.Fatal(err)
	}
	worktrees, err := service.List(ctx, "r")
	if err != nil || len(worktrees) != 2 || !worktrees[0].Main || worktrees[1].Branch != "hotfix/1" {
		t.Fatalf("worktrees = %+v, %v", worktrees, err)
	}
	gittest.WriteFile(t, path, "dirty.txt", "x")
	risks, _ := service.Risks(ctx, "r", worktrees[1].Path)
	if risks.ChangedFiles != 1 {
		t.Fatalf("risks = %+v", risks)
	}
	if _, err := service.Remove(ctx, "r", worktrees[1].Path, false); err == nil {
		t.Fatal("a dirty worktree was removed without force")
	}
	if _, err := service.Remove(ctx, "r", worktrees[1].Path, true); err != nil {
		t.Fatal(err)
	}
}
