// Package domain holds the entities several features agree on: repositories,
// references, commits, the working copy, sequences, diffs and operations. It
// performs no input or output; features read and write these entities.
package domain

import "errors"

// ErrInvalidField marks an entity that fails validation.
var ErrInvalidField = errors.New("invalid field")

func errEmptyField(name string) error {
	return errors.Join(ErrInvalidField, errors.New(name+" must not be empty"))
}

func errInvalidField(message string) error {
	return errors.Join(ErrInvalidField, errors.New(message))
}
