package core

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/chat/chattest"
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

	if entry := queue.add(track("wanted", 3), "ana", "ana"); entry == nil {
		t.Fatal("the first request was refused")
	}

	if entry := queue.add(track("wanted", 3), "ben", "ben"); entry != nil {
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

	if entry := dispatcher.enqueueRequest(context.Background(), nil, "ana", "ana"); entry != nil {
		t.Fatal("a nil track produced a queue entry")
	}

	// And nothing reached the playlist, so the request is recoverable: the
	// requester can ask again rather than being told it is a duplicate of
	// something that never played.
	if len(spotify.playlistAdds) != 0 {
		t.Fatalf("appended %v for a request that was refused", spotify.playlistAdds)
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

	entry := dispatcher.pending.add(track("doomed", 3), "ana", "ana")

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

// TestPlayNextHandsTheTrackOverAndLocksIt covers the admin-only "next" control.
//
// It is the button-shaped twin of a "prio:" chat request, and deliberately needs
// no language model: where the chat route depends on a model call succeeding,
// this one cannot silently decline.
func TestPlayNextHandsTheTrackOverAndLocksIt(t *testing.T) {
	spotify := &spotifyStub{remaining: time.Minute, playlist: playlistOf("p1", "p2")}
	dispatcher := newWalkTestDispatcher(t, spotify)

	dispatcher.pending.add(track("first", 3), "ana", "ana")
	chosen := dispatcher.pending.add(track("chosen", 3), "ben", "ben")

	if err := dispatcher.PlayQueueEntryNext(context.Background(), chosen.ID); err != nil {
		t.Fatalf("PlayQueueEntryNext: %v", err)
	}

	// Handed over, which is what "locked" means: Spotify's queue is append-only.
	if len(spotify.queued) != 1 || spotify.queued[0] != "chosen" {
		t.Fatalf("queued %v, want [chosen]", spotify.queued)
	}

	// It left the pending list, so the panel shows it in the committed zone
	// rather than twice.
	if _, waiting := dispatcher.pending.entryIDForTrack("chosen"); waiting {
		t.Fatal("chosen is still waiting in the pending queue")
	}

	// The track somebody else asked for is untouched and still waiting.
	if remaining := dispatcher.pending.snapshot(); len(remaining) != 1 || remaining[0].Track.ID != "first" {
		t.Fatalf("pending = %v, want only the other request", ids(remaining))
	}

	// And it must not be offered by the walk again, nor move the cursor: a
	// request sits at the playlist's tail, so counting it as walked would
	// abandon everything before it.
	if !dispatcher.committed.has("chosen") {
		t.Fatal("the pushed track was not committed, so the walk can offer it again")
	}

	assertCandidates(t, dispatcher.walkPlaylist(spotify.playlist), "p1", "p2")
}

// TestPlayNextOnAnUnknownEntryIsRefused covers the row that reached Spotify, or
// was removed, between the panel being drawn and the button being pressed.
func TestPlayNextOnAnUnknownEntryIsRefused(t *testing.T) {
	spotify := &spotifyStub{remaining: time.Minute}
	dispatcher := newWalkTestDispatcher(t, spotify)

	err := dispatcher.PlayQueueEntryNext(context.Background(), "never-existed")
	if !errors.Is(err, ErrUnknownQueueEntry) {
		t.Fatalf("PlayQueueEntryNext on an unknown entry = %v, want %v", err, ErrUnknownQueueEntry)
	}

	if len(spotify.queued) != 0 {
		t.Fatalf("queued %v for an entry that does not exist", spotify.queued)
	}
}

// TestPlayNextIsHonestWhenSomethingIsAlreadyQueued pins the one limitation down.
//
// Spotify's queue is append-only, so a track pushed while one of ours is already
// waiting lands behind it. The control does not pretend otherwise: both sit in
// the committed zone, in the order they will actually play.
func TestPlayNextIsHonestWhenSomethingIsAlreadyQueued(t *testing.T) {
	spotify := &spotifyStub{remaining: time.Minute}
	dispatcher := newWalkTestDispatcher(t, spotify)

	// Something of ours is already with Spotify.
	dispatcher.addToShadowQueue(track("already", 3), sourceWalk, "playing")

	chosen := dispatcher.pending.add(track("chosen", 3), "ben", "ben")

	if err := dispatcher.PlayQueueEntryNext(context.Background(), chosen.ID); err != nil {
		t.Fatalf("PlayQueueEntryNext: %v", err)
	}

	assertShadow(t, dispatcher, "already", "chosen")
}

// TestASongThatHasPlayedCanBeAskedForAgain: the dedup store holds only what is
// waiting, queued or playing. A guest can ask again for a song the night
// already had once it has finished, not while it plays, and not while it is
// waiting again.
func TestASongThatHasPlayedCanBeAskedForAgain(t *testing.T) {
	ctx := context.Background()
	dispatcher := newWalkTestDispatcher(t, &spotifyStub{})

	if !dispatcher.dedup.Reserve("earlier") {
		t.Fatal("could not claim the track to set the test up")
	}

	dispatcher.followPlayingClaim("earlier")

	if dispatcher.dedup.Reserve("earlier") {
		t.Fatal("a song was asked for again while it played")
	}

	dispatcher.followPlayingClaim("next")

	if !dispatcher.dedup.Reserve("earlier") {
		t.Fatal("a song that has played could not be asked for again")
	}

	// Asked for again and waiting: the next track change must not release it.
	dispatcher.enqueueRequest(ctx, track("earlier", 3), "ana", "ana")
	dispatcher.followPlayingClaim("earlier-but-not")
	dispatcher.followPlayingClaim("another")

	if dispatcher.dedup.Reserve("earlier") {
		t.Fatal("a waiting request lost its claim")
	}

	if dispatcher.dedup.Reserve("another") {
		t.Fatal("the playing song is not claimed")
	}
}

// TestAPlaylistSongIsNotADuplicateAfterARestart: the playlist is the night's
// record, not a list of what may not be asked for. Loading it at startup no
// longer claims its songs.
func TestAPlaylistSongIsNotADuplicateAfterARestart(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "p2")}
	dispatcher := newWalkTestDispatcher(t, spotify)

	if err := dispatcher.loadPlaylistSnapshot(context.Background()); err != nil {
		t.Fatal(err)
	}

	if !dispatcher.dedup.Reserve("p1") {
		t.Fatal("a song in the playlist was refused as a duplicate")
	}
}

