package secretscan

import (
	"context"
	"strconv"
	"strings"

	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

const (
	// maximumScannedDiff keeps a huge staged change (a vendored folder, a
	// data dump) from stalling the commit box. Past it the scan stops and
	// says so.
	maximumScannedDiff = 4 * 1024 * 1024
	maximumFindings    = 100
	maximumExcerpt     = 120
)

// Git is the part of the operations queue this feature uses.
type Git interface {
	Reader(repositoryID string) (*gitcommand.Runner, error)
}

// Finding is one probable secret in the staged changes.
type Finding struct {
	Path string `json:"path"`
	// Line is the line number in the new file; zero for a whole file.
	Line int    `json:"line"`
	Rule string `json:"rule"`
	// Excerpt is the line with the secret masked.
	Excerpt string `json:"excerpt"`
}

// Report is the result of a scan.
type Report struct {
	Findings []Finding `json:"findings"`
	// Partial is set when the staged diff was too large to scan whole.
	Partial bool `json:"partial"`
}

// Service scans staged changes.
type Service struct {
	git Git
}

// NewService returns the scanner.
func NewService(git Git) *Service {
	return &Service{git: git}
}

// ScanStaged looks for secrets in the lines and files the next commit adds.
// Only added lines count: a secret being removed is not a new leak.
func (service *Service) ScanStaged(ctx context.Context, repositoryID string) (Report, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return Report{}, err
	}
	report := Report{Findings: []Finding{}}
	names, err := runner.Run(ctx, "diff", "--cached", "--name-only", "--diff-filter=AR", "-z")
	if err != nil {
		return report, failures.Wrap(failures.KindGitFailed, "could not list the staged files", err)
	}
	for _, name := range strings.Split(names, "\x00") {
		if kind, found := MatchFile(name); found && name != "" {
			report.Findings = append(report.Findings, Finding{Path: name, Rule: kind, Excerpt: "The whole file is staged."})
		}
	}
	diff, err := runner.Run(ctx, "diff", "--cached", "--no-ext-diff", "--no-textconv", "--no-color", "-U0")
	if err != nil {
		return report, failures.Wrap(failures.KindGitFailed, "could not read the staged changes", err)
	}
	if len(diff) > maximumScannedDiff {
		diff = diff[:maximumScannedDiff]
		report.Partial = true
	}
	report.Findings = append(report.Findings, ScanDiff(diff)...)
	if len(report.Findings) > maximumFindings {
		report.Findings = report.Findings[:maximumFindings]
		report.Partial = true
	}
	return report, nil
}

// ScanDiff finds secrets on the added lines of a unified diff.
func ScanDiff(diff string) []Finding {
	findings := []Finding{}
	file := ""
	line := 0
	for _, text := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(text, "+++ "):
			file = strings.TrimPrefix(strings.TrimPrefix(text, "+++ "), "b/")
			if file == "/dev/null" {
				file = ""
			}
		case strings.HasPrefix(text, "@@"):
			line = newStart(text)
		case strings.HasPrefix(text, "+") && file != "":
			added := text[1:]
			if rule, secret, found := MatchLine(added); found {
				findings = append(findings, Finding{Path: file, Line: line, Rule: rule, Excerpt: excerpt(added, secret)})
			}
			line++
		case strings.HasPrefix(text, " "):
			line++
		}
	}
	return findings
}

// newStart reads the new side's first line from "@@ -a,b +c,d @@".
func newStart(header string) int {
	fields := strings.Fields(header)
	if len(fields) < 3 {
		return 0
	}
	start, _, _ := strings.Cut(strings.TrimPrefix(fields[2], "+"), ",")
	value, _ := strconv.Atoi(start)
	return value
}

// excerpt is the line, trimmed and shortened, with the secret masked.
func excerpt(line string, secret string) string {
	text := strings.TrimSpace(strings.Replace(line, secret, Mask(secret), 1))
	if runes := []rune(text); len(runes) > maximumExcerpt {
		text = string(runes[:maximumExcerpt]) + "…"
	}
	return text
}
