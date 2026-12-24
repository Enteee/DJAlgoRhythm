// Package spotify provides Spotify Web API integration for playlist management and track search.
package spotify

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zmb3/spotify/v2"
	spotifyauth "github.com/zmb3/spotify/v2/auth"
	"go.uber.org/zap"
	"golang.org/x/oauth2"

	"djalgorhythm/internal/core"
	"djalgorhythm/internal/netx"
	"djalgorhythm/internal/playback"
	"djalgorhythm/pkg/fuzzy"
	"djalgorhythm/pkg/text"
)

const (
	// MinValidYear represents the minimum reasonable year for music tracks.
	MinValidYear = 1950
	// FilePermission is the permission for token files.
	FilePermission = 0600
	// RecommendationSeedTracks is the number of recent tracks to use as seeds for recommendations.
	RecommendationSeedTracks = 5
	// maxRecentlyPlayed is the most Spotify will report from its play history.
	maxRecentlyPlayed = 50
	// SpotifyIDLength is the expected length of a Spotify track/artist/album ID.
	SpotifyIDLength = 22
	// MaxTrackSearchResults limits track search results for user queries and disambiguation.
	MaxTrackSearchResults = 10
	// MaxPlaylistSearchResults limits playlist search results for automated recommendations.
	MaxPlaylistSearchResults = 10
	// DefaultPlaylistSearchQuery is the fallback search query when LLM is unavailable.
	DefaultPlaylistSearchQuery = "popular music playlist"
	// MaxCandidateTracksPerPlaylist is the number of tracks to sample from each playlist.
	MaxCandidateTracksPerPlaylist = 3
	// MaxTotalCandidates is the maximum total number of candidate tracks to collect.
	MaxTotalCandidates = 16
	// songOversample is how many more tracks a playlist is sampled for than
	// are kept from it, since songs the night already had are passed over.
	songOversample = 2
	// MaxPlaylistsForCandidates limits playlists used for candidate track collection.
	MaxPlaylistsForCandidates = 4
	// playlistSearchPages is how many pages of playlist results a
	// recommendation picks its page from.
	playlistSearchPages = 4
	// MaxStyleChecks is how many of the ranked candidates the AI is asked about
	// before the pick gives up on finding one in no avoided style.
	MaxStyleChecks = 4
	// ReleaseDateYearLength is the expected length of a release date year string.
	ReleaseDateYearLength = 4
	// preferredArtworkSize is the album cover width we aim for, in pixels.
	// Spotify typically offers 640, 300 and 64; we take the largest, because the
	// cover is stretched across the whole chat background and a 300px source
	// visibly mushes when upscaled.
	preferredArtworkSize = 640
	// UnknownArtist is the default value when artist name is not available.
	UnknownArtist = "Unknown"

	// RepeatStateTrack represents the "track" repeat state.
	RepeatStateTrack = "track"
	// RepeatStateOff represents the "off" repeat state.
	RepeatStateOff = "off"
	// RepeatStateContext represents the "context" repeat state.
	RepeatStateContext = "context"
)

var (
	spotifyTrackRegex = regexp.MustCompile(`(?:https?://)?(?:open\.)?spotify\.com/track/([a-zA-Z0-9]+)`)
	spotifyURIRegex   = regexp.MustCompile(`spotify:track:([a-zA-Z0-9]+)`)
)

// Client provides Spotify Web API integration for playlist management and track operations.
type Client struct {
	config         *core.SpotifyConfig
	logger         *zap.Logger
	client         *spotify.Client
	normalizer     *fuzzy.Normalizer
	auth           *spotifyauth.Authenticator
	llm            core.LLMProvider // LLM provider for search query generation
	targetPlaylist string           // Playlist ID we're managing
	authz          *authorization   // Logging in; client is set once it completes
	// marketless is set once Spotify refuses a lookup in the account's market
	// for lack of a scope (a token from before user-read-private was asked
	// for): lookups then go without it, and unplayable songs are not filtered.
	marketless atomic.Bool
	// phrases are the AI DJ's last search phrases, which it is told not to
	// reuse.
	phrases recentPhrases
}

// recentPhrasesKept is how many of its last search phrases the AI DJ is told
// to steer clear of.
const recentPhrasesKept = 8

// recentPhrases is the AI DJ's last search phrases, oldest first.
type recentPhrases struct {
	mu   sync.Mutex
	list []string
}

// add records a phrase, forgetting the oldest beyond recentPhrasesKept.
func (r *recentPhrases) add(phrase string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.list = append(r.list, phrase)
	if len(r.list) > recentPhrasesKept {
		r.list = r.list[len(r.list)-recentPhrasesKept:]
	}
}

// snapshot is a copy of the phrases.
func (r *recentPhrases) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.list...)
}

// errInsufficientScope is how Spotify words a request the token is not
// allowed to make.
const errInsufficientScope = "Insufficient client scope"

// inMarket runs a lookup in the account's own market, so tracks say whether
// they can be played here, and again without the market when the token may
// not ask for it.
func (c *Client) inMarket(lookup func(opts ...spotify.RequestOption) error) error {
	if !c.marketless.Load() {
		err := lookup(spotify.Market(spotify.MarketFromToken))
		if err == nil || !strings.Contains(err.Error(), errInsufficientScope) {
			return err
		}

		c.marketless.Store(true)
		c.logger.Warn("The Spotify login cannot look songs up in its market; " +
			"songs it cannot play are not filtered until it logs in again")
	}

	return lookup()
}

// TokenData holds OAuth2 token information for Spotify authentication.
type TokenData struct {
	Token *oauth2.Token `json:"token"`
}

// NewClient creates a new Spotify client with the provided configuration, logger, and LLM provider.
func NewClient(config *core.SpotifyConfig, logger *zap.Logger, llm core.LLMProvider) *Client {
	auth := spotifyauth.New(
		spotifyauth.WithRedirectURL(config.RedirectURL),
		spotifyauth.WithScopes(
			spotifyauth.ScopePlaylistModifyPublic,
			spotifyauth.ScopePlaylistModifyPrivate,
			spotifyauth.ScopePlaylistReadPrivate,
			spotifyauth.ScopeUserModifyPlaybackState,
			spotifyauth.ScopeUserReadCurrentlyPlaying,
			spotifyauth.ScopeUserReadPlaybackState,
			// So that a restart can learn what the room has already heard.
			// A token issued before this scope was added will not carry it, and
			// the call fails until the owner authorizes again; the seeding
			// treats that as "no history" rather than as fatal.
			spotifyauth.ScopeUserReadRecentlyPlayed,
			// The account's country, so lookups say which songs it can play.
			spotifyauth.ScopeUserReadPrivate,
		),
		spotifyauth.WithClientID(config.ClientID),
		spotifyauth.WithClientSecret(config.ClientSecret),
	)

	c := &Client{
		config:     config,
		logger:     logger,
		normalizer: fuzzy.NewNormalizer(),
		auth:       auth,
		llm:        llm,
	}
	c.authz = newAuthorization(c)

	return c
}

// searchWithFiltering performs a Spotify search and filters out empty/invalid results.
func (c *Client) searchWithFiltering(ctx context.Context, query string,
	searchType spotify.SearchType, extra ...spotify.RequestOption) (*spotify.SearchResult, error) {
	if c.client == nil {
		return nil, errors.New("client not authenticated")
	}

	normalizedQuery := c.normalizer.NormalizeTitle(query)

	// In the account's own market, so every track says whether it can be
	// played here at all.
	var results *spotify.SearchResult
	err := c.inMarket(func(opts ...spotify.RequestOption) error {
		var searchErr error
		results, searchErr = c.client.Search(ctx, normalizedQuery, searchType, append(opts, extra...)...)
		return searchErr
	})
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	// Filter empty results for all search types (searchType is a bitfield)
	c.filterEmptyTracks(results)
	if results.Tracks != nil {
		results.Tracks.Tracks = playableOnly(results.Tracks.Tracks)
	}
	c.filterEmptyPlaylists(results)
	c.filterEmptyArtists(results)
	c.filterEmptyAlbums(results)
	c.filterEmptyShows(results)
	c.filterEmptyEpisodes(results)

	return results, nil
}

