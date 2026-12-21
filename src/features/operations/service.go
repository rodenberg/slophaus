// Package operations runs every git command that changes a repository: one
// writing operation at a time per repository, each logged with its commands,
// output and result, with progress events and cancellation (sections 6.32
// and 10.3).
package operations

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"slophaus/src/domain"
	"slophaus/src/shared/eventbus"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
	"slophaus/src/shared/pathidentity"
)

const (
	defaultNetworkTimeout = 60 * time.Second
	maximumLoggedOutput   = 64 * 1024
	defaultLogLimit       = 200
)

// Locator finds the folder of a registered repository.
type Locator interface {
	Locate(repositoryID string) (path string, trusted bool, err error)
}

// Configuration gives the settings the queue needs.
type Configuration interface {
	// NetworkTimeout ends a network command after this long without output.
	NetworkTimeout() time.Duration
	// PromptEnvironment lets git and ssh ask questions through the window.
	PromptEnvironment() []string
}

// Queue runs operations and keeps the activity log. Features reach it
// through ports; the frontend through Service.
type Queue struct {
	store         *Store
	locator       Locator
	configuration Configuration
	publisher     eventbus.Publisher

	mutex    sync.Mutex
	locks    map[string]*sync.Mutex
	running  map[string]runningOperation
	requests map[string]domain.OperationRequest
}

type runningOperation struct {
	operation domain.Operation
	cancel    context.CancelFunc
}

// NewQueue returns the queue.
func NewQueue(store *Store, locator Locator, configuration Configuration, publisher eventbus.Publisher) *Queue {
	store.markInterrupted()
	return &Queue{
		store: store, locator: locator, configuration: configuration, publisher: publisher,
		locks: map[string]*sync.Mutex{}, running: map[string]runningOperation{}, requests: map[string]domain.OperationRequest{},
	}
}

// Path returns the folder of a repository.
func (queue *Queue) Path(repositoryID string) (string, error) {
	path, _, err := queue.locator.Locate(repositoryID)
	return path, err
}

// Reader returns a read-only runner for a repository.
func (queue *Queue) Reader(repositoryID string) (*gitcommand.Runner, error) {
	path, trusted, err := queue.locator.Locate(repositoryID)
	if err != nil {
		return nil, err
	}
	return gitcommand.NewReader(path, trusted), nil
}

// Read runs a read-only git command in a repository. It never takes the
// write lock and never touches the index lock.
func (queue *Queue) Read(ctx context.Context, repositoryID string, arguments ...string) (string, error) {
	runner, err := queue.Reader(repositoryID)
	if err != nil {
		return "", err
	}
	return runner.Run(ctx, arguments...)
}

func (queue *Queue) lockFor(path string) *sync.Mutex {
	queue.mutex.Lock()
	defer queue.mutex.Unlock()
	key := pathidentity.Key(path)
	lock, found := queue.locks[key]
	if !found {
		lock = &sync.Mutex{}
		queue.locks[key] = lock
	}
	return lock
}

// Execute runs an operation under the repository's write lock and returns it
// with its log. A failure is returned as a typed failure.
func (queue *Queue) Execute(ctx context.Context, request domain.OperationRequest) (domain.Operation, error) {
	path, _, err := queue.locator.Locate(request.RepositoryID)
	if err != nil {
		return domain.Operation{}, err
	}
	operation := domain.Operation{
		ID: uuid.NewString(), RepositoryID: request.RepositoryID, Kind: request.Kind, Title: request.Title,
		StartedAt: time.Now(), Result: domain.OperationRunning, Commands: []domain.CommandRecord{},
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	queue.track(operation, cancel, request)
	defer queue.untrack(operation.ID)
	_ = queue.store.insert(operation)
	queue.publisher.Publish(domain.EventOperationStarted, domain.OperationStartedEvent{
		OperationID: operation.ID, RepositoryID: request.RepositoryID, Title: request.Title, Cancellable: true,
	})

	lock := queue.lockFor(path)
	lock.Lock()
	runErr := queue.perform(ctx, path, &operation, request)
	lock.Unlock()

	operation.FinishedAt = time.Now()
	var failure *failures.Failure
	switch {
	case runErr == nil:
		operation.Result = domain.OperationSucceeded
	case errors.Is(runErr, context.Canceled) || failures.Is(runErr, failures.KindCancelled):
		operation.Result = domain.OperationCancelled
		failure = Classify(runErr, request.Title)
	default:
		operation.Result = domain.OperationFailed
		failure = Classify(runErr, request.Title)
	}
	if failure != nil {
		operation.Message = MaskSecrets(failure.Message)
	}
	_ = queue.store.finish(operation)
	queue.publisher.Publish(domain.EventOperationFinished, domain.OperationFinishedEvent{
		OperationID: operation.ID, RepositoryID: request.RepositoryID, Title: request.Title,
		Result: operation.Result, Message: operation.Message, Milliseconds: operation.FinishedAt.Sub(operation.StartedAt).Milliseconds(),
	})
	changes := request.Changes
	if len(changes) == 0 {
		changes = []string{domain.PartWorkingCopy, domain.PartReferences, domain.PartHead, domain.PartStashes}
	}
	queue.publisher.Publish(domain.EventRepositoryChanged, domain.RepositoryChangedEvent{RepositoryID: request.RepositoryID, Parts: changes})
	if failure != nil {
		return operation, failure
	}
	return operation, nil
}

func (queue *Queue) perform(ctx context.Context, path string, operation *domain.Operation, request domain.OperationRequest) error {
	run := func(command domain.PlannedCommand) (string, error) {
		return queue.runCommand(ctx, path, operation, command)
	}
	if request.Perform != nil {
		return request.Perform(run)
	}
	for _, command := range request.Commands {
		if _, err := run(command); err != nil {
			return err
		}
	}
	return nil
}

func (queue *Queue) runCommand(ctx context.Context, path string, operation *domain.Operation, command domain.PlannedCommand) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	runner := gitcommand.NewRunner(path)
	invocation := gitcommand.Invocation{
		Arguments:   command.Arguments,
		Environment: command.Environment,
		OnLine:      func(line string) { queue.publishLine(operation.ID, line) },
	}
	if command.Input != "" {
		invocation.Input = strings.NewReader(command.Input)
	}
	if command.Network {
		invocation.Environment = append(append([]string{}, queue.configuration.PromptEnvironment()...), command.Environment...)
		invocation.InactivityTimeout = queue.configuration.NetworkTimeout()
	}
	result, err := runner.Execute(ctx, invocation)
	output := strings.TrimSpace(result.ErrorOutput + "\n" + result.Output)
	if len(output) > maximumLoggedOutput {
		output = output[:maximumLoggedOutput] + "\n[output cut]"
	}
	operation.Commands = append(operation.Commands, domain.CommandRecord{
		Arguments: maskAll(command.Arguments), ExitCode: result.ExitCode, Milliseconds: result.Milliseconds, Output: MaskSecrets(output),
	})
	return result.Output, err
}

