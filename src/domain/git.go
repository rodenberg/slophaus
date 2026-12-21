package domain

// ReferenceKind tells what a reference is.
type ReferenceKind string

// Reference kinds.
const (
	ReferenceKindHead   ReferenceKind = "head"
	ReferenceKindLocal  ReferenceKind = "local"
	ReferenceKindRemote ReferenceKind = "remote"
	ReferenceKindTag    ReferenceKind = "tag"
	ReferenceKindStash  ReferenceKind = "stash"
)

// Reference is a branch, a remote branch, a tag or a stash.
type Reference struct {
	Name         string        `json:"name"`
	FullName     string        `json:"fullName"`
	Kind         ReferenceKind `json:"kind"`
	Commit       string        `json:"commit"`
	Remote       string        `json:"remote"`
	Upstream     string        `json:"upstream"`
	UpstreamGone bool          `json:"upstreamGone"`
	Ahead        int           `json:"ahead"`
	Behind       int           `json:"behind"`
	Current      bool          `json:"current"`
	WorktreePath string        `json:"worktreePath"`
	Annotated    bool          `json:"annotated"`
	Subject      string        `json:"subject"`
	CommittedAt  int64         `json:"committedAt"`
}

// References is every label of a repository, read in one call.
type References struct {
	Head       string      `json:"head"`
	Branch     string      `json:"branch"`
	Detached   bool        `json:"detached"`
	Unborn     bool        `json:"unborn"`
	References []Reference `json:"references"`
}

// Person is a name and an email.
type Person struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// GraphNode is all the graph needs to place a commit.
type GraphNode struct {
	Hash    string   `json:"hash"`
	Parents []string `json:"parents"`
}

// Topology is the shape of a history: hashes and parents, newest first.
type Topology struct {
	Nodes     []GraphNode `json:"nodes"`
	Truncated bool        `json:"truncated"`
}

// Commit is one row of the commit list.
type Commit struct {
	Hash        string   `json:"hash"`
	Parents     []string `json:"parents"`
	Author      Person   `json:"author"`
	Committer   Person   `json:"committer"`
	AuthoredAt  int64    `json:"authoredAt"`
	CommittedAt int64    `json:"committedAt"`
	Subject     string   `json:"subject"`
}

// SignatureState is what the signature check of a commit said.
type SignatureState string

// Signature states.
const (
	SignatureNone       SignatureState = "none"
	SignatureGood       SignatureState = "good"
	SignatureBad        SignatureState = "bad"
	SignatureUnknownKey SignatureState = "unknownKey"
)

// Signature is the signature of a commit.
type Signature struct {
	State  SignatureState `json:"state"`
	Kind   string         `json:"kind"`
	Signer string         `json:"signer"`
}

// CommitDetails adds what the details pane shows.
type CommitDetails struct {
	Commit
	Body      string       `json:"body"`
	Signature Signature    `json:"signature"`
	Files     []FileChange `json:"files"`
	Contained []string     `json:"contained"`
}

// StatusEntry is one file of a status list.
type StatusEntry struct {
	Path         string           `json:"path"`
	PreviousPath string           `json:"previousPath"`
	Status       FileChangeStatus `json:"status"`
	Additions    int              `json:"additions"`
	Deletions    int              `json:"deletions"`
	Binary       bool             `json:"binary"`
	Submodule    bool             `json:"submodule"`
	LargeFile    bool             `json:"largeFile"`
}

// WorkingCopy is the state of the files against the index and HEAD.
type WorkingCopy struct {
	Branch    string        `json:"branch"`
	Head      string        `json:"head"`
	Upstream  string        `json:"upstream"`
	Ahead     int           `json:"ahead"`
	Behind    int           `json:"behind"`
	Staged    []StatusEntry `json:"staged"`
	Unstaged  []StatusEntry `json:"unstaged"`
	Conflicts []Conflict    `json:"conflicts"`
	Sequence  *Sequence     `json:"sequence"`
}

// SequenceKind is the unfinished operation Git is in.
type SequenceKind string

// Sequence kinds.
const (
	SequenceMerge        SequenceKind = "merge"
	SequenceRebase       SequenceKind = "rebase"
	SequenceCherryPick   SequenceKind = "cherryPick"
	SequenceRevert       SequenceKind = "revert"
	SequenceBisect       SequenceKind = "bisect"
	SequenceApplyMailbox SequenceKind = "applyMailbox"
)

// Sequence describes an unfinished operation.
type Sequence struct {
	Kind    SequenceKind `json:"kind"`
	Source  string       `json:"source"`
	Onto    string       `json:"onto"`
	Step    int          `json:"step"`
	Steps   int          `json:"steps"`
	Stopped string       `json:"stopped"`
	Current string       `json:"current"`
	CanSkip bool         `json:"canSkip"`
	Message string       `json:"message"`
}

