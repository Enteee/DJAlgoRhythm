package core

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"djalgorhythm/internal/chat/chattest"
)

// errBadGateway is what Spotify answered every push of "Take Me Out" with.
var errBadGateway = errors.New("failed to add track to queue: Bad gateway")

// newRefusalTestDispatcher builds a dispatcher at the moment of a push, with
// Spotify refusing the tracks in refused, and a room to tell.
func newRefusalTestDispatcher(t *testing.T, refused ...string) (*Dispatcher, *spotifyStub, *chattest.FakeFrontend) {
	t.Helper()

	spotify := &spotifyStub{activeDevice: true, currentTrackID: "song1", remaining: 5 * time.Second}
	spotify.addErr = make(map[string]error, len(refused))
	for _, id := range refused {
		spotify.addErr[id] = errBadGateway
	}

	dispatcher := newWalkTestDispatcher(t, spotify)
	dispatcher.dedup = newDedupRecorder()
	frontend := chattest.NewFake()
	frontend.Room = "room"
	dispatcher.frontend = frontend

	return dispatcher, spotify, frontend
}

// refusalNotices counts the room notices about refused tracks.
func refusalNotices(frontend *chattest.FakeFrontend) int {
	count := 0
	for _, sent := range frontend.Sent() {
		if slices.Contains(sent.Message.Keys(), "bot.track_refused") {
			count++
		}
	}

	return count
}

// TestARefusedRequestDoesNotBlockTheOnesBehindIt is the bug: Spotify refused
// the first request at every song change, and it stayed first in line while
// everything voted in behind it waited forever.
func TestARefusedRequestDoesNotBlockTheOnesBehindIt(t *testing.T) {
	dispatcher, spotify, frontend := newRefusalTestDispatcher(t, "refused")
	ctx := context.Background()
	dispatcher.enqueueRequest(ctx, track("refused", 3), "ana", "u_ana")
	dispatcher.enqueueRequest(ctx, track("next", 3), "sam", "u_sam")

	dispatcher.tryPushNext(ctx) // refused
	dispatcher.tryPushNext(ctx) // the loop's retry, a few seconds later in the same song

	if !slices.Equal(spotify.queued, []string{"next"}) {
		t.Fatalf("Spotify got %v, want the request behind the refused one", spotify.queued)
	}

	if waiting := trackIDs(dispatcher.pendingTracks()); !slices.Equal(waiting, []string{"refused"}) {
		t.Fatalf("waiting %v: one refusal must not drop the request yet", waiting)
	}

	if refusalNotices(frontend) != 0 {
		t.Fatal("the room was told about a single refusal")
	}
}

// TestRefusalsCountSongsNotAttempts holds the retries within one song to one
// strike, and gives up on the second song once Spotify has shown it takes
// other tracks.
func TestRefusalsCountSongsNotAttempts(t *testing.T) {
	dispatcher, spotify, frontend := newRefusalTestDispatcher(t, "refused")
	ctx := context.Background()
	// Claimed when the request was accepted, as the request path does.
	dispatcher.dedup.Reserve("refused")
	dispatcher.enqueueRequest(ctx, track("refused", 3), "ana", "u_ana")
	dispatcher.enqueueRequest(ctx, track("other", 3), "sam", "u_sam")

	// The loop looks several times during one song: one strike, and the
	// request behind it goes in instead.
	for range 3 {
		dispatcher.tryPushNext(ctx)
	}

	if got := trackIDs(dispatcher.pendingTracks()); !slices.Equal(got, []string{"refused"}) {
		t.Fatalf("waiting %v after one song, want the refused request still there", got)
	}

	// The next song is the one Spotify took, and the refused track fails again.
	spotify.currentTrackID = "other"
	dispatcher.tryPushNext(ctx)

	if got := len(dispatcher.pendingTracks()); got != 0 {
		t.Fatalf("still waiting after being refused during two songs (%d waiting)", got)
	}

	if !dispatcher.committed.has("refused") {
		t.Fatal("the refused request was not taken out of the running order")
	}

	if dispatcher.dedup.Has("refused") {
		t.Fatal("the refused track is still claimed, so nobody can ask for another try")
	}

	if n := refusalNotices(frontend); n != 1 {
		t.Fatalf("the room was told %d times, want once", n)
	}

	if dispatcher.refusals().failedDuring("refused", "other") {
		t.Fatal("a track given up on is still on the refusal record")
	}
}

