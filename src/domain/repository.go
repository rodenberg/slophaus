package domain

import "time"

// Repository is a folder registered in Slophaus. Sourcetree calls the entry
// a bookmark.
type Repository struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Path         string    `json:"path"`
	GroupID      string    `json:"groupId"`
	Position     int       `json:"position"`
	Pinned       bool      `json:"pinned"`
	Hidden       bool      `json:"hidden"`
	AvatarColor  string    `json:"avatarColor"`
	AvatarLetter string    `json:"avatarLetter"`
	Trusted      bool      `json:"trusted"`
	Missing      bool      `json:"missing"`
	LastOpenedAt time.Time `json:"lastOpenedAt"`
}

// RepositoryGroup is a named set of repositories in the list.
type RepositoryGroup struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	Position int    `json:"position"`
	Pinned   bool   `json:"pinned"`
}

// RepositorySummary is what the repository list shows for one repository.
type RepositorySummary struct {
	RepositoryID string        `json:"repositoryId"`
	Branch       string        `json:"branch"`
	Detached     bool          `json:"detached"`
	Ahead        int           `json:"ahead"`
	Behind       int           `json:"behind"`
	Changes      int           `json:"changes"`
	Conflicts    int           `json:"conflicts"`
	Sequence     *SequenceKind `json:"sequence"`
	Missing      bool          `json:"missing"`
}

// Tab is an open repository.
type Tab struct {
	RepositoryID string `json:"repositoryId"`
	Position     int    `json:"position"`
	Active       bool   `json:"active"`
	ViewState    string `json:"viewState"`
}

// ScannedRepository is a repository found under a folder.
type ScannedRepository struct {
	Path       string `json:"path"`
	Name       string `json:"name"`
	Registered bool   `json:"registered"`
}

// AddressCheck is what `git ls-remote` tells about a clone address.
type AddressCheck struct {
	Reachable     bool   `json:"reachable"`
	DefaultBranch string `json:"defaultBranch"`
	Branches      int    `json:"branches"`
	Tags          int    `json:"tags"`
	Message       string `json:"message"`
}
