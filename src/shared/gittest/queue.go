package gittest

import (
	"context"
	"strings"

	"slophaus/src/domain"
	"slophaus/src/shared/gitcommand"
)

// Queue runs operation requests directly in one repository, standing in for
// the operations queue in feature tests.
type Queue struct {
	Directory string
	// Ran collects the arguments of every command run.
	Ran [][]string
}

// Path returns the repository folder.
func (queue *Queue) Path(string) (string, error) { return queue.Directory, nil }

// Reader returns a read-only runner on the repository.
func (queue *Queue) Reader(string) (*gitcommand.Runner, error) {
	return gitcommand.NewReader(queue.Directory, true), nil
}

// Submit runs the request's commands, or its Perform function.
func (queue *Queue) Submit(ctx context.Context, request domain.OperationRequest, preview bool) (domain.Outcome, error) {
	outcome := domain.Outcome{Planned: request.Commands, Preview: preview}
	if preview {
		return outcome, nil
	}
	operation, err := queue.Execute(ctx, request)
	outcome.Operation = &operation
	return outcome, err
}

// Execute runs the request.
func (queue *Queue) Execute(ctx context.Context, request domain.OperationRequest) (domain.Operation, error) {
	runner := gitcommand.NewRunner(queue.Directory)
	run := func(command domain.PlannedCommand) (string, error) {
		queue.Ran = append(queue.Ran, command.Arguments)
		invocation := gitcommand.Invocation{Arguments: command.Arguments, Environment: command.Environment}
		if command.Input != "" {
			invocation.Input = strings.NewReader(command.Input)
		}
		result, err := runner.Execute(ctx, invocation)
		return result.Output, err
	}
	operation := domain.Operation{Title: request.Title, Result: domain.OperationSucceeded}
	var err error
	if request.Perform != nil {
		err = request.Perform(run)
	} else {
		for _, command := range request.Commands {
			if _, err = run(command); err != nil {
				break
			}
		}
	}
	if err != nil {
		operation.Result = domain.OperationFailed
	}
	return operation, err
}

// Settings answers every preference with its value in a map, or zero.
type Settings map[string]string

// Int reads a number.
func (settings Settings) Int(_ string, key string) int {
	value := 0
	for _, digit := range settings[key] {
		value = value*10 + int(digit-'0')
	}
	return value
}

// Bool reads a boolean.
func (settings Settings) Bool(_ string, key string) bool { return settings[key] == "true" }

// List reads a comma separated list.
func (settings Settings) List(_ string, key string) []string {
	items := []string{}
	for _, item := range strings.Split(settings[key], ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

// NoSafety records nothing.
type NoSafety struct{ Snapshots int }

// Snapshot counts the calls.
func (safety *NoSafety) Snapshot(context.Context, string, string, ...string) (string, error) {
	safety.Snapshots++
	return "", nil
}

// SnapshotReset counts the calls too.
func (safety *NoSafety) SnapshotReset(context.Context, string, string) (string, error) {
	safety.Snapshots++
	return "", nil
}

// Seal does nothing.
func (safety *NoSafety) Seal(context.Context, string) {}

// Record does nothing.
func (safety *NoSafety) Record(string, string, string, string) error { return nil }

// ForRepository reads a text preference.
func (settings Settings) ForRepository(_ string, key string) string { return settings[key] }
