package safety

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"slophaus/src/shared/gitcommand"
)

// A snapshot is a commit with the layout of a stash: its tree is the working
// copy and its second parent holds the index.

// authorship lets a snapshot be made where the user set no name yet.
var authorship = []string{
	"GIT_AUTHOR_NAME=Slophaus", "GIT_AUTHOR_EMAIL=slophaus@localhost",
	"GIT_COMMITTER_NAME=Slophaus", "GIT_COMMITTER_EMAIL=slophaus@localhost",
}

// state is the content of the working copy and of the index, as trees.
type state struct{ workingCopy, index string }

func output(ctx context.Context, runner *gitcommand.Runner, environment []string, arguments ...string) (string, error) {
	result, err := runner.Execute(ctx, gitcommand.Invocation{Arguments: arguments, Environment: environment})
	return strings.TrimSpace(result.Output), err
}

// capture makes a snapshot of the tracked files and of the untracked ones
// named. It returns "" when there is nothing in it that HEAD does not have.
func capture(ctx context.Context, runner *gitcommand.Runner, title string, untracked []string) (string, error) {
	stash, err := output(ctx, runner, nil, "stash", "create", "Slophaus safety: "+title)
	if err != nil {
		if commandError, ok := gitcommand.AsCommandError(err); !ok || !strings.Contains(commandError.Output, "You do not have the initial commit yet") {
			return "", err
		}
		stash = ""
	}
	present := []string{}
	for _, path := range untracked {
		if _, err := os.Lstat(filepath.Join(runner.WorkingDirectory(), path)); err == nil {
			present = append(present, path)
		}
	}
	if len(present) == 0 {
		return stash, nil
	}
	current, err := read(ctx, runner, stash)
	if err != nil {
		return "", err
	}
	// A second index takes the untracked files, so the real one is untouched.
	folder, err := os.MkdirTemp("", "slophaus-safety-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(folder)
	index := []string{"GIT_INDEX_FILE=" + filepath.Join(folder, "index")}
	if _, err := output(ctx, runner, index, "read-tree", current.workingCopy); err != nil {
		return "", err
	}
	if _, err := output(ctx, runner, index, append([]string{"add", "--force", "--"}, gitcommand.LiteralPaths(present)...)...); err != nil {
		return "", err
	}
	if current.workingCopy, err = output(ctx, runner, index, "write-tree"); err != nil {
		return "", err
	}
	return commit(ctx, runner, title, current)
}

// commit stores a state as a snapshot.
func commit(ctx context.Context, runner *gitcommand.Runner, title string, current state) (string, error) {
	head, err := output(ctx, runner, nil, "rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		// Before the first commit, an empty one stands in for HEAD.
		empty, err := emptyTree(ctx, runner)
		if err != nil {
			return "", err
		}
		if head, err = output(ctx, runner, authorship, "commit-tree", empty, "-m", "nothing committed yet"); err != nil {
			return "", err
		}
	}
	index, err := output(ctx, runner, authorship, "commit-tree", current.index, "-p", head, "-m", "index")
	if err != nil {
		return "", err
	}
	return output(ctx, runner, authorship, "commit-tree", current.workingCopy, "-p", head, "-p", index, "-m", "Slophaus safety: "+title)
}

func emptyTree(ctx context.Context, runner *gitcommand.Runner) (string, error) {
	tree, err := runner.RunWithInput(ctx, strings.NewReader(""), "mktree")
	return strings.TrimSpace(tree), err
}

// read returns the state a snapshot holds. An empty snapshot stands for HEAD,
// or for the index before the first commit.
func read(ctx context.Context, runner *gitcommand.Runner, snapshot string) (state, error) {
	if snapshot == "" {
		tree, err := output(ctx, runner, nil, "rev-parse", "--verify", "--quiet", "HEAD^{tree}")
		if err != nil {
			tree, err = output(ctx, runner, nil, "write-tree")
		}
		return state{workingCopy: tree, index: tree}, err
	}
	workingCopy, err := output(ctx, runner, nil, "rev-parse", "--verify", snapshot+"^{tree}")
	if err != nil {
		return state{}, err
	}
	index, err := output(ctx, runner, nil, "rev-parse", "--verify", snapshot+"^2^{tree}")
	return state{workingCopy: workingCopy, index: index}, err
}

// difference returns the patch from one tree to another, whatever the diff
// settings of the user are. It is empty when they are the same.
func difference(ctx context.Context, runner *gitcommand.Runner, from string, to string) (string, error) {
	if from == to {
		return "", nil
	}
	return runner.Run(ctx, "diff-tree", "-r", "-p", "--binary", "--full-index", "--no-renames", "--no-ext-diff", "--no-textconv",
		"--src-prefix=a/", "--dst-prefix=b/", from, to)
}
