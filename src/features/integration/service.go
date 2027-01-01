// Package integration merges, rebases (plain and interactive), cherry-picks,
// reverts and resets, and drives an unfinished sequence with Continue, Skip
// and Abort (F-MERGE, F-REBASE, F-IREBASE, F-PICK, section 10.7).
package integration

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
	"slophaus/src/shared/gitsequence"
)

// Git is the part of the operations queue this feature uses.
type Git interface {
	Reader(repositoryID string) (*gitcommand.Runner, error)
	Submit(ctx context.Context, request domain.OperationRequest, preview bool) (domain.Outcome, error)
}

// Safety keeps what a hard reset removes.
type Safety interface {
	SnapshotReset(ctx context.Context, repositoryID string, title string) (string, error)
	Seal(ctx context.Context, id string)
}

// Service is the frontend facade of integration.
type Service struct {
	git    Git
	safety Safety
	// editor is the command git runs as its editors: the Slophaus binary.
	editor string
}

// NewService returns the integration service. editor is the program git
// runs as its sequence and message editor.
func NewService(git Git, safety Safety, editor string) *Service {
	return &Service{git: git, safety: safety, editor: editor}
}

func gitFailure(message string, err error) error {
	if commandError, ok := gitcommand.AsCommandError(err); ok {
		return failures.Wrap(failures.KindGitFailed, message+": "+commandError.Reason(), err)
	}
	return failures.Wrap(failures.KindGitFailed, message, err)
}

func quote(path string) string {
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

func gitDirectory(ctx context.Context, runner *gitcommand.Runner) (string, error) {
	output, err := runner.Run(ctx, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", gitFailure("could not find the git folder", err)
	}
	return strings.TrimSpace(output), nil
}

// editorEnvironment makes git use the Slophaus editors with the files of
// the rebase directory, or accept every message as it is when there is none.
func (service *Service) editorEnvironment(gitDirectoryPath string) []string {
	directory := rebaseDirectory(gitDirectoryPath)
	if _, err := os.Stat(directory); err != nil || service.editor == "" {
		return []string{"GIT_EDITOR=true"}
	}
	return []string{
		"GIT_EDITOR=" + service.editor + " " + MessageEditorArgument,
		rebaseDirectoryVariable + "=" + directory,
		gitDirectoryVariable + "=" + gitDirectoryPath,
	}
}

// Sequence returns the unfinished operation, or nil.
func (service *Service) Sequence(ctx context.Context, repositoryID string) (*domain.Sequence, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return nil, err
	}
	directory, err := gitDirectory(ctx, runner)
	if err != nil {
		return nil, err
	}
	return gitsequence.Read(directory), nil
}

// MergePlan is what the merge dialog shows before anything runs.
type MergePlan struct {
	Commits        int      `json:"commits"`
	Files          []string `json:"files"`
	CanFastForward bool     `json:"canFastForward"`
	UpToDate       bool     `json:"upToDate"`
}

// PlanMerge tells what merging a source into HEAD would bring.
func (service *Service) PlanMerge(ctx context.Context, repositoryID string, source string) (MergePlan, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return MergePlan{}, err
	}
	plan := MergePlan{Files: []string{}}
	count, err := runner.Run(ctx, "rev-list", "--count", "HEAD.."+source)
	if err != nil {
		return MergePlan{}, gitFailure("could not compare with "+source, err)
	}
	plan.Commits, _ = strconv.Atoi(strings.TrimSpace(count))
	plan.UpToDate = plan.Commits == 0
	if base, err := runner.Run(ctx, "merge-base", "HEAD", source); err == nil {
		head, _ := runner.Run(ctx, "rev-parse", "HEAD")
		plan.CanFastForward = strings.TrimSpace(base) == strings.TrimSpace(head)
	}
	if files, err := runner.Run(ctx, "diff", "--name-only", "-z", "HEAD..."+source); err == nil {
		for _, file := range strings.Split(files, "\x00") {
			if file != "" {
				plan.Files = append(plan.Files, file)
			}
		}
	}
	return plan, nil
}

// MergeOptions are the options of the merge dialog.
type MergeOptions struct {
	Source string `json:"source"`
	// Mode is fastForward (when possible), noFastForward, fastForwardOnly or squash.
	Mode     string `json:"mode"`
	NoCommit bool   `json:"noCommit"`
	Message  string `json:"message"`
}

