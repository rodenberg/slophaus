package gitflow

import (
	"context"
	"strings"
	"testing"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gittest"
)

func TestFeatureAndReleaseRoundTrip(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	service := NewService(&gittest.Queue{Directory: directory})
	ctx := context.Background()

	suggestion, _ := service.Suggestion(ctx, "r")
	if suggestion.Action != "initialize" {
		t.Fatalf("suggestion = %+v", suggestion)
	}
	configuration, _ := service.Configuration(ctx, "r")
	configuration.VersionTag = "v"
	if _, err := service.Initialize(ctx, "r", configuration, false); err != nil {
		t.Fatal(err)
	}
	if configuration, _ := service.Configuration(ctx, "r"); !configuration.Initialized || configuration.Development != "develop" {
		t.Fatalf("configuration = %+v", configuration)
	}
	if _, err := service.Start(ctx, "r", StartOptions{Kind: KindFeature, Name: "invoice-export"}, false); err != nil {
		t.Fatal(err)
	}
	gittest.Commit(t, directory, "export invoices", map[string]string{"export.txt": "x\n"})
	suggestion, _ = service.Suggestion(ctx, "r")
	if suggestion.Action != "finish" || suggestion.Name != "invoice-export" {
		t.Fatalf("suggestion = %+v", suggestion)
	}
	if _, err := service.Finish(ctx, "r", FinishOptions{Kind: KindFeature, Name: "invoice-export", NoFastForward: true, DeleteBranch: true}, false); err != nil {
		t.Fatal(err)
	}
	if branches := gittest.Run(t, directory, "branch", "--format=%(refname:short)"); strings.Contains(branches, "feature/") {
		t.Fatalf("branches = %s", branches)
	}

	if _, err := service.Start(ctx, "r", StartOptions{Kind: KindRelease, Name: "1.0"}, false); err != nil {
		t.Fatal(err)
	}
	gittest.Commit(t, directory, "bump version", map[string]string{"VERSION": "1.0\n"})
	if _, err := service.Finish(ctx, "r", FinishOptions{Kind: KindRelease, Name: "1.0", NoFastForward: true, DeleteBranch: true, Tag: "v1.0"}, false); err != nil {
		t.Fatal(err)
	}
	if content := gittest.Run(t, directory, "show", "main:VERSION"); content != "1.0\n" {
		t.Fatalf("main:VERSION = %q", content)
	}
	if content := gittest.Run(t, directory, "show", "develop:VERSION"); content != "1.0\n" {
		t.Fatalf("develop:VERSION = %q", content)
	}
	if tags := gittest.Run(t, directory, "tag"); tags != "v1.0\n" {
		t.Fatalf("tags = %q", tags)
	}
}

// conflictingFinish leaves the finish of feature/x stopped on a conflict.
func conflictingFinish(t *testing.T, options FinishOptions) (*Service, string) {
	t.Helper()
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	service := NewService(conflictQueue{&gittest.Queue{Directory: directory}})
	ctx := context.Background()
	configuration, _ := service.Configuration(ctx, "r")
	if _, err := service.Initialize(ctx, "r", configuration, false); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Start(ctx, "r", StartOptions{Kind: KindFeature, Name: "x"}, false); err != nil {
		t.Fatal(err)
	}
	gittest.Commit(t, directory, "feature", map[string]string{"README.md": "feature\n"})
	gittest.Run(t, directory, "switch", "develop")
	gittest.Commit(t, directory, "develop", map[string]string{"README.md": "develop\n"})
	options.Kind, options.Name, options.DeleteBranch = KindFeature, "x", true
	if _, err := service.Finish(ctx, "r", options, false); err == nil {
		t.Fatal("the finish should stop on the conflict")
	}
	if service.Pending(ctx, "r") == "" {
		t.Fatal("the finish should wait")
	}
	return service, directory
}

// conflictQueue reports a stop on a conflict the way the operations queue does.
type conflictQueue struct{ *gittest.Queue }

func (queue conflictQueue) Submit(ctx context.Context, request domain.OperationRequest, preview bool) (domain.Outcome, error) {
	outcome, err := queue.Queue.Submit(ctx, request, preview)
	if err != nil && strings.Contains(err.Error(), "CONFLICT") {
		err = failures.Wrap(failures.KindConflicts, "conflicts", err)
	}
	return outcome, err
}

func TestAnAbortedFinishKeepsTheBranch(t *testing.T) {
	for name, test := range map[string]struct {
		options FinishOptions
		abort   string
	}{"merge": {FinishOptions{NoFastForward: true}, "merge"}, "rebase": {FinishOptions{Rebase: true}, "rebase"}} {
		t.Run(name, func(t *testing.T) {
			service, directory := conflictingFinish(t, test.options)
			ctx := context.Background()
			if _, err := service.Resume(ctx, "r"); err == nil {
				t.Fatal("resume should wait for the conflict")
			}
			gittest.Run(t, directory, test.abort, "--abort")
			if _, err := service.Resume(ctx, "r"); err == nil {
				t.Fatal("resume should refuse after an abort")
			}
			if title := service.Pending(ctx, "r"); title != "" {
				t.Fatalf("still pending: %s", title)
			}
			gittest.Run(t, directory, "rev-parse", "--verify", "refs/heads/feature/x")
		})
	}
}

func TestAConcludedFinishGoesOn(t *testing.T) {
	for name, options := range map[string]FinishOptions{"merge": {NoFastForward: true}, "squash": {Squash: true}} {
		t.Run(name, func(t *testing.T) {
			service, directory := conflictingFinish(t, options)
			ctx := context.Background()
			gittest.WriteFile(t, directory, "README.md", "both\n")
			gittest.Run(t, directory, "add", "README.md")
			if !options.Squash {
				gittest.Run(t, directory, "commit", "--no-edit")
			}
			if service.Pending(ctx, "r") == "" {
				t.Fatal("the finish should still wait")
			}
			if _, err := service.Resume(ctx, "r"); err != nil {
				t.Fatal(err)
			}
			if branches := gittest.Run(t, directory, "branch", "--list", "feature/*"); branches != "" {
				t.Fatalf("branches = %s", branches)
			}
			if content := gittest.Run(t, directory, "show", "develop:README.md"); content != "both\n" {
				t.Fatalf("develop:README.md = %q", content)
			}
		})
	}
}
