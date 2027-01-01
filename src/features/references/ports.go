// Package references lists and changes branches, remote branches and tags:
// create, checkout, rename, delete, upstreams, protection and comparison
// (F-BRANCH, F-TAG, F-REFS).
package references

import (
	"context"

	"slophaus/src/domain"
	"slophaus/src/shared/gitcommand"
)

// Git is the part of the operations queue this feature uses.
type Git interface {
	Reader(repositoryID string) (*gitcommand.Runner, error)
	Submit(ctx context.Context, request domain.OperationRequest, preview bool) (domain.Outcome, error)
}

// Settings gives the preferences this feature reads.
type Settings interface {
	List(repositoryID string, key string) []string
}

// Safety records what a destructive action removed, so it can be undone.
type Safety interface {
	Record(repositoryID string, kind string, name string, object string) error
	Snapshot(ctx context.Context, repositoryID string, title string, untracked ...string) (string, error)
}
