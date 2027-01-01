// Package gitcommand runs the system git command line interface. Slophaus
// uses the installed git program instead of a library so that credential
// helpers, SSH configuration, hooks, LFS and signing behave exactly as they
// do in a terminal. It is the only place that starts git.
package gitcommand

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"slophaus/src/shared/process"
)

// defaultExecutable is the git found on the PATH.
const defaultExecutable = "git"

var executable atomic.Value

// SetExecutable chooses the git program to run; empty restores the default.
func SetExecutable(path string) {
	if strings.TrimSpace(path) == "" {
		path = defaultExecutable
	}
	executable.Store(path)
}

// Executable returns the git program commands run.
func Executable() string {
	if value, ok := executable.Load().(string); ok && value != "" {
		return value
	}
	return defaultExecutable
}

// fixedOptions are given to every command, so output is parseable whatever
// the user's configuration says.
var fixedOptions = []string{
	"--no-pager",
	"-c", "core.quotePath=false",
	"-c", "color.ui=false",
	"-c", "core.longpaths=true",
}

// untrustedOptions neutralize the settings with which a repository's own
// configuration can make git run programs during a read (section 15).
var untrustedOptions = []string{
	"-c", "core.fsmonitor=false",
	"-c", "protocol.ext.allow=never",
	"-c", "diff.external=",
}

// ErrInactive is returned when a command printed nothing for longer than its
// inactivity timeout.
var ErrInactive = errors.New("git printed nothing for too long")

// Runner runs git commands inside a single working directory.
type Runner struct {
	workingDirectory string
	// ReadOnly runs with GIT_OPTIONAL_LOCKS=0, so a background status never
	// takes the index lock from a command the user runs elsewhere.
	ReadOnly bool
	// Untrusted neutralizes repository settings that run programs.
	Untrusted bool
	// Environment is added to every command's environment.
	Environment []string
}

// NewRunner returns a runner for the given working directory.
func NewRunner(workingDirectory string) *Runner {
	return &Runner{workingDirectory: workingDirectory}
}

// NewReader returns a read-only runner for the directory.
func NewReader(workingDirectory string, trusted bool) *Runner {
	return &Runner{workingDirectory: workingDirectory, ReadOnly: true, Untrusted: !trusted}
}

// WorkingDirectory returns the directory the commands run in.
func (runner *Runner) WorkingDirectory() string {
	return runner.workingDirectory
}

// Invocation is one git command with everything around it.
type Invocation struct {
	Arguments   []string
	Input       io.Reader
	Environment []string
	// OnLine receives each line of output as it is printed, standard error
	// included. Progress lines that end in a carriage return count as lines.
	OnLine func(line string)
	// InactivityTimeout ends the command when it prints nothing for that
	// long. Zero means no limit.
	InactivityTimeout time.Duration
}

// Result is what a finished command printed.
type Result struct {
	Output       string
	ErrorOutput  string
	ExitCode     int
	Milliseconds int64
}

// Run executes git with the arguments and returns its standard output.
func (runner *Runner) Run(ctx context.Context, arguments ...string) (string, error) {
	result, err := runner.Execute(ctx, Invocation{Arguments: arguments})
	return result.Output, err
}

// RunWithInput executes git with the arguments, feeding input to its standard
// input, and returns its standard output.
func (runner *Runner) RunWithInput(ctx context.Context, input io.Reader, arguments ...string) (string, error) {
	result, err := runner.Execute(ctx, Invocation{Arguments: arguments, Input: input})
	return result.Output, err
}

