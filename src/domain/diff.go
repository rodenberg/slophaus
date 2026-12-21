package domain

// FileChangeStatus tells how a file differs from the base.
type FileChangeStatus string

// File change statuses.
const (
	FileChangeStatusAdded     FileChangeStatus = "added"
	FileChangeStatusModified  FileChangeStatus = "modified"
	FileChangeStatusDeleted   FileChangeStatus = "deleted"
	FileChangeStatusRenamed   FileChangeStatus = "renamed"
	FileChangeStatusUntracked FileChangeStatus = "untracked"
)

// DiffLineKind tells whether a diff line is unchanged, added or removed.
type DiffLineKind string

// Diff line kinds.
const (
	DiffLineKindContext  DiffLineKind = "context"
	DiffLineKindAddition DiffLineKind = "addition"
	DiffLineKindDeletion DiffLineKind = "deletion"
)

// DiffLine is one line of a hunk. Line numbers are zero when the line does not
// exist on that side.
type DiffLine struct {
	Kind              DiffLineKind `json:"kind"`
	Content           string       `json:"content"`
	OldNumber         int          `json:"oldNumber"`
	NewNumber         int          `json:"newNumber"`
	NoNewlineAtEndOld bool         `json:"noNewlineAtEndOld"`
	NoNewlineAtEndNew bool         `json:"noNewlineAtEndNew"`
}

// Hunk is a contiguous block of changes in a file.
type Hunk struct {
	Header   string     `json:"header"`
	OldStart int        `json:"oldStart"`
	OldLines int        `json:"oldLines"`
	NewStart int        `json:"newStart"`
	NewLines int        `json:"newLines"`
	Lines    []DiffLine `json:"lines"`
}

// FileChange is the difference of one file.
type FileChange struct {
	Path         string           `json:"path"`
	PreviousPath string           `json:"previousPath"`
	Status       FileChangeStatus `json:"status"`
	Binary       bool             `json:"binary"`
	// TooLarge marks a file whose diff was not computed until asked.
	TooLarge bool `json:"tooLarge"`
	// Size is the file size in bytes, when known.
	Size int64 `json:"size"`
	// LargeFilePointer is set when the file is a Git LFS pointer.
	LargeFilePointer bool `json:"largeFilePointer"`
	// Submodule marks a submodule pointer change.
	Submodule bool `json:"submodule"`
	// Summary is a one-line description for changes without hunks, such as
	// a mode change or whitespace only.
	Summary   string `json:"summary"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Hunks     []Hunk `json:"hunks"`
}

// CountLines fills Additions and Deletions from the hunks.
func (change *FileChange) CountLines() {
	change.Additions = 0
	change.Deletions = 0
	for _, hunk := range change.Hunks {
		for _, line := range hunk.Lines {
			switch line.Kind {
			case DiffLineKindAddition:
				change.Additions++
			case DiffLineKindDeletion:
				change.Deletions++
			}
		}
	}
}
