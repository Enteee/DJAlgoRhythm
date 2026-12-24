package core

import (
	"context"
	"errors"
	"time"
)

// MessageType represents the different types of messages that can be processed by the bot.
type MessageType int

const (
	// MessageTypeSpotifyLink represents a message containing a Spotify track URL.
	MessageTypeSpotifyLink MessageType = iota
	// MessageTypeNonSpotifyLink represents a message containing a non-Spotify music URL.
	MessageTypeNonSpotifyLink
	// MessageTypeFreeText represents a free-form text message about music.
	MessageTypeFreeText
)

// InputMessage represents a message received from a chat platform with metadata.
type InputMessage struct {
	Type      MessageType
	Text      string
	URLs      []string
	GroupJID  string
	SenderJID string
	MessageID string
	Timestamp time.Time
}

// ErrNothingPlaying reports that playback is stopped or paused, as opposed to
// a request having failed. It lives here rather than in the spotify package
// because that package already imports core, and callers in core need to
// recognize it.
var ErrNothingPlaying = errors.New("no track currently playing")

// ErrNoActiveDevice reports that no Spotify device is available to control, so
// playback commands such as skip cannot be delivered.
var ErrNoActiveDevice = errors.New("no active Spotify device")

// ErrUnplayable reports a track the account cannot play where it is ("this
// content is not available"): handed to Spotify's queue, it stops the player
// dead when it comes up, so it is never handed over.
var ErrUnplayable = errors.New("track not playable for this account")

// ErrNothingToGoOn reports that a fresh start has nothing to take its first
// song's mood from: nothing is playing and the playlist is empty.
var ErrNothingToGoOn = errors.New("nothing playing and nothing in the playlist to go on")

// ErrAllAvoided reports that every candidate the AI DJ looked at sounds like
// a style the room avoids (Exclusions); a later try picks from new ones.
var ErrAllAvoided = errors.New("every candidate is in an avoided style")

// ErrExcluded reports a track whose artist the room has blocked: it is never
// handed to Spotify, unless a guest asked for it and the room let it in. It
// comes wrapped together with ErrUnplayable, so whatever moves on past a song
// that cannot play here moves on past it too.
var ErrExcluded = errors.New("track by a blocked artist")

// Track represents a music track with its metadata and identifiers.
type Track struct {
	ID    string
	Title string
	// Artist is every artist's name, joined with ", ", for showing.
	Artist string
	// Artists are the track's artists one by one, with their Spotify IDs,
	// for the room's artist blocklist. Empty for a track restored from the
	// queue database, which keeps only Artist.
	Artists  []ArtistRef
	Album    string
	Year     int
	Duration time.Duration
	URL      string
	// ArtworkURL is the album cover image. Empty when the release has no
	// artwork, which is the case for podcasts and local files.
	ArtworkURL string
}

// Playlist represents a Spotify playlist with its metadata.
type Playlist struct {
	ID          string
	Name        string
	Description string
	TrackCount  int
	Owner       string
}

// PlaybackCompliance represents the current Spotify playback settings compliance status.
type PlaybackCompliance struct {
	IsCorrectShuffle bool
	IsCorrectRepeat  bool
	Issues           []string
}

// IsOptimalForAutoDJ returns true if all settings are optimal for auto-DJing.
func (pc PlaybackCompliance) IsOptimalForAutoDJ() bool {
	return pc.IsCorrectShuffle && pc.IsCorrectRepeat
}

// MessageState represents the current processing state of a message in the orchestrator.
type MessageState int

