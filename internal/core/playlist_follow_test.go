package core

import (
	"context"
	"testing"
	"time"
)

func walkFrom(t *testing.T, dispatcher *Dispatcher, playingID string) []Track {
	t.Helper()

	candidates, source, err := dispatcher.nextCandidates(context.Background(), playingID)
	if err != nil {
		t.Fatalf("nextCandidates: %v", err)
	}

	if source != sourceWalk {
		t.Fatalf("source = %q, want the playlist walk", source)
	}

	return candidates
}

func assertCursor(t *testing.T, dispatcher *Dispatcher, playlist []Track, want int) {
	t.Helper()

	if got := playlistCursor(playlist, dispatcher.committed.walked()); got != want {
		t.Fatalf("cursor = %d, want %d", got, want)
	}
}

// TestAHandStartedPlaylistSongIsPlayedAndMovesTheCursor. Somebody jumps ahead
// in the Spotify app; the walk carries on after the song they chose rather than
// going back to the ones they jumped over, and never offers the song itself.
func TestAHandStartedPlaylistSongIsPlayedAndMovesTheCursor(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "p2", "p3", "p4", "p5")}
	dispatcher := newWalkTestDispatcher(t, spotify)
	dispatcher.committed.commit("p1", commitReasonQueued, true)

	assertCandidates(t, walkFrom(t, dispatcher, "p4"), "p5")
	assertCursor(t, dispatcher, spotify.playlist, 3)

	if !dispatcher.committed.has("p4") {
		t.Fatal("the hand-started song was not recorded as played")
	}
}

// TestAHandStartedSongAheadOfTheCursorNeverReplays. A song started further
// back than the cursor is recorded too, so the walk does not play it twice.
func TestAHandStartedSongAheadOfTheCursorNeverReplays(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "p2", "p3", "p4")}
	dispatcher := newWalkTestDispatcher(t, spotify)
	dispatcher.committed.commit("p3", commitReasonQueued, true)

	// p2 is behind the cursor: recorded, the cursor stays.
	assertCandidates(t, walkFrom(t, dispatcher, "p2"), "p4")
	assertCursor(t, dispatcher, spotify.playlist, 2)

	if !dispatcher.committed.has("p2") {
		t.Fatal("a song started behind the cursor was not recorded as played")
	}
}

// TestAHandStartedSongNeverMovesTheCursorBack: jumping backwards by hand plays
// one song; the walk then carries on where it was, not from there.
func TestAHandStartedSongNeverMovesTheCursorBack(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "p2", "p3", "p4", "p5")}
	dispatcher := newWalkTestDispatcher(t, spotify)
	dispatcher.committed.commit("p4", commitReasonQueued, true)

	assertCandidates(t, walkFrom(t, dispatcher, "p1"), "p5")
	assertCursor(t, dispatcher, spotify.playlist, 3)
}

// TestAHandStartedEarlierAIPickMovesTheCursor is Christmas Eve: the
// playlist's last song, an AI pick from over an hour before, started again in
// the Spotify app. It counts like any song started by hand, so the walk is
// spent and the AI DJ picks next instead of the walk going back.
func TestAHandStartedEarlierAIPickMovesTheCursor(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "p2", "p3", "ai")}
	dispatcher := newWalkTestDispatcher(t, spotify)
	dispatcher.committed.commit("p1", commitReasonQueued, true)
	dispatcher.committed.commit("ai", commitReasonQueued, false)
	backdate(dispatcher.committed, time.Hour)

	assertCandidates(t, walkFrom(t, dispatcher, "ai"))
	assertCursor(t, dispatcher, spotify.playlist, 3)
}

// TestOurOwnPushPlayingDoesNotMoveTheCursor. A request or AI pick we handed
// over sits at the tail; while it plays as handed over the walk must not jump
// there and abandon everything in between.
func TestOurOwnPushPlayingDoesNotMoveTheCursor(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "p2", "p3", "requested")}
	dispatcher := newWalkTestDispatcher(t, spotify)
	dispatcher.committed.commit("p1", commitReasonQueued, true)
	dispatcher.committed.commit("requested", commitReasonQueued, false)

	assertCandidates(t, walkFrom(t, dispatcher, "requested"), "p2", "p3")
	assertCursor(t, dispatcher, spotify.playlist, 0)
}