// playable reports whether the account can play a track. Spotify says so only
// when asked in a market; a track it said nothing about counts as playable.
func playable(track *spotify.FullTrack) bool {
	return track.IsPlayable == nil || *track.IsPlayable
}

// playableOnly drops the tracks the account cannot play.
func playableOnly(tracks []spotify.FullTrack) []spotify.FullTrack {
	out := tracks[:0]
	for i := range tracks {
		if playable(&tracks[i]) {
			out = append(out, tracks[i])
		}
	}

	return out
}

// filterEmptyEntities is a generic function to filter entities with empty essential fields.
func filterEmptyEntities[T any](
	logger *zap.Logger, entities []T, entityType string, getID func(*T) string, getName func(*T) string,
) (validEntities []T, skippedCount int) {
	validEntities = make([]T, 0, len(entities))

	for i := range entities {
		entity := &entities[i]
		id := getID(entity)
		name := getName(entity)
		if id == "" || name == "" {
			skippedCount++
			logger.Debug("Skipping entity with empty essential fields",
				zap.String("entityType", entityType),
				zap.String("entityID", id),
				zap.String("entityName", name))
			continue
		}
		validEntities = append(validEntities, *entity)
	}

	return
}

// filterEmptyTracks removes tracks with empty essential fields from search results.
func (c *Client) filterEmptyTracks(results *spotify.SearchResult) {
	if results.Tracks == nil {
		return
	}

	validTracks, skippedCount := filterEmptyEntities(
		c.logger,
		results.Tracks.Tracks,
		"tracks",
		func(t *spotify.FullTrack) string { return string(t.ID) },
		func(t *spotify.FullTrack) string { return t.Name },
	)

	c.logFilterResults("tracks", skippedCount, len(validTracks))
	results.Tracks.Tracks = validTracks
}

// filterEmptyPlaylists removes playlists with empty essential fields from search results.
func (c *Client) filterEmptyPlaylists(results *spotify.SearchResult) {
	if results.Playlists == nil {
		return
	}

	validPlaylists, skippedCount := filterEmptyEntities(
		c.logger,
		results.Playlists.Playlists,
		"playlists",
		func(p *spotify.SimplePlaylist) string { return string(p.ID) },
		func(p *spotify.SimplePlaylist) string { return p.Name },
	)

	c.logFilterResults("playlists", skippedCount, len(validPlaylists))
	results.Playlists.Playlists = validPlaylists
}

// logFilterResults logs the filtering results if any items were skipped.
func (c *Client) logFilterResults(itemType string, skippedCount, validCount int) {
	if skippedCount > 0 {
		c.logger.Debug("Filtered empty items from search results",
			zap.String("itemType", itemType),
			zap.Int("skippedCount", skippedCount),
			zap.Int("validCount", validCount))
	}
}

// filterEmptyArtists removes artists with empty essential fields from search results.
func (c *Client) filterEmptyArtists(results *spotify.SearchResult) {
	if results.Artists == nil {
		return
	}

	validArtists, skippedCount := filterEmptyEntities(
		c.logger,
		results.Artists.Artists,
		"artists",
		func(a *spotify.FullArtist) string { return string(a.ID) },
		func(a *spotify.FullArtist) string { return a.Name },
	)

	c.logFilterResults("artists", skippedCount, len(validArtists))
	results.Artists.Artists = validArtists
}

// filterEmptyAlbums removes albums with empty essential fields from search results.
func (c *Client) filterEmptyAlbums(results *spotify.SearchResult) {
	if results.Albums == nil {
		return
	}

	validAlbums, skippedCount := filterEmptyEntities(
		c.logger,
		results.Albums.Albums,
		"albums",
		func(a *spotify.SimpleAlbum) string { return string(a.ID) },
		func(a *spotify.SimpleAlbum) string { return a.Name },
	)

	c.logFilterResults("albums", skippedCount, len(validAlbums))
	results.Albums.Albums = validAlbums
}

// filterEmptyShows removes shows with empty essential fields from search results.
func (c *Client) filterEmptyShows(results *spotify.SearchResult) {
	if results.Shows == nil {
		return
	}

	validShows, skippedCount := filterEmptyEntities(
		c.logger,
		results.Shows.Shows,
		"shows",
		func(s *spotify.FullShow) string { return string(s.ID) },
		func(s *spotify.FullShow) string { return s.Name },
	)

	c.logFilterResults("shows", skippedCount, len(validShows))
	results.Shows.Shows = validShows
}

// filterEmptyEpisodes removes episodes with empty essential fields from search results.
func (c *Client) filterEmptyEpisodes(results *spotify.SearchResult) {
	if results.Episodes == nil {
		return
	}

	validEpisodes, skippedCount := filterEmptyEntities(
		c.logger,
		results.Episodes.Episodes,
		"episodes",
		func(e *spotify.EpisodePage) string { return string(e.ID) },
		func(e *spotify.EpisodePage) string { return e.Name },
	)

	c.logFilterResults("episodes", skippedCount, len(validEpisodes))
	results.Episodes.Episodes = validEpisodes
}

// SearchTrack searches for tracks on Spotify using the provided query string.
func (c *Client) SearchTrack(ctx context.Context, query string) ([]core.Track, error) {
	results, err := c.searchWithFiltering(ctx, query, spotify.SearchTypeTrack)
	if err != nil {
		return nil, err
	}

	if results.Tracks == nil || len(results.Tracks.Tracks) == 0 {
		return nil, errors.New("no tracks found")
	}

	capacity := len(results.Tracks.Tracks)
	if capacity > MaxTrackSearchResults {
		capacity = MaxTrackSearchResults
	}
	tracks := make([]core.Track, 0, capacity)
	for i := range results.Tracks.Tracks {
		if len(tracks) >= MaxTrackSearchResults {
			break
		}

		coreTrack := c.convertSpotifyTrack(&results.Tracks.Tracks[i])
		tracks = append(tracks, coreTrack)
	}

	return c.rankTracks(tracks, query), nil
}

// SearchTrackByISRC searches for a track on Spotify using an ISRC code.
func (c *Client) SearchTrackByISRC(ctx context.Context, isrc string) (*core.Track, error) {
	if c.client == nil {
		return nil, errors.New("client not authenticated")
	}

	// Build ISRC search query.
	query := "isrc:" + isrc

	results, err := c.searchWithFiltering(ctx, query, spotify.SearchTypeTrack)
	if err != nil {
		return nil, fmt.Errorf("ISRC search failed: %w", err)
	}

	if results.Tracks == nil || len(results.Tracks.Tracks) == 0 {
		return nil, errors.New("no track found for ISRC")
	}

	// Log warning if multiple tracks found for the same ISRC.
	if len(results.Tracks.Tracks) > 1 {
		c.logger.Warn("Multiple tracks found for ISRC, using first result",
			zap.String("isrc", isrc),
			zap.Int("count", len(results.Tracks.Tracks)))
	}

	// ISRC should return exactly one match.
	coreTrack := c.convertSpotifyTrack(&results.Tracks.Tracks[0])
	return &coreTrack, nil
}