// Merge merges a branch or commit into HEAD. Conflicts leave a sequence.
func (service *Service) Merge(ctx context.Context, repositoryID string, options MergeOptions, preview bool) (domain.Outcome, error) {
	if strings.TrimSpace(options.Source) == "" {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "choose what to merge")
	}
	arguments := []string{"merge", "--no-edit"}
	switch options.Mode {
	case "noFastForward":
		arguments = append(arguments, "--no-ff")
	case "fastForwardOnly":
		arguments = append(arguments, "--ff-only")
	case "squash":
		arguments = append(arguments, "--squash")
	}
	if options.NoCommit && options.Mode != "squash" {
		arguments = append(arguments, "--no-commit")
	}
	if message := strings.TrimSpace(options.Message); message != "" {
		arguments = append(arguments, "--message="+message)
	}
	arguments = append(arguments, options.Source)
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "merge", Title: "Merge " + options.Source,
		Commands: []domain.PlannedCommand{{Arguments: arguments, Environment: []string{"GIT_EDITOR=true"}}},
	}, preview)
}

// RebasePlan is what the rebase dialog shows before anything runs.
type RebasePlan struct {
	Commits int `json:"commits"`
	// Pushed counts the commits to rewrite that are already on a remote.
	Pushed int `json:"pushed"`
}

// PlanRebase counts the commits a rebase onto a reference rewrites, and
// those of them already pushed.
func (service *Service) PlanRebase(ctx context.Context, repositoryID string, onto string) (RebasePlan, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return RebasePlan{}, err
	}
	total, err := runner.Run(ctx, "rev-list", "--count", onto+"..HEAD")
	if err != nil {
		return RebasePlan{}, gitFailure("could not compare with "+onto, err)
	}
	local, _ := runner.Run(ctx, "rev-list", "--count", onto+"..HEAD", "--not", "--remotes")
	plan := RebasePlan{}
	plan.Commits, _ = strconv.Atoi(strings.TrimSpace(total))
	unpushed, _ := strconv.Atoi(strings.TrimSpace(local))
	plan.Pushed = plan.Commits - unpushed
	return plan, nil
}

// RebaseOptions are the options of the rebase dialog.
type RebaseOptions struct {
	Onto         string `json:"onto"`
	Autostash    bool   `json:"autostash"`
	RebaseMerges bool   `json:"rebaseMerges"`
	UpdateRefs   bool   `json:"updateRefs"`
}

func rebaseFlags(autostash bool, rebaseMerges bool, updateRefs bool) []string {
	flags := []string{}
	if autostash {
		flags = append(flags, "--autostash")
	}
	if rebaseMerges {
		flags = append(flags, "--rebase-merges")
	}
	if updateRefs {
		flags = append(flags, "--update-refs")
	}
	return flags
}

// Rebase replays the current branch onto a branch or commit.
func (service *Service) Rebase(ctx context.Context, repositoryID string, options RebaseOptions, preview bool) (domain.Outcome, error) {
	if strings.TrimSpace(options.Onto) == "" {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "choose what to rebase onto")
	}
	arguments := append(append([]string{"rebase"}, rebaseFlags(options.Autostash, options.RebaseMerges, options.UpdateRefs)...), options.Onto)
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "rebase", Title: "Rebase onto " + options.Onto,
		Commands: []domain.PlannedCommand{{Arguments: arguments, Environment: []string{"GIT_EDITOR=true"}}},
	}, preview)
}

// Steps lists the commits an interactive rebase from base would replay,
// oldest first, each with the action "pick". With autosquash, fixup! and
// squash! commits move under their target, as git would order them.
func (service *Service) Steps(ctx context.Context, repositoryID string, base string, autosquash bool) ([]domain.RebaseStep, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return nil, err
	}
	rangeArgument := base + "..HEAD"
	if base == "" {
		rangeArgument = "HEAD"
	}
	output, err := runner.Run(ctx, "log", "--reverse", "--topo-order", "--no-merges", "--format=%H%x00%s%x00%an%x00%B%x01", rangeArgument)
	if err != nil {
		return nil, gitFailure("could not list the commits", err)
	}
	steps := []domain.RebaseStep{}
	for _, record := range strings.Split(output, "\x01") {
		fields := strings.SplitN(strings.TrimLeft(record, "\n"), "\x00", 4)
		if len(fields) != 4 {
			continue
		}
		steps = append(steps, domain.RebaseStep{Action: "pick", Hash: fields[0], Subject: fields[1], Author: fields[2], Message: strings.TrimSpace(fields[3])})
	}
	if autosquash {
		steps = Autosquash(steps)
	}
	return steps, nil
}

