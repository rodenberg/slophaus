package workingcopy

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"slophaus/src/domain"
	"slophaus/src/shared/database"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gittest"
)

func newService(t *testing.T, directory string) (*Service, *gittest.NoSafety) {
	t.Helper()
	connection, err := database.OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	_, _ = connection.Exec(`INSERT INTO repositories (id, name, path, position, created_at) VALUES ('r', 'r', ?, 0, '')`, directory)
	safety := &gittest.NoSafety{}
	return NewService(&gittest.Queue{Directory: directory}, gittest.Settings{"commit.recentMessageCount": "20"}, safety, connection), safety
}

func TestStatusStageCommit(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.Commit(t, directory, "add", map[string]string{"a.txt": "one\n", "b.txt": "two\n"})
	gittest.WriteFile(t, directory, "a.txt", "one\nmore\n")
	gittest.WriteFile(t, directory, "new.txt", "x\ny\n")
	service, _ := newService(t, directory)
	ctx := context.Background()

	status, err := service.Status(ctx, "r")
	if err != nil || len(status.Unstaged) != 2 || len(status.Staged) != 0 || status.Branch != "main" {
		t.Fatalf("status = %+v, %v", status, err)
	}
	for _, entry := range status.Unstaged {
		if entry.Path == "new.txt" && (entry.Status != domain.FileChangeStatusUntracked || entry.Additions != 2) {
			t.Fatalf("untracked entry = %+v", entry)
		}
		if entry.Path == "a.txt" && entry.Additions != 1 {
			t.Fatalf("modified entry = %+v", entry)
		}
	}
	if err := service.StageFiles(ctx, "r", []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	status, _ = service.Status(ctx, "r")
	if len(status.Staged) != 1 || status.Staged[0].Path != "a.txt" {
		t.Fatalf("staged = %+v", status.Staged)
	}
	if _, err := service.Commit(ctx, "r", CommitOptions{Message: "Change a\n\nBody"}, false); err != nil {
		t.Fatal(err)
	}
	if message, _ := service.LastCommitMessage(ctx, "r"); message != "Change a\n\nBody" {
		t.Fatalf("message = %q", message)
	}
	if recent, _ := service.RecentMessages("r"); len(recent) != 1 {
		t.Fatalf("recent = %v", recent)
	}
	if _, err := service.Commit(ctx, "r", CommitOptions{Message: " "}, false); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("empty message err = %v", err)
	}
}

// A status that needs git-lfs and does not find it fails, and says so.
func TestStatusWithoutGitLFS(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.Commit(t, directory, "add", map[string]string{"art.bin": "one\n", ".gitattributes": "*.bin filter=lfs\n"})
	config, err := os.OpenFile(filepath.Join(directory, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = config.WriteString("[filter \"lfs\"]\n\tclean = \"echo 'git-lfs: command not found' >&2; exit 127\"\n\trequired = true\n")
	config.Close()
	gittest.WriteFile(t, directory, "art.bin", "two\n")
	service, _ := newService(t, directory)

	_, err = service.Status(context.Background(), "r")
	if !failures.Is(err, failures.KindGitFailed) || !strings.Contains(err.Error(), "uses Git LFS, but git-lfs was not found") {
		t.Fatalf("err = %v", err)
	}
}

func TestStageLinesOfAnUntrackedFile(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.WriteFile(t, directory, "new.txt", "keep\nskip\n")
	service, _ := newService(t, directory)
	hunk := domain.Hunk{OldStart: 0, OldLines: 0, NewStart: 1, NewLines: 2, Lines: []domain.DiffLine{
		{Kind: domain.DiffLineKindAddition, Content: "keep", NewNumber: 1},
		{Kind: domain.DiffLineKindAddition, Content: "skip", NewNumber: 2},
	}}
	if err := service.Stage(context.Background(), "r", LinePatch{Path: "new.txt", Hunk: hunk, Lines: []int{0}, Status: "untracked"}); err != nil {
		t.Fatal(err)
	}
	if index := gittest.Run(t, directory, "show", ":new.txt"); index != "keep\n" {
		t.Fatalf("index = %q", index)
	}
}

func TestDiscardFilesMakesASafetyStashAndTrashesUntracked(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.WriteFile(t, directory, "README.md", "changed\n")
	gittest.WriteFile(t, directory, "loose.txt", "x\n")
	service, safety := newService(t, directory)
	t.Setenv("HOME", t.TempDir())
	if err := os.Mkdir(filepath.Join(os.Getenv("HOME"), ".Trash"), 0o755); err != nil {
		t.Fatal(err)
	}
	service.settings = gittest.Settings{"workingCopy.untrackedToTrash": "true"}
	if _, err := service.DiscardFiles(context.Background(), "r", []string{"README.md", "loose.txt"}, false); err != nil {
		t.Fatal(err)
	}
	if safety.Snapshots != 1 {
		t.Fatalf("snapshots = %d", safety.Snapshots)
	}
	if content, _ := os.ReadFile(filepath.Join(directory, "README.md")); string(content) != "# test\n" {
		t.Fatalf("README = %q", content)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), ".Trash", "loose.txt")); err != nil {
		t.Fatalf("loose.txt is not in the Trash: %v", err)
	}
}

func TestConflictsAndSequenceInStatus(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewConflict(t)
	service, _ := newService(t, directory)
	status, err := service.Status(context.Background(), "r")
	if err != nil || len(status.Conflicts) != 1 || status.Conflicts[0].Markers != 1 || status.Conflicts[0].Kind != "bothModified" {
		t.Fatalf("conflicts = %+v, %v", status.Conflicts, err)
	}
	if status.Sequence == nil || status.Sequence.Kind != domain.SequenceMerge || status.Sequence.Stopped != "conflict" {
		t.Fatalf("sequence = %+v", status.Sequence)
	}
}
