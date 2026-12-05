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
	queue           []Track
	queueErr        error
	remaining       time.Duration
	remainingErr    error
	currentTrackID  string
	currentTrackErr error
	activeDevice    bool
	skipErr         error

	// skips counts SkipCurrentTrack calls, so a test can assert that an
	// unauthorized caller never reached playback.
	skips int
	// queueReads counts GetQueueTracks calls, which is how the committed-head
	// cache is observed.
	queueReads int
}

func (s *spotifyStub) GetQueueTracks(_ context.Context) ([]Track, error) {
	s.queueReads++

	if s.queueErr != nil {
		return nil, s.queueErr
	}

	return s.queue, nil
}

func (s *spotifyStub) GetCurrentTrackRemainingTime(_ context.Context) (time.Duration, error) {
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

func (s *spotifyStub) AddToPlaylist(_ context.Context, _, _ string) error {
	return errStubNotProgrammed
}

func (s *spotifyStub) AddToPlaylistAtPosition(_ context.Context, _, _ string, _ int) error {
	return errStubNotProgrammed
}

func (s *spotifyStub) AddToQueue(_ context.Context, _ string) error {
	return errStubNotProgrammed
}

func (s *spotifyStub) GetPlaylistTracksWithDetails(_ context.Context, _ string) ([]Track, error) {
	return nil, errStubNotProgrammed
}

func (s *spotifyStub) GetQueueTrackIDs(_ context.Context) ([]string, error) {
	return nil, errStubNotProgrammed
}

func (s *spotifyStub) GetCurrentTrack(_ context.Context) (*Track, error) {
	return nil, errStubNotProgrammed
}

func (s *spotifyStub) ExtractTrackID(_ string) (string, error) {
	return "", errStubNotProgrammed
}

func (s *spotifyStub) SetTargetPlaylist(_ string) {}

func (s *spotifyStub) GetNextPlaylistTracks(_ context.Context, _ int) ([]Track, error) {
	return nil, errStubNotProgrammed
}

func (s *spotifyStub) GetNextPlaylistTracksFromPosition(_ context.Context, _, _ int) ([]Track, error) {
	return nil, errStubNotProgrammed
}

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
