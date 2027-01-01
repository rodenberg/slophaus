package operations

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"slophaus/src/domain"
	"slophaus/src/shared/database"
	"slophaus/src/shared/eventbus"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
	"slophaus/src/shared/gittest"
)

type fixedLocator struct{ path string }

func (locator fixedLocator) Locate(string) (string, bool, error) { return locator.path, true, nil }

type testConfiguration struct{}

func (testConfiguration) NetworkTimeout() time.Duration { return time.Minute }
func (testConfiguration) PromptEnvironment() []string   { return nil }

func newService(t *testing.T, path string) (*Queue, *eventbus.Bus) {
	t.Helper()
	connection, err := database.OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	if _, err := connection.Exec(`INSERT INTO repositories (id, name, path, position, created_at) VALUES ('r', 'r', ?, 0, '')`, path); err != nil {
		t.Fatal(err)
	}
	bus := eventbus.New()
	return NewQueue(NewStore(connection), fixedLocator{path: path}, testConfiguration{}, bus), bus
}

func TestExecuteLogsCommandsAndAnnouncesChanges(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	service, bus := newService(t, directory)
	var changed []string
	bus.Subscribe(domain.EventRepositoryChanged, func(event eventbus.Event) {
		changed = event.Payload.(domain.RepositoryChangedEvent).Parts
	})

	operation, err := service.Execute(context.Background(), domain.OperationRequest{
		RepositoryID: "r", Kind: "branch", Title: "Create branch",
		Commands: []domain.PlannedCommand{{Arguments: []string{"branch", "topic"}}},
		Changes:  []string{domain.PartReferences},
	})
	if err != nil || operation.Result != domain.OperationSucceeded || len(operation.Commands) != 1 {
		t.Fatalf("operation = %+v, %v", operation, err)
	}
	if len(changed) != 1 || changed[0] != domain.PartReferences {
		t.Fatalf("changed = %v", changed)
	}
	log, err := service.Log("r", 10)
	if err != nil || len(log) != 1 || log[0].Commands[0].Arguments[0] != "branch" {
		t.Fatalf("log = %+v, %v", log, err)
	}
}

func TestExecuteClassifiesFailures(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	service, _ := newService(t, directory)
	gittest.WriteFile(t, directory, "README.md", "changed\n")
	gittest.Run(t, directory, "branch", "other")
	gittest.Run(t, directory, "checkout", "other")
	gittest.Commit(t, directory, "change readme", map[string]string{"README.md": "other\n"})
	gittest.Run(t, directory, "checkout", "main")
	gittest.WriteFile(t, directory, "README.md", "local\n")

	_, err := service.Execute(context.Background(), domain.OperationRequest{
		RepositoryID: "r", Title: "Checkout", Commands: []domain.PlannedCommand{{Arguments: []string{"checkout", "other"}}},
	})
	if !failures.Is(err, failures.KindWouldOverwrite) {
		t.Fatalf("err = %v", err)
	}
}

func TestOperationsOnOneRepositoryRunOneAtATime(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	service, _ := newService(t, directory)
	var active, maximum int
	var mutex sync.Mutex
	var waiting sync.WaitGroup
	for range 4 {
		waiting.Add(1)
		go func() {
			defer waiting.Done()
			_, _ = service.Execute(context.Background(), domain.OperationRequest{RepositoryID: "r", Title: "x",
				Perform: func(func(domain.PlannedCommand) (string, error)) error {
					mutex.Lock()
					active++
					maximum = max(maximum, active)
					mutex.Unlock()
					time.Sleep(20 * time.Millisecond)
					mutex.Lock()
					active--
					mutex.Unlock()
					return nil
				}})
		}()
	}
	waiting.Wait()
	if maximum != 1 {
		t.Fatalf("%d operations ran at once", maximum)
	}
}

func TestClassify(t *testing.T) {
	cases := map[string]failures.Kind{
		"fatal: Authentication failed for 'https://x'":                                                   failures.KindAuthenticationFailed,
		"fatal: unable to access 'https://x/': Could not resolve host: x":                                failures.KindHostUnreachable,
		" ! [rejected]        main -> main (fetch first)\nerror: failed to push some refs":               failures.KindPushRejected,
		"CONFLICT (content): Merge conflict in a.txt\nAutomatic merge failed":                            failures.KindConflicts,
		"fatal: Unable to create '/x/.git/index.lock': File exists.":                                     failures.KindIndexLocked,
		"error: src refspec main does not match any":                                                     failures.KindUnbornBranch,
		"git-lfs filter-process: git-lfs: command not found\nfatal: the remote end hung up unexpectedly": failures.KindHookFailed,
		"something else": failures.KindGitFailed,
	}
	for output, want := range cases {
		failure := Classify(&gitcommand.CommandError{Output: output, ExitCode: 1, Err: errors.New("exit 1")}, "x")
		if failure.Kind != want {
			t.Errorf("%q: kind = %s, want %s", output, failure.Kind, want)
		}
	}
	if Classify(gitcommand.ErrInactive, "Fetch").Kind != failures.KindTimedOut {
		t.Error("inactivity is not a timeout")
	}
}

