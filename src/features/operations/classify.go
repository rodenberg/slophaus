package operations

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

// classification maps what git printed to a failure kind the frontend
// reacts to (section 10.12). The first matching rule wins.
var classification = []struct {
	kind    failures.Kind
	pattern *regexp.Regexp
}{
	{failures.KindHookFailed, largeFilesMissing},
	{failures.KindAuthenticationFailed, regexp.MustCompile(`(?i)authentication failed|could not read (username|password)|permission denied \(publickey|invalid username or password|terminal prompts disabled|access denied|HTTP Basic: Access denied`)},
	{failures.KindHostUnreachable, regexp.MustCompile(`(?i)could not resolve host|connection refused|network is unreachable|operation timed out|connection timed out|could not connect|no route to host|Could not read from remote repository`)},
	{failures.KindPushRejected, regexp.MustCompile(`(?i)\[rejected\]|failed to push some refs|non-fast-forward|\(fetch first\)|stale info`)},
	{failures.KindWouldOverwrite, regexp.MustCompile(`(?i)would be overwritten by|untracked working tree files would be`)},
	{failures.KindConflicts, regexp.MustCompile(`(?m)^CONFLICT |Automatic merge failed|could not apply|after resolving the conflicts|Resolve all conflicts manually|fix conflicts and then`)},
	{failures.KindIndexLocked, regexp.MustCompile(`index\.lock': File exists|Another git process seems to be running`)},
	{failures.KindSequenceInProgress, regexp.MustCompile(`(?i)you are in the middle of|rebase-merge directory|You have not concluded your|you need to resolve your current index first|is already a rebase`)},
	{failures.KindUnbornBranch, regexp.MustCompile(`(?i)does not have any commits yet|src refspec .* does not match any|bad default revision 'HEAD'`)},
	{failures.KindDetachedHead, regexp.MustCompile(`(?i)You are not currently on a branch`)},
	{failures.KindHookFailed, regexp.MustCompile(`(?i)hook declined|pre-commit hook|commit-msg hook|pre-push hook.*fail|hook .*returned`)},
}

// Classify turns a git error into a failure with the most useful kind and
// git's own reason as the message.
func Classify(err error, title string) *failures.Failure {
	var failure *failures.Failure
	if errors.As(err, &failure) {
		return failure
	}
	if errors.Is(err, gitcommand.ErrInactive) {
		return failures.Wrap(failures.KindTimedOut, title+" stopped: git printed nothing for too long", err)
	}
	if errors.Is(err, context.Canceled) {
		return failures.Wrap(failures.KindCancelled, title+" was cancelled", err)
	}
	commandError, ok := gitcommand.AsCommandError(err)
	if !ok {
		return failures.Wrap(failures.KindGitFailed, title+" failed: "+err.Error(), err)
	}
	reason := Describe(commandError.Output)
	if reason == "" {
		reason = commandError.Reason()
	}
	if reason == "" {
		reason = "git exited with code " + itoa(commandError.ExitCode)
	}
	kind := failures.KindGitFailed
	for _, rule := range classification {
		if rule.pattern.MatchString(commandError.Output) {
			kind = rule.kind
			break
		}
	}
	failure = failures.Wrap(kind, MaskSecrets(reason), err)
	failure.Details = MaskSecrets(CleanOutput(commandError.Output))
	if len(failure.Details) > maximumDetails {
		failure.Details = failure.Details[:maximumDetails] + "\n[output cut]"
	}
	return failure
}

const maximumDetails = 16 * 1024

// CleanOutput turns git's raw output into what a terminal would end up
// showing: progress lines redrawn with carriage returns keep only their last
// state, and padding at line ends is dropped.
func CleanOutput(output string) string {
	lines := strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		if index := strings.LastIndex(strings.TrimRight(line, "\r"), "\r"); index >= 0 {
			line = line[index+1:]
		}
		line = strings.TrimRight(line, " \t\r")
		if line == "" && len(cleaned) > 0 && cleaned[len(cleaned)-1] == "" {
			continue
		}
		cleaned = append(cleaned, line)
	}
	return strings.TrimSpace(strings.Join(cleaned, "\n"))
}

// largeFilesMissing matches the hooks and the filter of a repository that
// uses Git LFS when git-lfs is not found.
var largeFilesMissing = regexp.MustCompile(`'git-lfs' was not found on your path|git-lfs: command not found|git: 'lfs' is not a git command`)

// pushFailed is git's last line when a push fails. Alone, without a fatal
// error or a refused branch, it means the pre-push hook stopped the push.
const pushFailed = "error: failed to push some refs"