// SearchTrackByTitleArtist searches for a track on Spotify using title and artist.
func (c *Client) SearchTrackByTitleArtist(ctx context.Context, title, artist string) (*core.Track, error) {
	if c.client == nil {
		return nil, errors.New("client not authenticated")
	}

	// Build query combining title and artist.
	query := fmt.Sprintf("%s %s", title, artist)

	results, err := c.searchWithFiltering(ctx, query, spotify.SearchTypeTrack)
	if err != nil {
		return nil, fmt.Errorf("title/artist search failed: %w", err)
	}

	if results.Tracks == nil || len(results.Tracks.Tracks) == 0 {
		return nil, errors.New("no track found for title/artist")
	}

	// Return the top result (most relevant).
	coreTrack := c.convertSpotifyTrack(&results.Tracks.Tracks[0])
	return &coreTrack, nil
}

// SearchPlaylist searches for playlists based on a query string.
func (c *Client) SearchPlaylist(ctx context.Context, query string, page int) ([]core.Playlist, error) {
	results, err := c.searchWithFiltering(ctx, query, spotify.SearchTypePlaylist,
		spotify.Limit(MaxPlaylistSearchResults), spotify.Offset(page*MaxPlaylistSearchResults))
	if err != nil {
		return nil, fmt.Errorf("playlist search failed: %w", err)
	}

	if results.Playlists == nil || len(results.Playlists.Playlists) == 0 {
		return nil, errors.New("no playlists found")
	}

	capacity := len(results.Playlists.Playlists)
	if capacity > MaxPlaylistSearchResults {
		capacity = MaxPlaylistSearchResults
	}
	playlists := make([]core.Playlist, 0, capacity)
	for i := range results.Playlists.Playlists {
		if len(playlists) >= MaxPlaylistSearchResults {
			break
		}

		playlist := &results.Playlists.Playlists[i]
		// Safe conversion from Spotify API uint to int
		trackCount := int(playlist.Tracks.Total) // #nosec G115 Spotify playlist counts are reasonable for int conversion

		corePlaylists := core.Playlist{
			ID:          string(playlist.ID),
			Name:        playlist.Name,
			Description: playlist.Description,
			TrackCount:  trackCount,
			Owner:       playlist.Owner.DisplayName,
		}
		playlists = append(playlists, corePlaylists)
	}

	return playlists, nil
}

// GetTrack retrieves a specific track by its Spotify ID.
func (c *Client) GetTrack(ctx context.Context, trackID string) (*core.Track, error) {
	if c.client == nil {
		return nil, errors.New("client not authenticated")
	}

	track, err := c.client.GetTrack(ctx, spotify.ID(trackID))
	if err != nil {
		return nil, fmt.Errorf("failed to get track: %w", err)
	}

	coreTrack := c.convertSpotifyTrack(track)
	return &coreTrack, nil
}

// maxArtistsPerLookup is how many artists Spotify looks up in one request.
const maxArtistsPerLookup = 50

// GetArtistGenres returns the genres Spotify files the artists under, each
// once, in the order they come; none for artists Spotify has not classified.
func (c *Client) GetArtistGenres(ctx context.Context, artistIDs []string) ([]string, error) {
	if c.client == nil {
		return nil, errors.New("client not authenticated")
	}

	ids := make([]spotify.ID, 0, len(artistIDs))
	for _, id := range artistIDs {
		if id != "" && len(ids) < maxArtistsPerLookup {
			ids = append(ids, spotify.ID(id))
		}
	}

	if len(ids) == 0 {
		return nil, nil
	}

	artists, err := c.client.GetArtists(ctx, ids...)
	if err != nil {
		return nil, fmt.Errorf("failed to look up artists: %w", err)
	}

	return genresOf(artists), nil
}

// genresOf is the artists' genres, each once, in the order they come.
func genresOf(artists []*spotify.FullArtist) []string {
	var genres []string
	seen := map[string]bool{}

	for _, artist := range artists {
		if artist == nil {
			continue
		}

		for _, genre := range artist.Genres {
			if !seen[genre] {
				seen[genre] = true
				genres = append(genres, genre)
			}
		}
	}

	return genres
}

// IsPlayable reports whether the account can play the track in its own
// country. It answers true when it cannot tell: without the scope to ask in
// the account's market, or when the lookup fails.
func (c *Client) IsPlayable(ctx context.Context, trackID string) (bool, error) {
	if c.client == nil {
		return true, errors.New("client not authenticated")
	}

	var track *spotify.FullTrack
	err := c.inMarket(func(opts ...spotify.RequestOption) error {
		var lookupErr error
		track, lookupErr = c.client.GetTrack(ctx, spotify.ID(trackID), opts...)
		return lookupErr
	})
	if err != nil {
		return true, fmt.Errorf("failed to look the track up: %w", err)
	}

	return playable(track), nil
}

// AddToPlaylist appends a track to the specified playlist.
//
// Everything is appended. There used to be an AddToPlaylistAtPosition beside
// this, used once to put a priority track at position 0 "to avoid replaying
// later" — but position 0 was itself what caused the replay, and the committed
// set now keeps a track out of the walk properly. It was also unsound: the
// library does not expose the API's position field, so it added the track and
// then reordered whatever a *second* playlist read reported as the last row,
// which is the wrong track if anything else appended in between.
func (c *Client) AddToPlaylist(ctx context.Context, playlistID, trackID string) error {
	if c.client == nil {
		return errors.New("client not authenticated")
	}

	if _, err := c.client.AddTracksToPlaylist(ctx, spotify.ID(playlistID), spotify.ID(trackID)); err != nil {
		return fmt.Errorf("failed to add track to playlist: %w", err)
	}

	c.logger.Info("Track added to playlist",
		zap.String("trackID", trackID),
		zap.String("playlistID", playlistID))

	return nil
}

// GetRecentlyPlayedTrackIDs returns what has played recently, most recent
// first, at most limit of them.
//
// Spotify keeps about the last fifty, which is why limit is capped there. It is
// the only record of "what has the room already heard" that survives a restart
// of this process, since nothing here is persisted.
func (c *Client) GetRecentlyPlayedTrackIDs(ctx context.Context, limit int) ([]string, error) {
	if c.client == nil {
		return nil, errors.New("client not authenticated")
	}

	if limit <= 0 {
		return nil, nil
	}

	if limit > maxRecentlyPlayed {
		limit = maxRecentlyPlayed
	}

	items, err := c.client.PlayerRecentlyPlayedOpt(ctx, &spotify.RecentlyPlayedOptions{Limit: limit})
	if err != nil {
		return nil, fmt.Errorf("failed to get recently played tracks: %w", err)
	}

	trackIDs := make([]string, 0, len(items))

	for i := range items {
		if id := string(items[i].Track.ID); id != "" {
			trackIDs = append(trackIDs, id)
		}
	}

	return trackIDs, nil
}

// AddToQueue adds a track to the user's Spotify playback queue.
func (c *Client) AddToQueue(ctx context.Context, trackID string) error {
	if c.client == nil {
		return errors.New("client not authenticated")
	}

	spotifyTrackID := spotify.ID(trackID)

	err := c.client.QueueSong(ctx, spotifyTrackID)
	if err != nil {
		return fmt.Errorf("failed to add track to queue: %w", err)
	}

	c.logger.Info("Track added to queue",
		zap.String("trackID", trackID))

	return nil
}

// SkipCurrentTrack advances playback to the next track.
//
// Spotify's queue is append-only, so skipping is the only control the app has
// over a track that has already been handed to it.
func (c *Client) SkipCurrentTrack(ctx context.Context) error {
	if c.client == nil {
		return errors.New("client not authenticated")
	}

	// Spotify answers 404/403 with no active device, which is worth reporting
	// as its own condition rather than a generic failure.
	active, err := c.HasActiveDevice(ctx)
	if err != nil {
		return fmt.Errorf("failed to check for an active device: %w", err)
	}

	if !active {
		return core.ErrNoActiveDevice
	}

	if err := c.client.Next(ctx); err != nil {
		return fmt.Errorf("failed to skip the current track: %w", err)
	}

	c.logger.Info("Skipped the current track")

	return nil
}