func TestMaskSecrets(t *testing.T) {
	got := MaskSecrets("pushing to https://user:token123@github.com/a/b.git")
	if strings.Contains(got, "token123") || !strings.Contains(got, "https://***@github.com") {
		t.Fatalf("masked = %q", got)
	}
}

func TestParseProgress(t *testing.T) {
	phase, percent, detail, ok := parseProgress("Receiving objects:  45% (450/1000), 1.2 MiB | 2.3 MiB/s")
	if !ok || phase != "Receiving objects" || percent != 45 || !strings.HasPrefix(detail, "(450/1000)") {
		t.Fatalf("got %q %d %q %v", phase, percent, detail, ok)
	}
}

func TestDescribe(t *testing.T) {
	pushProtection := "Writing objects:   2% (1/46)\rWriting objects: 100% (46/46), done.\n" +
		"remote: error: GH013: Repository rule violations found for refs/heads/develop.        \n" +
		"remote: - GITHUB PUSH PROTECTION        \n" +
		"remote:     - Push cannot contain secrets        \n" +
		"remote:       —— Stripe API Key ————————————————————————————————————        \n" +
		"remote:        locations:        \n" +
		"remote:          - commit: f4b3f32987ad32820c6fd0e80493359e544d15e0        \n" +
		"remote:            path: src/features/secretscan/secretscan_test.go:18        \n" +
		"remote:          - commit: f4b3f32987ad32820c6fd0e80493359e544d15e0        \n" +
		"remote:            path: src/features/secretscan/secretscan_test.go:68        \n" +
		"remote:        https://github.com/owner/name/security/secret-scanning/unblock-secret/example        \n" +
		"error: failed to push some refs to 'github.com:owner/name.git'\n\n" +
		"To github.com:owner/name.git\n" +
		"!\trefs/heads/develop:refs/heads/develop\t[remote rejected] (push declined due to repository rule violations)\nDone"
	cases := map[string]string{
		pushProtection: "GitHub blocked the push because it contains a secret (Stripe API Key) in " +
			"src/features/secretscan/secretscan_test.go:18, src/features/secretscan/secretscan_test.go:68, commit f4b3f32. " +
			"Remove it from those commits and push again, or if it is not a real secret, allow it with the link in the details.",
		"To origin\n!\trefs/heads/main:refs/heads/main\t[rejected] (fetch first)\nDone":                                                                                                "The remote has commits on main that you don't have yet. Pull, then push again.",
		"remote: error: GH006: Protected branch update failed for refs/heads/main.\nTo origin\n!\trefs/heads/main:refs/heads/main\t[remote rejected] (protected branch hook declined)": "The remote rejected main (protected branch hook declined): GH006: Protected branch update failed for refs/heads/main.",
		"remote: GitLab: You are not allowed to push code to this project.\nfatal: Could not read from remote repository.":                                                             "The remote said: GitLab: You are not allowed to push code to this project.",
		"This repository is configured for Git LFS but 'git-lfs' was not found on your path.\n\nerror: failed to push some refs to 'github.com:owner/name.git'":                        "This repository uses Git LFS, but git-lfs was not found. Install git-lfs, then try again.",
		"git-lfs filter-process: git-lfs: command not found\nfatal: the remote end hung up unexpectedly":                                                                               "This repository uses Git LFS, but git-lfs was not found. Install git-lfs, then try again.",
		"2 tests failed\nerror: failed to push some refs to 'github.com:owner/name.git'":                                                                                               "The pre-push hook stopped the push. The details show what it printed.",
		"fatal: the remote end hung up unexpectedly\nerror: failed to push some refs to 'github.com:owner/name.git'":                                                                   "",
		"error: src refspec x does not match any\nerror: failed to push some refs to 'github.com:owner/name.git'":                                                                      "",
		"error: pathspec 'x' did not match any file(s) known to git":                                                                                                                   "",
	}
	for output, want := range cases {
		if got := Describe(output); got != want {
			t.Errorf("Describe(%q)\n got %q\nwant %q", output[:min(40, len(output))], got, want)
		}
	}
}

func TestCleanOutput(t *testing.T) {
	got := CleanOutput("Counting objects:  50% (1/2)\rCounting objects: 100% (2/2), done.\nremote: hello        \n\n\n\nDone\n")
	want := "Counting objects: 100% (2/2), done.\nremote: hello\n\nDone"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