// TestADeviceThatRefusesEverythingDropsNothing is what "Take Me Out" turned
// out to be: the device answered every command with a 502, whatever the track.
// That is not the tracks' fault, and dropping the room's requests one by one
// with "Spotify would not play this" would be wrong and misleading.
func TestADeviceThatRefusesEverythingDropsNothing(t *testing.T) {
	dispatcher, spotify, frontend := newRefusalTestDispatcher(t, "a", "b")
	ctx := context.Background()
	dispatcher.enqueueRequest(ctx, track("a", 3), "ana", "u_ana")
	dispatcher.enqueueRequest(ctx, track("b", 3), "sam", "u_sam")

	for _, song := range []string{"song1", "song2", "song3"} {
		spotify.currentTrackID = song
		dispatcher.tryPushNext(ctx)
		dispatcher.tryPushNext(ctx)
	}

	if got := trackIDs(dispatcher.pendingTracks()); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("waiting %v, want both requests kept while nothing at all gets through", got)
	}

	if refusalNotices(frontend) != 0 {
		t.Fatal("the room was blamed on the tracks for a device that refuses everything")
	}
}

// TestNoDeviceIsNotTheTracksFault keeps a push that failed for want of a
// device from counting against the track.
func TestNoDeviceIsNotTheTracksFault(t *testing.T) {
	dispatcher, spotify, _ := newRefusalTestDispatcher(t, "refused")
	ctx := context.Background()
	dispatcher.enqueueRequest(ctx, track("refused", 3), "ana", "u_ana")
	spotify.activeDevice = false

	for _, song := range []string{"song1", "song2", "song3"} {
		spotify.currentTrackID = song
		dispatcher.tryPushNext(ctx)
	}

	if got := len(dispatcher.pendingTracks()); got != 1 {
		t.Fatalf("a request was dropped because the device was away (%d waiting)", got)
	}
}

// TestARefusedPlaylistTrackIsPassedOverQuietly gives up on a walk track
// Spotify keeps refusing, without telling anyone: nobody asked for it. With it
// the last unplayed track, the walk would otherwise offer it forever and the
// autodj would never step in.
func TestARefusedPlaylistTrackIsPassedOverQuietly(t *testing.T) {
	dispatcher, spotify, frontend := newRefusalTestDispatcher(t, "p1")
	spotify.playlist = playlistOf("p1")
	ctx := context.Background()

	dispatcher.tryPushNext(ctx) // p1 refused during the first song

	// Somebody's request goes through meanwhile, so the device works.
	dispatcher.enqueueRequest(ctx, track("req", 3), "ana", "u_ana")
	dispatcher.tryPushNext(ctx)

	spotify.currentTrackID = "req"
	if exhausted := dispatcher.tryPushNext(ctx); exhausted {
		t.Fatal("the walk ran dry before the track was given up on")
	}

	if !dispatcher.committed.has("p1") {
		t.Fatal("the walk will keep offering a track Spotify keeps refusing")
	}

	if exhausted := dispatcher.tryPushNext(ctx); !exhausted {
		t.Fatal("with its one track given up on, the walk should leave the floor to the autodj")
	}

	if refusalNotices(frontend) != 0 {
		t.Fatal("the room was told about a playlist track nobody asked for")
	}
}

// TestASuccessfulPushClearsTheRecord starts a track's count over once Spotify
// takes it.
func TestASuccessfulPushClearsTheRecord(t *testing.T) {
	dispatcher, spotify, _ := newRefusalTestDispatcher(t, "flaky")
	ctx := context.Background()
	dispatcher.enqueueRequest(ctx, track("flaky", 3), "ana", "u_ana")

	dispatcher.tryPushNext(ctx) // refused once

	spotify.currentTrackID = "song2"
	delete(spotify.addErr, "flaky")
	dispatcher.tryPushNext(ctx) // taken

	if !slices.Equal(spotify.queued, []string{"flaky"}) {
		t.Fatalf("Spotify got %v, want the track once it was accepted", spotify.queued)
	}

	if dispatcher.refusals().failedDuring("flaky", "song1") {
		t.Fatal("a track Spotify took is still on the refusal record")
	}
}

// TestSkippingPassesOverARefusedTrack holds an administrator's skip to the
// same rule as the loop.
func TestSkippingPassesOverARefusedTrack(t *testing.T) {
	dispatcher, spotify, _ := newRefusalTestDispatcher(t, "refused")
	ctx := context.Background()
	dispatcher.enqueueRequest(ctx, track("refused", 3), "ana", "u_ana")
	dispatcher.enqueueRequest(ctx, track("next", 3), "sam", "u_sam")

	dispatcher.tryPushNext(ctx) // refused during this song

	if err := dispatcher.SkipCurrentTrack(ctx); err != nil {
		t.Fatalf("skip failed: %v", err)
	}

	if !slices.Equal(spotify.queued, []string{"next"}) {
		t.Fatalf("Spotify got %v, want the skip to line up the request behind the refused one", spotify.queued)
	}
}
