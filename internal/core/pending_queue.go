package core

import (
	"errors"
	"sort"
	"strconv"
	"sync"
	"time"
)

// Vote values accepted by VoteQueueEntry. Anything else is rejected.
const (
	// VoteUp pushes an entry towards the front.
	VoteUp = 1
	// VoteDown sinks an entry. It never removes it: only an administrator can
	// do that.
	VoteDown = -1
	// VoteNone clears a previous vote.
	VoteNone = 0
)

// Errors returned by queue actions.
var (
	// ErrUnknownQueueEntry reports an entry that is not pending, which is also
	// what a client sees when it tries to act on an already-committed track.
	ErrUnknownQueueEntry = errors.New("unknown queue entry")
	// ErrInvalidVote reports a vote value outside up/down/none.
	ErrInvalidVote = errors.New("invalid vote")
)

// PendingEntry is one accepted request waiting to be handed to Spotify.
//
// Entries here are still fully under the app's control: they can be reordered
// by voting or removed outright. Once the queue filler pushes one to Spotify it
// leaves this list and becomes immovable, because Spotify's queue is
// append-only.
type PendingEntry struct {
	// ID is stable for the entry's lifetime and is what clients act on. It is
	// not the track ID, because the same track may be requested twice.
	ID    string
	Track Track
	// RequestedBy is the display name of whoever asked, empty when the bot
	// queued it to keep the music going.
	RequestedBy string
	// RequesterID is the chat user ID of whoever asked, empty with RequestedBy.
	// The name is for showing; the ID is what ties the request to the same
	// person's votes, since names change and repeat.
	RequesterID string
	// Score is the net vote tally.
	Score int
	// Votes records each voter's direction so a vote can be changed or undone,
	// and so one person cannot vote twice.
	Votes map[string]int
	// Sequence preserves insertion order, which breaks score ties so an
	// unvoted room behaves like a plain first-in-first-out queue.
	Sequence int64
	QueuedAt time.Time
}

// VoteOf returns a user's vote on this entry.
func (e *PendingEntry) VoteOf(userID string) int {
	if e.Votes == nil {
		return VoteNone
	}

	return e.Votes[userID]
}

// pendingQueue is the app-owned ordering of accepted requests.
//
// It exists because voting has to be able to reorder playback, and nothing in
// Spotify's API can reorder its queue. Holding requests here until the last
// moment is what keeps them mutable.
type pendingQueue struct {
	mu       sync.Mutex
	entries  []*PendingEntry
	sequence int64
	nextID   int64
	// changed is signaled after every change, for whoever saves the queue;
	// one buffered slot coalesces a burst into one save.
	changed chan struct{}
}

// newPendingQueue returns an empty queue.
func newPendingQueue() *pendingQueue {
	return &pendingQueue{changed: make(chan struct{}, 1)}
}

// changedLocked signals a change without ever blocking. Callers hold q.mu.
func (q *pendingQueue) changedLocked() {
	q.notifyChanged()
}

// notifyChanged signals a change to something saved along with the queue.
func (q *pendingQueue) notifyChanged() {
	select {
	case q.changed <- struct{}{}:
	default:
	}
}

// saved returns everything a restart needs to carry on: the entries in order,
// and the counters that keep new IDs and tie-breaks after the restored ones.
func (q *pendingQueue) saved() (entries []PendingEntry, nextID, sequence int64) {
	entries = q.snapshot()

	q.mu.Lock()
	defer q.mu.Unlock()

	return entries, q.nextID, q.sequence
}

// restore puts back a saved queue, keeping only entries keep accepts, and
// reports how many it kept. Entries a fresh process has already gained (none,
// normally) stay; a saved track already waiting is not added twice.
func (q *pendingQueue) restore(saved *SavedQueue, keep func(*PendingEntry) bool) int {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.nextID = max(q.nextID, saved.NextID)
	q.sequence = max(q.sequence, saved.Sequence)

	waiting := make(map[string]bool, len(q.entries))
	for _, entry := range q.entries {
		waiting[entry.Track.ID] = true
	}

	kept := 0

	for i := range saved.Entries {
		entry := saved.Entries[i]
		if waiting[entry.Track.ID] || !keep(&entry) {
			continue
		}

		if entry.Votes == nil {
			entry.Votes = make(map[string]int)
		}

		waiting[entry.Track.ID] = true
		q.entries = append(q.entries, &entry)
		kept++
	}

	q.sortLocked()
	q.changedLocked()

	return kept
}

// add appends a request.
//
// Priority requests never come through here: they are handed to Spotify at once
// so that they play next, which also puts them beyond voting.
func (q *pendingQueue) add(track *Track, requestedBy, requesterID string) *PendingEntry {
	q.mu.Lock()
	defer q.mu.Unlock()

	// One entry per track. The ID comment above is about a track being requested
	// again *later*, after the first has played; two entries for the same track
	// waiting at once means it plays twice in a row, and it also breaks
	// progression detection, which reads the head of what we queued.
	for _, existing := range q.entries {
		if existing.Track.ID == track.ID {
			return nil
		}
	}

	q.nextID++
	q.sequence++

	entry := &PendingEntry{
		ID:          "q" + strconv.FormatInt(q.nextID, 10),
		Track:       *track,
		RequestedBy: requestedBy,
		RequesterID: requesterID,
		Votes:       make(map[string]int),
		Sequence:    q.sequence,
		QueuedAt:    time.Now(),
	}

	q.entries = append(q.entries, entry)
	q.sortLocked()
	q.changedLocked()

	return entry
}