const (
	// StateReady indicates the orchestrator is ready to process messages.
	StateReady MessageState = iota
	// StateDispatch indicates message is being dispatched for processing.
	StateDispatch
	// StateHandleSpotifyLink indicates processing a Spotify link.
	StateHandleSpotifyLink
	// StateAskWhichSong indicates asking user for song clarification.
	StateAskWhichSong
	// StateLLMDisambiguate indicates using LLM for song disambiguation.
	StateLLMDisambiguate
	// StateEnhancedLLMDisambiguate indicates using enhanced LLM disambiguation with Spotify search.
	StateEnhancedLLMDisambiguate
	// StateConfirmationPrompt indicates waiting for user confirmation.
	StateConfirmationPrompt
	// StateWaitThumbs indicates waiting for thumbs up/down reaction.
	StateWaitThumbs
	// StateWaitReply indicates waiting for user reply.
	StateWaitReply
	// StateAwaitAdminApproval indicates waiting for admin approval.
	StateAwaitAdminApproval
	// StateAddToPlaylist indicates adding track to playlist.
	StateAddToPlaylist
	// StateReactAdded indicates reacting to successfully added track.
	StateReactAdded
	// StateReactDuplicate indicates reacting to duplicate track.
	StateReactDuplicate
	// StateReactError indicates reacting to error condition.
	StateReactError
	// StateClarifyAsk indicates asking for clarification.
	StateClarifyAsk
	// StateGiveUp indicates giving up on processing the message.
	StateGiveUp
	// StateChooseAlternative indicates the requester rejected the best match
	// and is picking from the next few.
	StateChooseAlternative
)

// MessageContext holds the state and data for a message being processed by the orchestrator.
type MessageContext struct {
	Input      InputMessage
	State      MessageState
	Candidates []Track
	SelectedID string
	Error      error
	RetryCount int
	StartTime  time.Time
	TimeoutAt  time.Time
	IsPriority bool
	TrackMood  string
	// SearchQuery is what the request was searched for: the song the model
	// read out of the message, or the message itself.
	SearchQuery string
	// AvoidedStyle is the avoided style the AI said the request falls under,
	// which is why it waits for approval; "" when it does not.
	AvoidedStyle string
}

// SpotifyClient defines the interface for interacting with the Spotify Web API.
type SpotifyClient interface {
	SearchTrack(ctx context.Context, query string) ([]Track, error)
	GetTrack(ctx context.Context, trackID string) (*Track, error)
	AddToPlaylist(ctx context.Context, playlistID, trackID string) error
	AddToQueue(ctx context.Context, trackID string) error
	GetPlaylistTracksWithDetails(ctx context.Context, playlistID string) ([]Track, error)
	// SkipCurrentTrack advances playback. It returns ErrNoActiveDevice when
	// there is nothing to control.
	SkipCurrentTrack(ctx context.Context) error
	GetCurrentTrackID(ctx context.Context) (string, error)
	// GetCurrentTrack returns the playing track in full, including artwork.
	// It returns ErrNothingPlaying when playback is stopped or paused.
	GetCurrentTrack(ctx context.Context) (*Track, error)
	// GetRecentlyPlayedTrackIDs reports what has played recently, most recent
	// first. It is how a restart learns what the room has already heard, since
	// nothing about this is persisted. It needs the recently-played OAuth
	// scope, so a token issued before that scope was requested will fail here;
	// callers must treat that as "no history", not as fatal.
	GetRecentlyPlayedTrackIDs(ctx context.Context, limit int) ([]string, error)
	ExtractTrackID(url string) (string, error)
	SetTargetPlaylist(playlistID string)
	// GetRecommendedTrack picks a track that follows the playlist's last
	// songs, steered toward the room's mood and away from what it avoids.
	// It returns ErrAllAvoided when every candidate sounds like an avoided style.
	GetRecommendedTrack(ctx context.Context, steer *Steering) (trackID, searchQuery, newTrackMood string, err error)
	CheckPlaybackCompliance(ctx context.Context) (*PlaybackCompliance, error)
	SetShuffle(ctx context.Context, shuffle bool) error
	SetRepeat(ctx context.Context, state string) error
	GetCurrentTrackRemainingTime(ctx context.Context) (time.Duration, error)
	HasActiveDevice(ctx context.Context) (bool, error)
	// RecommendTrackFor picks a track that fits the seeds, never one of the
	// excluded IDs, the way GetRecommendedTrack does from the playlist.
	RecommendTrackFor(
		ctx context.Context, seeds []Track, exclude map[string]bool, steer *Steering,
	) (trackID, searchQuery, newTrackMood string, err error)
	// ReplacePlaylist makes the playlist hold exactly the one track.
	ReplacePlaylist(ctx context.Context, playlistID, trackID string) error
	// GetQueue reads what Spotify will play: the playing track, its listing of
	// what comes next (its queue, then the rest of the playing context) and
	// the context's URI, "" for playback started from a list of tracks. With
	// nothing playing, Spotify lists no queue although its app keeps one, so
	// current is "" then: the queue could not be read.
	GetQueue(ctx context.Context) (current string, upcoming []Track, contextURI string, err error)
	// IsPlayable reports whether the account can play the track where it is.
	// It answers true when it cannot tell, so a check that fails never
	// silences the room.
	IsPlayable(ctx context.Context, trackID string) (bool, error)
	// PlayTrack plays the track now. It returns ErrNoActiveDevice when there
	// is nothing to control.
	PlayTrack(ctx context.Context, trackID string) error
	// GetArtistGenres returns the genres Spotify files the artists under,
	// each once; often none, for artists Spotify has not classified.
	GetArtistGenres(ctx context.Context, artistIDs []string) ([]string, error)
}

