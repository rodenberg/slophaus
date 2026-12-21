// Package blame tells which commit last changed each line of a file at any
// commit, with whitespace and moved-line options (F-BLAME).
package blame

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

// Git is the part of the operations queue this feature uses.
type Git interface {
	Reader(repositoryID string) (*gitcommand.Runner, error)
}

// Service is the frontend facade of blame.
type Service struct {
	git Git
}

// NewService returns the blame service.
func NewService(git Git) *Service {
	return &Service{git: git}
}

// Options are the blame options of section 6.23.
type Options struct {
	IgnoreWhitespace bool `json:"ignoreWhitespace"`
	DetectMoves      bool `json:"detectMoves"`
	IgnoreRevisions  bool `json:"ignoreRevisions"`
}

// Blame returns the lines of a file at a commit and the blocks of lines
// each commit last changed.
func (service *Service) Blame(ctx context.Context, repositoryID string, path string, commit string, options Options) (domain.Blame, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.Blame{}, err
	}
	arguments := []string{"blame", "--porcelain"}
	if options.IgnoreWhitespace {
		arguments = append(arguments, "-w")
	}
	if options.DetectMoves {
		arguments = append(arguments, "-M", "-C")
	}
	if options.IgnoreRevisions {
		file := filepath.Join(runner.WorkingDirectory(), ".git-blame-ignore-revs")
		if _, err := os.Stat(file); err == nil {
			arguments = append(arguments, "--ignore-revs-file", file)
		}
	}
	if commit != "" {
		arguments = append(arguments, commit)
	}
	output, err := runner.Run(ctx, append(arguments, "--", path)...)
	if err != nil {
		if commandError, ok := gitcommand.AsCommandError(err); ok {
			return domain.Blame{}, failures.Wrap(failures.KindGitFailed, "could not blame "+path+": "+commandError.Reason(), err)
		}
		return domain.Blame{}, err
	}
	return Parse(output), nil
}

// Parse reads `git blame --porcelain` into lines and blocks.
func Parse(output string) domain.Blame {
	type commitInformation struct {
		author       string
		authoredAt   int64
		subject      string
		previousPath string
		previousLine int
	}
	known := map[string]*commitInformation{}
	blame := domain.Blame{Lines: []string{}, Blocks: []domain.BlameBlock{}}
	var current *commitInformation
	var hash string
	var finalLine int
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "\t") {
			blame.Lines = append(blame.Lines, line[1:])
			information := known[hash]
			last := len(blame.Blocks) - 1
			if last >= 0 && blame.Blocks[last].Commit == hash && blame.Blocks[last].StartLine+blame.Blocks[last].LineCount == finalLine {
				blame.Blocks[last].LineCount++
				continue
			}
			blame.Blocks = append(blame.Blocks, domain.BlameBlock{
				Commit: hash, Author: information.author, AuthoredAt: information.authoredAt, Subject: information.subject,
				StartLine: finalLine, LineCount: 1, PreviousPath: information.previousPath, PreviousLine: information.previousLine,
			})
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 3 && len(fields[0]) == 40 && isNumber(fields[1]) && isNumber(fields[2]) {
			hash = fields[0]
			finalLine, _ = strconv.Atoi(fields[2])
			current = known[hash]
			if current == nil {
				current = &commitInformation{}
				known[hash] = current
			}
			continue
		}
		if current == nil {
			continue
		}
		key, value, _ := strings.Cut(line, " ")
		switch key {
		case "author":
			current.author = value
		case "author-time":
			current.authoredAt, _ = strconv.ParseInt(value, 10, 64)
		case "summary":
			current.subject = value
		case "previous":
			previous, path, _ := strings.Cut(value, " ")
			current.previousPath = path
			_ = previous
		}
	}
	return blame
}

func isNumber(text string) bool {
	_, err := strconv.Atoi(text)
	return err == nil
}

// PreviousRevision returns the parent of a commit, for "blame the previous
// version".
func (service *Service) PreviousRevision(ctx context.Context, repositoryID string, commit string) (string, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return "", err
	}
	output, err := runner.Run(ctx, "rev-parse", "--verify", "--quiet", commit+"^")
	if err != nil {
		return "", failures.New(failures.KindNotFound, "this commit has no parent")
	}
	return strings.TrimSpace(output), nil
}
