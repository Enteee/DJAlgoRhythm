package core

import (
	"context"
	"reflect"
	"sync"
	"testing"
	"time"
)

// memoryQueueStore is a QueueStore in memory, counting saves.
type memoryQueueStore struct {
	mu    sync.Mutex
	saved *SavedQueue
	saves int
}

func (s *memoryQueueStore) LoadQueue(context.Context) (*SavedQueue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.saved == nil {
		return &SavedQueue{}, nil
	}

	return s.saved, nil
}

func (s *memoryQueueStore) SaveQueue(_ context.Context, queue *SavedQueue) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.saved = queue
	s.saves++

	return nil
}

func (s *memoryQueueStore) last() *SavedQueue {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.saved
}

// savedRoom runs a first life of the room: three requests, the last voted
// to the top, then a clean shutdown.
func savedRoom(t *testing.T) *memoryQueueStore {
	t.Helper()

	ctx := context.Background()
	saved := &memoryQueueStore{}

	before := newQueueTestDispatcher(t, &spotifyStub{})
	before.SetQueueStore(saved)
	before.startQueuePersistence(ctx)

	before.enqueueRequest(ctx, track("a", 3), "ana", "ana")
	before.enqueueRequest(ctx, track("b", 3), "ben", "ben")
	third := before.enqueueRequest(ctx, track("c", 3), "cleo", "cleo")

	if err := before.VoteQueueEntry(ctx, third.ID, "u1", VoteUp); err != nil {
		t.Fatal(err)
	}

	before.stopQueuePersistence(ctx)

	return saved
}

// restartedRoom starts a second life from what was saved, with "b" having
// played while the box was off: the play history says so.
func restartedRoom(t *testing.T, saved *memoryQueueStore) *Dispatcher {
	t.Helper()

	after := newQueueTestDispatcher(t, &spotifyStub{})
	after.SetQueueStore(saved)
	after.committed.commit("b", commitReasonHistory, true)
	after.restoreQueue(context.Background())

	return after
}

func TestTheQueueSurvivesARestart(t *testing.T) {
	after := restartedRoom(t, savedRoom(t))

	entries := after.pending.snapshot()
	if got := trackIDsOf(entries); !reflect.DeepEqual(got, []string{"c", "a"}) {
		t.Fatalf("restored %v, want c (voted up) then a, without the played b", got)
	}

	if entries[0].VoteOf("u1") != VoteUp || entries[0].Score != 1 || entries[0].RequestedBy != "cleo" {
		t.Fatalf("restored entry lost its vote or requester: %+v", entries[0])
	}

	if after.requesterFor("a") != "ana" {
		t.Fatalf("the screen would not credit ana once a plays")
	}
}

func TestRequestsAfterARestartCarryOn(t *testing.T) {
	after := restartedRoom(t, savedRoom(t))
	restored := after.pending.snapshot()

	fresh := after.enqueueRequest(context.Background(), track("d", 3), "dora", "dora")

	// No reused IDs, and a tie still goes to whoever asked first.
	for i := range restored {
		if restored[i].ID == fresh.ID {
			t.Fatalf("a new request reused the restored ID %s", fresh.ID)
		}
	}

	if got := trackIDsOf(after.pending.snapshot()); !reflect.DeepEqual(got, []string{"c", "a", "d"}) {
		t.Fatalf("queue = %v, want the new request last", got)
	}
}

// TestWhatHasPlayedSurvivesARestart: the walk's record of the night comes
// back, and a guest's waiting request for a song the night already had is
// not mistaken for one that played while the box was off.
func TestWhatHasPlayedSurvivesARestart(t *testing.T) {
	ctx := context.Background()
	saved := &memoryQueueStore{}

	before := newQueueTestDispatcher(t, &spotifyStub{})
	before.SetQueueStore(saved)
	before.startQueuePersistence(ctx)
	before.committed.commit("earlier", commitReasonQueued, true)
	before.enqueueRequest(ctx, track("earlier", 3), "ana", "ana")
	before.stopQueuePersistence(ctx)

	after := newQueueTestDispatcher(t, &spotifyStub{})
	after.SetQueueStore(saved)
	after.restoreQueue(ctx)

	if !after.committed.walked()["earlier"] {
		t.Error("the walk forgot what it played before the restart")
	}

	if got := trackIDsOf(after.pending.snapshot()); !reflect.DeepEqual(got, []string{"earlier"}) {
		t.Fatalf("restored %v, want the request for the earlier song still waiting", got)
	}
}

func TestEveryChangeIsSaved(t *testing.T) {
	ctx := context.Background()
	saved := &memoryQueueStore{}

	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dispatcher.SetQueueStore(saved)
	dispatcher.startQueuePersistence(ctx)
	t.Cleanup(func() { dispatcher.stopQueuePersistence(ctx) })

	dispatcher.enqueueRequest(ctx, track("a", 3), "ana", "ana")
	awaitSaved(t, saved, 1)

	dispatcher.pending.promote("a")
	awaitSaved(t, saved, 0)
}

func awaitSaved(t *testing.T, saved *memoryQueueStore, want int) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if last := saved.last(); last != nil && len(last.Entries) == want {
			return
		}

		time.Sleep(5 * time.Millisecond)
	}

	t.Fatalf("the saved queue never held %d entries", want)
}

func trackIDsOf(entries []PendingEntry) []string {
	out := make([]string, 0, len(entries))
	for i := range entries {
		out = append(out, entries[i].Track.ID)
	}

	return out
}