// ReplacePlaylist makes the playlist hold exactly the one track, whatever
// it held before, in a single request.
func (c *Client) ReplacePlaylist(ctx context.Context, playlistID, trackID string) error {
	if c.client == nil {
		return errors.New("client not authenticated")
	}

	// Always exactly one URI: an empty list would be sent as null.
	uri := spotify.URI("spotify:track:" + trackID)
	if _, err := c.client.ReplacePlaylistItems(ctx, spotify.ID(playlistID), uri); err != nil {
		return fmt.Errorf("failed to replace the playlist: %w", err)
	}

	c.logger.Info("Replaced the playlist with one track",
		zap.String("playlistID", playlistID),
		zap.String("trackID", trackID))

	return nil
}

// PlayTrack plays the track now, by its own URI. It returns
// core.ErrNoActiveDevice when there is nothing to control.
//
// Not "the playlist from position 0": right after the playlist is replaced,
// the player still holds its old copy and resolves the position against that,
// so it restarted the playing song instead. A track URI cannot be misread, and
// it leaves no old playlist context for the player to drift back into; what
// follows comes from the queue, as it always does.
func (c *Client) PlayTrack(ctx context.Context, trackID string) error {
	if c.client == nil {
		return errors.New("client not authenticated")
	}

	active, err := c.HasActiveDevice(ctx)
	if err != nil {
		return fmt.Errorf("failed to check for an active device: %w", err)
	}

	if !active {
		return core.ErrNoActiveDevice
	}

	opts := &spotify.PlayOptions{URIs: []spotify.URI{spotify.URI("spotify:track:" + trackID)}}
	if err := c.client.PlayOpt(ctx, opts); err != nil {
		return fmt.Errorf("failed to play the track: %w", err)
	}

	c.logger.Info("Playing a track now", zap.String("trackID", trackID))

	return nil
}

// GetQueue reads what Spotify will play: the playing track's ID, the tracks
// its listing says come next, and the playing context's URI ("" when playback
// was started from a list of tracks, as a fresh start does).
//
// The listing is Spotify's queue followed by the rest of the playing context;
// it does not say where one ends and the other begins, so the caller has to.
// With nothing playing, current is "": the queue cannot be read then.
func (c *Client) GetQueue(ctx context.Context) (current string, upcoming []core.Track, contextURI string, err error) {
	if c.client == nil {
		return "", nil, "", errors.New("client not authenticated")
	}

	queue, err := c.client.GetQueue(ctx)
	if err != nil {
		return "", nil, "", fmt.Errorf("failed to read the queue: %w", err)
	}

	state, err := c.client.PlayerState(ctx)
	if err != nil {
		return "", nil, "", fmt.Errorf("failed to read the player: %w", err)
	}

	if state != nil && state.PlaybackContext.URI != "" {
		contextURI = string(state.PlaybackContext.URI)
	}

	// Stopped or paused, Spotify still names the last track but lists no
	// queue, though its app keeps every song in it. Read as empty, each of our
	// songs looked gone and one more was pushed every few seconds, piling up
	// in the app until it played them all. No current track says the queue
	// could not be read.
	if state == nil || !state.Playing {
		return "", nil, contextURI, nil
	}

	upcoming = make([]core.Track, 0, len(queue.Items))
	for i := range queue.Items {
		if queue.Items[i].ID == "" {
			// A podcast episode or a local file: nothing we could have queued.
			continue
		}
		upcoming = append(upcoming, c.convertSpotifyTrack(&queue.Items[i]))
	}

	return string(queue.CurrentlyPlaying.ID), upcoming, contextURI, nil
}

// GetCurrentTrackID gets the currently playing track ID. It returns
// core.ErrNothingPlaying when playback is stopped or paused.
func (c *Client) GetCurrentTrackID(ctx context.Context) (string, error) {
	track, err := c.GetCurrentTrack(ctx)
	if err != nil {
		return "", err
	}

	return track.ID, nil
}

// GetCurrentTrack returns the currently playing track in full, including its
// album artwork. It returns core.ErrNothingPlaying when playback is stopped or
// paused, which callers must distinguish from an API failure: a stopped player
// is a valid state, a failed request is not.
func (c *Client) GetCurrentTrack(ctx context.Context) (*core.Track, error) {
	currently, err := c.client.PlayerCurrentlyPlaying(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get currently playing: %w", err)
	}

	if currently == nil || currently.Item == nil || !currently.Playing {
		return nil, core.ErrNothingPlaying
	}

	track := c.convertSpotifyTrack(currently.Item)

	return &track, nil
}

// SetTargetPlaylist sets the playlist ID that we're managing.
func (c *Client) SetTargetPlaylist(playlistID string) {
	c.targetPlaylist = playlistID
	c.logger.Info("Target playlist set", zap.String("playlistID", playlistID))
}

// CheckPlaybackCompliance checks if current playback settings are optimal for auto-DJing.
func (c *Client) CheckPlaybackCompliance(ctx context.Context) (*core.PlaybackCompliance, error) {
	if c.client == nil {
		return nil, errors.New("client not authenticated")
	}

	// Get current playback state
	state, err := c.client.PlayerState(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get player state: %w", err)
	}

	compliance := &core.PlaybackCompliance{
		IsCorrectShuffle: true,
		IsCorrectRepeat:  true,
		Issues:           []string{},
	}

	if state == nil || state.Item == nil {
		return compliance, nil // No playback active, consider this OK
	}

	// Check only settings compliance (shuffle/repeat)
	c.checkSettingsCompliance(state, compliance)

	return compliance, nil
}

// checkSettingsCompliance verifies shuffle and repeat settings.
func (c *Client) checkSettingsCompliance(state *spotify.PlayerState, compliance *core.PlaybackCompliance) {
	// Check shuffle setting (should be off for auto-DJing)
	if state.ShuffleState {
		compliance.IsCorrectShuffle = false
		compliance.Issues = append(compliance.Issues, "Shuffle is enabled (should be off for auto-DJing)")
		c.logger.Debug("Shuffle is enabled, which may interfere with auto-DJing")
	}

	// Check repeat setting (should be off for auto-DJing)
	if state.RepeatState != RepeatStateOff {
		compliance.IsCorrectRepeat = false
		compliance.Issues = append(compliance.Issues, "Repeat is not set to off (should be off for auto-DJing)")
		c.logger.Debug("Repeat is not set to off, which may interfere with auto-DJing",
			zap.String("currentRepeatState", state.RepeatState))
	}
}

// GetRecommendedTrack gets a track ID using LLM-enhanced search based on recent
// playlist tracks, steered toward the room's mood and away from what it avoids.
func (c *Client) GetRecommendedTrack(
	ctx context.Context, steer *core.Steering,
) (trackID, searchQuery, newTrackMood string, err error) {
	if c.client == nil {
		return "", "", "", errors.New("client not authenticated")
	}

	// Get playlist tracks with full details
	playlistTracks, err := c.GetPlaylistTracksWithDetails(ctx, c.targetPlaylist)
	if err != nil {
		return "", "", "", fmt.Errorf("failed to get playlist tracks: %w", err)
	}

	if len(playlistTracks) == 0 {
		return "", "", "", errors.New("playlist is empty, cannot generate recommendations")
	}

	// Get recent tracks for search context (simple approach)
	recentTracks := c.getRecentTracksForSearch(playlistTracks, RecommendationSeedTracks)

	return c.recommendFrom(ctx, recentTracks, c.avoidanceOf(playlistTracks, nil), steer)
}