// Autosquash moves "fixup! x" and "squash! x" commits right after the
// commit whose subject is x, with the matching action.
func Autosquash(steps []domain.RebaseStep) []domain.RebaseStep {
	ordered := []domain.RebaseStep{}
	moved := map[int]bool{}
	for index, step := range steps {
		if moved[index] {
			continue
		}
		ordered = append(ordered, step)
		for later := index + 1; later < len(steps); later++ {
			for _, prefix := range []string{"fixup! ", "squash! "} {
				if steps[later].Subject == prefix+step.Subject && !moved[later] {
					follower := steps[later]
					follower.Action = strings.TrimSuffix(prefix, "! ")
					ordered = append(ordered, follower)
					moved[later] = true
				}
			}
		}
	}
	return ordered
}

// TodoList writes the steps as git's todo list.
func TodoList(steps []domain.RebaseStep) string {
	var builder strings.Builder
	for _, step := range steps {
		action := step.Action
		switch action {
		case "pick", "reword", "edit", "squash", "fixup", "drop":
		default:
			action = "pick"
		}
		builder.WriteString(action + " " + step.Hash + " " + strings.ReplaceAll(step.Subject, "\n", " ") + "\n")
	}
	return builder.String()
}

// InteractiveOptions are the options of the interactive rebase dialog.
type InteractiveOptions struct {
	Base       string `json:"base"`
	Autostash  bool   `json:"autostash"`
	KeepEmpty  bool   `json:"keepEmpty"`
	UpdateRefs bool   `json:"updateRefs"`
}

// RebaseInteractively runs `git rebase -i` with the dialog's todo list and
// messages, through the Slophaus editors. A conflict, an edit step or a
// failing hook stops git; the sequence banner takes over.
func (service *Service) RebaseInteractively(ctx context.Context, repositoryID string, options InteractiveOptions, steps []domain.RebaseStep, preview bool) (domain.Outcome, error) {
	if len(steps) == 0 {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "there is nothing to rebase")
	}
	if steps[0].Action == "squash" || steps[0].Action == "fixup" {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "the first commit cannot be squashed: there is nothing before it to squash into")
	}
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	directoryOfGit, err := gitDirectory(ctx, runner)
	if err != nil {
		return domain.Outcome{}, err
	}
	arguments := append([]string{"rebase", "--interactive"}, rebaseFlags(options.Autostash, false, options.UpdateRefs)...)
	if options.KeepEmpty {
		arguments = append(arguments, "--empty=keep")
	}
	if options.Base == "" {
		arguments = append(arguments, "--root")
	} else {
		arguments = append(arguments, options.Base)
	}
	directory := rebaseDirectory(directoryOfGit)
	command := domain.PlannedCommand{Arguments: arguments, Note: "With the todo list of the dialog", Environment: []string{
		"GIT_SEQUENCE_EDITOR=" + quote(service.editor) + " " + SequenceEditorArgument,
		"GIT_EDITOR=" + quote(service.editor) + " " + MessageEditorArgument,
		rebaseDirectoryVariable + "=" + directory,
		gitDirectoryVariable + "=" + directoryOfGit,
	}}
	if preview {
		return domain.Outcome{Planned: []domain.PlannedCommand{command}, Preview: true}, nil
	}
	if err := writeRebaseFiles(directory, steps); err != nil {
		return domain.Outcome{}, err
	}
	outcome, err := service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "rebase", Title: "Interactive rebase", Commands: []domain.PlannedCommand{command},
	}, false)
	if gitsequence.Read(directoryOfGit) == nil {
		_ = os.RemoveAll(directory)
	}
	return outcome, err
}

