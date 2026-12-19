package core

import (
	"context"
	"testing"
	"time"
)

// shadowIDs renders the shadow queue as track IDs, which is what every
// reconciliation assertion here is really about.
func shadowIDs(d *Dispatcher) []string {
	items := d.shadowQueueSnapshot()
	out := make([]string, 0, len(items))

	for i := range items {
		out = append(out, items[i].TrackID)
	}

	return out
}

func assertShadow(t *testing.T, d *Dispatcher, want ...string) {
	t.Helper()

	got := shadowIDs(d)
	if len(got) != len(want) {
		t.Fatalf("shadow queue = %v, want %v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("shadow queue = %v, want %v", got, want)
		}
	}
}

// TestATrackFollowingItselfStillDrains is the regression test for the worst of
// the queue defects.
//
// Progression used to be detected by comparing the playing track with the one
// seen on the previous tick, which is silently equal when a track follows
// itself. The entry never drained, so we went on believing we owned what played
// next and pushed nothing more. Now the second copy waits behind the first, and
// drains as soon as the player moves on from it.
func TestATrackFollowingItselfStillDrains(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})

	// Two copies of one track queued behind "a" — which is what the old
	// push/skip race produced, and what a playlist holding a track twice
	// produces legitimately.
	dispatcher.addToShadowQueue(track("b", 3), sourceWalk, "a")
	dispatcher.addToShadowQueue(track("b", 3), sourceWalk, "a")

	// The first copy starts. Only it drains: the second is still waiting, and
	// stopping at the playing track is what keeps us from eating it.
	if drained := dispatcher.reconcileShadowQueue("b"); drained != 1 {
		t.Fatalf("drained %d on the first copy starting, want 1", drained)
	}

	assertShadow(t, dispatcher, "b")

	// Still "b" on the next tick: the first copy playing on, as far as anyone
	// can tell, so the second must stay.
	if drained := dispatcher.reconcileShadowQueue("b"); drained != 0 {
		t.Fatalf("drained %d while a copy of it was still playing, want 0", drained)
	}

	// Once the player has moved on, the second copy has been and gone.
	if drained := dispatcher.reconcileShadowQueue("c"); drained != 1 {
		t.Fatalf("drained %d after the player moved on, want 1", drained)
	}

	assertShadow(t, dispatcher)
}

// TestASecondQueuedTrackWaitsForTheFirst is the off-by-one a priority request
// caused at a party: it went in behind a request already handed to Spotify,
// both anchored to the playing track, and once the first started the second
// looked skipped. It was dropped while still waiting, and from then on every
// track we pushed disappeared from the room's queue a song early.
func TestASecondQueuedTrackWaitsForTheFirst(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})

	dispatcher.addToShadowQueue(track("butterflies", 3), sourceRequest, "insta")
	dispatcher.addToShadowQueue(track("macarena", 3), sourcePriority, "insta")

	if drained := dispatcher.reconcileShadowQueue("butterflies"); drained != 1 {
		t.Fatalf("drained %d when the first started, want 1", drained)
	}

	// The next tick, the first still playing: the second is still waiting.
	if drained := dispatcher.reconcileShadowQueue("butterflies"); drained != 0 {
		t.Fatalf("drained %d while the track it waits behind plays, want 0", drained)
	}

	assertShadow(t, dispatcher, "macarena")

	if drained := dispatcher.reconcileShadowQueue("macarena"); drained != 1 {
		t.Fatalf("drained %d when it started, want 1", drained)
	}

	assertShadow(t, dispatcher)
}

// TestATrackQueuedBehindItselfIsNotDrainedEarly guards the ordering inside
// judgeShadowHead.
//
// Asking "is this the playing track?" before "has the player left the anchor?"
// would drop the entry the instant it was recorded, because both IDs are the
// same track. It has to mean "not yet".
func TestATrackQueuedBehindItselfIsNotDrainedEarly(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})

	dispatcher.addToShadowQueue(track("a", 3), sourceWalk, "a")

	if drained := dispatcher.reconcileShadowQueue("a"); drained != 0 {
		t.Fatalf("drained %d while the anchor was still playing, want 0", drained)
	}

	assertShadow(t, dispatcher, "a")

	// Once something else plays, the queued copy has been and gone.
	if drained := dispatcher.reconcileShadowQueue("c"); drained != 1 {
		t.Fatalf("drained %d after the player moved on, want 1", drained)
	}

	assertShadow(t, dispatcher)
}

func TestReconciliationHoldsWhileTheAnchorPlays(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dispatcher.addToShadowQueue(track("b", 3), sourceWalk, "a")

	// Same reading twice over, which is what a paused player looks like.
	if drained := dispatcher.reconcileShadowQueue("a"); drained != 0 {
		t.Fatalf("drained %d with the anchor still playing, want 0", drained)
	}

	if drained := dispatcher.reconcileShadowQueue("a"); drained != 0 {
		t.Fatalf("drained %d on a second look, want 0", drained)
	}

	assertShadow(t, dispatcher, "b")
}