func (queue *Queue) publishLine(operationID string, line string) {
	if phase, percent, detail, ok := parseProgress(line); ok {
		queue.publisher.Publish(domain.EventOperationProgress, domain.OperationProgressEvent{OperationID: operationID, Phase: phase, Percent: percent, Detail: detail})
		return
	}
	queue.publisher.Publish(domain.EventOperationOutput, domain.OperationOutputEvent{OperationID: operationID, Text: MaskSecrets(line)})
}

func (queue *Queue) track(operation domain.Operation, cancel context.CancelFunc, request domain.OperationRequest) {
	queue.mutex.Lock()
	defer queue.mutex.Unlock()
	queue.running[operation.ID] = runningOperation{operation: operation, cancel: cancel}
	queue.requests[operation.ID] = request
}

func (queue *Queue) untrack(operationID string) {
	queue.mutex.Lock()
	defer queue.mutex.Unlock()
	delete(queue.running, operationID)
}

// Running returns the operations in progress.
func (queue *Queue) Running() []domain.Operation {
	queue.mutex.Lock()
	defer queue.mutex.Unlock()
	operations := []domain.Operation{}
	for _, running := range queue.running {
		operations = append(operations, running.operation)
	}
	return operations
}

// Cancel stops a running operation; git and the programs it started end.
func (queue *Queue) Cancel(operationID string) {
	queue.mutex.Lock()
	running, found := queue.running[operationID]
	queue.mutex.Unlock()
	if found {
		running.cancel()
	}
}

// Log returns the activity log of a repository, newest first.
func (queue *Queue) Log(repositoryID string, limit int) ([]domain.Operation, error) {
	if limit <= 0 {
		limit = defaultLogLimit
	}
	return queue.store.List(repositoryID, limit)
}

// Retry runs a logged operation of this session again.
func (queue *Queue) Retry(ctx context.Context, operationID string) (domain.Operation, error) {
	queue.mutex.Lock()
	request, found := queue.requests[operationID]
	queue.mutex.Unlock()
	if !found {
		return domain.Operation{}, failures.New(failures.KindNotFound, "this operation can no longer be retried")
	}
	return queue.Execute(ctx, request)
}

// ClearLog empties the activity log of a repository.
func (queue *Queue) ClearLog(repositoryID string) error {
	return queue.store.Clear(repositoryID)
}

// Service is the frontend facade of the queue.
type Service struct {
	queue *Queue
}

// NewService returns the facade.
func NewService(queue *Queue) *Service {
	return &Service{queue: queue}
}

// Running returns the operations in progress.
func (service *Service) Running() []domain.Operation { return service.queue.Running() }

// Cancel stops a running operation.
func (service *Service) Cancel(operationID string) { service.queue.Cancel(operationID) }

// Log returns the activity log of a repository, newest first.
func (service *Service) Log(repositoryID string, limit int) ([]domain.Operation, error) {
	return service.queue.Log(repositoryID, limit)
}

// Retry runs a logged operation of this session again.
func (service *Service) Retry(ctx context.Context, operationID string) (domain.Operation, error) {
	return service.queue.Retry(ctx, operationID)
}

// ClearLog empties the activity log of a repository.
func (service *Service) ClearLog(repositoryID string) error {
	return service.queue.ClearLog(repositoryID)
}

// Submit runs a request, or with preview only returns its planned commands.
// Requests with a Perform function list their commands for the preview too.
func (queue *Queue) Submit(ctx context.Context, request domain.OperationRequest, preview bool) (domain.Outcome, error) {
	outcome := domain.Outcome{Planned: request.Commands, Preview: preview}
	if outcome.Planned == nil {
		outcome.Planned = []domain.PlannedCommand{}
	}
	if preview {
		return outcome, nil
	}
	operation, err := queue.Execute(ctx, request)
	outcome.Operation = &operation
	return outcome, err
}
