package core

import (
	"context"
	"errors"
	"slices"
	"testing"

	"djalgorhythm/internal/chat/chattest"
)

// newClearTestDispatcher builds a dispatcher that can clear the playlist, with
// "now" playing and the AI DJ answering "fresh".
func newClearTestDispatcher(t *testing.T) (*Dispatcher, *spotifyStub, *dedupRecorder) {
	t.Helper()

	spotify := &spotifyStub{
		activeDevice:   true,
		currentTrack:   track("now", 3),
		currentTrackID: "fresh",
		playlist:       playlistOf("old1", "old2"),
		recommend:      "fresh",
		tracks:         map[string]*Track{"fresh": track("fresh", 3)},
	}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dedup := newDedupRecorder()
	dispatcher.dedup = dedup

	return dispatcher, spotify, dedup
}

func TestClearingThePlaylistStartsAfreshFromOneSong(t *testing.T) {
	dispatcher, spotify, dedup := newClearTestDispatcher(t)
	dispatcher.pending.add(track("asked", 3), "ana", "u_ana")
	dedup.Add("asked")

	if err := dispatcher.ClearPlaylist(context.Background()); err != nil {
		t.Fatalf("ClearPlaylist: %v", err)
	}

	if !slices.Equal(spotify.replacedWith, []string{"fresh"}) {
		t.Errorf("playlist replaced with %v, want exactly the new song", spotify.replacedWith)
	}

	// By its own URI: "the playlist from 0" was read against the player's old
	// copy of the playlist and restarted the playing song instead.
	if !slices.Equal(spotify.played, []string{"fresh"}) {
		t.Errorf("played %v, want the new song itself", spotify.played)
	}

	if len(dispatcher.pending.snapshot()) != 0 {
		t.Error("the waiting requests are still there")
	}

	if dedup.Has("asked") {
		t.Error("a dropped request's song cannot be asked for again")
	}

	if !dedup.Has("fresh") || !dispatcher.committed.walked()["fresh"] {
		t.Error("the new song is not recorded as the walk's place in the playlist")
	}
}

func TestTheRoomIsToldOfTheFreshStart(t *testing.T) {
	dispatcher, _, _ := newClearTestDispatcher(t)
	frontend := chattest.NewFake()
	frontend.Room = "room"
	dispatcher.frontend = frontend

	if err := dispatcher.ClearPlaylist(context.Background()); err != nil {
		t.Fatalf("ClearPlaylist: %v", err)
	}

	sent := frontend.Sent()
	if len(sent) != 1 || !slices.Contains(sent[0].Message.Keys(), "bot.playlist_cleared") {
		t.Fatalf("sent %+v, want the fresh start announced to the room", sent)
	}
}

func TestAFreshStartFitsThePlayingSongAndNeverRepeatsTheNight(t *testing.T) {
	dispatcher, spotify, _ := newClearTestDispatcher(t)
	dispatcher.committed.commit("played", commitReasonQueued, false)

	if err := dispatcher.ClearPlaylist(context.Background()); err != nil {
		t.Fatalf("ClearPlaylist: %v", err)
	}

	if len(spotify.recommendSeeds) != 1 || spotify.recommendSeeds[0].ID != "now" {
		t.Errorf("seeded with %v, want the playing song", spotify.recommendSeeds)
	}

	for _, id := range []string{"now", "played"} {
		if !spotify.recommendExclude[id] {
			t.Errorf("%q was not excluded from the pick", id)
		}
	}
}

func TestAFreshStartWithNothingPlayingFollowsThePlaylist(t *testing.T) {
	dispatcher, spotify, _ := newClearTestDispatcher(t)
	spotify.currentTrack = nil

	if err := dispatcher.ClearPlaylist(context.Background()); err != nil {
		t.Fatalf("ClearPlaylist: %v", err)
	}

	if len(spotify.recommendSeeds) != 2 || spotify.recommendSeeds[1].ID != "old2" {
		t.Errorf("seeded with %v, want the playlist's last songs", spotify.recommendSeeds)
	}
}

func TestClearingIsRefusedWithoutChangingAnything(t *testing.T) {
	for name, tc := range map[string]struct {
		arrange func(*spotifyStub)
		want    error
	}{
		"nothing to go on": {
			arrange: func(s *spotifyStub) { s.currentTrack, s.playlist = nil, nil },
			want:    ErrNothingToGoOn,
		},
		"no device": {
			arrange: func(s *spotifyStub) { s.activeDevice = false },
			want:    ErrNoActiveDevice,
		},
		"no song found": {
			arrange: func(s *spotifyStub) { s.recommendErr = errStubNotProgrammed },
			want:    errStubNotProgrammed,
		},
	} {
		t.Run(name, func(t *testing.T) {
			dispatcher, spotify, _ := newClearTestDispatcher(t)
			dispatcher.pending.add(track("asked", 3), "ana", "u_ana")
			tc.arrange(spotify)

			if err := dispatcher.ClearPlaylist(context.Background()); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}

			if len(spotify.replacedWith) != 0 || len(spotify.played) != 0 {
				t.Error("the playlist or playback changed on a refusal")
			}

			if len(dispatcher.pending.snapshot()) != 1 {
				t.Error("the waiting requests went on a refusal")
			}
		})
	}
}

func TestClearingCancelsAnAIDJSuggestionInFlight(t *testing.T) {
	dispatcher, _, _ := newClearTestDispatcher(t)
	canceled := false
	dispatcher.pendingApprovalMessages = map[string]*queueApprovalContext{
		"m1": {trackID: "suggested", cancelFunc: func() { canceled = true }},
	}
	dispatcher.queueManagementFlows["f1"] = &QueueManagementFlow{
		FlowID:        "f1",
		PendingTracks: map[string]string{"suggested": "Suggested"},
	}
	dispatcher.queueManagementActive = true

	if err := dispatcher.ClearPlaylist(context.Background()); err != nil {
		t.Fatalf("ClearPlaylist: %v", err)
	}

	if !canceled || len(dispatcher.pendingApprovalMessages) != 0 {
		t.Error("the suggestion's approval timeout is still running")
	}

	if len(dispatcher.queueManagementFlows) != 0 || dispatcher.queueManagementActive {
		t.Error("the old suggestion can still land in the new playlist")
	}
}

// TestASongAlreadyWithSpotifyStillShowsAsUpNext: Spotify's queue cannot be
// emptied, so a song handed to it plays after the new one, and the room is
// shown that.
func TestASongAlreadyWithSpotifyStillShowsAsUpNext(t *testing.T) {
	dispatcher, _, _ := newClearTestDispatcher(t)
	dispatcher.addToShadowQueue(track("handed", 3), sourceWalk, "now")

	if err := dispatcher.ClearPlaylist(context.Background()); err != nil {
		t.Fatalf("ClearPlaylist: %v", err)
	}

	queued := dispatcher.shadowQueueSnapshot()
	if len(queued) != 1 || queued[0].TrackID != "handed" {
		t.Fatalf("shadow queue = %v, want the handed song still waiting", queued)
	}

	if queued[0].QueuedWhilePlaying != "fresh" {
		t.Errorf("anchored behind %q, want the new song", queued[0].QueuedWhilePlaying)
	}
}