// TestAGuestWaitsBeforeAskingForASongAgain: once a song has played a guest may
// ask for it again only after --committed-track-max-age-hours, and is told
// how long that is; an admin need not wait. The autodj never replays it.
func TestAGuestWaitsBeforeAskingForASongAgain(t *testing.T) {
	ctx := context.Background()
	dispatcher := newWalkTestDispatcher(t, &spotifyStub{})
	frontend := chattest.NewFake()
	frontend.Admins["boss"] = true
	dispatcher.frontend = frontend
	dispatcher.config.App.CommittedTrackMaxAgeHours = 1.5

	dispatcher.committed.commit("earlier", commitReasonQueued, true)
	dispatcher.committed.mu.Lock()
	record := dispatcher.committed.seen["earlier"]
	record.at = time.Now().Add(-time.Hour)
	dispatcher.committed.seen["earlier"] = record
	dispatcher.committed.mu.Unlock()

	guest := &chat.Message{ID: "m1", ChatID: "room", SenderID: "ana"}
	if dispatcher.claimRequest(ctx, &MessageContext{}, guest, "earlier") {
		t.Fatal("a guest asked again for a song that played an hour ago")
	}

	sent := frontend.Sent()
	if len(sent) != 1 || sent[0].Message.Keys()[0] != "success.played_recently" {
		t.Fatalf("the guest was told %+v", sent)
	}

	if !strings.Contains(sent[0].Text, "30 min") {
		t.Errorf("the guest was not told how long to wait: %q", sent[0].Text)
	}

	admin := &chat.Message{ID: "m2", ChatID: "room", SenderID: "boss"}
	if !dispatcher.claimRequest(ctx, &MessageContext{}, admin, "earlier") {
		t.Fatal("an admin had to wait")
	}

	// Waiting again now, so a guest is told it is a duplicate.
	if dispatcher.claimRequest(ctx, &MessageContext{}, guest, "earlier") {
		t.Fatal("a guest claimed a song an admin's request holds")
	}

	dispatcher.committed.mu.Lock()
	record = dispatcher.committed.seen["earlier"]
	record.at = time.Now().Add(-2 * time.Hour)
	dispatcher.committed.seen["earlier"] = record
	dispatcher.committed.mu.Unlock()
	dispatcher.dedup.Remove("earlier")

	if !dispatcher.claimRequest(ctx, &MessageContext{}, guest, "earlier") {
		t.Fatal("a guest could not ask again after the wait")
	}
}
