package safety_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"slophaus/src/domain"
	"slophaus/src/features/diffs"
	"slophaus/src/features/integration"
	"slophaus/src/features/references"
	"slophaus/src/features/safety"
	"slophaus/src/features/workingcopy"
	"slophaus/src/shared/database"
	"slophaus/src/shared/gittest"
)

var ctx = context.Background()

type fixture struct {
	*testing.T
	directory   string
	safety      *safety.Service
	workingCopy *workingcopy.Service
	diffs       *diffs.Service
	integration *integration.Service
	references  *references.Service
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	connection, err := database.OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	if _, err := connection.Exec(`INSERT INTO repositories (id, name, path, position, created_at) VALUES ('r', 'r', ?, 0, 'now')`, directory); err != nil {
		t.Fatal(err)
	}
	settings := gittest.Settings{"safety.stashBeforeDestructive": "true", "safety.keepDays": "14"}
	queue := &gittest.Queue{Directory: directory}
	service := safety.NewService(connection, queue, settings)
	return fixture{T: t, directory: directory, safety: service,
		workingCopy: workingcopy.NewService(queue, settings, service, connection),
		diffs:       diffs.NewService(queue, settings, nil),
		integration: integration.NewService(queue, service, ""),
		references:  references.NewService(queue, settings, service)}
}

func (f fixture) write(path string, content string) {
	f.Helper()
	gittest.WriteFile(f.T, f.directory, path, content)
}

func (f fixture) expect(path string, want string) {
	f.Helper()
	content, err := os.ReadFile(filepath.Join(f.directory, path))
	if err != nil || string(content) != want {
		f.Fatalf("%s = %q (%v), want %q", path, content, err, want)
	}
}

func (f fixture) expectStatus(want string) {
	f.Helper()
	if status := gittest.Run(f.T, f.directory, "status", "--short"); status != want {
		f.Fatalf("status = %q, want %q", status, want)
	}
}

func (f fixture) count() int {
	f.Helper()
	entries, err := f.safety.Entries("r")
	if err != nil {
		f.Fatal(err)
	}
	return len(entries)
}

func (f fixture) undo() error {
	f.Helper()
	entry, err := f.safety.Latest("r")
	if err != nil || entry.ID == "" {
		f.Fatalf("nothing to undo (%v)", err)
	}
	_, err = f.safety.Undo(ctx, entry.ID)
	return err
}

func (f fixture) must(_ domain.Outcome, err error) {
	f.Helper()
	if err != nil {
		f.Fatal(err)
	}
}

func TestUndoADiscardWhileOtherFilesAreModified(t *testing.T) {
	f := newFixture(t)
	gittest.Commit(t, f.directory, "files", map[string]string{"a.txt": "a\n", "b.txt": "b\n"})
	f.write("a.txt", "A staged\n")
	gittest.Run(t, f.directory, "add", "a.txt")
	f.write("a.txt", "A staged\nand not\n")
	f.write("b.txt", "B\n")
	f.must(f.workingCopy.DiscardFiles(ctx, "r", []string{"a.txt"}, false))
	f.expect("a.txt", "a\n")
	f.write("b.txt", "B newer\n")
	if err := f.undo(); err != nil {
		t.Fatal(err)
	}
	f.expect("a.txt", "A staged\nand not\n")
	f.expect("b.txt", "B newer\n")
	f.expectStatus("MM a.txt\n M b.txt\n")
	if f.count() != 0 {
		t.Fatal("an undone entry should be gone")
	}
	if left := gittest.Run(t, f.directory, "for-each-ref", "refs/slophaus"); left != "" {
		t.Fatalf("private references left: %s", left)
	}
}

func TestUndoNeverOverwritesNewerChanges(t *testing.T) {
	f := newFixture(t)
	f.write("README.md", "first\n")
	f.must(f.workingCopy.DiscardFiles(ctx, "r", []string{"README.md"}, false))
	f.write("README.md", "second\n")
	if err := f.undo(); err == nil {
		t.Fatal("undo should refuse")
	}
	f.expect("README.md", "second\n")
	if f.count() != 1 {
		t.Fatal("the safety copy should be kept")
	}
}

