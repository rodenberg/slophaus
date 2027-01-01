// Package patches creates patches from the working copy, the index or
// commits, applies them with a check first, and archives commits
// (F-PATCH).
package patches

import (
	"context"
	"strings"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

// Git is the part of the operations queue this feature uses.
type Git interface {
	Reader(repositoryID string) (*gitcommand.Runner, error)
	Submit(ctx context.Context, request domain.OperationRequest, preview bool) (domain.Outcome, error)
}

// Service is the frontend facade of patches.
type Service struct {
	git Git
}

// NewService returns the patches service.
func NewService(git Git) *Service {
	return &Service{git: git}
}

// Create returns a patch: source is "workingCopy", "staged", or a commit
// or range ("a..b") formatted with format-patch.
func (service *Service) Create(ctx context.Context, repositoryID string, source string, paths []string) (string, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return "", err
	}
	var arguments []string
	switch source {
	case "workingCopy":
		arguments = []string{"diff", "--no-ext-diff", "--binary", "HEAD"}
	case "staged":
		arguments = []string{"diff", "--no-ext-diff", "--binary", "--cached"}
	default:
		if strings.Contains(source, "..") {
			arguments = []string{"format-patch", "--stdout", "--binary", source}
		} else {
			arguments = []string{"format-patch", "--stdout", "--binary", "-1", source}
		}
	}
	if len(paths) > 0 {
		arguments = append(append(arguments, "--"), gitcommand.LiteralPaths(paths)...)
	}
	output, err := runner.Run(ctx, arguments...)
	if err != nil {
		return "", failures.Wrap(failures.KindGitFailed, "could not create the patch", err)
	}
	return output, nil
}

// ApplyOptions say where a patch goes: the working copy, the index, or as
// commits (git am).
type ApplyOptions struct {
	Patch  string `json:"patch"`
	Target string `json:"target"`
}

// Check reports whether a patch applies, without applying it.
func (service *Service) Check(ctx context.Context, repositoryID string, options ApplyOptions) (string, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return "", err
	}
	arguments := []string{"apply", "--check"}
	if options.Target == "index" {
		arguments = append(arguments, "--cached")
	}
	if _, err := runner.RunWithInput(ctx, strings.NewReader(options.Patch), append(arguments, "-")...); err != nil {
		if commandError, ok := gitcommand.AsCommandError(err); ok {
			return "", failures.New(failures.KindConflicts, commandError.Reason())
		}
		return "", err
	}
	return "The patch applies cleanly.", nil
}

// Apply applies a patch to the working copy, the index, or as commits.
func (service *Service) Apply(ctx context.Context, repositoryID string, options ApplyOptions) (domain.Outcome, error) {
	var arguments []string
	switch options.Target {
	case "index":
		arguments = []string{"apply", "--cached", "-"}
	case "commits":
		arguments = []string{"am", "--3way"}
	default:
		arguments = []string{"apply", "--3way", "-"}
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "patch", Title: "Apply a patch",
		Commands: []domain.PlannedCommand{{Arguments: arguments, Input: options.Patch}},
	}, false)
}

// Archive writes a commit's files to a zip or tar file.
func (service *Service) Archive(ctx context.Context, repositoryID string, commit string, format string, destination string) (domain.Outcome, error) {
	if format != "zip" && format != "tar" && format != "tar.gz" {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "choose zip, tar or tar.gz")
	}
	if strings.TrimSpace(destination) == "" {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "choose where to save the archive")
	}
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "archive", Title: "Archive " + commit,
		Commands: []domain.PlannedCommand{{Arguments: []string{"archive", "--format=" + format, "--output=" + destination, commit}}},
		Changes:  []string{},
	}, false)
}