// RecommendTrackFor picks a track the way GetRecommendedTrack does, but
// seeded from the given tracks rather than the playlist's last ones, and
// never one of the excluded IDs. It is how a fresh start finds its first song
// while the playlist is about to be emptied.
func (c *Client) RecommendTrackFor(
	ctx context.Context, seeds []core.Track, exclude map[string]bool, steer *core.Steering,
) (trackID, searchQuery, newTrackMood string, err error) {
	if c.client == nil {
		return "", "", "", errors.New("client not authenticated")
	}

	if len(seeds) == 0 {
		return "", "", "", errors.New("no tracks to seed a recommendation from")
	}

	// The playlist still holds the night's songs; their titles keep their
	// versions and covers out too. Best effort: the IDs alone still work.
	known := seeds
	if playlistTracks, err := c.GetPlaylistTracksWithDetails(ctx, c.targetPlaylist); err == nil {
		known = append(append([]core.Track(nil), seeds...), playlistTracks...)
	} else {
		c.logger.Debug("Could not read the playlist's titles for a fresh start", zap.Error(err))
	}

	return c.recommendFrom(ctx, seeds, c.avoidanceOf(known, exclude), steer)
}

// recommendFrom asks for a mood from the seeds, leaning toward the room's
// mood and away from the styles it avoids, finds a track for it that is not
// excluded, by no blocked artist and in no avoided style, and names that
// track's own mood. The room's guidance also goes into the ranking, so a
// candidate that clashes with it ranks lower.
func (c *Client) recommendFrom(
	ctx context.Context, seeds []core.Track, avoid *avoidance, steer *core.Steering,
) (trackID, searchQuery, newTrackMood string, err error) {
	searchQuery = c.generateSearchQuery(ctx, seeds, steer)

	trackID, err = c.findTrackFromSearch(ctx, searchQuery, rankingQuery(searchQuery, steer), avoid, &steer.Exclusions)
	if err != nil {
		return "", "", "", err
	}

	return trackID, searchQuery, c.generateNewTrackMood(ctx, trackID), nil
}

// avoidance is what a recommendation must not pick: the tracks the night
// already had, by ID, and their songs, by fuzzy.SongKey, so no version or
// cover of a song the room has heard either. Guests' requests are not held to
// it; a guest may ask for a song again.
type avoidance struct {
	ids   map[string]struct{}
	songs map[string]struct{}
}

// avoidanceOf avoids the tracks, and the extra IDs whose titles are unknown.
func (c *Client) avoidanceOf(tracks []core.Track, extra map[string]bool) *avoidance {
	avoid := &avoidance{
		ids:   make(map[string]struct{}, len(tracks)+len(extra)),
		songs: make(map[string]struct{}, len(tracks)),
	}

	for i := range tracks {
		avoid.ids[tracks[i].ID] = struct{}{}
		if key := c.normalizer.SongKey(tracks[i].Title); key != "" {
			avoid.songs[key] = struct{}{}
		}
	}

	for id, excluded := range extra {
		if excluded {
			avoid.ids[id] = struct{}{}
		}
	}

	return avoid
}

// newSong reports whether a candidate is a song the avoidance has not met,
// and marks it met, so the candidates hold one version of each song too.
func (c *Client) newSong(avoid *avoidance, track *core.Track) bool {
	key := c.normalizer.SongKey(track.Title)
	if key == "" {
		return true
	}

	if _, met := avoid.songs[key]; met {
		return false
	}

	avoid.songs[key] = struct{}{}

	return true
}

// rankingQuery is what candidates are ranked against: the search phrase and,
// with a mood set or styles avoided, what the room asks for.
func rankingQuery(searchQuery string, steer *core.Steering) string {
	if guidance := steer.Guidance(); guidance != "" {
		return searchQuery + "; the room's mood: " + guidance
	}

	return searchQuery
}

// fallbackSearch is searched for without an AI to ask: this pick's flavor of
// the mood, the mood's own search, or something generic.
func fallbackSearch(steer *core.Steering) string {
	if steer.Facet != "" {
		return steer.Facet + " playlist"
	}

	if search := steer.Mood.FallbackSearch(); search != "" {
		return search
	}

	return DefaultPlaylistSearchQuery
}

// generateSearchQuery generates a search query using LLM, steered toward the
// room's mood and away from what it avoids and from its own recent phrases,
// or falls back to the mood's own search.
func (c *Client) generateSearchQuery(ctx context.Context, recentTracks []core.Track, steer *core.Steering) string {
	if c.llm != nil && len(recentTracks) > 0 {
		phrase, err := c.llm.GenerateTrackMoodToward(ctx, recentTracks, steer.Guidance(), c.phrases.snapshot())
		if err != nil {
			c.logger.Warn("Failed to generate track mood, using fallback", zap.Error(err))
			return fallbackSearch(steer)
		}
		c.phrases.add(phrase)
		return phrase
	}
	c.logger.Debug("Using fallback search query (no LLM or no tracks)")
	return fallbackSearch(steer)
}

// generateNewTrackMood generates mood for a new track or returns a fallback.
func (c *Client) generateNewTrackMood(ctx context.Context, trackID string) string {
	newTrack, err := c.GetTrack(ctx, trackID)
	if err != nil {
		c.logger.Warn("Failed to get new track details for mood generation",
			zap.String("trackID", trackID), zap.Error(err))
		return "unknown"
	}

	if c.llm != nil {
		mood, err := c.llm.GenerateTrackMood(ctx, []core.Track{*newTrack})
		if err != nil {
			c.logger.Warn("Failed to generate new track mood, using fallback", zap.Error(err))
			return DefaultPlaylistSearchQuery
		}
		return mood
	}
	return DefaultPlaylistSearchQuery
}

// getRecentTracksForSearch extracts recent tracks for LLM context (simplified).
func (c *Client) getRecentTracksForSearch(playlistTracks []core.Track, count int) []core.Track {
	if len(playlistTracks) == 0 {
		return nil
	}

	// Take the last 'count' tracks from playlist (most recent)
	start := len(playlistTracks) - count
	if start < 0 {
		start = 0
	}

	return playlistTracks[start:]
}

// collectCandidateTracksFromPlaylists gathers random tracks from multiple playlists using sequential sampling.
func (c *Client) collectCandidateTracksFromPlaylists(
	ctx context.Context,
	playlists []core.Playlist,
	avoid *avoidance,
	maxCandidates int,
) ([]core.Track, error) {
	// Track seen tracks to avoid duplicates across playlists
	const seenCapacityMultiplier = 2
	seen := make(map[string]struct{}, maxCandidates*seenCapacityMultiplier)
	candidates := make([]core.Track, 0, maxCandidates)

	// Sequential iteration with early stopping
	for _, playlist := range playlists {
		if len(candidates) >= maxCandidates {
			break // Early stop when we have enough candidates
		}

		// Sample tracks from this playlist: more than are kept, since songs
		// the night already had are passed over.
		sample, err := c.GetRandomPlaylistTracks(ctx, playlist, MaxCandidateTracksPerPlaylist*songOversample, avoid.ids)
		if err != nil {
			c.logger.Debug("Sampling failed",
				zap.String("playlistID", playlist.ID),
				zap.String("playlistName", playlist.Name),
				zap.Error(err))
			continue
		}

		// Add unique tracks from this sample, a few per playlist
		taken := 0
		for i := range sample {
			track := &sample[i]
			if _, duplicate := seen[track.ID]; duplicate {
				continue
			}
			seen[track.ID] = struct{}{}

			if !c.newSong(avoid, track) {
				continue
			}

			candidates = append(candidates, *track)
			taken++

			if len(candidates) >= maxCandidates || taken >= MaxCandidateTracksPerPlaylist {
				break
			}
		}
	}

	if len(candidates) == 0 {
		return nil, fmt.Errorf("no candidate tracks collected from %d playlists", len(playlists))
	}

	c.logger.Info("Candidate collection (sampled)",
		zap.Int("fromPlaylists", len(playlists)),
		zap.Int("totalCandidates", len(candidates)))

	return candidates, nil
}