func writeRebaseFiles(directory string, steps []domain.RebaseStep) error {
	_ = os.RemoveAll(directory)
	messages := filepath.Join(directory, messagesFolderName)
	if err := os.MkdirAll(messages, privateFolderMode); err != nil {
		return failures.Wrap(failures.KindInvalidInput, "could not prepare the rebase", err)
	}
	if err := os.WriteFile(filepath.Join(directory, todoFileName), []byte(TodoList(steps)), privateFileMode); err != nil {
		return err
	}
	for _, step := range steps {
		if (step.Action == "reword" || step.Action == "squash") && strings.TrimSpace(step.Message) != "" {
			if err := os.WriteFile(filepath.Join(messages, step.Hash), []byte(step.Message+"\n"), privateFileMode); err != nil {
				return err
			}
		}
	}
	return nil
}

// FoldInto commits the staged changes as "fixup! x" (or "squash! x") and
// folds them into commit x with an autosquash rebase.
func (service *Service) FoldInto(ctx context.Context, repositoryID string, hash string, squash bool) (domain.Outcome, error) {
	flag := "--fixup=" + hash
	title := "Fixup into " + short(hash)
	if squash {
		flag = "--squash=" + hash
		title = "Squash into " + short(hash)
	}
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	base := hash + "^"
	if _, err := runner.Run(ctx, "rev-parse", "--verify", "--quiet", base); err != nil {
		base = "--root"
	}
	commands := []domain.PlannedCommand{
		{Arguments: []string{"commit", flag, "--no-edit"}, Environment: []string{"GIT_EDITOR=true"}},
		{Arguments: []string{"rebase", "--interactive", "--autosquash", "--autostash", base}, Environment: []string{"GIT_SEQUENCE_EDITOR=true", "GIT_EDITOR=true"}},
	}
	return service.git.Submit(ctx, domain.OperationRequest{RepositoryID: repositoryID, Kind: "rebase", Title: title, Commands: commands}, false)
}

func short(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}

// PickOptions are the options of cherry-pick and revert.
type PickOptions struct {
	Commits      []string `json:"commits"`
	NoCommit     bool     `json:"noCommit"`
	RecordOrigin bool     `json:"recordOrigin"`
	Mainline     int      `json:"mainline"`
}

// CherryPick applies commits, in the order given, onto HEAD.
func (service *Service) CherryPick(ctx context.Context, repositoryID string, options PickOptions, preview bool) (domain.Outcome, error) {
	if len(options.Commits) == 0 {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "choose at least one commit")
	}
	arguments := []string{"cherry-pick"}
	if options.NoCommit {
		arguments = append(arguments, "--no-commit")
	}
	if options.RecordOrigin {
		arguments = append(arguments, "-x")
	}
	if options.Mainline > 0 {
		arguments = append(arguments, "--mainline", strconv.Itoa(options.Mainline))
	}
	arguments = append(arguments, options.Commits...)
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "cherryPick", Title: "Cherry-pick " + describeCommits(options.Commits),
		Commands: []domain.PlannedCommand{{Arguments: arguments, Environment: []string{"GIT_EDITOR=true"}}},
	}, preview)
}

// Revert makes commits that undo the given ones.
func (service *Service) Revert(ctx context.Context, repositoryID string, options PickOptions, preview bool) (domain.Outcome, error) {
	if len(options.Commits) == 0 {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "choose at least one commit")
	}
	arguments := []string{"revert", "--no-edit"}
	if options.NoCommit {
		arguments = append(arguments, "--no-commit")
	}
	if options.Mainline > 0 {
		arguments = append(arguments, "--mainline", strconv.Itoa(options.Mainline))
	}
	arguments = append(arguments, options.Commits...)
	return service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "revert", Title: "Revert " + describeCommits(options.Commits),
		Commands: []domain.PlannedCommand{{Arguments: arguments, Environment: []string{"GIT_EDITOR=true"}}},
	}, preview)
}

func describeCommits(commits []string) string {
	if len(commits) == 1 {
		return short(commits[0])
	}
	return strconv.Itoa(len(commits)) + " commits"
}

// ResetPlan names what a hard reset would lose.
type ResetPlan struct {
	LostCommits []string `json:"lostCommits"`
	LostFiles   []string `json:"lostFiles"`
}