func TestAnUnreadablePlayerChangesNothing(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dispatcher.addToShadowQueue(track("b", 3), sourceWalk, "a")

	if drained := dispatcher.reconcileShadowQueue(""); drained != 0 {
		t.Fatalf("drained %d with no readable player, want 0", drained)
	}

	assertShadow(t, dispatcher, "b")
}

// TestAnAnchorlessEntryWaitsForItsOwnTrack covers a push made while the player
// could not be read. There is no anchor to leave, so the only progress visible
// is the track itself starting.
func TestAnAnchorlessEntryWaitsForItsOwnTrack(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dispatcher.addToShadowQueue(track("b", 3), sourceWalk, "")

	if drained := dispatcher.reconcileShadowQueue("something-else"); drained != 0 {
		t.Fatalf("drained %d with nothing to conclude, want 0", drained)
	}

	if drained := dispatcher.reconcileShadowQueue("b"); drained != 1 {
		t.Fatalf("drained %d once it started playing, want 1", drained)
	}
}

// TestASkipPastOurTrackDrainsIt covers an administrator skipping straight over
// something we had queued: the player has left the anchor and is not playing our
// entry, so the entry is gone whether it played or not.
func TestASkipPastOurTrackDrainsIt(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dispatcher.addToShadowQueue(track("b", 3), sourceWalk, "a")

	if drained := dispatcher.reconcileShadowQueue("z"); drained != 1 {
		t.Fatalf("drained %d after the player moved somewhere else, want 1", drained)
	}

	assertShadow(t, dispatcher)
}

// TestTheAgeReaperIsMeasuredInMinutes pins the ceiling down.
//
// It used to be two hours, which is also how long the room could be left to
// Spotify's own autoplay if an entry ever leaked. The reaper is a backstop, so
// what matters is that it is on the order of a few tracks.
func TestTheAgeReaperIsMeasuredInMinutes(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dispatcher.config.App.ShadowQueueMaxAgeMinutes = DefaultShadowQueueMaxAgeMinutes

	dispatcher.addToShadowQueue(track("fresh", 3), sourceWalk, "a")
	dispatcher.addToShadowQueue(track("stuck", 3), sourceWalk, "a")

	// Backdate one entry past the ceiling.
	dispatcher.shadowQueueMutex.Lock()
	dispatcher.shadowQueue[1].AddedAt = time.Now().Add(
		-time.Duration(DefaultShadowQueueMaxAgeMinutes+1) * time.Minute)
	dispatcher.shadowQueueMutex.Unlock()

	if removed := dispatcher.removeOldShadowQueueItems(); removed != 1 {
		t.Fatalf("reaped %d entries, want 1", removed)
	}

	assertShadow(t, dispatcher, "fresh")

	if DefaultShadowQueueMaxAgeMinutes >= 60 {
		t.Fatalf("max shadow queue age is %d minutes, which is back to leaving the room"+
			" to Spotify for an hour or more", DefaultShadowQueueMaxAgeMinutes)
	}
}

// TestASkipAndTheFillerCannotBothQueueATrack is the push/skip race.
//
// Both paths used to read the shadow queue size and then post, with nothing
// holding the gap. The hook fires from inside the Spotify call — precisely the
// window the bug lived in — so the reentrant caller arrives at the worst possible
// moment rather than a hopefully-unlucky one.
func TestASkipAndTheFillerCannotBothQueueATrack(t *testing.T) {
	spotify := &spotifyStub{remaining: 5 * time.Second}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.config.App.QueuePushLeadSecs = DefaultQueuePushLeadSecs
	dispatcher.pending.add(track("wanted", 3), "ana", "ana")

	reentered := false
	spotify.onAddToQueue = func() {
		if reentered {
			return
		}

		reentered = true

		// An administrator hits skip in the window between us deciding to push
		// and Spotify recording it. Under the push lock this blocks until the
		// first push is recorded, then finds the track already ours.
		go dispatcher.ensureNextTrackQueued(context.Background())

		// Give that goroutine every chance to get in first.
		time.Sleep(50 * time.Millisecond)
	}

	dispatcher.pushMutex.Lock()
	dispatcher.pushNextTrackLocked(context.Background(), track("wanted", 3), sourceRequest, "")
	dispatcher.pushMutex.Unlock()

	// Let the skip path finish whatever it was going to do.
	time.Sleep(100 * time.Millisecond)

	if !reentered {
		t.Fatal("the hook never fired, so this test proved nothing")
	}

	if len(spotify.queued) != 1 {
		t.Fatalf("queued %v, want the track handed over exactly once", spotify.queued)
	}
}
