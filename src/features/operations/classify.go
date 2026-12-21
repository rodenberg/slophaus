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
	reason := commandError.Reason()
	if reason == "" {
		reason = "git exited with code " + itoa(commandError.ExitCode)
	}
	for _, rule := range classification {
		if rule.pattern.MatchString(commandError.Output) {
			return failures.Wrap(rule.kind, reason, err)
		}
	}
	return failures.Wrap(failures.KindGitFailed, reason, err)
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