var (
	pushProtection  = regexp.MustCompile(`(?i)push cannot contain secrets|GH009|GH013.*secret`)
	secretType      = regexp.MustCompile(`(?m)^remote:\s*[—-]{2}\s+(.+?)\s+[—-]{3,}\s*$`)
	secretPath      = regexp.MustCompile(`(?m)^remote:\s*path:\s*(\S+)`)
	secretCommit    = regexp.MustCompile(`(?m)^remote:\s*-?\s*commit:\s*([0-9a-f]{7,40})`)
	porcelainReject = regexp.MustCompile(`(?m)^!\s+\S*?:(\S+)\s+\[(?:remote )?rejected\]\s+\((.+)\)\s*$`)
	humanReject     = regexp.MustCompile(`(?m)^\s*!\s+\[(?:remote )?rejected\]\s+\S+\s+->\s+(\S+)\s+\((.+)\)\s*$`)
	remoteError     = regexp.MustCompile(`(?m)^remote:\s*((?:error|fatal|GitLab|ERROR):?\s*.+?)\s*$`)
)

// Describe explains in plain words why a command failed when git's output
// says more than its last error line, as a push refused by the server does.
// It returns "" when it has nothing better than git's own reason.
func Describe(output string) string {
	if pushProtection.MatchString(output) {
		return describePushProtection(output)
	}
	if largeFilesMissing.MatchString(output) {
		return "This repository uses Git LFS, but git-lfs was not found. Install git-lfs, then try again."
	}
	branch, why := "", ""
	if match := porcelainReject.FindStringSubmatch(output); match != nil {
		branch, why = match[1], match[2]
	} else if match := humanReject.FindStringSubmatch(output); match != nil {
		branch, why = match[1], match[2]
	}
	branch = strings.TrimPrefix(branch, "refs/heads/")
	said := ""
	if match := remoteError.FindStringSubmatch(output); match != nil {
		said = strings.TrimPrefix(strings.TrimPrefix(match[1], "error: "), "fatal: ")
	}
	switch {
	case why == "fetch first" || why == "non-fast-forward":
		return "The remote has commits on " + branch + " that you don't have yet. Pull, then push again."
	case why == "stale info":
		return "The remote " + branch + " changed since your last fetch. Fetch, then try again."
	case why != "" && said != "":
		return "The remote rejected " + branch + " (" + why + "): " + said
	case why != "":
		return "The remote rejected " + branch + ": " + why + "."
	case said != "":
		return "The remote said: " + said
	case stoppedByHook(output):
		return "The pre-push hook stopped the push. The details show what it printed."
	}
	return ""
}

func stoppedByHook(output string) bool {
	failed := false
	for _, line := range strings.Split(output, "\n") {
		switch line = strings.TrimSpace(line); {
		case strings.HasPrefix(line, pushFailed):
			failed = true
		case strings.HasPrefix(line, "error: "), strings.HasPrefix(line, "fatal: "), strings.HasPrefix(line, "!"):
			return false
		}
	}
	return failed
}

func describePushProtection(output string) string {
	kinds := uniqueMatches(secretType, output)
	paths := uniqueMatches(secretPath, output)
	commits := uniqueMatches(secretCommit, output)
	message := "GitHub blocked the push because it contains a secret"
	if len(kinds) > 0 {
		message += " (" + strings.Join(kinds, ", ") + ")"
	}
	if len(paths) > 0 {
		message += " in " + strings.Join(limit(paths, 3), ", ")
	}
	if len(commits) > 0 {
		short := make([]string, len(commits))
		for index, commit := range commits {
			short[index] = commit[:min(7, len(commit))]
		}
		message += ", commit " + strings.Join(limit(short, 3), ", ")
	}
	return message + ". Remove it from those commits and push again, or if it is not a real secret, allow it with the link in the details."
}

func uniqueMatches(pattern *regexp.Regexp, text string) []string {
	var values []string
	seen := map[string]bool{}
	for _, match := range pattern.FindAllStringSubmatch(text, -1) {
		if value := strings.TrimSpace(match[1]); value != "" && !seen[value] {
			seen[value] = true
			values = append(values, value)
		}
	}
	return values
}

func limit(values []string, count int) []string {
	if len(values) <= count {
		return values
	}
	return append(values[:count:count], "and "+itoa(len(values)-count)+" more")
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	digits := []byte{}
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	if negative {
		return "-" + string(digits)
	}
	return string(digits)
}

var credentialsInAddress = regexp.MustCompile(`(?i)(https?://)[^/@\s]+@`)

// MaskSecrets strips credentials embedded in addresses before text is stored
// or shown.
func MaskSecrets(text string) string {
	return credentialsInAddress.ReplaceAllString(text, "${1}***@")
}

func maskAll(arguments []string) []string {
	masked := make([]string, len(arguments))
	for index, argument := range arguments {
		masked[index] = MaskSecrets(argument)
	}
	return masked
}

var progressPattern = regexp.MustCompile(`^(?:remote: )?([A-Za-z ]+):\s+(\d+)%(.*)$`)

// parseProgress reads a git progress line such as
// "Receiving objects:  45% (450/1000), 1.2 MiB | 2.3 MiB/s".
func parseProgress(line string) (phase string, percent int, detail string, ok bool) {
	match := progressPattern.FindStringSubmatch(strings.TrimSpace(line))
	if match == nil {
		return "", 0, "", false
	}
	number := 0
	for _, digit := range match[2] {
		number = number*10 + int(digit-'0')
	}
	return match[1], number, strings.Trim(match[3], " ,"), true
}
