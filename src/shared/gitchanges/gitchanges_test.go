package gitchanges

import (
	"testing"

	"slophaus/src/domain"
)

func TestParseNameStatusAndNumstat(t *testing.T) {
	changes := ParseNameStatus("M\x00a.go\x00R087\x00old name.txt\x00new name.txt\x00A\x00b.png\x00D\x00gone\x00")
	if len(changes) != 4 {
		t.Fatalf("changes = %+v", changes)
	}
	if changes[1].Status != domain.FileChangeStatusRenamed || changes[1].PreviousPath != "old name.txt" || changes[1].Path != "new name.txt" {
		t.Fatalf("rename = %+v", changes[1])
	}
	Apply(changes, ParseNumstat("3\t1\ta.go\x002\t0\t\x00old name.txt\x00new name.txt\x00-\t-\tb.png\x000\t9\tgone\x00"))
	if changes[0].Additions != 3 || changes[0].Deletions != 1 || changes[1].Additions != 2 || !changes[2].Binary || changes[3].Deletions != 9 {
		t.Fatalf("counted = %+v", changes)
	}
}