func TestUndoOneDiscardedHunkOfTwo(t *testing.T) {
	f := newFixture(t)
	lines := strings.Split("1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20", " ")
	content := func() string { return strings.Join(lines, "\r\n") + "\r\n" }
	gittest.Commit(t, f.directory, "lines", map[string]string{"a.txt": content()})
	lines[1], lines[17] = "two", "eighteen"
	edited := content()
	f.write("a.txt", edited)
	f.must(f.workingCopy.DiscardFiles(ctx, "r", []string{"a.txt"}, false))
	if err := f.undo(); err != nil {
		t.Fatal(err)
	}
	f.expect("a.txt", edited)
}

func TestUndoABinaryAndANewStagedFile(t *testing.T) {
	f := newFixture(t)
	gittest.Commit(t, f.directory, "binary", map[string]string{"image": "\x00\x01\x02"})
	f.write("image", "\x00\x01\x03\x04")
	f.write("new.txt", "new\n")
	gittest.Run(t, f.directory, "add", "new.txt")
	f.must(f.workingCopy.DiscardFiles(ctx, "r", []string{"image", "new.txt"}, false))
	f.expectStatus("")
	if err := f.undo(); err != nil {
		t.Fatal(err)
	}
	f.expect("image", "\x00\x01\x03\x04")
	f.expect("new.txt", "new\n")
	f.expectStatus(" M image\nA  new.txt\n")
}

