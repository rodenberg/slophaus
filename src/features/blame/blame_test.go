package blame

import (
	"context"
	"testing"

	"slophaus/src/shared/gittest"
)

func TestBlameBlocks(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.Commit(t, directory, "first", map[string]string{"a.txt": "one\ntwo\nthree\n"})
	gittest.Commit(t, directory, "second", map[string]string{"a.txt": "one\nTWO\nthree\n"})
	blame, err := NewService(&gittest.Queue{Directory: directory}).Blame(context.Background(), "r", "a.txt", "", Options{})
	if err != nil || len(blame.Lines) != 3 || len(blame.Blocks) != 3 {
		t.Fatalf("blame = %+v, %v", blame, err)
	}
	if blame.Blocks[1].Subject != "second" || blame.Blocks[0].Subject != "first" || blame.Blocks[0].Author != "Test" || blame.Blocks[1].StartLine != 2 {
		t.Fatalf("blocks = %+v", blame.Blocks)
	}
}
