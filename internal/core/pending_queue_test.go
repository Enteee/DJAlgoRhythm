package core

import (
	"errors"
	"testing"
	"time"
)

// track builds a minimal track for queue tests.
func track(id string, minutes int) *Track {
	return &Track{
		ID:       id,
		Title:    "Title " + id,
		Artist:   "Artist " + id,
		Duration: time.Duration(minutes) * time.Minute,
	}
}

// ids renders a queue's order as track IDs, which is what every ordering
// assertion here is really about.
func ids(entries []PendingEntry) []string {
	out := make([]string, 0, len(entries))
	for i := range entries {
		out = append(out, entries[i].Track.ID)
	}

	return out
}

// assertOrder fails unless the queue holds exactly want, in that order.
func assertOrder(t *testing.T, queue *pendingQueue, want ...string) {
	t.Helper()

	got := ids(queue.snapshot())

	if len(got) != len(want) {
		t.Fatalf("queue order = %v, want %v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("queue order = %v, want %v", got, want)
		}
	}
}

func TestPendingQueueKeepsInsertionOrderWithoutVotes(t *testing.T) {
	queue := newPendingQueue()
	queue.add(track("a", 3), "ana", "ana")
	queue.add(track("b", 3), "ben", "ben")
	queue.add(track("c", 3), "cleo", "cleo")

	// A room where nobody votes has to behave like a plain queue, or requests
	// would appear to be reordered at random.
	assertOrder(t, queue, "a", "b", "c")
}

func TestPendingQueueOrdersByScoreThenInsertion(t *testing.T) {
	queue := newPendingQueue()
	queue.add(track("a", 3), "ana", "ana")
	entryB := queue.add(track("b", 3), "ben", "ben")
	entryC := queue.add(track("c", 3), "cleo", "cleo")

	if err := queue.vote(entryC.ID, "u1", VoteUp); err != nil {
		t.Fatalf("vote: %v", err)
	}

	assertOrder(t, queue, "c", "a", "b")

	// b and c now tie on score, so insertion order decides between them.
	if err := queue.vote(entryB.ID, "u2", VoteUp); err != nil {
		t.Fatalf("vote: %v", err)
	}

	assertOrder(t, queue, "b", "c", "a")
}

func TestPendingQueueDownvoteSinksButDoesNotRemove(t *testing.T) {
	queue := newPendingQueue()
	entryA := queue.add(track("a", 3), "ana", "ana")
	queue.add(track("b", 3), "ben", "ben")

	if err := queue.vote(entryA.ID, "u1", VoteDown); err != nil {
		t.Fatalf("vote: %v", err)
	}

	// Sunk, not dropped: removal is an explicit admin action.
	assertOrder(t, queue, "b", "a")
}

func TestPendingQueueVoteIsOnePerUserAndToggles(t *testing.T) {
	queue := newPendingQueue()
	entry := queue.add(track("a", 3), "ana", "ana")

	for range 3 {
		if err := queue.vote(entry.ID, "u1", VoteUp); err != nil {
			t.Fatalf("vote: %v", err)
		}
	}

	// Up, off, up again: three identical clicks leave it voted.
	snapshot := queue.snapshot()
	if snapshot[0].Score != 1 {
		t.Fatalf("score after three identical votes = %d, want 1", snapshot[0].Score)
	}

	if got := snapshot[0].VoteOf("u1"); got != VoteUp {
		t.Fatalf("recorded vote = %d, want %d", got, VoteUp)
	}

	// Switching direction must move the score by two, not stack a second vote.
	if err := queue.vote(entry.ID, "u1", VoteDown); err != nil {
		t.Fatalf("vote: %v", err)
	}

	if snapshot = queue.snapshot(); snapshot[0].Score != -1 {
		t.Fatalf("score after switching direction = %d, want -1", snapshot[0].Score)
	}
}

func TestPendingQueueRejectsUnknownEntryAndBadVote(t *testing.T) {
	queue := newPendingQueue()
	entry := queue.add(track("a", 3), "ana", "ana")

	if err := queue.vote("nope", "u1", VoteUp); !errors.Is(err, ErrUnknownQueueEntry) {
		t.Fatalf("vote on unknown entry = %v, want ErrUnknownQueueEntry", err)
	}

	if err := queue.vote(entry.ID, "u1", 7); !errors.Is(err, ErrInvalidVote) {
		t.Fatalf("vote with direction 7 = %v, want ErrInvalidVote", err)
	}
}

func TestPendingQueueRemoveByID(t *testing.T) {
	queue := newPendingQueue()
	queue.add(track("a", 3), "ana", "ana")
	entryB := queue.add(track("b", 3), "ben", "ben")

	removed, err := queue.remove(entryB.ID)
	if err != nil {
		t.Fatalf("remove: %v", err)
	}

	if removed.Track.ID != "b" {
		t.Fatalf("removed %q, want b", removed.Track.ID)
	}

	assertOrder(t, queue, "a")

	if _, err := queue.remove(entryB.ID); !errors.Is(err, ErrUnknownQueueEntry) {
		t.Fatalf("second remove = %v, want ErrUnknownQueueEntry", err)
	}
}

func TestPendingQueuePromoteRemovesOnlyTheQueuedTrack(t *testing.T) {
	queue := newPendingQueue()
	queue.add(track("a", 3), "ana", "ana")
	queue.add(track("b", 3), "ben", "ben")

	if got := queue.promote("a"); got == nil || got.Track.ID != "a" {
		t.Fatalf("promote(a) = %v, want the entry for a", got)
	}

	// The rest of the list is untouched, which is what keeps tracks the filler
	// did not need yet votable.
	assertOrder(t, queue, "b")

	if got := queue.promote("a"); got != nil {
		t.Fatalf("promote(a) twice returned %v, want nil", got)
	}
}

func TestPendingQueueTracksFollowsVotedOrder(t *testing.T) {
	queue := newPendingQueue()
	queue.add(track("a", 3), "ana", "ana")
	entryB := queue.add(track("b", 3), "ben", "ben")

	if err := queue.vote(entryB.ID, "u1", VoteUp); err != nil {
		t.Fatalf("vote: %v", err)
	}

	tracks := queue.tracks()
	if len(tracks) != 2 || tracks[0].ID != "b" || tracks[1].ID != "a" {
		t.Fatalf("tracks() = %v, want [b a]", tracks)
	}

	// tracks() must not consume: the filler decides what it needs and promotion
	// is what removes an entry.
	assertOrder(t, queue, "b", "a")
}

func TestPendingQueueSnapshotIsACopy(t *testing.T) {
	queue := newPendingQueue()
	entry := queue.add(track("a", 3), "ana", "ana")

	if err := queue.vote(entry.ID, "u1", VoteUp); err != nil {
		t.Fatalf("vote: %v", err)
	}

	snapshot := queue.snapshot()
	snapshot[0].Score = 99
	snapshot[0].Votes["u2"] = VoteDown

	fresh := queue.snapshot()
	if fresh[0].Score != 1 || len(fresh[0].Votes) != 1 {
		t.Fatalf("snapshot mutation leaked into the queue: score=%d votes=%v",
			fresh[0].Score, fresh[0].Votes)
	}
}