// withoutBlocked is the candidates by no blocked artist.
func withoutBlocked(candidates []core.Track, keepOut *core.Exclusions) []core.Track {
	if len(keepOut.Artists) == 0 {
		return candidates
	}

	kept := candidates[:0:0]
	for i := range candidates {
		if _, blocked := keepOut.Blocks(&candidates[i]); !blocked {
			kept = append(kept, candidates[i])
		}
	}

	return kept
}

// firstUnavoided walks the ranked tracks and returns the first the AI says is
// in none of the avoided styles, asking about at most MaxStyleChecks of them;
// core.ErrAllAvoided when every one it asked about is. With no styles, or no
// AI, it is the top-ranked track. A check that fails lets its track through.
func (c *Client) firstUnavoided(ctx context.Context, ranked []core.Track, styles []string) (core.Track, error) {
	if c.llm == nil || len(styles) == 0 {
		return ranked[0], nil
	}

	for i := range ranked {
		if i >= MaxStyleChecks {
			break
		}

		style, err := c.llm.MatchesAvoidedStyle(ctx, &ranked[i], styles)
		if err != nil {
			c.logger.Warn("Could not check a candidate's style, letting it through",
				zap.String("trackID", ranked[i].ID), zap.Error(err))
			return ranked[i], nil
		}

		if style == "" {
			return ranked[i], nil
		}

		c.logger.Info("Skipped a candidate in an avoided style",
			zap.String("title", ranked[i].Title),
			zap.String("artist", ranked[i].Artist),
			zap.String("style", style))
	}

	return core.Track{}, core.ErrAllAvoided
}

// topPickWeights are the chances of the best-ranked candidates to be the one
// tried first: the AI's favorite most often, but not every time.
var topPickWeights = []float64{0.5, 0.3, 0.2}

// withOneOfTopFirst moves one of the top-ranked tracks to the front, chosen by
// r in [0, 1) against topPickWeights, and keeps the rest in rank order.
func withOneOfTopFirst(ranked []core.Track, r float64) []core.Track {
	top := min(len(ranked), len(topPickWeights))
	if top < 2 { //nolint:mnd // one track leaves nothing to choose
		return ranked
	}

	total := 0.0
	for _, weight := range topPickWeights[:top] {
		total += weight
	}

	chosen, cumulative := top-1, 0.0
	for i, weight := range topPickWeights[:top] {
		cumulative += weight / total
		if r < cumulative {
			chosen = i
			break
		}
	}

	out := make([]core.Track, 0, len(ranked))
	out = append(out, ranked[chosen])
	out = append(out, ranked[:chosen]...)

	return append(out, ranked[chosen+1:]...)
}

// selectRandomPlaylists selects up to maxCount playlists with bias towards earlier playlists.
func (c *Client) selectRandomPlaylists(playlists []core.Playlist, maxCount int) []core.Playlist {
	if len(playlists) <= maxCount {
		return playlists // Return all if we have fewer than maxCount
	}

	// Use weighted selection biased towards earlier playlists, gently: a
	// strong bias always picked the same top few
	const decayFactor = 0.2 // Controls bias strength - higher values = more bias

	// Calculate weights using exponential decay
	weights := make([]float64, len(playlists))
	totalWeight := 0.0
	for i := range playlists {
		weight := math.Exp(-float64(i) * decayFactor)
		weights[i] = weight
		totalWeight += weight
	}

	// Select playlists using weighted random sampling without replacement
	selected := make([]core.Playlist, 0, maxCount)
	selectedIndices := make(map[int]bool)

	for len(selected) < maxCount {
		// Generate random value in [0, totalWeight)
		// #nosec G404 -- picking music needs no cryptographic randomness.
		r := rand.Float64() * totalWeight

		// Find the selected playlist
		cumWeight := 0.0
		for i, weight := range weights {
			if selectedIndices[i] {
				continue // Skip already selected playlists
			}
			cumWeight += weight
			if r <= cumWeight {
				selected = append(selected, playlists[i])
				selectedIndices[i] = true
				totalWeight -= weight // Remove weight from total
				break
			}
		}
	}

	return selected
}

// findTrackFromSearch searches for playlists and uses AI to select the best
// matching track, by no blocked artist and in no avoided style.
func (c *Client) findTrackFromSearch(ctx context.Context, searchQuery, rankQuery string,
	avoid *avoidance, keepOut *core.Exclusions) (string, error) {
	// Search for playlists on a random one of the first pages, so the same
	// phrase does not always lead to the same playlists; the first page when
	// that one is empty.
	// #nosec G404 -- picking music needs no cryptographic randomness.
	page := rand.IntN(playlistSearchPages)
	playlists, err := c.SearchPlaylist(ctx, searchQuery, page)
	if err != nil && page > 0 {
		playlists, err = c.SearchPlaylist(ctx, searchQuery, 0)
	}
	if err != nil {
		return "", fmt.Errorf("playlist search failed: %w", err)
	}

	if len(playlists) == 0 {
		return "", fmt.Errorf("no playlists found for query: %s", searchQuery)
	}

	// Randomly select up to MaxPlaylistsForCandidates playlists for variety and performance
	selectedPlaylists := c.selectRandomPlaylists(playlists, MaxPlaylistsForCandidates)

	// Collect candidate tracks from selected playlists
	candidates, err := c.collectCandidateTracksFromPlaylists(ctx, selectedPlaylists, avoid, MaxTotalCandidates)
	if err != nil {
		return "", fmt.Errorf("failed to collect candidate tracks: %w", err)
	}

	candidates = withoutBlocked(candidates, keepOut)
	if len(candidates) == 0 {
		return "", fmt.Errorf("no candidate tracks found in any of the %d playlists", len(playlists))
	}

	// Use AI to rank candidates based on search query relevance
	rankedTracks := candidates
	if c.llm != nil {
		rankedTracks = c.llm.RankTracks(ctx, rankQuery, candidates)
	}

	if len(rankedTracks) == 0 {
		return "", errors.New("no ranked tracks available")
	}

	// The best-ranked track in no avoided style, starting from one of the top
	// few rather than always the first, which was the most famous song in
	// reach every time.
	// #nosec G404 -- choosing a song needs no cryptographic randomness.
	rankedTracks = withOneOfTopFirst(rankedTracks, rand.Float64())
	selectedTrack, err := c.firstUnavoided(ctx, rankedTracks, keepOut.Styles)
	if err != nil {
		return "", err
	}

	c.logger.Info("Selected AI-ranked track for queue management",
		zap.String("searchQuery", searchQuery),
		zap.String("selectedTrackID", selectedTrack.ID),
		zap.String("title", selectedTrack.Title),
		zap.String("artist", selectedTrack.Artist),
		zap.Int("totalCandidates", len(candidates)),
		zap.Int("rankedCandidates", len(rankedTracks)))

	return selectedTrack.ID, nil
}

