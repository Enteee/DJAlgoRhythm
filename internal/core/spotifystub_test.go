package core

import (
	"context"
	"errors"
	"time"
)

// errStubNotProgrammed reports a call a test did not set up. Returning an error
// rather than panicking keeps a surprise call from looking like a crash in the
// code under test.
var errStubNotProgrammed = errors.New("spotify stub: call not programmed")

// spotifyStub is a hand-written core.SpotifyClient for tests.
//
// Only the fields a test sets are used; everything else returns
// errStubNotProgrammed, so a test that reaches an unexpected call fails with a
// clear reason instead of a nil-pointer panic.
type spotifyStub struct {
	remaining       time.Duration
	remainingErr    error
	currentTrackID  string
	currentTrackErr error
	activeDevice    bool
	skipErr         error

	// skips counts SkipCurrentTrack calls, so a test can assert that an
	// unauthorized caller never reached playback.
	skips int
	// queued records what was pushed to Spotify's queue, in order.
	queued []string
	// remainingReads counts GetCurrentTrackRemainingTime calls, which is how
	// the committed-head cache is observed.
	remainingReads int

	// onAddToQueue runs from inside AddToQueue, before it records the track.
	// That is the window the push races live in, so a test can reach into it
	// directly instead of timing goroutines and hoping.
	onAddToQueue func()

	// playlist is the managed playlist, in order, as the walk sees it.
	playlist []Track
	// playlistErr fails the playlist read, which is the one failure the walk is
	// allowed to give up on.
	playlistErr error
	// playlistReads counts full playlist reads, so a test can hold the walk to
	// one of them per push decision. It used to take two.
	playlistReads int
	// playlistAdds records appends, in order.
	playlistAdds []string

	// recentlyPlayed is what Spotify reports as play history, most recent
	// first, and recentlyPlayedErr is the missing-scope case.
	recentlyPlayed    []string
	recentlyPlayedErr error

	// volume is what the active device reports; volumeErr stands for a device
	// that exposes none, and setVolumeErr for one that refuses to be set.
	volume       int
	volumeErr    error
	setVolumeErr error
	// volumeSteps records every level the fade passed through, in order.
	volumeSteps []int
}

func (s *spotifyStub) GetCurrentTrackRemainingTime(_ context.Context) (time.Duration, error) {
	s.remainingReads++

	return s.remaining, s.remainingErr
}

func (s *spotifyStub) GetCurrentTrackID(_ context.Context) (string, error) {
	return s.currentTrackID, s.currentTrackErr
}

func (s *spotifyStub) SkipCurrentTrack(_ context.Context) error {
	s.skips++

	return s.skipErr
}

func (s *spotifyStub) HasActiveDevice(_ context.Context) (bool, error) {
	return s.activeDevice, nil
}

func (s *spotifyStub) SearchTrack(_ context.Context, _ string) ([]Track, error) {
	return nil, errStubNotProgrammed
}

func (s *spotifyStub) GetTrack(_ context.Context, _ string) (*Track, error) {
	return nil, errStubNotProgrammed
}

func (s *spotifyStub) AddToPlaylist(_ context.Context, _, trackID string) error {
	s.playlistAdds = append(s.playlistAdds, trackID)
	s.playlist = append(s.playlist, Track{ID: trackID})

	return nil
}

func (s *spotifyStub) AddToQueue(_ context.Context, trackID string) error {
	if s.onAddToQueue != nil {
		s.onAddToQueue()
	}

	s.queued = append(s.queued, trackID)

	return nil
}

func (s *spotifyStub) GetPlaylistTracksWithDetails(_ context.Context, _ string) ([]Track, error) {
	s.playlistReads++

	if s.playlistErr != nil {
		return nil, s.playlistErr
	}

	return s.playlist, nil
}

func (s *spotifyStub) GetRecentlyPlayedTrackIDs(_ context.Context, _ int) ([]string, error) {
	return s.recentlyPlayed, s.recentlyPlayedErr
}

func (s *spotifyStub) GetCurrentTrack(_ context.Context) (*Track, error) {
	return nil, errStubNotProgrammed
}

func (s *spotifyStub) ExtractTrackID(_ string) (string, error) {
	return "", errStubNotProgrammed
}

func (s *spotifyStub) SetTargetPlaylist(_ string) {}

func (s *spotifyStub) GetRecommendedTrack(
	_ context.Context,
) (trackID, searchQuery, newTrackMood string, err error) {
	return "", "", "", errStubNotProgrammed
}

func (s *spotifyStub) CheckPlaybackCompliance(_ context.Context) (*PlaybackCompliance, error) {
	return nil, errStubNotProgrammed
}

func (s *spotifyStub) SetShuffle(_ context.Context, _ bool) error {
	return errStubNotProgrammed
}

func (s *spotifyStub) SetRepeat(_ context.Context, _ string) error {
	return errStubNotProgrammed
}

func (s *spotifyStub) CurrentVolume(_ context.Context) (int, error) {
	if s.volumeErr != nil {
		return 0, s.volumeErr
	}

	return s.volume, nil
}

func (s *spotifyStub) SetVolume(_ context.Context, percent int) error {
	if s.setVolumeErr != nil {
		return s.setVolumeErr
	}

	s.volumeSteps = append(s.volumeSteps, percent)

	return nil
}