// LLMProvider defines the interface for interacting with Large Language Model providers.
type LLMProvider interface {
	RankTracks(ctx context.Context, searchQuery string, tracks []Track) []Track
	IsNotMusicRequest(ctx context.Context, text string) (bool, error)
	IsPriorityRequest(ctx context.Context, text string) (bool, error)
	IsHelpRequest(ctx context.Context, text string) (bool, error)
	GenerateTrackMood(ctx context.Context, tracks []Track) (string, error)
	// GenerateTrackMoodToward is GenerateTrackMood steered toward the room's
	// mood, described by guidance, and away from the recent phrases in avoid.
	GenerateTrackMoodToward(ctx context.Context, tracks []Track, guidance string, avoid []string) (string, error)
	ExtractSongQuery(ctx context.Context, userText string) (string, error)
	// NameCrew gives a group of guests a short name from the songs they
	// share, other than any name in avoid (the names on the wall, and the
	// crew's former ones).
	NameCrew(ctx context.Context, tracks []Track, avoid []string) (string, error)
	// MatchesAvoidedStyle reports which of the avoided styles the track falls
	// under, or "" for none. It answers "" with the error when it cannot
	// tell, so a failing AI lets songs through rather than silencing the room.
	MatchesAvoidedStyle(ctx context.Context, track *Track, styles []string) (string, error)
	// NameTrackStyle names the track's style in a few words ("big band
	// swing"), for the room's avoid list. genres are what Spotify files its
	// artists under, which beat the model's memory; known are the styles
	// already on the list, one of which it answers with when the song fits.
	// It answers an error rather than guess when it cannot tell.
	NameTrackStyle(ctx context.Context, track *Track, genres, known []string) (string, error)
	// JudgeGuess reports which parts of the playing song a song quiz guess
	// names, forgiving typos and partial names. It answers the zero verdict
	// with the error when it cannot tell, so the quiz falls back to its own
	// matching.
	JudgeGuess(ctx context.Context, track *Track, guess string) (GuessVerdict, error)
}

// GuessVerdict is what a song quiz guess got right: the title, an artist,
// and the release year it names (0 for none).
type GuessVerdict struct {
	Title  bool
	Artist bool
	Year   int
}

// DedupStore defines the interface for a deduplication store to prevent duplicate track additions.
type DedupStore interface {
	Has(trackID string) bool
	// Reserve claims a track and reports whether the claim succeeded, which is
	// Has and Add in one step. Accept gates must use it: the gap between asking
	// and recording spans an approval round trip, and two requests for one
	// track both got through it.
	Reserve(trackID string) bool
	Add(trackID string)
	Remove(trackID string)
	Load(trackIDs []string)
	Size() int
	Clear()
}