// GetPlaylistTracksWithDetails gets full track objects from a playlist (avoids N+1 API calls).
func (c *Client) GetPlaylistTracksWithDetails(ctx context.Context, playlistID string) ([]core.Track, error) {
	if c.client == nil {
		return nil, errors.New("client not authenticated")
	}

	spotifyPlaylistID := spotify.ID(playlistID)
	var allTracks []core.Track
	limit := 100
	offset := 0

	for {
		items, err := c.client.GetPlaylistItems(ctx, spotifyPlaylistID,
			spotify.Limit(limit), spotify.Offset(offset))
		if err != nil {
			return nil, fmt.Errorf("failed to get playlist items: %w", err)
		}

		for i := range items.Items {
			// Only process tracks (not episodes or null items)
			if items.Items[i].Track.Track != nil {
				track := c.convertSpotifyTrack(items.Items[i].Track.Track)
				allTracks = append(allTracks, track)
			}
		}

		if len(items.Items) < limit {
			break
		}

		offset += limit
	}

	c.logger.Info("Retrieved playlist tracks with details",
		zap.String("playlistID", playlistID),
		zap.Int("count", len(allTracks)))

	return allTracks, nil
}

// GetRandomPlaylistTracks efficiently samples up to n tracks from a playlist.
func (c *Client) GetRandomPlaylistTracks(
	ctx context.Context,
	playlist core.Playlist,
	n int,
	excludeIDs map[string]struct{},
) ([]core.Track, error) {
	if playlist.TrackCount <= 0 || n <= 0 {
		return nil, nil
	}

	want := n
	if want > playlist.TrackCount {
		want = playlist.TrackCount
	}

	// Generate random indices with page grouping
	pages := c.generateSamplingPages(playlist.TrackCount, want)
	if len(pages) == 0 {
		return nil, nil
	}

	// Fetch tracks from pages
	return c.fetchTracksFromPages(ctx, playlist.ID, pages, want, excludeIDs)
}

// generateSamplingPages creates a map of page numbers to in-page offsets for sampling.
func (c *Client) generateSamplingPages(total, want int) map[int][]int {
	// Build unique random indices with small oversample to survive exclusions
	const oversampleMultiplier = 2
	budget := want * oversampleMultiplier
	if budget > total {
		budget = total
	}

	idxSet := make(map[int]struct{}, budget)
	for len(idxSet) < budget {
		// #nosec G404 -- picking music needs no cryptographic randomness.
		idxSet[rand.IntN(total)] = struct{}{}
	}

	// Page coalescing: group indices by page
	const pageSize = 100
	pages := make(map[int][]int)
	for idx := range idxSet {
		page := idx / pageSize
		inPage := idx % pageSize
		pages[page] = append(pages[page], inPage)
	}

	return pages
}

// fetchTracksFromPages retrieves tracks from the specified pages and offsets.
func (c *Client) fetchTracksFromPages(
	ctx context.Context,
	playlistID string,
	pages map[int][]int,
	want int,
	excludeIDs map[string]struct{},
) ([]core.Track, error) {
	tracks := make([]core.Track, 0, want)
	spotifyPlaylistID := spotify.ID(playlistID)
	const pageSize = 100

	for page, offsets := range pages {
		if ctx.Err() != nil {
			return tracks, ctx.Err()
		}

		// In the account's own market: a track the account cannot play stops
		// the player dead when it comes up ("this content is not available").
		var items *spotify.PlaylistItemPage
		err := c.inMarket(func(opts ...spotify.RequestOption) error {
			var pageErr error
			items, pageErr = c.client.GetPlaylistItems(ctx, spotifyPlaylistID,
				append([]spotify.RequestOption{spotify.Limit(pageSize), spotify.Offset(page * pageSize)}, opts...)...)
			return pageErr
		})
		if err != nil {
			c.logger.Debug("Sampler page fetch failed",
				zap.String("playlistID", playlistID),
				zap.Int("page", page),
				zap.Error(err))
			continue
		}

		for _, offset := range offsets {
			track, ok := c.sampleAt(items.Items, offset, excludeIDs)
			if !ok {
				continue
			}

			tracks = append(tracks, track)
			if len(tracks) >= want {
				return tracks, nil // Early stop
			}
		}
	}

	return tracks, nil
}

// sampleAt is the track at offset on a page of playlist items, unless there
// is none, the account cannot play it, or it is excluded.
func (c *Client) sampleAt(items []spotify.PlaylistItem, offset int, excludeIDs map[string]struct{}) (core.Track, bool) {
	if offset < 0 || offset >= len(items) {
		return core.Track{}, false
	}

	item := items[offset]
	if item.Track.Track == nil || !playable(item.Track.Track) {
		return core.Track{}, false
	}

	track := c.convertSpotifyTrack(item.Track.Track)
	if _, excluded := excludeIDs[track.ID]; excluded {
		return core.Track{}, false
	}

	return track, true
}

// resolveShortURL resolves shortened Spotify URLs to their final destination.
func (c *Client) resolveShortURL(shortURL string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), text.URLResolveTimeout)
	defer cancel()

	client := netx.NewHTTPClient(text.URLResolveTimeout)
	client.CheckRedirect = func(_ *http.Request, via []*http.Request) error {
		if len(via) >= text.MaxRedirects {
			return http.ErrUseLastResponse
		}
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodHead, shortURL, http.NoBody)
	if err != nil {
		return "", err
	}

	req.Header.Set("User-Agent",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 "+
			"(KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	finalURL := resp.Request.URL.String()

	// Check if we got a Spotify track URL
	u, err := url.Parse(finalURL)
	if err != nil {
		return "", err
	}

	hostname := strings.ToLower(u.Hostname())
	if hostname == "open.spotify.com" && strings.Contains(u.Path, "/track/") {
		return finalURL, nil
	}

	// If still a shortened URL, try fetching page content
	if hostname == text.SpotifyAppLinkDomain {
		return c.resolveWithPageContent(shortURL)
	}

	return "", errors.New("URL did not resolve to a Spotify track")
}

// resolveWithPageContent fetches page content to extract Spotify URL.
func (c *Client) resolveWithPageContent(shortURL string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), text.URLResolveTimeout)
	defer cancel()

	client := netx.NewHTTPClient(text.URLResolveTimeout)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, shortURL, http.NoBody)
	if err != nil {
		return "", err
	}

	req.Header.Set("User-Agent",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 "+
			"(KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/webp,*/*;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	// Read page content to extract Spotify URL
	buf := make([]byte, text.ReadBufferSize)
	n, _ := resp.Body.Read(buf)
	content := string(buf[:n])

	// Extract Spotify track URL using regex
	spotifyURLRegex := regexp.MustCompile(`https://open\.spotify\.com/track/[a-zA-Z0-9]+`)
	matches := spotifyURLRegex.FindStringSubmatch(content)

	if len(matches) > 0 {
		return matches[0], nil
	}

	return "", errors.New("could not find Spotify track URL in page content")
}

// ExtractTrackID extracts a Spotify track ID from various URL formats.
func (c *Client) ExtractTrackID(rawURL string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)

	if matches := spotifyURIRegex.FindStringSubmatch(rawURL); len(matches) > 1 {
		return matches[1], nil
	}

	if matches := spotifyTrackRegex.FindStringSubmatch(rawURL); len(matches) > 1 {
		return matches[1], nil
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}

	// Handle shortened URLs by resolving them first
	hostname := strings.ToLower(u.Hostname())
	if hostname == "spotify.link" || hostname == text.SpotifyAppLinkDomain {
		resolvedURL, err := c.resolveShortURL(rawURL)
		if err != nil {
			return "", fmt.Errorf("failed to resolve shortened URL: %w", err)
		}
		// Recursively extract from the resolved URL
		return c.ExtractTrackID(resolvedURL)
	}

	trackID := extractTrackIDFromPath(u.Path)
	if trackID == "" {
		return "", errors.New("no track ID found in URL")
	}
	return trackID, nil
}

