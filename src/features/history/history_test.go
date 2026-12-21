package history

import (
	"context"
	"testing"

	"slophaus/src/domain"
	"slophaus/src/shared/gitcommand"
	"slophaus/src/shared/gittest"
)

type fixedGit struct{ path string }

func (git fixedGit) Reader(string) (*gitcommand.Runner, error) {
	return gitcommand.NewReader(git.path, true), nil
}

type noSettings struct{}

func (noSettings) Int(string, string) int { return 0 }

func TestTopologyRowsAndDetails(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.Run(t, directory, "checkout", "-b", "feature")
	gittest.Commit(t, directory, "feature work", map[string]string{"feature.txt": "f\n"})
	gittest.Run(t, directory, "checkout", "main")
	gittest.Commit(t, directory, "main work", map[string]string{"main.txt": "m\n"})
	gittest.Run(t, directory, "merge", "--no-ff", "feature", "-m", "Merge feature")
	service := NewService(fixedGit{path: directory}, noSettings{})
	defer service.Close()

	topology, err := service.Topology(context.Background(), "r", TopologyOptions{Scope: "all"})
	if err != nil || len(topology.Nodes) != 4 || len(topology.Nodes[0].Parents) != 2 {
		t.Fatalf("topology = %+v, %v", topology, err)
	}
	hashes := []string{topology.Nodes[0].Hash, topology.Nodes[3].Hash}
	commits, err := service.Commits("r", hashes)
	if err != nil || len(commits) != 2 || commits[0].Subject != "Merge feature" || commits[1].Subject != "initial commit" {
		t.Fatalf("commits = %+v, %v", commits, err)
	}
	details, err := service.Details(context.Background(), "r", topology.Nodes[0].Hash, 0)
	if err != nil || len(details.Files) != 1 || details.Files[0].Path != "feature.txt" {
		t.Fatalf("details against first parent = %+v, %v", details.Files, err)
	}
	root, err := service.Details(context.Background(), "r", topology.Nodes[3].Hash, 0)
	if err != nil || len(root.Files) != 1 || root.Files[0].Status != domain.FileChangeStatusAdded {
		t.Fatalf("root details = %+v, %v", root.Files, err)
	}
}

func TestSearch(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.Commit(t, directory, "Add invoice export", map[string]string{"internal/export.go": "package export // csv\n"})
	gittest.Commit(t, directory, "Fix typo", map[string]string{"README.md": "# fixed\n"})
	service := NewService(fixedGit{path: directory}, noSettings{})
	defer service.Close()
	ctx := context.Background()

	cases := map[string]domain.SearchQuery{
		"message":   {Kind: "message", Text: "INVOICE"},
		"content":   {Kind: "content", Text: "csv"},
		"file name": {Kind: "file", Text: "export"},
	}
	for name, query := range cases {
		commits, err := service.Search(ctx, "r", query)
		if err != nil || len(commits) != 1 || commits[0].Subject != "Add invoice export" {
			t.Errorf("%s: %+v, %v", name, commits, err)
		}
	}
	if commits, _ := service.Search(ctx, "r", domain.SearchQuery{Kind: "message", Text: "INVOICE", MatchCase: true}); len(commits) != 0 {
		t.Errorf("match case found %+v", commits)
	}
}

func TestFileHistoryFollowsRenames(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.Commit(t, directory, "add", map[string]string{"old.txt": "a\nb\nc\nd\n"})
	gittest.Run(t, directory, "mv", "old.txt", "new.txt")
	gittest.Run(t, directory, "commit", "-m", "rename")
	service := NewService(fixedGit{path: directory}, noSettings{})
	defer service.Close()
	commits, err := service.FileHistory(context.Background(), "r", "new.txt", "")
	if err != nil || len(commits) != 2 {
		t.Fatalf("history = %+v, %v", commits, err)
	}
}
