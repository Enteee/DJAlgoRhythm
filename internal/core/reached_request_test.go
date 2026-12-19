package core

import (
	"context"
	"testing"
	"time"
)

// TestARequestSpotifyReachesThroughThePlaylistPlaysOnce is the double play.
//
// The request was appended to the playlist right after the playing track, and
// Spotify, playing the playlist, reached it on its own before the push lead.
// It stayed pending, was handed to Spotify again at the end of the song, and
// played twice; while it waited, the autodj could not step in either.
func TestARequestSpotifyReachesThroughThePlaylistPlaysOnce(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "requested")}
	dispatcher := newWalkTestDispatcher(t, spotify)
	dispatcher.committed.commit("p1", commitReasonQueued, true)
	dispatcher.enqueueRequest(context.Background(), track("requested", 3), "guest", "guest")

	// Spotify is playing the request, nearly over: the moment of the push.
	spotify.currentTrackID = "requested"
	spotify.remaining = 5 * time.Second

	dispatcher.tryPushNext(context.Background())

	for _, queued := range spotify.queued {
		if queued == "requested" {
			t.Fatal("the request that is already playing was handed to Spotify again")
		}
	}

	if waiting := dispatcher.pendingTracks(); len(waiting) != 0 {
		t.Fatalf("the playing request still waits in the queue: %v", waiting)
	}

	if !dispatcher.committed.has("requested") {
		t.Fatal("the playing request was not recorded as used, so the walk could offer it again")
	}
}