// extractTrackIDFromPath extracts a Spotify track ID from a URL path.
func extractTrackIDFromPath(path string) string {
	pathParts := strings.Split(strings.Trim(path, "/"), "/")
	for i, part := range pathParts {
		if part == "track" && i+1 < len(pathParts) {
			trackID := pathParts[i+1]
			if idx := strings.Index(trackID, "?"); idx != -1 {
				trackID = trackID[:idx]
			}
			return trackID
		}
	}
	return ""
}

func (c *Client) convertSpotifyTrack(track *spotify.FullTrack) core.Track {
	artists := make([]string, 0, len(track.Artists))
	refs := make([]core.ArtistRef, 0, len(track.Artists))
	for _, artist := range track.Artists {
		artists = append(artists, artist.Name)
		refs = append(refs, core.ArtistRef{ID: string(artist.ID), Name: artist.Name})
	}

	var year int
	if track.Album.ReleaseDate != "" {
		if len(track.Album.ReleaseDate) >= ReleaseDateYearLength {
			if _, err := fmt.Sscanf(track.Album.ReleaseDate[:4], "%d", &year); err != nil {
				year = 0
			}
		}
	}

	return core.Track{
		ID:         string(track.ID),
		Title:      track.Name,
		Artist:     strings.Join(artists, ", "),
		Artists:    refs,
		Album:      track.Album.Name,
		Year:       year,
		Duration:   time.Duration(track.Duration) * time.Millisecond,
		URL:        track.ExternalURLs["spotify"],
		ArtworkURL: pickArtwork(track.Album.Images),
	}
}

// pickArtwork chooses the album image closest to preferredArtworkSize.
//
// The cost of the larger variant is paid once per track by the server, which
// caches it and serves every guest from memory. Returns "" when a release has
// no images, which happens for podcasts and local files.
func pickArtwork(images []spotify.Image) string {
	best := ""
	bestDistance := math.MaxInt

	for _, image := range images {
		if image.URL == "" {
			continue
		}

		distance := absInt(image.Width - preferredArtworkSize)
		if best == "" || distance < bestDistance {
			best = image.URL
			bestDistance = distance
		}
	}

	return best
}

// absInt returns the absolute value of n.
func absInt(n int) int {
	if n < 0 {
		return -n
	}

	return n
}

func (c *Client) rankTracks(tracks []core.Track, originalQuery string) []core.Track {
	normalizedQuery := c.normalizer.NormalizeTitle(originalQuery)

	type scoredTrack struct {
		track core.Track
		score float64
	}

	scored := make([]scoredTrack, 0, len(tracks))

	for i := range tracks {
		score := c.calculateRelevanceScore(&tracks[i], normalizedQuery)
		scored = append(scored, scoredTrack{track: tracks[i], score: score})
	}

	for i := range len(scored) - 1 {
		for j := i + 1; j < len(scored); j++ {
			if scored[i].score < scored[j].score {
				scored[i], scored[j] = scored[j], scored[i]
			}
		}
	}

	rankedTracks := make([]core.Track, 0, len(scored))
	for i := range scored {
		rankedTracks = append(rankedTracks, scored[i].track)
	}

	return rankedTracks
}

func (c *Client) calculateRelevanceScore(track *core.Track, normalizedQuery string) float64 {
	normalizedTitle := c.normalizer.NormalizeTitle(track.Title)
	normalizedArtist := c.normalizer.NormalizeArtist(track.Artist)

	titleSimilarity := c.normalizer.CalculateSimilarity(normalizedTitle, normalizedQuery)
	combinedText := normalizedArtist + " " + normalizedTitle
	combinedSimilarity := c.normalizer.CalculateSimilarity(combinedText, normalizedQuery)

	titleWeight := 0.7
	combinedWeight := 0.3

	score := titleWeight*titleSimilarity + combinedWeight*combinedSimilarity

	if track.Year > MinValidYear {
		score += 0.1
	}

	if track.Duration > 30*time.Second && track.Duration < 10*time.Minute {
		score += 0.05
	}

	return score
}

// SetShuffle sets the shuffle state for the user's playback.
func (c *Client) SetShuffle(ctx context.Context, shuffle bool) error {
	if c.client == nil {
		return errors.New("spotify client not initialized")
	}

	err := c.client.Shuffle(ctx, shuffle)
	if err != nil {
		return fmt.Errorf("failed to set shuffle to %t: %w", shuffle, err)
	}

	c.logger.Debug("Set Spotify shuffle",
		zap.Bool("shuffle", shuffle))

	return nil
}

// SetRepeat sets the repeat state for the user's playback
// state should be "track", "context", or "off".
func (c *Client) SetRepeat(ctx context.Context, state string) error {
	if c.client == nil {
		return errors.New("spotify client not initialized")
	}

	// Validate repeat state
	switch state {
	case RepeatStateTrack, RepeatStateContext, RepeatStateOff:
		// Valid states
	default:
		return fmt.Errorf("invalid repeat state: %s (must be 'track', 'context', or 'off')", state)
	}

	err := c.client.Repeat(ctx, state)
	if err != nil {
		return fmt.Errorf("failed to set repeat to %s: %w", state, err)
	}

	c.logger.Debug("Set Spotify repeat",
		zap.String("state", state))

	return nil
}

// GetCurrentTrackRemainingTime gets the remaining duration of the currently playing track.
func (c *Client) GetCurrentTrackRemainingTime(ctx context.Context) (time.Duration, error) {
	if c.client == nil {
		return 0, errors.New("spotify client not initialized")
	}

	state, err := c.client.PlayerState(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to get player state: %w", err)
	}

	if state == nil || state.Item == nil || !state.Playing {
		return 0, nil // No track playing or paused
	}

	// Calculate remaining time in current track
	remainingMs := state.Item.Duration - state.Progress
	if remainingMs < 0 {
		remainingMs = 0 // Prevent negative duration
	}

	remaining := time.Duration(remainingMs) * time.Millisecond

	c.logger.Debug("Current track remaining time",
		zap.Duration("remaining", remaining),
		zap.Int("progressMs", state.Progress),
		zap.Int("durationMs", state.Item.Duration))

	return remaining, nil
}

// PlaybackState reports the playing track and how far into it playback is,
// for lyrics. It is the coarse fallback to the Spotify app's own position
// (playback.FileSource): one API round trip old, and a seek is only seen on
// the next call.
func (c *Client) PlaybackState(ctx context.Context) (playback.State, error) {
	if c.client == nil {
		return playback.State{}, playback.ErrUnavailable
	}

	state, err := c.client.PlayerState(ctx)
	if err != nil {
		return playback.State{}, fmt.Errorf("%w: %w", playback.ErrUnavailable, err)
	}

	if state == nil || state.Item == nil {
		return playback.State{}, playback.ErrUnavailable
	}

	return playback.State{
		TrackID:  string(state.Item.ID),
		Position: time.Duration(state.Progress) * time.Millisecond,
		Playing:  state.Playing,
	}, nil
}

// HasActiveDevice checks if there are any active Spotify devices available for playback.
func (c *Client) HasActiveDevice(ctx context.Context) (bool, error) {
	if c.client == nil {
		return false, errors.New("spotify client not initialized")
	}

	devices, err := c.client.PlayerDevices(ctx)
	if err != nil {
		return false, fmt.Errorf("failed to get player devices: %w", err)
	}

	// Check if any device is active
	for _, device := range devices {
		if device.Active {
			c.logger.Debug("Found active device",
				zap.String("deviceName", device.Name),
				zap.String("deviceType", device.Type),
				zap.String("deviceID", device.ID.String()))
			return true, nil
		}
	}

	c.logger.Debug("No active devices found",
		zap.Int("totalDevices", len(devices)))
	return false, nil
}
