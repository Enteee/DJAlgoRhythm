package core

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap"
)

// queueSaveTimeout bounds one save, so a stuck disk cannot hold up shutdown.
const queueSaveTimeout = 5 * time.Second

// SavedQueue is what survives a restart: the requests still waiting, in order
// with their votes, the counters new entries continue from, who asked for
// recent tracks, so the screen still credits them once they play, and what
// has already left the playlist's running order, so a restart does not replay
// the night.
type SavedQueue struct {
	Entries  []PendingEntry
	NextID   int64
	Sequence int64
	// Requesters maps track IDs to who asked for them, oldest first.
	Requesters []Requester
	// Taste is who stood behind the songs played inside the taste window,
	// oldest first.
	Taste []TasteSong
	// Committed is what has left the playlist's running order.
	Committed []CommittedTrack
}

// CommittedTrack is a track that has left the playlist's running order: why,
// when, and whether the playlist walk consumed it (which is what the cursor
// is derived from).
type CommittedTrack struct {
	TrackID string
	At      time.Time
	Reason  string
	Walked  bool
}

// Requester is who asked for a track.
type Requester struct {
	TrackID string
	Name    string
	// UserID is the requester's chat user ID; empty in a queue saved by an
	// older build.
	UserID string
}

// QueueStore keeps the waiting requests across restarts.
type QueueStore interface {
	// LoadQueue returns the last saved queue; an empty one when nothing was
	// ever saved.
	LoadQueue(ctx context.Context) (*SavedQueue, error)
	// SaveQueue replaces what is saved.
	SaveQueue(ctx context.Context, queue *SavedQueue) error
}

// persistenceState is the save loop's lifetime.
type persistenceState struct {
	mu   sync.Mutex
	stop context.CancelFunc
	done chan struct{}
}

// SetQueueStore keeps the room's queue in store across restarts. Call it
// before Start; without it the queue lives in memory only.
func (d *Dispatcher) SetQueueStore(store QueueStore) {
	d.queueStore = store
}

// restoreQueue puts back the requests that were waiting when the last run
// ended.
//
// It runs after the play history has been read, because the box may have been
// off for a while with Spotify playing on: a saved request whose track has
// played since (or is playing now) is dropped rather than played again.
func (d *Dispatcher) restoreQueue(ctx context.Context) {
	if d.queueStore == nil {
		return
	}

	saved, err := d.queueStore.LoadQueue(ctx)
	if err != nil {
		// A queue lost is how it always was; not starting would be worse.
		d.logger.Error("Could not load the saved queue, starting with an empty one", zap.Error(err))

		return
	}

	for _, requester := range saved.Requesters {
		d.rememberRequester(requester.TrackID, requester.Name, requester.UserID)
	}

	d.restoreTaste(saved.Taste)

	dropped := 0
	kept := d.pending.restore(saved, func(entry *PendingEntry) bool {
		if d.committed.has(entry.Track.ID) {
			dropped++
			// It played while the box was off; its supporters still count.
			d.recordTaste(entry, time.Now())

			return false
		}

		return true
	})

	// After the entries are checked, which goes by the play history alone: a
	// saved record says nothing about a request that is still waiting (one
	// handed over would not be in the saved queue), but a guest may have asked
	// again for a song the night already had, and that request must survive.
	d.committed.restore(saved.Committed)

	restored := d.pending.snapshot()
	for i := range restored {
		d.rememberRequester(restored[i].Track.ID, restored[i].RequestedBy, restored[i].RequesterID)
		// Waiting, so a second request for it is a duplicate.
		d.dedup.Add(restored[i].Track.ID)
	}

	d.logger.Info("Restored the saved queue",
		zap.Int("waiting", kept),
		zap.Int("playedSince", dropped),
		zap.Int("requesters", len(saved.Requesters)))

	if kept > 0 {
		d.publishQueue(ctx)
	}
}

// startQueuePersistence saves the queue after every change, a burst of changes
// once, until stopQueuePersistence.
func (d *Dispatcher) startQueuePersistence(ctx context.Context) {
	if d.queueStore == nil {
		return
	}

	loopCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})

	d.persistence.mu.Lock()
	d.persistence.stop, d.persistence.done = stop, done
	d.persistence.mu.Unlock()

	go func() {
		defer close(done)

		for {
			select {
			case <-loopCtx.Done():
				return
			case <-d.pending.changed:
				d.saveQueue(loopCtx)
			case <-d.committed.changed:
				d.saveQueue(loopCtx)
			}
		}
	}()
}

// stopQueuePersistence ends the save loop and saves one last time, so a clean
// shutdown never loses the last change.
func (d *Dispatcher) stopQueuePersistence(ctx context.Context) {
	d.persistence.mu.Lock()
	stop, done := d.persistence.stop, d.persistence.done
	d.persistence.stop, d.persistence.done = nil, nil
	d.persistence.mu.Unlock()

	if stop == nil {
		return
	}

	stop()
	<-done

	d.saveQueue(context.WithoutCancel(ctx))
}

// saveQueue writes the queue as it stands now.
func (d *Dispatcher) saveQueue(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, queueSaveTimeout)
	defer cancel()

	entries, nextID, sequence := d.pending.saved()
	queue := &SavedQueue{
		Entries: entries, NextID: nextID, Sequence: sequence,
		Requesters: d.requesterList(), Taste: d.tasteHistory(time.Now()),
		Committed: d.committed.saved(),
	}

	if err := d.queueStore.SaveQueue(ctx, queue); err != nil {
		d.logger.Warn("Could not save the queue", zap.Error(err))
	}
}

// requesterList returns who asked for recent tracks, oldest first.
func (d *Dispatcher) requesterList() []Requester {
	if d.requesters == nil {
		return nil
	}

	keys := d.requesters.Keys()
	out := make([]Requester, 0, len(keys))

	for _, trackID := range keys {
		if requester, ok := d.requesters.Peek(trackID); ok {
			out = append(out, requester)
		}
	}

	return out
}
