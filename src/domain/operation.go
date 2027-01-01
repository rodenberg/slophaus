package domain

import "time"

// PlannedCommand is one git invocation of an operation, shown in the preview
// and the log.
type PlannedCommand struct {
	Arguments   []string `json:"arguments"`
	Note        string   `json:"note"`
	Destructive bool     `json:"destructive"`
	// Input is written to the command's standard input; never shown.
	Input string `json:"-"`
	// Network marks a command that may reach a remote: it gets the prompt
	// helpers and the inactivity timeout.
	Network bool `json:"network"`
	// Environment is added to the command's environment; never shown.
	Environment []string `json:"-"`
}

// OperationResult is how an operation ended.
type OperationResult string

// Operation results.
const (
	OperationRunning   OperationResult = "running"
	OperationSucceeded OperationResult = "succeeded"
	OperationFailed    OperationResult = "failed"
	OperationCancelled OperationResult = "cancelled"
)

// CommandRecord is one command that ran, kept in the activity log.
type CommandRecord struct {
	Arguments    []string `json:"arguments"`
	ExitCode     int      `json:"exitCode"`
	Milliseconds int64    `json:"milliseconds"`
	Output       string   `json:"output"`
}

// Operation is one user action that ran one or more git commands.
type Operation struct {
	ID           string          `json:"id"`
	RepositoryID string          `json:"repositoryId"`
	Kind         string          `json:"kind"`
	Title        string          `json:"title"`
	StartedAt    time.Time       `json:"startedAt"`
	FinishedAt   time.Time       `json:"finishedAt"`
	Result       OperationResult `json:"result"`
	Message      string          `json:"message"`
	Commands     []CommandRecord `json:"commands"`
}

// Repository parts an operation can change; the frontend reloads only those.
const (
	PartWorkingCopy   = "workingCopy"
	PartReferences    = "references"
	PartHead          = "head"
	PartStashes       = "stashes"
	PartConfiguration = "configuration"
)

// OperationRequest asks the operations queue to run git commands in a
// repository under its write lock.
type OperationRequest struct {
	RepositoryID string
	Kind         string
	Title        string
	Commands     []PlannedCommand
	// Changes lists the repository parts to announce as changed afterwards.
	Changes []string
	// Perform, when set, runs instead of the commands in order. It gets a
	// function that runs one command and logs it.
	Perform func(run func(PlannedCommand) (string, error)) error
}

// Outcome is what a write method returns: the commands it planned, and the
// operation that ran unless only a preview was asked for.
type Outcome struct {
	Planned   []PlannedCommand `json:"planned"`
	Preview   bool             `json:"preview"`
	Operation *Operation       `json:"operation"`
}

// SafetyEntry is something that can be undone: a safety stash or a deleted
// reference.
type SafetyEntry struct {
	ID           string    `json:"id"`
	RepositoryID string    `json:"repositoryId"`
	OperationID  string    `json:"operationId"`
	Kind         string    `json:"kind"`
	Name         string    `json:"name"`
	Object       string    `json:"object"`
	CreatedAt    time.Time `json:"createdAt"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

// Safety entry kinds.
const (
	SafetyStash     = "stash"
	SafetyReset     = "reset"
	SafetyBranch    = "branch"
	SafetyTag       = "tag"
	SafetyStashDrop = "stash_drop"
)

// Prompt kinds.
const (
	PromptUsername   = "username"
	PromptPassword   = "password"
	PromptPassphrase = "passphrase"
	PromptHostKey    = "hostKey"
	PromptConfirm    = "confirm"
)

// Prompt is a question Git asked that the window answers.
type Prompt struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Question string `json:"question"`
	Host     string `json:"host"`
	Username string `json:"username"`
	Secret   bool   `json:"secret"`
}

// PromptAnswer is what the window answered.
type PromptAnswer struct {
	Value     string `json:"value"`
	Cancelled bool   `json:"cancelled"`
	Remember  bool   `json:"remember"`
}

// CustomAction is a user script shown in menus, the palette and the toolbar.
type CustomAction struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Targets     []string `json:"targets"`
	Script      string   `json:"script"`
	Interpreter string   `json:"interpreter"`
	Shortcut    string   `json:"shortcut"`
	Output      string   `json:"output"`
	InMenu      bool     `json:"inMenu"`
	InToolbar   bool     `json:"inToolbar"`
	Confirm     bool     `json:"confirm"`
	Refresh     bool     `json:"refresh"`
}

// CustomActionContext is the selection a custom action runs on.
type CustomActionContext struct {
	RepositoryID string            `json:"repositoryId"`
	Commit       string            `json:"commit"`
	Branch       string            `json:"branch"`
	Tag          string            `json:"tag"`
	File         string            `json:"file"`
	Remote       string            `json:"remote"`
	Answers      map[string]string `json:"answers"`
}

// CustomActionResult is the output of a custom action.
type CustomActionResult struct {
	ExitCode int    `json:"exitCode"`
	Output   string `json:"output"`
}
