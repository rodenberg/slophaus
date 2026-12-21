package gitflow

import (
	"context"
	"strings"
	"testing"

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
