package secretscan

import (
	"context"
	"strings"
	"testing"

	"slophaus/src/shared/gittest"
)

// The fake keys below are split in two so the source never holds a whole
// key: hosts such as GitHub block pushes that contain one, even in tests.

func TestMatchLine(t *testing.T) {
	cases := map[string]string{
		`aws_access_key_id = AKIA` + `IOSFODNN7EXAMPLQ`:                                                                    "AWS access key",
		`-----BEGIN OPENSSH PRIVATE KEY-----`:                                                                              "Private key",
		`token: ghp_` + `aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789`:                                                             "GitHub token",
		`GITLAB=glpat-` + `abcdefghij1234567890`:                                                                           "GitLab token",
		`slack = "xoxb-` + `1234567890-abcdefghij"`:                                                                        "Slack token",
		`STRIPE_KEY=sk_live_` + `4eC39HqLyjWDarjtT1zdp7dc`:                                                                 "Stripe live key",
		`key: AIza` + `SyD-9tSrke72PouQMnMX-a7eZSW0jkFMBWY`:                                                                "Google API key",
		`ANTHROPIC_API_KEY=sk-ant-` + `api03-abcdefghijklmnopqrstuvwxyz012345`:                                             "Anthropic API key",
		`url = "postgres://admin:Xk29vLq8pZ@db.internal:5432/app"`:                                                         "Password in an address",
		`db_password = "q8Zt!m2Lw9#xR4vb"`:                                                                                 "Password or secret",
		`"client_secret": "3f9a6c21d8e44b7f9e0a51c7b2d8e6f1"`:                                                              "Password or secret",
		`Authorization: eyJhbGciOiJIUzI1NiJ9.` + `eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U`: "JSON web token",
	}
	for line, want := range cases {
		got, _, ok := MatchLine(line)
		if !ok || got != want {
			t.Errorf("%q: got %q, %v; want %q", line, got, ok, want)
		}
	}
}

func TestMatchLineIgnoresPlaceholdersAndCode(t *testing.T) {
	lines := []string{
		`password = "changeme"`,
		`password := os.Getenv("DB_PASSWORD")`,
		`api_key: ${API_KEY}`,
		`secret = "your_secret_here"`,
		`password = "aaaaaaaaaaaa"`,
		`url = "https://user:<password>@example.com"`,
		`token := ghp_` + `aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789 // slophaus:allow-secret`,
		`func Password() string { return hash(input) }`,
		`const passwordField = "password"`,
	}
	for _, line := range lines {
		if rule, _, ok := MatchLine(line); ok {
			t.Errorf("%q flagged as %s", line, rule)
		}
	}
}

func TestMatchFile(t *testing.T) {
	flagged := []string{".env", "config/.env.production", "keys/id_ed25519", "certs/server.pem", "deploy.p12", "credentials.json"}
	for _, name := range flagged {
		if _, ok := MatchFile(name); !ok {
			t.Errorf("%s not flagged", name)
		}
	}
	for _, name := range []string{".env.example", "README.md", "keys/id_ed25519.pub", "env.go"} {
		if kind, ok := MatchFile(name); ok {
			t.Errorf("%s flagged as %s", name, kind)
		}
	}
}

func TestMask(t *testing.T) {
	if got := Mask("sk_live_" + "4eC39HqLyjWDarjtT1zdp7dc"); got != "sk_l••••••••••••" || strings.Contains(got, "4eC3") {
		t.Fatalf("mask = %q", got)
	}
}

func TestScanStagedFindsAddedSecretsOnly(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.Commit(t, directory, "old secret", map[string]string{"config.go": "package config\n\nconst token = \"ghp_" + "aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789\"\n"})
	// Removing the old secret and adding a new one in another file.
	gittest.WriteFile(t, directory, "config.go", "package config\n")
	gittest.WriteFile(t, directory, "deploy/settings.py", "DEBUG = False\nAWS_KEY = 'AKIA"+"IOSFODNN7EXAMPLQ'\n")
	gittest.WriteFile(t, directory, ".env", "NAME=value\n")
	gittest.Run(t, directory, "add", "--all")

	report, err := NewService(&gittest.Queue{Directory: directory}).ScanStaged(context.Background(), "r")
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Findings) != 2 {
		t.Fatalf("findings = %+v", report.Findings)
	}
	file, line := report.Findings[0], report.Findings[1]
	if file.Path != ".env" || file.Line != 0 {
		t.Fatalf("file finding = %+v", file)
	}
	if line.Path != "deploy/settings.py" || line.Line != 2 || line.Rule != "AWS access key" || strings.Contains(line.Excerpt, "IOSFODNN7") {
		t.Fatalf("line finding = %+v", line)
	}
}