// vote records or clears one user's vote. Re-sending the same direction clears
// it, so the control toggles.
func (q *pendingQueue) vote(entryID, userID string, direction int) error {
	if direction != VoteUp && direction != VoteDown && direction != VoteNone {
		return ErrInvalidVote
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	entry := q.findLocked(entryID)
	if entry == nil {
		return ErrUnknownQueueEntry
	}

	previous := entry.Votes[userID]
	if previous == direction {
		direction = VoteNone
	}

	if direction == VoteNone {
		delete(entry.Votes, userID)
	} else {
		entry.Votes[userID] = direction
	}

	entry.Score += direction - previous
	q.sortLocked()
	q.changedLocked()

	return nil
}

// remove drops an entry by ID, reporting whether it was present.
func (q *pendingQueue) remove(entryID string) (*PendingEntry, error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	for i, entry := range q.entries {
		if entry.ID != entryID {
			continue
		}

		q.entries = append(q.entries[:i], q.entries[i+1:]...)
		q.changedLocked()

		return entry, nil
	}

	return nil, ErrUnknownQueueEntry
}

// clear drops every entry and returns them.
func (q *pendingQueue) clear() []*PendingEntry {
	q.mu.Lock()
	defer q.mu.Unlock()

	removed := q.entries
	if len(removed) == 0 {
		return nil
	}

	q.entries = nil
	q.changedLocked()

	return removed
}

// promote removes the first entry holding trackID. This is how an entry leaves
// the list at the moment it is handed to Spotify and becomes immovable.
//
// Removal is keyed on the track rather than the entry ID because the caller is
// the queue filler, which works in tracks: it reads the order from tracks() and
// stops as soon as the duration target is met. Removing only what was actually
// queued is what keeps the untouched tail pending and still votable.
func (q *pendingQueue) promote(trackID string) *PendingEntry {
	q.mu.Lock()
	defer q.mu.Unlock()

	for i, entry := range q.entries {
		if entry.Track.ID != trackID {
			continue
		}

		q.entries = append(q.entries[:i], q.entries[i+1:]...)
		q.changedLocked()

		return entry
	}

	return nil
}

// tracks returns the pending tracks in play order, without removing them.
func (q *pendingQueue) tracks() []Track {
	q.mu.Lock()
	defer q.mu.Unlock()

	out := make([]Track, 0, len(q.entries))

	for _, entry := range q.entries {
		out = append(out, entry.Track)
	}

	return out
}

// snapshot returns a copy of the current order, safe to hand to a frontend.
func (q *pendingQueue) snapshot() []PendingEntry {
	q.mu.Lock()
	defer q.mu.Unlock()

	out := make([]PendingEntry, 0, len(q.entries))

	for _, entry := range q.entries {
		copied := *entry
		copied.Votes = make(map[string]int, len(entry.Votes))

		for userID, direction := range entry.Votes {
			copied.Votes[userID] = direction
		}

		out = append(out, copied)
	}

	return out
}

// findLocked returns an entry by ID. Callers must hold q.mu.
func (q *pendingQueue) findLocked(entryID string) *PendingEntry {
	for _, entry := range q.entries {
		if entry.ID == entryID {
			return entry
		}
	}

	return nil
}

// sortLocked orders by net score, then insertion order. Callers must hold q.mu.
//
// The sort is stable on sequence, so equal scores keep first-in-first-out and a
// room where nobody votes behaves exactly like a plain queue.
func (q *pendingQueue) sortLocked() {
	sort.SliceStable(q.entries, func(i, j int) bool {
		left, right := q.entries[i], q.entries[j]

		if left.Score != right.Score {
			return left.Score > right.Score
		}

		return left.Sequence < right.Sequence
	})
}

// entry returns a copy of one waiting entry, or false when it is not waiting.
//
// A copy rather than the pointer findLocked hands out, so a caller that goes on
// to make several Spotify calls cannot be reading fields another goroutine is
// still editing.
func (q *pendingQueue) entry(entryID string) (PendingEntry, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()

	found := q.findLocked(entryID)
	if found == nil {
		return PendingEntry{}, false
	}

	return *found, true
}

// entryIDForTrack returns the waiting entry holding a track.
func (q *pendingQueue) entryIDForTrack(trackID string) (string, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()

	for _, entry := range q.entries {
		if entry.Track.ID == trackID {
			return entry.ID, true
		}
	}

	return "", false
}

// setVote assigns one person's vote outright, rather than toggling it.
//
// vote() toggles because the panel's arrows mean "undo" when pressed twice. A
// reaction already says which way it means, and removing the reaction is what
// undoes it, so the two need different verbs on the same underlying vote.
func (q *pendingQueue) setVote(entryID, userID string, direction int) error {
	if direction != VoteUp && direction != VoteDown && direction != VoteNone {
		return ErrInvalidVote
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	entry := q.findLocked(entryID)
	if entry == nil {
		return ErrUnknownQueueEntry
	}

	previous := entry.Votes[userID]
	if previous == direction {
		return nil
	}

	if direction == VoteNone {
		delete(entry.Votes, userID)
	} else {
		entry.Votes[userID] = direction
	}

	entry.Score += direction - previous
	q.sortLocked()
	q.changedLocked()

	return nil
}
