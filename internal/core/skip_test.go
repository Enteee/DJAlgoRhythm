package core

import (
	"context"
	"testing"
)

// newSkipTestDispatcher builds a dispatcher able to skip.
func newSkipTestDispatcher(t *testing.T, spotify *spotifyStub) *Dispatcher {
	t.Helper()

	return newQueueTestDispatcher(t, spotify)
}

// TestSkippingWithAnEmptyRoomQueueStillPlaysThePlaylist is the bug this fixes.
//
// "Put our next track in place first" used to read only the pending queue, so
// an empty room queue counted as nothing to play even with a playlist full of
// unplayed songs. The skip then handed the floor to Spotify — and at the end of
// the playing context that is not autoplay, it is silence.
func TestSkippingWithAnEmptyRoomQueueStillPlaysThePlaylist(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "p2")}
	dispatcher := newSkipTestDispatcher(t, spotify)

	if err := dispatcher.SkipCurrentTrack(context.Background()); err != nil {
		t.Fatalf("SkipCurrentTrack: %v", err)
	}

	if len(spotify.queued) != 1 || spotify.queued[0] != "p1" {
		t.Fatalf("queued %v before skipping, want the next playlist track", spotify.queued)
	}

	if spotify.skips != 1 {
		t.Fatalf("skips = %d, want 1", spotify.skips)
	}

	// And it is used up, or the walk would offer it again a moment later.
	if !dispatcher.committed.has("p1") {
		t.Error("the track queued by the skip was not recorded as used")
	}
}

// TestSkippingWithNothingLeftAsksTheAutodj. An empty queue and a spent
// playlist is precisely what the autodj is for, so a skip reaches for it
// rather than refusing.
//
// Directly, without the approval prompt the queue loop uses: the gap being
// filled is the one the administrator just created by pressing skip, so asking
// them to approve its replacement is a round trip to confirm their own
// decision.
func TestSkippingWithNothingLeftAsksTheAutodj(t *testing.T) {
	spotify := &recommendingStub{spotifyStub: spotifyStub{}}
	dispatcher := newSkipTestDispatcher(t, &spotify.spotifyStub)
	dispatcher.spotify = spotify
	dispatcher.dedup = newDedupRecorder()

	if err := dispatcher.SkipCurrentTrack(context.Background()); err != nil {
		t.Fatalf("SkipCurrentTrack: %v", err)
	}

	if spotify.recommendations != 1 {
		t.Fatalf("recommendations = %d, want the autodj asked once", spotify.recommendations)
	}

	if len(spotify.queued) != 1 || spotify.queued[0] != "suggested" {
		t.Fatalf("queued %v, want the recommended track", spotify.queued)
	}

	if spotify.skips != 1 {
		t.Fatalf("skips = %d, want the skip to have gone ahead", spotify.skips)
	}

	// Recorded like any other addition, so it is not offered again and the
	// night has a record of what played.
	if !dispatcher.committed.has("suggested") {
		t.Error("the recommended track was not recorded as used")
	}

	if len(spotify.playlistAdds) != 1 {
		t.Errorf("playlist adds = %v, want the recommendation appended", spotify.playlistAdds)
	}
}

// TestSkippingPrefersARequestOverThePlaylist keeps the room's choice ahead of
// the autodj's, which is the whole reason the queue exists.
func TestSkippingPrefersARequestOverThePlaylist(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1")}
	dispatcher := newSkipTestDispatcher(t, spotify)
	dispatcher.pending.add(track("requested", 3), "ana", "ana")

	if err := dispatcher.SkipCurrentTrack(context.Background()); err != nil {
		t.Fatalf("SkipCurrentTrack: %v", err)
	}

	if len(spotify.queued) != 1 || spotify.queued[0] != "requested" {
		t.Fatalf("queued %v, want the request ahead of the playlist", spotify.queued)
	}
}
