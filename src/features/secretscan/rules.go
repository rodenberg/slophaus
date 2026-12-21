// Package secretscan looks for keys, tokens, passwords and key files in the
// changes about to be committed, so the commit box can warn before a secret
// lands in the history, where removing it means rewriting it.
package secretscan

import (
	"math"
	"path"
	"regexp"
	"strings"
)

// rule is one kind of secret recognised by a pattern on an added line.
type rule struct {
	name    string
	pattern *regexp.Regexp
	// group is the submatch holding the secret itself; 0 is the whole match.
	group int
	// generic rules match a keyword and a value; the value must look random
	// and not like a placeholder.
	generic bool
}

// rules are checked in order; the first match on a line wins.
var rules = []rule{
	{name: "Private key", pattern: regexp.MustCompile(`-----BEGIN ((RSA|EC|DSA|OPENSSH|PGP|ENCRYPTED) )?PRIVATE KEY( BLOCK)?-----`)},
	{name: "AWS access key", pattern: regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{name: "AWS secret key", pattern: regexp.MustCompile(`(?i)aws.{0,20}(secret|private).{0,20}['"]([0-9a-zA-Z/+]{40})['"]`), group: 3},
	{name: "GitHub token", pattern: regexp.MustCompile(`\b(ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{36,}\b`)},
	{name: "GitHub token", pattern: regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{60,}\b`)},
	{name: "GitLab token", pattern: regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}\b`)},
	{name: "Slack token", pattern: regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}\b`)},
	{name: "Slack webhook", pattern: regexp.MustCompile(`https://hooks\.slack\.com/services/T[A-Z0-9]+/B[A-Z0-9]+/[A-Za-z0-9]+`)},
	{name: "Stripe live key", pattern: regexp.MustCompile(`\b(sk|rk)_live_[A-Za-z0-9]{20,}\b`)},
	{name: "Google API key", pattern: regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`)},
	{name: "Anthropic API key", pattern: regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{32,}`)},
	{name: "OpenAI API key", pattern: regexp.MustCompile(`\bsk-(proj-)?[A-Za-z0-9_-]{32,}`)},
	{name: "npm token", pattern: regexp.MustCompile(`\bnpm_[A-Za-z0-9]{36}\b`)},
	{name: "JSON web token", pattern: regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`)},
	{name: "Password in an address", pattern: regexp.MustCompile(`\b[a-z][a-z0-9+.-]*://[^\s:/@'"]+:([^\s:/@'"]{6,})@`), group: 1, generic: true},
	{
		name:    "Password or secret",
		pattern: regexp.MustCompile(`(?i)(password|passwd|pwd|secret|secret[_-]?key|api[_-]?key|access[_-]?key|access[_-]?token|auth[_-]?token|client[_-]?secret|private[_-]?key)["']?\s*[:=]\s*["']?([^\s"',;]{8,})`),
		group:   2,
		generic: true,
	},
}

// placeholderHints mark values that are examples or references, not secrets.
var placeholderHints = []string{
	"example", "changeme", "change_me", "placeholder", "your_", "your-", "xxxx", "****", "dummy", "sample", "redacted",
	"${", "{{", "<", "process.env", "os.getenv", "getenv(", "env[", "environ", "settings.", "config.", "vault:", "secretkeyref",
}

// allowMarkers let a line be committed on purpose.
var allowMarkers = []string{"slophaus:allow-secret", "gitleaks:allow", "pragma: allowlist secret", "nosec"}

// minimumEntropy is the randomness, in bits per character, a generic value
// needs before it counts as a probable secret. English words and simple
// identifiers sit below it; keys and tokens above.
const minimumEntropy = 3.2

// MatchLine returns the rule a line breaks and the secret it holds, or
// ok false.
func MatchLine(line string) (name string, secret string, ok bool) {
	lowered := strings.ToLower(line)
	for _, marker := range allowMarkers {
		if strings.Contains(lowered, marker) {
			return "", "", false
		}
	}
	for _, candidate := range rules {
		match := candidate.pattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		value := match[candidate.group]
		if candidate.generic && !looksSecret(value) {
			continue
		}
		return candidate.name, value, true
	}
	return "", "", false
}

func looksSecret(value string) bool {
	lowered := strings.ToLower(value)
	for _, hint := range placeholderHints {
		if strings.Contains(lowered, hint) {
			return false
		}
	}
	// A value made of one repeated character, or a plain word, is not a key.
	return entropy(value) >= minimumEntropy
}

// entropy is the Shannon entropy of a text, in bits per character.
func entropy(text string) float64 {
	if text == "" {
		return 0
	}
	counts := map[rune]int{}
	for _, character := range text {
		counts[character]++
	}
	length := float64(len([]rune(text)))
	total := 0.0
	for _, count := range counts {
		probability := float64(count) / length
		total -= probability * math.Log2(probability)
	}
	return total
}

// sensitiveNames are file names that hold secrets by nature.
var sensitiveNames = map[string]string{
	".env":             "Environment file",
	"id_rsa":           "SSH private key",
	"id_dsa":           "SSH private key",
	"id_ecdsa":         "SSH private key",
	"id_ed25519":       "SSH private key",
	"credentials.json": "Credentials file",
	".pgpass":          "PostgreSQL password file",
	".netrc":           "Login file",
	".git-credentials": "Git credentials",
}

// sensitiveExtensions are file types that usually hold keys or certificates
// with their private part.
var sensitiveExtensions = map[string]string{
	".pem":      "Key or certificate file",
	".key":      "Key file",
	".p12":      "Certificate with private key",
	".pfx":      "Certificate with private key",
	".jks":      "Java keystore",
	".keystore": "Keystore",
}

// templateSuffixes mark files that are examples of a sensitive file.
var templateSuffixes = []string{".example", ".sample", ".template", ".dist", ".defaults"}

// MatchFile tells whether a file's name alone makes it likely to hold a
// secret, and what kind of file it is.
func MatchFile(filePath string) (string, bool) {
	name := strings.ToLower(path.Base(filePath))
	for _, suffix := range templateSuffixes {
		if strings.HasSuffix(name, suffix) {
			return "", false
		}
	}
	if kind, found := sensitiveNames[name]; found {
		return kind, true
	}
	if strings.HasPrefix(name, ".env.") {
		return "Environment file", true
	}
	if kind, found := sensitiveExtensions[path.Ext(name)]; found {
		return kind, true
	}
	return "", false
}

// Mask shows the first characters of a secret and hides the rest, so the
// warning itself does not spread it.
func Mask(secret string) string {
	const shown = 4
	runes := []rune(secret)
	if len(runes) <= shown {
		return strings.Repeat("•", len(runes))
	}
	hidden := len(runes) - shown
	if hidden > 12 {
		hidden = 12
	}
	return string(runes[:shown]) + strings.Repeat("•", hidden)
}
