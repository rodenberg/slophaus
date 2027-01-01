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
	// known is the last fingerprint of each watched repository. It outlives a
	// change of pace, so what happened between two polls is still announced.
	known map[string]map[string]string
}

type watch struct {
	cancel context.CancelFunc
	now    chan struct{}
}

// NewChangeWatcher returns a watcher publishing on the bus. The interval of
// the repository in front comes from the settings.
func NewChangeWatcher(publisher eventbus.Publisher, interval func() time.Duration) *ChangeWatcher {
	return &ChangeWatcher{publisher: publisher, interval: interval, watching: map[string]*watch{}, known: map[string]map[string]string{}}
}

// Watch starts watching, replacing an earlier watch of the repository. A
// repository that was already watched is checked at once, against what the
// earlier watch last saw.
func (watcher *ChangeWatcher) Watch(repositoryID string, runner *gitcommand.Runner, foreground bool) {
	ctx, cancel := context.WithCancel(context.Background())
	current := &watch{cancel: cancel, now: make(chan struct{}, 1)}
	watcher.mutex.Lock()
	if earlier, found := watcher.watching[repositoryID]; found {
		earlier.cancel()
	}
	watcher.watching[repositoryID] = current
	watcher.mutex.Unlock()
	interval := backgroundInterval
	if foreground {
		interval = foregroundInterval
		if configured := watcher.interval(); configured > 0 {
			interval = configured
		}
	}
	go watcher.poll(ctx, repositoryID, runner, interval, current)
}

// Unwatch stops watching a repository.
func (watcher *ChangeWatcher) Unwatch(repositoryID string) {
	watcher.mutex.Lock()
	defer watcher.mutex.Unlock()
	if current, found := watcher.watching[repositoryID]; found {
		current.cancel()
		delete(watcher.watching, repositoryID)
	}
	delete(watcher.known, repositoryID)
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

func (watcher *ChangeWatcher) poll(ctx context.Context, repositoryID string, runner *gitcommand.Runner, interval time.Duration, own *watch) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		parts, active := watcher.compare(repositoryID, own, Fingerprint(ctx, runner))
		if !active {
			return
		}
		if len(parts) > 0 {
			watcher.publisher.Publish(domain.EventRepositoryChanged, domain.RepositoryChangedEvent{RepositoryID: repositoryID, Parts: parts})
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-own.now:
		}
	}
}

// compare keeps a fingerprint and returns the parts that differ from the one
// before. The first fingerprint of a repository differs in nothing. A watch
// that was replaced or stopped keeps nothing and is no longer active.
func (watcher *ChangeWatcher) compare(repositoryID string, own *watch, current map[string]string) ([]string, bool) {
	watcher.mutex.Lock()
	defer watcher.mutex.Unlock()
	if watcher.watching[repositoryID] != own {
		return nil, false
	}
	previous, found := watcher.known[repositoryID]
	watcher.known[repositoryID] = current
	parts := []string{}
	if found {
		for part, value := range current {
			if previous[part] != value {
				parts = append(parts, part)
			}
		}
	}
	return parts, true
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