func TestDiscardLinesOfAnUntrackedFileKeepsACopy(t *testing.T) {
	f := newFixture(t)
	f.write("[new].txt", "one\ntwo\nthree\n")
	change, err := f.diffs.File(ctx, "r", diffs.Source{Kind: "untracked", Path: "[new].txt"}, diffs.Options{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	patch := workingcopy.LinePatch{Path: "[new].txt", Hunk: change.Hunks[0], Lines: []int{1}, Status: "untracked"}
	if err := f.workingCopy.Discard(ctx, "r", patch); err != nil {
		t.Fatal(err)
	}
	f.expect("[new].txt", "one\nthree\n")
	if err := f.undo(); err != nil {
		t.Fatal(err)
	}
	f.expect("[new].txt", "one\ntwo\nthree\n")
	f.expectStatus("?? [new].txt\n")

	// The whole hunk is the whole file: it goes, instead of being emptied.
	patch.Lines = nil
	if err := f.workingCopy.Discard(ctx, "r", patch); err != nil {
		t.Fatal(err)
	}
	f.expectStatus("")
}

func TestDiscardBeforeTheFirstCommitKeepsACopy(t *testing.T) {
	f := newFixture(t)
	gittest.Run(t, f.directory, "update-ref", "-d", "HEAD")
	f.write("new.txt", "one\ntwo\n")
	change, err := f.diffs.File(ctx, "r", diffs.Source{Kind: "untracked", Path: "new.txt"}, diffs.Options{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.workingCopy.Discard(ctx, "r", workingcopy.LinePatch{Path: "new.txt", Hunk: change.Hunks[0], Lines: []int{0}}); err != nil {
		t.Fatal(err)
	}
	f.expect("new.txt", "two\n")
	if err := f.undo(); err != nil {
		t.Fatal(err)
	}
	f.expect("new.txt", "one\ntwo\n")
}

func TestDiscardTakesNamesLiterally(t *testing.T) {
	f := newFixture(t)
	gittest.Commit(t, f.directory, "pages", map[string]string{"app/i.tsx": "i\n"})
	f.write("app/[id].tsx", "id\n")
	gittest.Run(t, f.directory, "--literal-pathspecs", "add", "app/[id].tsx")
	gittest.Run(t, f.directory, "commit", "--message", "id")
	f.write("app/i.tsx", "i changed\n")
	f.write("app/[id].tsx", "id changed\n")
	f.must(f.workingCopy.DiscardFiles(ctx, "r", []string{"app/[id].tsx"}, false))
	f.expect("app/[id].tsx", "id\n")
	f.expect("app/i.tsx", "i changed\n")
}

func TestOnlyUntrackedFilesDiscardedLeavesNothingToUndo(t *testing.T) {
	f := newFixture(t)
	f.write("README.md", "changed\n")
	f.write("loose.txt", "x\n")
	f.must(f.workingCopy.DiscardFiles(ctx, "r", []string{"loose.txt"}, false))
	if f.count() != 0 {
		t.Fatal("no entry should be offered")
	}
}

func TestUndoAHardReset(t *testing.T) {
	for name, edit := range map[string]string{"clean": "", "with changes": "edited\n"} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			head := gittest.Commit(t, f.directory, "second", map[string]string{"second.txt": "2\n"})
			want := ""
			if edit != "" {
				f.write("second.txt", edit)
				want = " M second.txt\n"
			}
			f.must(f.integration.Reset(ctx, "r", "HEAD~1", "hard", false))
			if gittest.Head(t, f.directory) == head {
				t.Fatal("the reset did nothing")
			}
			if err := f.undo(); err != nil {
				t.Fatal(err)
			}
			if gittest.Head(t, f.directory) != head {
				t.Fatal("the branch did not move back")
			}
			f.expectStatus(want)
			if edit != "" {
				f.expect("second.txt", edit)
			}
		})
	}
}

func TestUndoAHardResetKeepsNewerCommitsAndOtherBranches(t *testing.T) {
	f := newFixture(t)
	gittest.Commit(t, f.directory, "second", map[string]string{"second.txt": "2\n"})
	f.must(f.integration.Reset(ctx, "r", "HEAD~1", "hard", false))
	gittest.Run(t, f.directory, "switch", "--create", "other")
	if err := f.undo(); err == nil || !strings.Contains(err.Error(), "check out main first") {
		t.Fatalf("on another branch: %v", err)
	}
	gittest.Run(t, f.directory, "switch", "main")
	newer := gittest.Commit(t, f.directory, "newer", map[string]string{"newer.txt": "3\n"})
	if err := f.undo(); err == nil {
		t.Fatal("undo should refuse once there is a newer commit")
	}
	if gittest.Head(t, f.directory) != newer {
		t.Fatal("the newer commit was lost")
	}
}

func TestARefusedActionLeavesNothingToUndo(t *testing.T) {
	f := newFixture(t)
	f.write("README.md", "changed\n")
	if _, err := f.integration.Reset(ctx, "r", "no-such-commit", "hard", false); err == nil {
		t.Fatal("the reset should fail")
	}
	gittest.Run(t, f.directory, "stash")
	gittest.Run(t, f.directory, "switch", "--create", "unmerged")
	gittest.Commit(t, f.directory, "work", map[string]string{"work.txt": "w\n"})
	gittest.Run(t, f.directory, "switch", "main")
	if _, err := f.references.DeleteBranch(ctx, "r", references.DeleteBranchOptions{Name: "unmerged", Local: true}, false); err == nil {
		t.Fatal("git should refuse the delete")
	}
	if f.count() != 0 {
		t.Fatal("no entry should be left")
	}
}

func TestUndoDeletedBranchAndAnnotatedTag(t *testing.T) {
	f := newFixture(t)
	gittest.Run(t, f.directory, "branch", "topic")
	gittest.Run(t, f.directory, "tag", "--annotate", "v1", "--message", "release notes")
	f.must(f.references.DeleteBranch(ctx, "r", references.DeleteBranchOptions{Name: "topic", Local: true}, false))
	if err := f.undo(); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, f.directory, "rev-parse", "--verify", "refs/heads/topic")
	f.must(f.references.DeleteTag(ctx, "r", "v1", "", false))
	if err := f.undo(); err != nil {
		t.Fatal(err)
	}
	if message := gittest.Run(t, f.directory, "tag", "--list", "--format=%(contents:subject)"); message != "release notes\n" {
		t.Fatalf("tag message = %q", message)
	}
}