// TestAPendingRequestReachedThroughThePlaylistDoesNotMoveTheCursor. Spotify
// can reach a waiting request at the tail on its own; that is the room's
// request settling, not a song started outside the bot, so a skip still plays
// the playlist from where the walk was.
func TestAPendingRequestReachedThroughThePlaylistDoesNotMoveTheCursor(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "p2", "requested"), currentTrackID: "requested"}
	dispatcher := newSkipTestDispatcher(t, spotify)
	dispatcher.config.App.QueuePushLeadSecs = DefaultQueuePushLeadSecs
	dispatcher.pending.add(track("requested", 3), "ana", "ana")

	if err := dispatcher.SkipCurrentTrack(context.Background()); err != nil {
		t.Fatalf("SkipCurrentTrack: %v", err)
	}

	if len(spotify.queued) != 1 || spotify.queued[0] != "p1" {
		t.Fatalf("queued %v, want the walk to carry on from the top", spotify.queued)
	}
}

// TestNothingPlayingFollowsNothing: a paused or unreadable player says nothing
// about where the room is.
func TestNothingPlayingFollowsNothing(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "p2", "p3")}
	dispatcher := newWalkTestDispatcher(t, spotify)

	assertCandidates(t, walkFrom(t, dispatcher, ""), "p1", "p2", "p3")
	assertCursor(t, dispatcher, spotify.playlist, -1)
}

// TestJumpingAheadThenSkippingCarriesOnAfterTheJump: start a song further down
// in the Spotify app, press skip, and the next song is the one after it.
func TestJumpingAheadThenSkippingCarriesOnAfterTheJump(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "p2", "p3", "p4", "p5"), currentTrackID: "p4"}
	dispatcher := newSkipTestDispatcher(t, spotify)
	dispatcher.config.App.QueuePushLeadSecs = DefaultQueuePushLeadSecs
	dispatcher.committed.commit("p1", commitReasonQueued, true)

	if err := dispatcher.SkipCurrentTrack(context.Background()); err != nil {
		t.Fatalf("SkipCurrentTrack: %v", err)
	}

	if len(spotify.queued) != 1 || spotify.queued[0] != "p5" {
		t.Fatalf("queued %v, want the song after the one started by hand", spotify.queued)
	}
}

// TestJumpingToTheLastSongThenSkippingAsksTheAIDJ is what happened at 19:29
// on Christmas Eve: the last song started by hand, then skip. The walk is
// spent, so the AI DJ picks, rather than the walk going back to where it was.
func TestJumpingToTheLastSongThenSkippingAsksTheAIDJ(t *testing.T) {
	spotify := &recommendingStub{spotifyStub: spotifyStub{
		playlist:       playlistOf("p1", "p2", "p3", "last"),
		currentTrackID: "last",
	}}
	dispatcher := newSkipTestDispatcher(t, &spotify.spotifyStub)
	dispatcher.spotify = spotify
	dispatcher.dedup = newDedupRecorder()
	dispatcher.config.App.QueuePushLeadSecs = DefaultQueuePushLeadSecs
	dispatcher.committed.commit("p1", commitReasonQueued, true)

	if err := dispatcher.SkipCurrentTrack(context.Background()); err != nil {
		t.Fatalf("SkipCurrentTrack: %v", err)
	}

	if spotify.recommendations != 1 {
		t.Fatalf("recommendations = %d, want the AI DJ asked once", spotify.recommendations)
	}

	if len(spotify.queued) != 1 || spotify.queued[0] != "suggested" {
		t.Fatalf("queued %v, want the AI DJ's pick, not a song from the playlist", spotify.queued)
	}
}
