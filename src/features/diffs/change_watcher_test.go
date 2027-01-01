package diffs

import (
	"slices"
	"testing"
	"time"

	"slophaus/src/domain"
	"slophaus/src/shared/gitcommand"
	"slophaus/src/shared/gittest"
)

type recorder chan domain.RepositoryChangedEvent

func (events recorder) Publish(_ string, data any) {
	events <- data.(domain.RepositoryChangedEvent)
}

// A change made while a tab is in the background is announced when the tab
// comes to the front, although the slow watch never polled again.
func TestWatchAnnouncesWhatTheEarlierWatchMissed(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	runner := gitcommand.NewReader(directory, true)
	events := make(recorder, 10)
	watcher := NewChangeWatcher(events, func() time.Duration { return time.Hour })
	defer watcher.Stop()

	watcher.Watch("r", runner, false)
	waitUntil(t, func() bool {
		watcher.mutex.Lock()
		defer watcher.mutex.Unlock()
		return watcher.known["r"] != nil
	})
	gittest.WriteFile(t, directory, "README.md", "edited in the background\n")
	watcher.CheckNow("r")
	watcher.Watch("r", runner, true)
	select {
	case event := <-events:
		if !slices.Contains(event.Parts, domain.PartWorkingCopy) {
			t.Fatalf("event = %+v", event)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the change was never announced")
	}

	// Closing the tab forgets what was seen: the next watch starts afresh.
	watcher.Unwatch("r")
	if watcher.known["r"] != nil {
		t.Fatal("an unwatched repository is still known")
	}
}

func waitUntil(t *testing.T, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !done(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
	}
}
