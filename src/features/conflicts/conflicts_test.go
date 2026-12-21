package conflicts

import (
	"context"
	"testing"

	"slophaus/src/shared/failures"
	"slophaus/src/shared/gittest"
)

func TestResolveByEditingAndByTakingASide(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewConflict(t)
	service := NewService(&gittest.Queue{Directory: directory})
	ctx := context.Background()

	versions, err := service.Versions(ctx, "r", "conflict.txt")
	if err != nil || versions.Ours != "one\nOURS\nthree\n" || versions.Theirs != "one\nTHEIRS\nthree\n" || versions.Base != "one\ntwo\nthree\n" {
		t.Fatalf("versions = %+v, %v", versions, err)
	}
	if _, err := service.MarkResolved(ctx, "r", []string{"conflict.txt"}, false); !failures.Is(err, failures.KindConflicts) {
		t.Fatalf("resolving a file with markers: %v", err)
	}
	left, err := service.SaveResult("r", "conflict.txt", "one\nBOTH\nthree\n")
	if err != nil || left != 0 {
		t.Fatalf("left = %d, %v", left, err)
	}
	if _, err := service.MarkResolved(ctx, "r", []string{"conflict.txt"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := service.MarkUnresolved(ctx, "r", "conflict.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.TakeSide(ctx, "r", []string{"conflict.txt"}, "theirs"); err != nil {
		t.Fatal(err)
	}
	if index := gittest.Run(t, directory, "show", ":conflict.txt"); index != "one\nTHEIRS\nthree\n" {
		t.Fatalf("index = %q", index)
	}
	if _, err := service.SaveResult("r", "../outside.txt", "x"); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("writing outside the repository: %v", err)
	}
}
