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
	// addErr refuses AddToQueue for these track IDs, the way Spotify answered
	// "Take Me Out" with a 502 at every song change. A refused track is not
	// recorded as queued.
	addErr map[string]error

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

	// artistGenres answers GetArtistGenres, for every artist.
	artistGenres []string

	// currentTrack is the playing track in full; nil reads as nothing playing.
	currentTrack *Track
	// tracks answers GetTrack; an unknown ID is errStubNotProgrammed.
	tracks map[string]*Track

	// recommend answers RecommendTrackFor, and recommendSeeds and
	// recommendExclude record what it was asked with.
	recommend        string
	recommendErr     error
	recommendSeeds   []Track
	recommendExclude map[string]bool
	// recommendMoods records the mood every recommendation was asked for,
	// and recommendSteers all it was steered by.
	recommendMoods  []Mood
	recommendSteers []Steering

	// replacedWith records ReplacePlaylist calls, and replaceErr fails them.
	replacedWith []string
	replaceErr   error
	// spotifyQueue answers GetQueue when set: what Spotify lists after the
	// playing track, and the context it plays. Unset, GetQueue fails, which is
	// the fallback to our own record.
	spotifyQueue   []Track
	spotifyContext string
	queueRead      bool
	// currentAfter answers GetCurrentTrackID in turn, the last one for good:
	// how Spotify keeps reporting the old track for a moment after a skip.
	currentAfter []string

	// unplayable lists the tracks the account cannot play; every other track
	// can be.
	unplayable map[string]bool

	// played records PlayTrack calls, and playErr fails them.
	played  []string
	playErr error
}

func (s *spotifyStub) GetCurrentTrackRemainingTime(_ context.Context) (time.Duration, error) {
	s.remainingReads++

	return s.remaining, s.remainingErr
}

func (s *spotifyStub) GetCurrentTrackID(_ context.Context) (string, error) {
	if len(s.currentAfter) > 0 {
		s.currentTrackID = s.currentAfter[0]
		if len(s.currentAfter) > 1 {
			s.currentAfter = s.currentAfter[1:]
		}
	}

	return s.currentTrackID, s.currentTrackErr
}

func (s *spotifyStub) GetQueue(_ context.Context) (current string, upcoming []Track, contextURI string, err error) {
	if !s.queueRead {
		return "", nil, "", errStubNotProgrammed
	}

	return s.currentTrackID, s.spotifyQueue, s.spotifyContext, nil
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

func (s *spotifyStub) GetTrack(_ context.Context, trackID string) (*Track, error) {
	if track, ok := s.tracks[trackID]; ok {
		return track, nil
	}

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

	if err := s.addErr[trackID]; err != nil {
		return err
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
	if s.currentTrack == nil {
		return nil, ErrNothingPlaying
	}

	return s.currentTrack, nil
}

func (s *spotifyStub) RecommendTrackFor(
	_ context.Context, seeds []Track, exclude map[string]bool, steer *Steering,
) (trackID, searchQuery, newTrackMood string, err error) {
	s.recommendMoods = append(s.recommendMoods, steer.Mood)
	s.recommendSteers = append(s.recommendSteers, *steer)
	s.recommendSeeds = seeds
	s.recommendExclude = exclude

	if s.recommendErr != nil {
		return "", "", "", s.recommendErr
	}

	if s.recommend == "" {
		return "", "", "", errStubNotProgrammed
	}

	return s.recommend, "a fresh start", "fresh", nil
}

func (s *spotifyStub) GetArtistGenres(_ context.Context, _ []string) ([]string, error) {
	return s.artistGenres, nil
}

func (s *spotifyStub) IsPlayable(_ context.Context, trackID string) (bool, error) {
	return !s.unplayable[trackID], nil
}

func (s *spotifyStub) ReplacePlaylist(_ context.Context, _, trackID string) error {
	if s.replaceErr != nil {
		return s.replaceErr
	}

	s.replacedWith = append(s.replacedWith, trackID)
	s.playlist = []Track{{ID: trackID}}

	return nil
}

func (s *spotifyStub) PlayTrack(_ context.Context, trackID string) error {
	if s.playErr != nil {
		return s.playErr
	}

	s.played = append(s.played, trackID)

	return nil
}

func (s *spotifyStub) ExtractTrackID(_ string) (string, error) {
	return "", errStubNotProgrammed
}

func (s *spotifyStub) SetTargetPlaylist(_ string) {}

func (s *spotifyStub) GetRecommendedTrack(
	_ context.Context, steer *Steering,
) (trackID, searchQuery, newTrackMood string, err error) {
	s.recommendMoods = append(s.recommendMoods, steer.Mood)
	s.recommendSteers = append(s.recommendSteers, *steer)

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
