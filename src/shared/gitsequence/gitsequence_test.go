package gitsequence

import (
	"path/filepath"
	"testing"

	"slophaus/src/domain"
	"slophaus/src/shared/gittest"
)

func TestReadAMergeWithConflicts(t *testing.T) {
	directory := gittest.NewConflict(t)
	sequence := Read(filepath.Join(directory, ".git"))
	if sequence == nil || sequence.Kind != domain.SequenceMerge || sequence.Source != "other" {
		t.Fatalf("sequence = %+v", sequence)
	}
}

func TestReadNothingInProgress(t *testing.T) {
	if sequence := Read(filepath.Join(gittest.NewRepository(t), ".git")); sequence != nil {
		t.Fatalf("sequence = %+v", sequence)
	}
}

func TestReadAnInteractiveRebaseStoppedToEdit(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.Commit(t, directory, "second", map[string]string{"a.txt": "a"})
	gittest.Commit(t, directory, "third", map[string]string{"b.txt": "b"})
	t.Setenv("GIT_SEQUENCE_EDITOR", "sed -i.bak 's/^pick/edit/'")
	gittest.Run(t, directory, "rebase", "-i", "HEAD~2")
	sequence := Read(filepath.Join(directory, ".git"))
	if sequence == nil || sequence.Kind != domain.SequenceRebase || sequence.Stopped != "edit" || sequence.Step != 1 || sequence.Steps != 2 || sequence.Source != "main" {
		t.Fatalf("sequence = %+v", sequence)
	}
}
