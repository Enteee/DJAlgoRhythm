package core

import (
	"context"
	"sync"
	"testing"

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
