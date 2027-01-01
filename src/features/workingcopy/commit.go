package workingcopy

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

// CommitOptions are the options of the commit box (section 6.7).
type CommitOptions struct {
	Message   string `json:"message"`
	Amend     bool   `json:"amend"`
	SignOff   bool   `json:"signOff"`
	SkipHooks bool   `json:"skipHooks"`
	// Sign is "", "sign" or "noSign"; empty follows Git's configuration.
	Sign       string `json:"sign"`
	Author     string `json:"author"`
	Date       string `json:"date"`
	AllowEmpty bool   `json:"allowEmpty"`
	// Paths, when set, commits only these files (the "no staging" mode).
	Paths []string `json:"paths"`
}

// CommitArguments builds the commit command; the message goes on standard
// input.
func CommitArguments(options CommitOptions) []string {
	arguments := []string{"commit", "--file=-", "--cleanup=strip"}
	if options.Amend {
		arguments = append(arguments, "--amend")
	}
	if options.SignOff {
		arguments = append(arguments, "--signoff")
	}
	if options.SkipHooks {
		arguments = append(arguments, "--no-verify")
	}
	switch options.Sign {
	case "sign":
		arguments = append(arguments, "--gpg-sign")
	case "noSign":
		arguments = append(arguments, "--no-gpg-sign")
	}
	if author := strings.TrimSpace(options.Author); author != "" {
		arguments = append(arguments, "--author="+author)
	}
	if date := strings.TrimSpace(options.Date); date != "" {
		arguments = append(arguments, "--date="+date)
	}
	if options.AllowEmpty {
		arguments = append(arguments, "--allow-empty")
	}
	if len(options.Paths) > 0 {
		arguments = append(append(arguments, "--only", "--"), gitcommand.LiteralPaths(options.Paths)...)
	}
	return arguments
}

// Commit records the staged changes. A failing hook leaves the message in
// place in the window and its output in the failure.
func (service *Service) Commit(ctx context.Context, repositoryID string, options CommitOptions, preview bool) (domain.Outcome, error) {
	if strings.TrimSpace(options.Message) == "" {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "write a commit message first")
	}
	command := domain.PlannedCommand{Arguments: CommitArguments(options), Input: options.Message}
	title := "Commit"
	if options.Amend {
		title = "Amend the last commit"
	}
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	request := domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "commit", Title: title, Commands: []domain.PlannedCommand{command},
		Perform: func(run func(domain.PlannedCommand) (string, error)) error {
			_, err := run(command)
			if err != nil && !options.SkipHooks && hasCommitHooks(ctx, runner) {
				if commandError, ok := gitcommand.AsCommandError(err); ok && !strings.Contains(commandError.Output, "nothing to commit") &&
					!strings.Contains(commandError.Output, "fatal:") {
					return failures.Wrap(failures.KindHookFailed, "a commit hook stopped the commit:\n"+commandError.Output, err)
				}
			}
			return err
		},
	}
	outcome, err := service.git.Submit(ctx, request, preview)
	if err == nil && !preview {
		service.rememberMessage(repositoryID, strings.TrimSpace(options.Message))
	}
	return outcome, err
}

// hasCommitHooks reports whether a pre-commit or commit-msg hook is set up.
func hasCommitHooks(ctx context.Context, runner *gitcommand.Runner) bool {
	output, err := runner.Run(ctx, "rev-parse", "--git-path", "hooks")
	if err != nil {
		return false
	}
	directory := strings.TrimSpace(output)
	if !filepath.IsAbs(directory) {
		directory = filepath.Join(runner.WorkingDirectory(), directory)
	}
	for _, name := range []string{"pre-commit", "commit-msg", "prepare-commit-msg"} {
		if information, err := os.Stat(filepath.Join(directory, name)); err == nil && information.Mode()&0o111 != 0 {
			return true
		}
	}
	return false
}

// LastCommitMessage returns the message of HEAD, for amending.
func (service *Service) LastCommitMessage(ctx context.Context, repositoryID string) (string, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return "", err
	}
	output, err := runner.Run(ctx, "log", "-1", "--format=%B")
	if err != nil {
		return "", failures.New(failures.KindUnbornBranch, "there is no commit to amend yet")
	}
	return strings.TrimRight(output, "\n"), nil
}

// LastCommitPushed reports whether HEAD is already on a remote branch, so
// amending it would need a force push.
func (service *Service) LastCommitPushed(ctx context.Context, repositoryID string) bool {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return false
	}
	output, err := runner.Run(ctx, "branch", "--remotes", "--contains", "HEAD")
	return err == nil && strings.TrimSpace(output) != ""
}

// Template returns the commit template: Git's commit.template, else the
// one Slophaus keeps.
func (service *Service) Template(ctx context.Context, repositoryID string, applicationTemplate string) string {
	runner, err := service.git.Reader(repositoryID)
	if err == nil {
		if output, err := runner.Run(ctx, "config", "--path", "--get", "commit.template"); err == nil {
			path := strings.TrimSpace(output)
			if !filepath.IsAbs(path) {
				path = filepath.Join(runner.WorkingDirectory(), path)
			}
			if content, err := os.ReadFile(path); err == nil {
				return string(content)
			}
		}
	}
	if content, err := os.ReadFile(applicationTemplate); err == nil {
		return string(content)
	}
	return ""
}

// Identity is the author a commit will have.
type Identity struct {
	Name       string `json:"name"`
	Email      string `json:"email"`
	SigningKey string `json:"signingKey"`
	Signs      bool   `json:"signs"`
	Format     string `json:"format"`
}

// Identity returns the name, email and signing setup a commit will use.
func (service *Service) Identity(ctx context.Context, repositoryID string) Identity {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return Identity{}
	}
	read := func(key string) string {
		output, _ := runner.Run(ctx, "config", "--get", key)
		return strings.TrimSpace(output)
	}
	format := read("gpg.format")
	if format == "" {
		format = "openpgp"
	}
	return Identity{Name: read("user.name"), Email: read("user.email"), SigningKey: read("user.signingKey"),
		Signs: read("commit.gpgSign") == "true", Format: format}
}
