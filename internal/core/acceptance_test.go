package core

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"djalgorhythm/internal/store"
)

// TestTwoRequestsForOneTrackYieldOneAcceptance is the double-accept defect.
//
// The gate was Has followed much later by Add, and between the two lies an
// approval round trip. Two people asking for the same track at once both saw it
// absent, both were approved, and it played twice in a row. Reserve closes the
// gap by answering and claiming in one step.
func TestTwoRequestsForOneTrackYieldOneAcceptance(t *testing.T) {
	dedup := store.NewDedupStore(100, 0.001)

	const racers = 8

	var (
		wait     sync.WaitGroup
		mu       sync.Mutex
		accepted int
	)

	wait.Add(racers)

	for range racers {
		go func() {
			defer wait.Done()

			if dedup.Reserve("wanted") {
				mu.Lock()
				accepted++
				mu.Unlock()
			}
		}()
	}

	wait.Wait()

	if accepted != 1 {
		t.Fatalf("%d of %d concurrent requests were accepted, want exactly 1", accepted, racers)
	}
}

// TestAReleasedTrackCanBeAskedForAgain is the other half of the claim. Without
// it a track somebody was refused, or whose playlist write failed, would be
// unrequestable for the rest of the night with nothing to show why.
func TestAReleasedTrackCanBeAskedForAgain(t *testing.T) {
	dedup := store.NewDedupStore(100, 0.001)

	if !dedup.Reserve("wanted") {
		t.Fatal("the first claim was refused")
	}

	if dedup.Reserve("wanted") {
		t.Fatal("a claimed track was claimed twice")
	}

	dedup.Remove("wanted")

	if !dedup.Reserve("wanted") {
		t.Fatal("a released track could not be asked for again")
	}
}

// TestADeniedRequestReleasesItsClaim drives the real denial path, which is where
// the release has to happen for the room to notice.
func TestADeniedRequestReleasesItsClaim(t *testing.T) {
	dispatcher := newWalkTestDispatcher(t, &spotifyStub{})
	dedup := newDedupRecorder()
	dispatcher.dedup = dedup

	if !dispatcher.dedup.Reserve("refused") {
		t.Fatal("could not claim the track to set the test up")
	}

	dispatcher.releaseRequest("refused")

	if dedup.Has("refused") {
		t.Fatal("a denied request kept its claim, so nobody can ask for that track again")
	}
}

// TestThePendingQueueRefusesADuplicateTrack keeps one track to one entry.
//
// Two entries for the same track waiting at once means it plays twice in a row,
// and it also breaks progression detection, which reasons about the head of what
// we handed over.
func TestThePendingQueueRefusesADuplicateTrack(t *testing.T) {
	queue := newPendingQueue()

	if entry := queue.add(track("wanted", 3), "ana"); entry == nil {
		t.Fatal("the first request was refused")
	}

	if entry := queue.add(track("wanted", 3), "ben"); entry != nil {
		t.Fatalf("a second entry for the same track was accepted as %q", entry.ID)
	}

	assertOrder(t, queue, "wanted")
}

// TestARequestWeCannotDescribeIsRefused covers the request that used to be
// accepted invisibly.
//
// With no pending entry it had no queue row, so nobody could vote on it or take
// it out — while the claim it held stopped anyone asking for it again. The old
// comment promised it would "still play"; once committed, the walk skips it.
func TestARequestWeCannotDescribeIsRefused(t *testing.T) {
	// The stub refuses GetTrack, which is what a Spotify lookup failure looks
	// like at the point the queue row would be built.
	spotify := &spotifyStub{}
	dispatcher := newWalkTestDispatcher(t, spotify)
	dedup := newDedupRecorder()
	dispatcher.dedup = dedup
	dispatcher.frontend = nil

	if resolved := dispatcher.resolveTrack(context.Background(), nil, "unreadable"); resolved != nil {
		t.Fatalf("resolveTrack returned %+v for a track Spotify would not describe", resolved)
	}

	if entry := dispatcher.enqueueRequest(context.Background(), nil, "ana"); entry != nil {
		t.Fatal("a nil track produced a queue entry")
	}

	// And nothing reached the playlist, so the request is recoverable: the
	// requester can ask again rather than being told it is a duplicate of
	// something that never played.
	if len(spotify.playlistAdds) != 0 {
		t.Fatalf("appended %v for a request that was refused", spotify.playlistAdds)
	}
}

