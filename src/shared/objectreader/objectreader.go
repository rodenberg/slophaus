// Package objectreader reads git objects through one long-lived
// `git cat-file --batch` process, so loading the rows of a long history costs
// one pipe write per commit instead of one process (section 10.4).
package objectreader

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"slophaus/src/domain"
	"slophaus/src/shared/gitcommand"
)

// ErrMissing is returned for an object the repository does not have.
var ErrMissing = errors.New("object missing")

// Object is a git object's type and content.
type Object struct {
	Hash    string
	Type    string
	Content []byte
}

// Reader keeps a cat-file process running for one repository.
type Reader struct {
	runner *gitcommand.Runner

	mutex  sync.Mutex
	cancel context.CancelFunc
	input  io.WriteCloser
	output *bufio.Reader
	wait   func() error
}

// New returns a reader for the repository; the process starts on first use.
func New(runner *gitcommand.Runner) *Reader {
	return &Reader{runner: runner}
}

// Close ends the process.
func (reader *Reader) Close() {
	reader.mutex.Lock()
	defer reader.mutex.Unlock()
	reader.stop()
}

func (reader *Reader) stop() {
	if reader.cancel == nil {
		return
	}
	_ = reader.input.Close()
	reader.cancel()
	_ = reader.wait()
	reader.cancel = nil
}

func (reader *Reader) start() error {
	ctx, cancel := context.WithCancel(context.Background())
	command := reader.runner.Command(ctx, gitcommand.Invocation{Arguments: []string{"cat-file", "--batch"}})
	input, err := command.StdinPipe()
	if err != nil {
		cancel()
		return fmt.Errorf("opening cat-file input: %w", err)
	}
	output, err := command.StdoutPipe()
	if err != nil {
		cancel()
		return fmt.Errorf("opening cat-file output: %w", err)
	}
	if err := command.Start(); err != nil {
		cancel()
		return fmt.Errorf("starting cat-file: %w", err)
	}
	reader.cancel = cancel
	reader.input = input
	reader.output = bufio.NewReaderSize(output, 64*1024)
	reader.wait = command.Wait
	return nil
}

// Read returns one object by any name git accepts (a hash, HEAD:path, :2:path).
func (reader *Reader) Read(name string) (Object, error) {
	if strings.ContainsAny(name, "\n") {
		return Object{}, fmt.Errorf("invalid object name %q", name)
	}
	reader.mutex.Lock()
	defer reader.mutex.Unlock()
	if reader.cancel == nil {
		if err := reader.start(); err != nil {
			return Object{}, err
		}
	}
	object, err := reader.read(name)
	if err != nil && !errors.Is(err, ErrMissing) {
		// The stream may be out of step: start over on the next read.
		reader.stop()
	}
	return object, err
}

func (reader *Reader) read(name string) (Object, error) {
	if _, err := io.WriteString(reader.input, name+"\n"); err != nil {
		return Object{}, fmt.Errorf("asking for %s: %w", name, err)
	}
	header, err := reader.output.ReadString('\n')
	if err != nil {
		return Object{}, fmt.Errorf("reading the header of %s: %w", name, err)
	}
	fields := strings.Fields(header)
	if len(fields) == 2 && (fields[1] == "missing" || fields[1] == "ambiguous") {
		return Object{}, ErrMissing
	}
	if len(fields) != 3 {
		return Object{}, fmt.Errorf("unexpected cat-file header %q", header)
	}
	size, err := strconv.Atoi(fields[2])
	if err != nil {
		return Object{}, fmt.Errorf("unexpected object size %q", fields[2])
	}
	content := make([]byte, size+1)
	if _, err := io.ReadFull(reader.output, content); err != nil {
		return Object{}, fmt.Errorf("reading %s: %w", name, err)
	}
	return Object{Hash: fields[0], Type: fields[1], Content: content[:size]}, nil
}

// ReadCommit reads and parses a commit.
func (reader *Reader) ReadCommit(hash string) (domain.Commit, string, error) {
	object, err := reader.Read(hash)
	if err != nil {
		return domain.Commit{}, "", err
	}
	if object.Type != "commit" {
		return domain.Commit{}, "", fmt.Errorf("%s is a %s, not a commit", hash, object.Type)
	}
	commit, body := ParseCommit(object.Hash, string(object.Content))
	return commit, body, nil
}

// ParseCommit reads a raw commit object into a commit and its message body
// (the message without the subject line).
func ParseCommit(hash string, content string) (domain.Commit, string) {
	commit := domain.Commit{Hash: hash, Parents: []string{}}
	headers, message, _ := strings.Cut(content, "\n\n")
	for _, line := range strings.Split(headers, "\n") {
		if strings.HasPrefix(line, " ") {
			continue // continuation of a multi-line header such as gpgsig
		}
		key, value, _ := strings.Cut(line, " ")
		switch key {
		case "parent":
			commit.Parents = append(commit.Parents, value)
		case "author":
			commit.Author, commit.AuthoredAt = parsePersonLine(value)
		case "committer":
			commit.Committer, commit.CommittedAt = parsePersonLine(value)
		}
	}
	subject, body, _ := strings.Cut(message, "\n")
	commit.Subject = strings.TrimSpace(subject)
	return commit, strings.Trim(body, "\n")
}

// parsePersonLine reads "Name <email> 1700000000 +0100".
func parsePersonLine(value string) (domain.Person, int64) {
	open := strings.LastIndex(value, "<")
	closing := strings.LastIndex(value, ">")
	if open < 0 || closing < open {
		return domain.Person{Name: strings.TrimSpace(value)}, 0
	}
	person := domain.Person{Name: strings.TrimSpace(value[:open]), Email: value[open+1 : closing]}
	fields := strings.Fields(value[closing+1:])
	if len(fields) == 0 {
		return person, 0
	}
	seconds, _ := strconv.ParseInt(fields[0], 10, 64)
	return person, seconds
}
