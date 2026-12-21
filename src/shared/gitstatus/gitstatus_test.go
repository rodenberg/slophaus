package gitstatus

import "testing"

func TestParse(t *testing.T) {
	output := "# branch.oid 1234\x00# branch.head feature/x\x00# branch.upstream origin/feature/x\x00# branch.ab +2 -1\x00# stash 3\x00" +
		"1 .M N... 100644 100644 100644 aaa aaa src/main.go\x00" +
		"1 M. N... 100644 100644 100644 aaa bbb name with spaces.txt\x00" +
		"2 R. N... 100644 100644 100644 aaa aaa R100 new.txt\x00old.txt\x00" +
		"u UU N... 100644 100644 100644 100644 a b c conflict.txt\x00" +
		"1 .M S.M. 160000 160000 160000 aaa aaa vendor/module\x00" +
		"? node_modules/\x00! ignored.log\x00"
	status := Parse(output)

	if status.Head != "1234" || status.Branch != "feature/x" || status.Upstream != "origin/feature/x" ||
		status.Ahead != 2 || status.Behind != 1 || status.StashCount != 3 {
		t.Fatalf("headers = %+v", status)
	}
	if len(status.Entries) != 7 || status.ChangeCount != 6 || status.Conflicts != 1 || status.Untracked != 1 {
		t.Fatalf("entries = %+v", status.Entries)
	}
	if entry := status.Entries[1]; entry.Path != "name with spaces.txt" || entry.Index != 'M' || entry.Worktree != '.' {
		t.Fatalf("modified entry = %+v", entry)
	}
	if entry := status.Entries[2]; entry.Kind != KindRenamed || entry.Path != "new.txt" || entry.OriginalPath != "old.txt" {
		t.Fatalf("renamed entry = %+v", entry)
	}
	if entry := status.Entries[3]; entry.Kind != KindUnmerged || entry.ConflictKind != "bothModified" {
		t.Fatalf("unmerged entry = %+v", entry)
	}
	if entry := status.Entries[4]; !entry.Submodule {
		t.Fatalf("submodule entry = %+v", entry)
	}
}

func TestParseUnbornAndDetached(t *testing.T) {
	if status := Parse("# branch.oid (initial)\x00# branch.head main\x00"); !status.Unborn || status.Branch != "main" {
		t.Fatalf("unborn = %+v", status)
	}
	if status := Parse("# branch.oid abc\x00# branch.head (detached)\x00"); !status.Detached || status.Branch != "" {
		t.Fatalf("detached = %+v", status)
	}
}