// TestQueuePositionCountsTheRoomsQueue covers a number that was always either
// absent or wrong.
//
// It used to be counted over the shadow queue — what has already been handed to
// Spotify — where a freshly accepted request is not, and usually never will be,
// because it is promoted straight out of pending at that moment. So the
// confirmation either carried no position or, if the filler happened to push the
// track first, the number one.
func TestQueuePositionCountsTheRoomsQueue(t *testing.T) {
	queue := newPendingQueue()
	queue.add(track("first", 3), "ana")
	queue.add(track("second", 3), "ben")
	queue.add(track("third", 3), "cal")

	for trackID, want := range map[string]int{"first": 1, "second": 2, "third": 3} {
		if got := queue.position(trackID); got != want {
			t.Errorf("position(%q) = %d, want %d", trackID, got, want)
		}
	}

	// Zero for a track nobody is waiting on, which is what suppresses the
	// position from the message entirely.
	if got := queue.position("never-asked-for"); got != 0 {
		t.Errorf("position of an unrequested track = %d, want 0", got)
	}
}

// TestQueuePositionFollowsTheVoting is the point of reporting it at all: the
// number has to mean the same thing the queue panel shows.
func TestQueuePositionFollowsTheVoting(t *testing.T) {
	queue := newPendingQueue()
	queue.add(track("first", 3), "ana")
	second := queue.add(track("second", 3), "ben")

	if err := queue.vote(second.ID, "cal", VoteUp); err != nil {
		t.Fatalf("vote: %v", err)
	}

	if got := queue.position("second"); got != 1 {
		t.Fatalf("position of a voted-up track = %d, want 1", got)
	}
}

// TestAPriorityConfirmationCarriesNoQueuePosition keeps the number off a message
// where it would be meaningless: a priority track is not waiting in the room's
// queue at all.
func TestAPriorityConfirmationCarriesNoQueuePosition(t *testing.T) {
	for _, key := range []string{"success.track_priority_playing", "success.track_priority_queued"} {
		if got := queuePositionMessageKey(key); got != "" {
			t.Errorf("queuePositionMessageKey(%q) = %q, want no position variant", key, got)
		}
	}

	if got := queuePositionMessageKey("success.track_added"); got != "success.track_added_with_queue" {
		t.Errorf("queuePositionMessageKey for a plain add = %q", got)
	}
}

// TestARemovalDuringAPushIsRefusedRatherThanIgnored covers the removal that
// reported success and then played anyway.
//
// The filler reads the pending queue and then makes several Spotify calls before
// posting. A removal landing inside that gap used to take the entry out, tell
// the administrator it had worked, and watch the track play. The hook fires from
// inside the Spotify call, which is that gap exactly.
func TestARemovalDuringAPushIsRefusedRatherThanIgnored(t *testing.T) {
	spotify := &spotifyStub{remaining: 5 * time.Second}
	dispatcher := newWalkTestDispatcher(t, spotify)

	entry := dispatcher.pending.add(track("doomed", 3), "ana")

	var (
		removeErr  error
		removeDone = make(chan struct{})
	)

	spotify.onAddToQueue = func() {
		// An administrator hits remove while the push is in flight.
		go func() {
			defer close(removeDone)

			removeErr = dispatcher.RemoveQueueEntry(context.Background(), entry.ID)
		}()

		time.Sleep(50 * time.Millisecond)
	}

	dispatcher.ensureNextTrackQueued(context.Background())

	<-removeDone

	if len(spotify.queued) != 1 {
		t.Fatalf("queued %v, want the push to have gone through once", spotify.queued)
	}

	// The track is with Spotify and beyond recall, so the only honest answer is
	// that it is no longer in the list being acted on. Reporting success would
	// leave the panel showing a row removed and the speakers playing it.
	if !errors.Is(removeErr, ErrUnknownQueueEntry) {
		t.Fatalf("removing a track mid-push returned %v, want %v", removeErr, ErrUnknownQueueEntry)
	}
}
