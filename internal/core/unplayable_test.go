package core

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// TestAnUnplayableTrackIsNeverHandedToSpotify: Spotify takes it into its
// queue without a word, then stops dead when it comes up.
func TestAnUnplayableTrackIsNeverHandedToSpotify(t *testing.T) {
	spotify := &spotifyStub{unplayable: map[string]bool{"blocked": true}}
	dispatcher := newQueueTestDispatcher(t, spotify)

	err := dispatcher.queueToSpotifyLocked(context.Background(), track("blocked", 3), sourceRequest)
	if !errors.Is(err, ErrUnplayable) {
		t.Fatalf("err = %v, want ErrUnplayable", err)
	}

	if len(spotify.queued) != 0 || len(dispatcher.shadowQueueSnapshot()) != 0 {
		t.Fatalf("queued %v, want nothing handed over", spotify.queued)
	}
}

// TestASkipPassesOverAnUnplayableTrack: the next playlist track cannot play
// here, so the one after it is queued instead of skipping onto silence.
func TestASkipPassesOverAnUnplayableTrack(t *testing.T) {
	spotify := &spotifyStub{
		activeDevice: true,
		playlist:     playlistOf("blocked", "fine"),
		unplayable:   map[string]bool{"blocked": true},
	}
	dispatcher := newSkipTestDispatcher(t, spotify)

	if err := dispatcher.SkipCurrentTrack(context.Background()); err != nil {
		t.Fatalf("SkipCurrentTrack: %v", err)
	}

	if !slices.Equal(spotify.queued, []string{"fine"}) {
		t.Fatalf("queued %v, want the playable track after the blocked one", spotify.queued)
	}

	if !dispatcher.committed.has("blocked") {
		t.Error("the blocked track will be offered again")
	}
}

// pickingStub gives a different recommendation each time it is asked.
type pickingStub struct {
	spotifyStub

	picks []string
}

func (s *pickingStub) GetRecommendedTrack(
	_ context.Context, _ *Steering,
) (trackID, searchQuery, newTrackMood string, err error) {
	if len(s.picks) == 0 {
		return "", "", "", errStubNotProgrammed
	}

	trackID, s.picks = s.picks[0], s.picks[1:]

	return trackID, "a query", "a mood", nil
}

func (s *pickingStub) GetTrack(_ context.Context, trackID string) (*Track, error) {
	return track(trackID, 3), nil
}

// TestTheAIDJPicksAgainWhenItsPickCannotPlay: a skip with nothing left asks
// the AI DJ, and its first pick turns out to be blocked here.
func TestTheAIDJPicksAgainWhenItsPickCannotPlay(t *testing.T) {
	spotify := &pickingStub{
		spotifyStub: spotifyStub{activeDevice: true, unplayable: map[string]bool{"blocked": true}},
		picks:       []string{"blocked", "fine"},
	}
	dispatcher := newSkipTestDispatcher(t, &spotify.spotifyStub)
	dispatcher.spotify = spotify
	dispatcher.dedup = newDedupRecorder()

	if err := dispatcher.SkipCurrentTrack(context.Background()); err != nil {
		t.Fatalf("SkipCurrentTrack: %v", err)
	}

	if !slices.Equal(spotify.queued, []string{"fine"}) {
		t.Fatalf("queued %v, want the AI DJ's second, playable pick", spotify.queued)
	}
}