// PlanReset lists the commits that only HEAD reaches and the changed files,
// which a hard reset to the commit would lose.
func (service *Service) PlanReset(ctx context.Context, repositoryID string, commit string) (ResetPlan, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return ResetPlan{}, err
	}
	plan := ResetPlan{LostCommits: []string{}, LostFiles: []string{}}
	branch, _ := runner.Run(ctx, "symbolic-ref", "--quiet", "HEAD")
	arguments := []string{"log", "--format=%h %s", "--max-count=50", commit + "..HEAD", "--not"}
	if branch = strings.TrimSpace(branch); branch != "" {
		arguments = append(arguments, "--exclude="+strings.TrimPrefix(branch, "refs/heads/"))
	}
	arguments = append(arguments, "--branches", "--remotes", "--tags")
	if output, err := runner.Run(ctx, arguments...); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
			if line != "" {
				plan.LostCommits = append(plan.LostCommits, line)
			}
		}
	}
	if output, err := runner.Run(ctx, "status", "--porcelain=v1", "-z", "--untracked-files=no"); err == nil {
		for _, entry := range strings.Split(output, "\x00") {
			if len(entry) > 3 {
				plan.LostFiles = append(plan.LostFiles, entry[3:])
			}
		}
	}
	return plan, nil
}

// Reset moves the current branch to a commit. Soft keeps everything staged,
// mixed keeps the changes unstaged, hard discards them after a safety stash.
func (service *Service) Reset(ctx context.Context, repositoryID string, commit string, mode string, preview bool) (domain.Outcome, error) {
	switch mode {
	case "soft", "mixed", "hard":
	default:
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "unknown reset mode "+mode)
	}
	request := domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "reset", Title: "Reset (" + mode + ") to " + short(commit),
		Commands: []domain.PlannedCommand{{Arguments: []string{"reset", "--" + mode, commit}, Destructive: mode == "hard"}},
	}
	if mode == "hard" && !preview {
		entry, err := service.safety.SnapshotReset(ctx, repositoryID, "Before a hard reset to "+short(commit))
		if err != nil {
			return domain.Outcome{}, err
		}
		defer service.safety.Seal(ctx, entry)
	}
	return service.git.Submit(ctx, request, preview)
}

// sequenceCommand returns the git command that continues, skips or aborts
// a sequence of a kind.
func sequenceCommand(kind domain.SequenceKind, action string) ([]string, bool) {
	switch kind {
	case domain.SequenceMerge:
		switch action {
		case "continue":
			return []string{"commit", "--no-edit"}, true
		case "abort":
			return []string{"merge", "--abort"}, true
		}
		return nil, false
	case domain.SequenceRebase:
		return []string{"rebase", "--" + action}, true
	case domain.SequenceCherryPick:
		return []string{"cherry-pick", "--" + action}, true
	case domain.SequenceRevert:
		return []string{"revert", "--" + action}, true
	case domain.SequenceApplyMailbox:
		return []string{"am", "--" + action}, true
	case domain.SequenceBisect:
		if action == "abort" {
			return []string{"bisect", "reset"}, true
		}
	}
	return nil, false
}

func (service *Service) sequenceAction(ctx context.Context, repositoryID string, action string, title string) (domain.Outcome, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.Outcome{}, err
	}
	directoryOfGit, err := gitDirectory(ctx, runner)
	if err != nil {
		return domain.Outcome{}, err
	}
	sequence := gitsequence.Read(directoryOfGit)
	if sequence == nil {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "nothing is in progress")
	}
	arguments, ok := sequenceCommand(sequence.Kind, action)
	if !ok {
		return domain.Outcome{}, failures.New(failures.KindInvalidInput, "this cannot be done now")
	}
	outcome, err := service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "sequence", Title: title,
		Commands: []domain.PlannedCommand{{Arguments: arguments, Environment: service.editorEnvironment(directoryOfGit)}},
	}, false)
	if gitsequence.Read(directoryOfGit) == nil {
		_ = os.RemoveAll(rebaseDirectory(directoryOfGit))
	}
	return outcome, err
}

// Continue goes on with the unfinished operation once conflicts are
// resolved or an edit is done.
func (service *Service) Continue(ctx context.Context, repositoryID string) (domain.Outcome, error) {
	return service.sequenceAction(ctx, repositoryID, "continue", "Continue")
}

// Skip drops the commit the sequence stopped at and goes on.
func (service *Service) Skip(ctx context.Context, repositoryID string) (domain.Outcome, error) {
	return service.sequenceAction(ctx, repositoryID, "skip", "Skip this commit")
}

// Abort puts everything back as it was before the operation started.
func (service *Service) Abort(ctx context.Context, repositoryID string) (domain.Outcome, error) {
	return service.sequenceAction(ctx, repositoryID, "abort", "Abort")
}
