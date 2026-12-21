package domain

// Event names, published on the bus and forwarded to the frontend.
const (
	EventRepositoryChanged     = "repository:changed"
	EventRepositoryListChanged = "repository:list-changed"
	EventOperationStarted      = "operation:started"
	EventOperationProgress     = "operation:progress"
	EventOperationOutput       = "operation:output"
	EventOperationFinished     = "operation:finished"
	EventSequenceChanged       = "sequence:changed"
	EventPromptRequested       = "prompt:requested"
	EventPromptClosed          = "prompt:closed"
	EventFetchFinished         = "fetch:finished"
	EventThemesChanged         = "themes:changed"
)

// RepositoryChangedEvent says which parts of a repository changed.
type RepositoryChangedEvent struct {
	RepositoryID string   `json:"repositoryId"`
	Parts        []string `json:"parts"`
}

// RepositoryListChangedEvent says the repository list changed.
type RepositoryListChangedEvent struct{}

// OperationStartedEvent announces a running operation.
type OperationStartedEvent struct {
	OperationID  string `json:"operationId"`
	RepositoryID string `json:"repositoryId"`
	Title        string `json:"title"`
	Cancellable  bool   `json:"cancellable"`
}

// OperationProgressEvent is a progress line Git reported.
type OperationProgressEvent struct {
	OperationID string `json:"operationId"`
	Phase       string `json:"phase"`
	Percent     int    `json:"percent"`
	Detail      string `json:"detail"`
}

// OperationOutputEvent is a line of output.
type OperationOutputEvent struct {
	OperationID string `json:"operationId"`
	Text        string `json:"text"`
}

// OperationFinishedEvent announces how an operation ended.
type OperationFinishedEvent struct {
	OperationID  string          `json:"operationId"`
	RepositoryID string          `json:"repositoryId"`
	Title        string          `json:"title"`
	Result       OperationResult `json:"result"`
	Message      string          `json:"message"`
	Milliseconds int64           `json:"milliseconds"`
}

// SequenceChangedEvent says a merge or rebase started, stopped or ended.
type SequenceChangedEvent struct {
	RepositoryID string    `json:"repositoryId"`
	Sequence     *Sequence `json:"sequence"`
}

// PromptRequestedEvent asks the window to answer a prompt.
type PromptRequestedEvent struct {
	Prompt Prompt `json:"prompt"`
}

// PromptClosedEvent says a prompt was answered, cancelled or timed out.
type PromptClosedEvent struct {
	PromptID string `json:"promptId"`
}

// FetchFinishedEvent says a background fetch ended.
type FetchFinishedEvent struct {
	RepositoryID string         `json:"repositoryId"`
	NewCommits   map[string]int `json:"newCommits"`
	Error        string         `json:"error"`
	FetchedAt    int64          `json:"fetchedAt"`
}

// ThemesChangedEvent says the theme list changed.
type ThemesChangedEvent struct{}
