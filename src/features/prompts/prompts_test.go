package prompts

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"slophaus/src/domain"
	"slophaus/src/shared/eventbus"
	"slophaus/src/shared/gittest"
	"slophaus/src/shared/helperchannel"
)

func TestClassify(t *testing.T) {
	cases := map[string]domain.Prompt{
		"Username for 'https://github.com': ":                   {Kind: domain.PromptUsername, Host: "https://github.com"},
		"Password for 'https://ron@github.com': ":               {Kind: domain.PromptPassword, Host: "https://github.com", Username: "ron", Secret: true},
		"Enter passphrase for key '/Users/x/.ssh/id_ed25519': ": {Kind: domain.PromptPassphrase, Host: "/Users/x/.ssh/id_ed25519", Secret: true},
		"The authenticity of host 'example.com (1.2.3.4)' can't be established.\nED25519 key fingerprint is SHA256:abc.\nAre you sure you want to continue connecting (yes/no/[fingerprint])?": {Kind: domain.PromptHostKey, Host: "example.com (1.2.3.4)"},
	}
	for question, want := range cases {
		got := Classify(question)
		if got.Kind != want.Kind || got.Host != want.Host || got.Username != want.Username || got.Secret != want.Secret {
			t.Errorf("%q: got %+v", question, got)
		}
	}
}

// TestGitAsksThroughTheBroker runs a real git command whose credential
// question goes through a stand-in askpass program to the broker.
func TestGitAsksThroughTheBroker(t *testing.T) {
	gittest.Isolate(t)
	directory, err := os.MkdirTemp("", "pr")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(directory)
	bus := eventbus.New()
	broker := NewBroker(bus)
	if err := broker.Listen(directory); err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	service := NewService(broker)
	bus.Subscribe(domain.EventPromptRequested, func(event eventbus.Event) {
		prompt := event.Payload.(domain.PromptRequestedEvent).Prompt
		go func() {
			time.Sleep(10 * time.Millisecond)
			_ = service.Answer(prompt.ID, domain.PromptAnswer{Value: "answer-to-" + string(prompt.Kind)})
		}()
	})

	// A shell script stands in for the Slophaus binary: it forwards the
	// question with the same helper channel the binary uses.
	helper := filepath.Join(directory, "askpass")
	test := os.Args[0]
	script := "#!/bin/sh\nSLOPHAUS_ASKPASS_TEST=1 exec " + test + " -test.run=TestHelperProcess -- \"$@\"\n"
	if err := os.WriteFile(helper, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("git", "credential", "fill")
	command.Stdin = strings.NewReader("protocol=https\nhost=example.com\n\n")
	command.Env = append(os.Environ(), broker.Environment()...)
	command.Env = append(command.Env, "GIT_ASKPASS="+helper, "GIT_TERMINAL_PROMPT=0")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git credential fill: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "username=answer-to-username") || !strings.Contains(string(output), "password=answer-to-password") {
		t.Fatalf("output = %s", output)
	}
}

func TestHelperProcess(t *testing.T) {
	if os.Getenv("SLOPHAUS_ASKPASS_TEST") != "1" {
		return
	}
	arguments := []string{}
	for index, argument := range os.Args {
		if argument == "--" {
			arguments = os.Args[index+1:]
		}
	}
	_ = helperchannel.HelperVariable
	os.Exit(RunAskpass(arguments))
}

func TestAskTimesOutWithTheContext(t *testing.T) {
	broker := NewBroker(eventbus.New())
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := broker.Ask(ctx, domain.Prompt{Question: "x"}); err == nil {
		t.Fatal("expected the prompt to end with the context")
	}
}