// Command builds the exec.Cmd of an invocation without starting it, for
// callers that keep a process running (such as the object reader).
func (runner *Runner) Command(ctx context.Context, invocation Invocation) *exec.Cmd {
	arguments := append([]string{}, fixedOptions...)
	if runner.Untrusted {
		arguments = append(arguments, untrustedOptions...)
	}
	arguments = append(arguments, invocation.Arguments...)
	command := exec.CommandContext(ctx, Executable(), arguments...)
	command.Dir = runner.workingDirectory
	environment := append(os.Environ(), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
	if runner.ReadOnly {
		environment = append(environment, "GIT_OPTIONAL_LOCKS=0")
	}
	environment = append(environment, runner.Environment...)
	command.Env = append(environment, invocation.Environment...)
	command.Stdin = invocation.Input
	process.HideConsoleWindow(command)
	startInOwnGroup(command)
	command.Cancel = func() error { return stopGroup(command) }
	command.WaitDelay = time.Second
	return command
}

// Execute runs an invocation and returns what it printed.
func (runner *Runner) Execute(ctx context.Context, invocation Invocation) (Result, error) {
	started := time.Now()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	command := runner.Command(ctx, invocation)

	var standardOutput, standardError bytes.Buffer
	var inactive atomic.Bool
	activity := make(chan struct{}, 1)
	lines := &lineSink{onLine: invocation.OnLine, activity: activity}
	if invocation.OnLine == nil && invocation.InactivityTimeout == 0 {
		command.Stdout = &standardOutput
		command.Stderr = &standardError
	} else {
		command.Stdout = io.MultiWriter(&standardOutput, lines.writer())
		command.Stderr = io.MultiWriter(&standardError, lines.writer())
	}

	if invocation.InactivityTimeout > 0 {
		go watchInactivity(ctx, invocation.InactivityTimeout, activity, func() {
			inactive.Store(true)
			cancel()
		})
	}

	err := command.Run()
	lines.close()
	result := Result{
		Output:       standardOutput.String(),
		ErrorOutput:  standardError.String(),
		Milliseconds: time.Since(started).Milliseconds(),
	}
	if command.ProcessState != nil {
		result.ExitCode = command.ProcessState.ExitCode()
	}
	if err == nil {
		return result, nil
	}
	if inactive.Load() {
		err = ErrInactive
	} else if ctx.Err() != nil && errors.Is(context.Cause(ctx), context.Canceled) {
		err = errors.Join(context.Canceled, err)
	}
	if result.ExitCode == 0 {
		result.ExitCode = -1
	}
	return result, &CommandError{
		Arguments: invocation.Arguments,
		Output:    strings.TrimSpace(standardError.String() + "\n" + standardOutput.String()),
		ExitCode:  result.ExitCode,
		Err:       err,
	}
}

func watchInactivity(ctx context.Context, timeout time.Duration, activity <-chan struct{}, stop func()) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-activity:
			if !timer.Stop() {
				<-timer.C
			}
			timer.Reset(timeout)
		case <-timer.C:
			stop()
			return
		}
	}
}

// lineSink splits output into lines on newlines and carriage returns.
type lineSink struct {
	onLine   func(string)
	activity chan<- struct{}
	mutex    sync.Mutex
	writers  []*io.PipeWriter
	readers  sync.WaitGroup
}

// close ends the pipes and waits until every line was delivered.
func (sink *lineSink) close() {
	for _, writer := range sink.writers {
		_ = writer.Close()
	}
	sink.readers.Wait()
}

func (sink *lineSink) writer() io.Writer {
	reader, writer := io.Pipe()
	sink.writers = append(sink.writers, writer)
	sink.readers.Add(1)
	go func() {
		defer sink.readers.Done()
		scanner := bufio.NewScanner(reader)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		scanner.Split(scanLinesAndReturns)
		for scanner.Scan() {
			select {
			case sink.activity <- struct{}{}:
			default:
			}
			if sink.onLine != nil {
				sink.mutex.Lock()
				sink.onLine(scanner.Text())
				sink.mutex.Unlock()
			}
		}
		_, _ = io.Copy(io.Discard, reader)
	}()
	return writer
}

func scanLinesAndReturns(data []byte, atEnd bool) (int, []byte, error) {
	if atEnd && len(data) == 0 {
		return 0, nil, nil
	}
	if index := bytes.IndexAny(data, "\r\n"); index >= 0 {
		return index + 1, data[:index], nil
	}
	if atEnd {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// CommandError describes a failed git invocation.
type CommandError struct {
	Arguments []string
	Output    string
	ExitCode  int
	Err       error
}

func (commandError *CommandError) Error() string {
	return fmt.Sprintf("git %s: %v: %s",
		strings.Join(commandError.Arguments, " "),
		commandError.Err,
		commandError.Output,
	)
}

// Reason returns what git said went wrong: its first error, else its fatal
// message, else its first line. A failed checkout repeats one error per file.
func (commandError *CommandError) Reason() string {
	var firstError, fatal, summary, firstLine string
	for _, line := range strings.Split(commandError.Output, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case strings.HasPrefix(line, "fatal: "):
			fatal = strings.TrimPrefix(line, "fatal: ")
		case strings.HasPrefix(line, "error: failed to push some refs"):
			// Ends every failed push and never says why.
			summary = strings.TrimPrefix(line, "error: ")
		case firstError == "" && strings.HasPrefix(line, "error: "):
			firstError = strings.TrimPrefix(line, "error: ")
		case firstLine == "":
			firstLine = line
		}
	}
	for _, candidate := range []string{firstError, fatal, summary, firstLine} {
		if candidate != "" {
			return candidate
		}
	}
	return ""
}

func (commandError *CommandError) Unwrap() error {
	return commandError.Err
}

// AsCommandError returns the command error inside err, if any.
func AsCommandError(err error) (*CommandError, bool) {
	var commandError *CommandError
	ok := errors.As(err, &commandError)
	return commandError, ok
}
