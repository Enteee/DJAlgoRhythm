package core

import (
	"context"
	"testing"

	"djalgorhythm/internal/chat/chattest"
)

// trackStub answers GetTrack with one track, cover and all.
type trackStub struct {
	*spotifyStub

	track *Track
}

func (s *trackStub) GetTrack(context.Context, string) (*Track, error) {
	return s.track, nil
}

// TestAnAddedSongBringsItsCover: the "Added" reply is about one song, and the
// frontend hears its cover first so the reply can show it.
func TestAnAddedSongBringsItsCover(t *testing.T) {
	cover := "https://i.scdn.co/image/dreams"
	dispatcher := newQueueTestDispatcher(t, &trackStub{
		spotifyStub: &spotifyStub{},
		track:       &Track{ID: "dreams", Title: "Dreams", Artist: "Fleetwood Mac", ArtworkURL: cover},
	})
	frontend := chattest.NewFake()
	dispatcher.frontend = frontend

	dispatcher.reactAdded(context.Background(), &MessageContext{}, requestFrom("u_mia"), "dreams")

	announced := frontend.Artwork()
	if len(announced) != 1 || announced[0].TrackID != "dreams" || announced[0].URL != cover {
		t.Fatalf("announced %+v, want the cover of dreams", announced)
	}

	if len(frontend.Sent()) != 1 {
		t.Fatalf("sent %d messages, want the one reply", len(frontend.Sent()))
	}
}

// TestASongWithoutCoverAnnouncesNothing: nothing to show, nothing to say.
func TestASongWithoutCoverAnnouncesNothing(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &trackStub{
		spotifyStub: &spotifyStub{},
		track:       &Track{ID: "bare", Title: "Bare", Artist: "Nobody"},
	})
	frontend := chattest.NewFake()
	dispatcher.frontend = frontend

	dispatcher.reactAdded(context.Background(), &MessageContext{}, requestFrom("u_mia"), "bare")

	if announced := frontend.Artwork(); len(announced) != 0 {
		t.Fatalf("announced %+v for a song without a cover", announced)
	}
}
