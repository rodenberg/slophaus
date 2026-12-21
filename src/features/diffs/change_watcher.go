package diffs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"slophaus/src/domain"
	"slophaus/src/shared/eventbus"
	"slophaus/src/shared/gitcommand"
)

// Intervals of the poll. Polling git is cheaper and more reliable than
// watching every folder of a large tree (section 10.10).
const (
	foregroundInterval = 1500 * time.Millisecond
	backgroundInterval = 30 * time.Second
)

// ChangeWatcher announces which parts of a watched repository changed.
type ChangeWatcher struct {
	publisher eventbus.Publisher
	interval  func() time.Duration

	mutex    sync.Mutex
	watching map[string]*watch
}

type watch struct {
	cancel context.CancelFunc
	now    chan struct{}
}

// NewChangeWatcher returns a watcher publishing on the bus. The interval of
// the repository in front comes from the settings.
func NewChangeWatcher(publisher eventbus.Publisher, interval func() time.Duration) *ChangeWatcher {
	return &ChangeWatcher{publisher: publisher, interval: interval, watching: map[string]*watch{}}
}

// Watch starts watching, replacing an earlier watch of the repository.
func (watcher *ChangeWatcher) Watch(repositoryID string, runner *gitcommand.Runner, foreground bool) {
	watcher.Unwatch(repositoryID)
	ctx, cancel := context.WithCancel(context.Background())
	current := &watch{cancel: cancel, now: make(chan struct{}, 1)}
	watcher.mutex.Lock()
	watcher.watching[repositoryID] = current
	watcher.mutex.Unlock()
	interval := backgroundInterval
	if foreground {
		interval = foregroundInterval
		if configured := watcher.interval(); configured > 0 {
			interval = configured
		}
	}
	go watcher.poll(ctx, repositoryID, runner, interval, current.now)
}

// Unwatch stops watching a repository.
func (watcher *ChangeWatcher) Unwatch(repositoryID string) {
	watcher.mutex.Lock()
	defer watcher.mutex.Unlock()
	if current, found := watcher.watching[repositoryID]; found {
		current.cancel()
		delete(watcher.watching, repositoryID)
	}
}

// CheckNow asks a watched repository to be checked at once.
func (watcher *ChangeWatcher) CheckNow(repositoryID string) {
	watcher.mutex.Lock()
	defer watcher.mutex.Unlock()
	if current, found := watcher.watching[repositoryID]; found {
		select {
		case current.now <- struct{}{}:
		default:
		}
	}
}

// Stop ends every watch.
func (watcher *ChangeWatcher) Stop() {
	watcher.mutex.Lock()
	defer watcher.mutex.Unlock()
	for id, current := range watcher.watching {
		current.cancel()
		delete(watcher.watching, id)
	}
}

func (watcher *ChangeWatcher) poll(ctx context.Context, repositoryID string, runner *gitcommand.Runner, interval time.Duration, now <-chan struct{}) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	previous := Fingerprint(ctx, runner)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-now:
		}
		current := Fingerprint(ctx, runner)
		if ctx.Err() != nil {
			return
		}
		parts := []string{}
		for part, value := range current {
			if previous[part] != value {
				parts = append(parts, part)
			}
		}
		previous = current
		if len(parts) > 0 {
			watcher.publisher.Publish(domain.EventRepositoryChanged, domain.RepositoryChangedEvent{RepositoryID: repositoryID, Parts: parts})
		}
	}
}

// Fingerprint summarises each part of a repository: the working copy (the
// status and the size and time of every changed file, so editing an already
// modified file is noticed), the references and HEAD, and the stashes.
func Fingerprint(ctx context.Context, runner *gitcommand.Runner) map[string]string {
	status, _ := runner.Run(ctx, "status", "--porcelain=v2", "-z", "--untracked-files=all")
	gitDirectory, _ := runner.Run(ctx, "rev-parse", "--absolute-git-dir")
	gitDirectory = strings.TrimSpace(gitDirectory)
	workingCopy := sha256.New()
	workingCopy.Write([]byte(status))
	for _, entry := range strings.Split(status, "\x00") {
		fields := strings.Fields(entry)
		if len(fields) == 0 {
			continue
		}
		path := fields[len(fields)-1]
		if information, err := os.Stat(filepath.Join(runner.WorkingDirectory(), path)); err == nil {
			fmt.Fprintf(workingCopy, "%s:%d:%d;", path, information.Size(), information.ModTime().UnixNano())
		}
	}
	for _, name := range []string{"MERGE_HEAD", "rebase-merge", "rebase-apply", "CHERRY_PICK_HEAD", "REVERT_HEAD", "index"} {
		if information, err := os.Stat(filepath.Join(gitDirectory, name)); err == nil {
			fmt.Fprintf(workingCopy, "%s:%d;", name, information.ModTime().UnixNano())
		}
	}

	head, _ := runner.Run(ctx, "rev-parse", "HEAD")
	symbolic, _ := runner.Run(ctx, "symbolic-ref", "--quiet", "HEAD")
	references, _ := runner.Run(ctx, "for-each-ref", "--format=%(refname) %(objectname)", "refs/heads", "refs/remotes", "refs/tags")
	stashes := ""
	if information, err := os.Stat(filepath.Join(gitDirectory, "logs", "refs", "stash")); err == nil {
		stashes = fmt.Sprintf("%d:%d", information.Size(), information.ModTime().UnixNano())
	}
	return map[string]string{
		domain.PartWorkingCopy: hex.EncodeToString(workingCopy.Sum(nil)),
		domain.PartHead:        head + symbolic,
		domain.PartReferences:  hash(references),
		domain.PartStashes:     stashes,
	}
}

func hash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}
