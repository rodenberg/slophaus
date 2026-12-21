package repositories

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

const (
	cloneInactivityTimeout = 120 * time.Second
	checkAddressTimeout    = 20 * time.Second
)

var progressPattern = regexp.MustCompile(`^(?:remote: )?([A-Za-z ]+):\s+(\d+)%(.*)$`)

// CloneOptions describes a clone (mockup 11).
type CloneOptions struct {
	URL         string `json:"url"`
	Destination string `json:"destination"`
	Name        string `json:"name"`
	GroupID     string `json:"groupId"`
	Branch      string `json:"branch"`
	Depth       int    `json:"depth"`
	Submodules  bool   `json:"submodules"`
	LargeFiles  bool   `json:"largeFiles"`
	NoCheckout  bool   `json:"noCheckout"`
}

func (options CloneOptions) target() string {
	name := strings.TrimSpace(options.Name)
	if name == "" {
		name = nameFromAddress(options.URL)
	}
	return filepath.Join(expandHome(strings.TrimSpace(options.Destination)), name)
}

// nameFromAddress returns the folder git would make for an address.
func nameFromAddress(address string) string {
	address = strings.TrimRight(strings.TrimSpace(address), "/")
	address = strings.TrimSuffix(address, ".git")
	if index := strings.LastIndexAny(address, "/:"); index >= 0 {
		address = address[index+1:]
	}
	if address == "" {
		return "repository"
	}
	return address
}

// PlanClone returns the command Clone will run, for the preview.
func (service *Service) PlanClone(options CloneOptions) []domain.PlannedCommand {
	return []domain.PlannedCommand{{Arguments: cloneArguments(options), Network: true}}
}

func cloneArguments(options CloneOptions) []string {
	arguments := []string{"clone", "--progress"}
	if options.Branch != "" {
		arguments = append(arguments, "--branch", options.Branch)
	}
	if options.Depth > 0 {
		arguments = append(arguments, "--depth", strconv.Itoa(options.Depth))
	}
	if options.Submodules {
		arguments = append(arguments, "--recurse-submodules")
	}
	if options.NoCheckout {
		arguments = append(arguments, "--no-checkout")
	}
	return append(arguments, "--", strings.TrimSpace(options.URL), options.target())
}

// clones holds the cancel functions of running clones, by operation.
var clones sync.Map

// Clone clones a repository with progress events, and adds it to the list.
// A failed or cancelled clone removes the partial folder.
func (service *Service) Clone(ctx context.Context, operationID string, options CloneOptions) (domain.Repository, error) {
	if strings.TrimSpace(options.URL) == "" || strings.TrimSpace(options.Destination) == "" {
		return domain.Repository{}, failures.New(failures.KindInvalidInput, "an address and a destination are needed")
	}
	target := options.target()
	if _, err := os.Stat(target); err == nil {
		return domain.Repository{}, failures.New(failures.KindConflict, target+" already exists")
	}
	if operationID == "" {
		operationID = uuid.NewString()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	clones.Store(operationID, cancel)
	defer clones.Delete(operationID)

	title := "Clone " + nameFromAddress(options.URL)
	service.publisher.Publish(domain.EventOperationStarted, domain.OperationStartedEvent{OperationID: operationID, Title: title, Cancellable: true})
	started := time.Now()

	if err := os.MkdirAll(filepath.Dir(target), folderMode); err != nil {
		return domain.Repository{}, failures.Wrap(failures.KindInvalidInput, "could not create "+filepath.Dir(target), err)
	}
	runner := gitcommand.NewRunner(filepath.Dir(target))
	environment := service.prompts()
	if !options.LargeFiles {
		environment = append(environment, "GIT_LFS_SKIP_SMUDGE=1")
	}
	_, err := runner.Execute(ctx, gitcommand.Invocation{
		Arguments:         cloneArguments(options),
		Environment:       environment,
		InactivityTimeout: cloneInactivityTimeout,
		OnLine:            func(line string) { service.publishProgress(operationID, line) },
	})
	finished := domain.OperationFinishedEvent{OperationID: operationID, Title: title, Result: domain.OperationSucceeded, Milliseconds: time.Since(started).Milliseconds()}
	if err != nil {
		_ = os.RemoveAll(target)
		finished.Result = domain.OperationFailed
		if errors.Is(err, context.Canceled) {
			finished.Result = domain.OperationCancelled
		}
		failure := gitFailure("could not clone", err)
		finished.Message = failure.Error()
		service.publisher.Publish(domain.EventOperationFinished, finished)
		return domain.Repository{}, failure
	}
	service.publisher.Publish(domain.EventOperationFinished, finished)
	repository, err := service.register(target, true)
	if err != nil || options.GroupID == "" {
		return repository, err
	}
	return service.SetGroup(repository.ID, options.GroupID)
}

// CancelClone stops a running clone.
func (service *Service) CancelClone(operationID string) {
	if cancel, found := clones.Load(operationID); found {
		cancel.(context.CancelFunc)()
	}
}

func (service *Service) publishProgress(operationID string, line string) {
	if match := progressPattern.FindStringSubmatch(strings.TrimSpace(line)); match != nil {
		percent, _ := strconv.Atoi(match[2])
		service.publisher.Publish(domain.EventOperationProgress, domain.OperationProgressEvent{
			OperationID: operationID, Phase: match[1], Percent: percent, Detail: strings.Trim(match[3], " ,"),
		})
		return
	}
	service.publisher.Publish(domain.EventOperationOutput, domain.OperationOutputEvent{OperationID: operationID, Text: line})
}

// CheckAddress asks the address for its branches and tags without cloning.
// It never prompts: a private repository shows as needing a sign-in.
func (service *Service) CheckAddress(ctx context.Context, address string) domain.AddressCheck {
	ctx, cancel := context.WithTimeout(ctx, checkAddressTimeout)
	defer cancel()
	runner := gitcommand.NewReader(os.TempDir(), false)
	output, err := runner.Run(ctx, "ls-remote", "--symref", "--", strings.TrimSpace(address))
	if err != nil {
		message := "not reachable"
		if commandError, ok := gitcommand.AsCommandError(err); ok && commandError.Reason() != "" {
			message = commandError.Reason()
		}
		return domain.AddressCheck{Message: message}
	}
	check := domain.AddressCheck{Reachable: true}
	for _, line := range strings.Split(output, "\n") {
		switch {
		case strings.HasPrefix(line, "ref: refs/heads/") && strings.HasSuffix(line, "\tHEAD"):
			check.DefaultBranch = strings.TrimSuffix(strings.TrimPrefix(line, "ref: refs/heads/"), "\tHEAD")
		case strings.Contains(line, "\trefs/heads/"):
			check.Branches++
		case strings.Contains(line, "\trefs/tags/") && !strings.HasSuffix(line, "^{}"):
			check.Tags++
		}
	}
	return check
}
