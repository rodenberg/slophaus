package secretscan

import "strings"

const (
	redacted = "[redacted]"
	// maximumPerLine bounds the search for further secrets on one line.
	maximumPerLine = 8
)

// Redact replaces probable secrets in a diff or other text, so it can be shown
// to a model. Unlike ScanDiff it covers removed and unchanged lines too: they
// are just as secret. A private key is withheld through its last line.
func Redact(text string) string {
	lines := strings.Split(text, "\n")
	inKey := false
	for index, line := range lines {
		if inKey {
			inKey = !strings.Contains(line, "PRIVATE KEY") && !strings.HasPrefix(line, "diff --git ")
			if !strings.HasPrefix(line, "diff --git ") {
				lines[index] = redacted
				continue
			}
		}
		for range maximumPerLine {
			name, secret, found := MatchLine(line)
			if !found {
				break
			}
			if name == "Private key" {
				inKey = !strings.Contains(line, "-----END")
				line = redacted
				break
			}
			line = strings.ReplaceAll(line, secret, redacted)
		}
		lines[index] = line
	}
	return strings.Join(lines, "\n")
}
