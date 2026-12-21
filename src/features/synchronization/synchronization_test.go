package synchronization

import (
	"context"
	"testing"

	"slophaus/src/domain"
	"slophaus/src/shared/eventbus"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gittest"
)

type settings struct{ gittest.Settings }

func (values settings) ForRepository(_ string, key string) string { return values.Settings[key] }

func newService(directory string) *Service {
	return NewService(&gittest.Queue{Directory: directory},
		settings{gittest.Settings{"references.protectedBranches": "main, release/*", "synchronization.forcePush": "lease"}},
		eventbus.New(), func() []string { return nil })
}

func TestPushPlanSpotsARejectedPushAndPullFixesIt(t *testing.T) {
	gittest.Isolate(t)
	remote, clone := gittest.NewRemotePair(t)
	// Someone else pushes a commit.
	other := t.TempDir()
	gittest.Run(t, other, "clone", remote, "other")
	gittest.Commit(t, other+"/other", "theirs", map[string]string{"theirs.txt": "x\n"})
	gittest.Run(t, other+"/other", "push", "origin", "main")
	// We commit locally and fetch.
	gittest.Commit(t, clone, "ours", map[string]string{"ours.txt": "y\n"})
	service := newService(clone)
	ctx := context.Background()
	if _, err := service.Fetch(ctx, "r", FetchOptions{}, false); err != nil {
		t.Fatal(err)
	}
	plan, err := service.PlanPush(ctx, "r")
	if err != nil || len(plan.Branches) != 1 || !plan.Branches[0].WouldReject || !plan.Branches[0].Protected || plan.Remote != "origin" {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	if _, err := service.Push(ctx, "r", PushOptions{Remote: "origin", Branches: plan.Branches, ForceWithLease: true}, false); !failures.Is(err, failures.KindProtectedBranch) {
		t.Fatalf("force push to main: %v", err)
	}
	if _, err := service.Pull(ctx, "r", PullOptions{Remote: "origin", Branch: "main", Mode: "rebase"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := service.PushCurrent(ctx, "r"); err != nil {
		t.Fatal(err)
	}
	plan, _ = service.PlanPush(ctx, "r")
	if plan.Branches[0].Ahead != 0 || plan.Branches[0].Behind != 0 {
		t.Fatalf("after push = %+v", plan.Branches[0])
	}
}

func TestPullDefaultsFollowGitConfiguration(t *testing.T) {
	gittest.Isolate(t)
	_, clone := gittest.NewRemotePair(t)
	gittest.Run(t, clone, "config", "pull.rebase", "true")
	options, err := newService(clone).PullDefaults(context.Background(), "r")
	if err != nil || options.Mode != "rebase" || options.Remote != "origin" || options.Branch != "main" {
		t.Fatalf("options = %+v, %v", options, err)
	}
}

func TestArguments(t *testing.T) {
	if got := FetchArguments(FetchOptions{Prune: true}); got[len(got)-1] != "--all" {
		t.Fatalf("fetch = %v", got)
	}
	pull := PullArguments(PullOptions{Mode: "fastForward", Autostash: true, Remote: "origin", Branch: "main"})
	want := []string{"pull", "--progress", "--ff-only", "--autostash", "origin", "main"}
	if len(pull) != len(want) {
		t.Fatalf("pull = %v", pull)
	}
	_ = domain.Outcome{}
}
