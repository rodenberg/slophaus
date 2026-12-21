// Package failures defines errors the frontend reacts to by cause. A Failure
// serialises its kind in the error message so the frontend can read it from a
// rejected binding call.
package failures

import (
	"encoding/json"
	"errors"
)

// Kind identifies the cause of a failure.
type Kind string

// Failure kinds the frontend knows.
const (
	KindNotFound          Kind = "notFound"
	KindInvalidInput      Kind = "invalidInput"
	KindConflict          Kind = "conflict"
	KindExecutableMissing Kind = "executableMissing"
	KindGitFailed         Kind = "gitFailed"
	KindUnmergedBranch    Kind = "unmergedBranch"
	// KindInUse is a file a program still uses: the same action may succeed
	// once that program is closed.
	KindInUse Kind = "inUse"
	// KindNeedsAdministrator is an action the system allows administrators only.
	KindNeedsAdministrator Kind = "needsAdministrator"
	// KindDenied is an action the user refused.
	KindDenied Kind = "denied"

	// Git specific kinds (section 10.12 of the plan).
	KindGitMissing           Kind = "gitMissing"
	KindGitTooOld            Kind = "gitTooOld"
	KindNotARepository       Kind = "notARepository"
	KindRepositoryMissing    Kind = "repositoryMissing"
	KindAuthenticationFailed Kind = "authenticationFailed"
	KindHostUnreachable      Kind = "hostUnreachable"
	KindPushRejected         Kind = "pushRejected"
	KindProtectedBranch      Kind = "protectedBranch"
	KindWouldOverwrite       Kind = "wouldOverwrite"
	KindConflicts            Kind = "conflicts"
	KindSequenceInProgress   Kind = "sequenceInProgress"
	KindHookFailed           Kind = "hookFailed"
	KindIndexLocked          Kind = "indexLocked"
	KindUnbornBranch         Kind = "unbornBranch"
	KindDetachedHead         Kind = "detachedHead"
	KindCancelled            Kind = "cancelled"
	KindTimedOut             Kind = "timedOut"
)

// Failure is an error with a kind and a message meant for the user.
type Failure struct {
	Kind    Kind   `json:"kind"`
	Message string `json:"message"`
	// Details holds what git printed, cleaned up, for the "Details" view.
	Details string `json:"details,omitempty"`
	cause   error
}

// New returns a failure without an underlying cause.
func New(kind Kind, message string) *Failure {
	return &Failure{Kind: kind, Message: message}
}

// Wrap returns a failure that keeps its cause for logs and errors.Is.
func Wrap(kind Kind, message string, cause error) *Failure {
	return &Failure{Kind: kind, Message: message, cause: cause}
}

// Error returns the failure as JSON, which the frontend parses.
func (failure *Failure) Error() string {
	encoded, err := json.Marshal(failure)
	if err != nil {
		return failure.Message
	}
	return string(encoded)
}

// Unwrap returns the underlying cause.
func (failure *Failure) Unwrap() error {
	return failure.cause
}

// Is reports whether err is a failure of the given kind.
func Is(err error, kind Kind) bool {
	var failure *Failure
	return errors.As(err, &failure) && failure.Kind == kind
}
