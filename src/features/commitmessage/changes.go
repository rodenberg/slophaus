package commitmessage

import (
	"context"
	"strings"
	"unicode/utf8"

	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

// describe writes what the model is asked about: recent subjects for style,
// the files changed and the redacted diff.
func (service *Service) describe(ctx context.Context, runner *gitcommand.Runner, amend bool) (string, error) {
	comparison := []string{"-c", "core.quotepath=false", "diff", "--cached", "--no-ext-diff", "--no-textconv", "--no-color"}
	if amend {
		base, err := amendBase(ctx, runner)
		if err != nil {
			return "", err
		}
		comparison = append(comparison, base)
	}
	diff := func(arguments ...string) (string, error) {
		output, err := runner.Run(ctx, append(append([]string{}, comparison...), arguments...)...)
		if err != nil {
			return "", failures.Wrap(failures.KindGitFailed, "could not read the staged changes", err)
		}
		return output, nil
	}

	names, err := diff("--name-status", "-M", "-z")
	if err != nil {
		return "", err
	}
	summary, excluded := service.files(names)
	if summary == "" {
		return "", failures.New(failures.KindInvalidInput, "stage some changes first")
	}

	arguments := []string{"-M", "--src-prefix=a/", "--dst-prefix=b/", "--", ":/"}
	for _, path := range excluded {
		arguments = append(arguments, ":(top,exclude,literal)"+path)
	}
	patch, err := diff(arguments...)
	if err != nil {
		return "", err
	}

	var text strings.Builder
	// A repository without commits has no subjects to follow.
	if subjects, err := runner.Run(ctx, "log", "-10", "--format=%s"); err == nil && strings.TrimSpace(subjects) != "" {
		text.WriteString("Recent commit subjects:\n" + service.redact(strings.TrimSpace(subjects)) + "\n\n")
	}
	text.WriteString("Changed files:\n" + summary + "\nDiff:\n" + shorten(service.redact(patch)))
	return text.String(), nil
}

// files reads "git diff --name-status -z" into one line per file, and returns
// the paths whose contents stay on this machine.
func (service *Service) files(output string) (summary string, excluded []string) {
	fields := strings.Split(output, "\x00")
	var lines strings.Builder
	for index := 0; index+1 < len(fields); {
		status := fields[index]
		count := 1
		// Renames and copies name the old path and the new one.
		if strings.HasPrefix(status, "R") || strings.HasPrefix(status, "C") {
			count = 2
		}
		end := min(index+1+count, len(fields))
		paths := fields[index+1 : end]
		index = end
		lines.WriteString(status[:1] + " " + strings.Join(paths, " -> "))
		for _, path := range paths {
			if service.withheld(path) {
				excluded = append(excluded, paths...)
				lines.WriteString(" (contents withheld)")
				break
			}
		}
		lines.WriteString("\n")
	}
	return lines.String(), excluded
}

// amendBase is what the amended commit is compared with: the parent of HEAD,
// or the empty tree when HEAD is the first commit.
func amendBase(ctx context.Context, runner *gitcommand.Runner) (string, error) {
	if _, err := runner.Run(ctx, "rev-parse", "--verify", "--quiet", "HEAD^"); err == nil {
		return "HEAD^", nil
	}
	tree, err := runner.Run(ctx, "hash-object", "-t", "tree", "--stdin")
	if err != nil {
		return "", failures.Wrap(failures.KindGitFailed, "could not read the last commit", err)
	}
	return strings.TrimSpace(tree), nil
}

// shorten trims each file's diff and then the whole, saying what was cut.
func shorten(patch string) string {
	const separator = "\ndiff --git "
	files := strings.Split(patch, separator)
	for index := range files {
		files[index] = cut(files[index], maximumFileDiff)
	}
	return cut(strings.Join(files, separator), maximumDiff)
}

func cut(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit] + "\n[cut: too long]"
}
