package references

import (
	"context"
	"strings"
	"testing"

	"slophaus/src/shared/gittest"
)

func TestRenameBranchOnTheRemote(t *testing.T) {
	for _, test := range []struct{ local, remote, name, want string }{
		{"old", "old", "new", "new"},
		// The remote branch already has the new name, so it must survive.
		{"login", "feature/login", "feature/login", "feature/login"},
	} {
		t.Run(test.name, func(t *testing.T) {
			gittest.Isolate(t)
			_, directory := gittest.NewRemotePair(t)
			gittest.Run(t, directory, "switch", "--create", test.local)
			gittest.Commit(t, directory, "work", map[string]string{"work.txt": "w\n"})
			gittest.Run(t, directory, "push", "--set-upstream", "origin", test.local+":"+test.remote)
			service := NewService(&gittest.Queue{Directory: directory}, gittest.Settings{}, &gittest.NoSafety{})
			if _, err := service.RenameBranch(context.Background(), "r", test.local, test.name, true, false); err != nil {
				t.Fatal(err)
			}
			heads := gittest.Run(t, directory, "ls-remote", "--heads", "origin")
			if !strings.Contains(heads, "refs/heads/"+test.want+"\n") {
				t.Fatalf("remote branches = %s", heads)
			}
			if test.remote != test.want && strings.Contains(heads, "refs/heads/"+test.remote+"\n") {
				t.Fatalf("the old name is still on the remote: %s", heads)
			}
			if upstream := gittest.Run(t, directory, "rev-parse", "--abbrev-ref", test.name+"@{upstream}"); upstream != "origin/"+test.want+"\n" {
				t.Fatalf("upstream = %q", upstream)
			}
		})
	}
}

func TestRenameBranchToItsOwnNameIsRefused(t *testing.T) {
	gittest.Isolate(t)
	_, directory := gittest.NewRemotePair(t)
	gittest.Run(t, directory, "switch", "--create", "topic")
	gittest.Run(t, directory, "push", "--set-upstream", "origin", "topic")
	service := NewService(&gittest.Queue{Directory: directory}, gittest.Settings{}, &gittest.NoSafety{})
	if _, err := service.RenameBranch(context.Background(), "r", "topic", "topic", true, false); err == nil {
		t.Fatal("the rename should be refused")
	}
	if heads := gittest.Run(t, directory, "ls-remote", "--heads", "origin", "topic"); heads == "" {
		t.Fatal("the remote branch was deleted")
	}
}