// Conflict is a file Git could not merge.
type Conflict struct {
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	Binary   bool   `json:"binary"`
	Resolved bool   `json:"resolved"`
	Markers  int    `json:"markers"`
}

// ConflictVersions is a conflicted file as base, ours, theirs and as it is
// on disk.
type ConflictVersions struct {
	Path    string `json:"path"`
	Base    string `json:"base"`
	Ours    string `json:"ours"`
	Theirs  string `json:"theirs"`
	Working string `json:"working"`
	Binary  bool   `json:"binary"`
}

// RebaseStep is one line of an interactive rebase.
type RebaseStep struct {
	Action  string `json:"action"`
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	Author  string `json:"author"`
	Message string `json:"message"`
}

// Stash is one stash entry.
type Stash struct {
	Index     int    `json:"index"`
	Name      string `json:"name"`
	Commit    string `json:"commit"`
	Message   string `json:"message"`
	Branch    string `json:"branch"`
	CreatedAt int64  `json:"createdAt"`
	Safety    bool   `json:"safety"`
}

// StashContents is the files a stash holds, in three groups.
type StashContents struct {
	Staged       []FileChange `json:"staged"`
	Unstaged     []FileChange `json:"unstaged"`
	Untracked    []FileChange `json:"untracked"`
	AppliesClean bool         `json:"appliesClean"`
}

// Remote is one remote of a repository.
type Remote struct {
	Name      string `json:"name"`
	FetchURL  string `json:"fetchUrl"`
	PushURL   string `json:"pushUrl"`
	Host      string `json:"host"`
	Owner     string `json:"owner"`
	Project   string `json:"project"`
	WebURL    string `json:"webUrl"`
	AccountID string `json:"accountId"`
}

// BlameBlock is a run of lines last changed by one commit.
type BlameBlock struct {
	Commit       string `json:"commit"`
	Author       string `json:"author"`
	AuthoredAt   int64  `json:"authoredAt"`
	Subject      string `json:"subject"`
	StartLine    int    `json:"startLine"`
	LineCount    int    `json:"lineCount"`
	PreviousPath string `json:"previousPath"`
	PreviousLine int    `json:"previousLine"`
}

// Blame is a file at a commit with the commit that last changed each line.
type Blame struct {
	Lines  []string     `json:"lines"`
	Blocks []BlameBlock `json:"blocks"`
}

// Worktree is one working copy of a repository.
type Worktree struct {
	Path     string `json:"path"`
	Branch   string `json:"branch"`
	Head     string `json:"head"`
	Main     bool   `json:"main"`
	Locked   bool   `json:"locked"`
	Prunable bool   `json:"prunable"`
	Detached bool   `json:"detached"`
	Bare     bool   `json:"bare"`
}

// Submodule is one submodule of a repository.
type Submodule struct {
	Path        string `json:"path"`
	URL         string `json:"url"`
	Recorded    string `json:"recorded"`
	Current     string `json:"current"`
	Initialized bool   `json:"initialized"`
	Differs     bool   `json:"differs"`
	Dirty       bool   `json:"dirty"`
}

// GitFlowConfiguration is the gitflow.* keys of a repository.
type GitFlowConfiguration struct {
	Initialized bool   `json:"initialized"`
	Production  string `json:"production"`
	Development string `json:"development"`
	Feature     string `json:"feature"`
	Release     string `json:"release"`
	Hotfix      string `json:"hotfix"`
	Support     string `json:"support"`
	VersionTag  string `json:"versionTag"`
}

// GitFlowSuggestion is the likely next git flow step from the current branch.
type GitFlowSuggestion struct {
	Action string `json:"action"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Title  string `json:"title"`
}

// SearchQuery is what the Search view asks for.
type SearchQuery struct {
	Text          string `json:"text"`
	Kind          string `json:"kind"`
	AllBranches   bool   `json:"allBranches"`
	Author        string `json:"author"`
	Since         string `json:"since"`
	Until         string `json:"until"`
	Path          string `json:"path"`
	MatchCase     bool   `json:"matchCase"`
	RegularSyntax bool   `json:"regularSyntax"`
	Limit         int    `json:"limit"`
}

// GitInformation is the Git program Slophaus runs.
type GitInformation struct {
	Path       string `json:"path"`
	Version    string `json:"version"`
	Supported  bool   `json:"supported"`
	LargeFiles bool   `json:"largeFiles"`
	Name       string `json:"name"`
	Email      string `json:"email"`
}
