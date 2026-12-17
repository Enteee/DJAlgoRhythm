package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"djalgorhythm/internal/netx"
)

// ErrNotFound means LRCLIB has no synced lyrics that pass the checks for the
// playing version: none at all, only plain text, an instrumental, or nothing
// whose timing fits the track.
var ErrNotFound = errors.New("lyrics: no usable synced lyrics")

const (
	// DefaultBaseURL is LRCLIB's public API.
	DefaultBaseURL = "https://lrclib.net"
	// requestTimeout bounds one LRCLIB call; the first line of a song is
	// rarely sung in its first seconds, so a slow answer is still in time.
	requestTimeout = 10 * time.Second
	// durationTolerance is how far LRCLIB's duration may be from Spotify's.
	// LRCLIB applies the same window to its own lookups; versions of one song
	// (radio edit, album, live) usually differ by more.
	durationTolerance = 2 * time.Second
	// minSungLines is the least a song with lyrics has; fewer is a stub.
	minSungLines = 4
	// ambiguityTolerance is how far the first sung line of two matching
	// versions may differ before neither is trusted.
	ambiguityTolerance = time.Second

	// LRCLIB's query parameters.
	paramArtist = "artist_name"
	paramTrack  = "track_name"
)

// Query names the playing track. Duration is required: it is what tells the
// versions of a song apart.
type Query struct {
	Artist   string
	Title    string
	Album    string
	Duration time.Duration
}

// Client looks lyrics up on LRCLIB.
type Client struct {
	http    *http.Client
	baseURL string
}

// NewClient returns a client for LRCLIB at baseURL (DefaultBaseURL in
// production). Requests carry only the track's artist, title, album and
// duration.
func NewClient(baseURL string) *Client {
	return &Client{http: netx.NewHTTPClient(requestTimeout), baseURL: strings.TrimRight(baseURL, "/")}
}

// record is one LRCLIB entry.
type record struct {
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	SyncedLyrics string  `json:"syncedLyrics"`
}

// Find returns synced lyrics for the playing version, or ErrNotFound.
//
// The exact lookup comes first. LRCLIB matches the duration itself there. When
// it has nothing, a search by a cleaned-up title catches entries filed without
// Spotify's version suffixes (" - Remastered 2011", "(feat. …)"); only results
// within the duration tolerance count, and if those disagree about the timing
// none is used.
func (c *Client) Find(ctx context.Context, query Query) (*Lyrics, error) {
	if query.Duration <= 0 || query.Title == "" {
		return nil, ErrNotFound
	}

	exact, err := c.get(ctx, query)
	if err != nil {
		return nil, err
	}

	if exact != nil {
		if found, checkErr := usable(exact, query.Duration); checkErr == nil {
			return found, nil
		}
	}

	results, err := c.search(ctx, query)
	if err != nil {
		return nil, err
	}

	return pick(results, query.Duration)
}

// get is LRCLIB's exact lookup; nil without error when it has no entry.
func (c *Client) get(ctx context.Context, query Query) (*record, error) {
	params := url.Values{
		paramArtist:  {primaryArtist(query.Artist)},
		paramTrack:   {query.Title},
		"album_name": {query.Album},
		"duration":   {strconv.Itoa(int(math.Round(query.Duration.Seconds())))},
	}

	var found record
	if ok, err := c.call(ctx, "/api/get", params, &found); err != nil || !ok {
		return nil, err
	}

	return &found, nil
}

// search is LRCLIB's fuzzy lookup by cleaned-up title and main artist.
func (c *Client) search(ctx context.Context, query Query) ([]record, error) {
	params := url.Values{
		paramArtist: {primaryArtist(query.Artist)},
		paramTrack:  {baseTitle(query.Title)},
	}

	var results []record
	if _, err := c.call(ctx, "/api/search", params, &results); err != nil {
		return nil, err
	}

	return results, nil
}

// call performs one GET and decodes the JSON answer into out. A 404 is no
// entry, not an error.
func (c *Client) call(ctx context.Context, path string, params url.Values, out any) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path+"?"+params.Encode(), http.NoBody)
	if err != nil {
		return false, fmt.Errorf("lyrics: build request: %w", err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return false, fmt.Errorf("lyrics: %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return false, nil
	case resp.StatusCode != http.StatusOK:
		return false, fmt.Errorf("lyrics: %s answered %s", path, resp.Status)
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return false, fmt.Errorf("lyrics: decode %s: %w", path, err)
	}

	return true, nil
}

// pick chooses among search results: those within the duration tolerance
// that pass the checks. When they disagree about where the singing starts,
// none is trusted.
func pick(results []record, duration time.Duration) (*Lyrics, error) {
	var candidates []*Lyrics

	for i := range results {
		if !closeEnough(results[i].Duration, duration) {
			continue
		}

		if found, err := usable(&results[i], duration); err == nil {
			candidates = append(candidates, found)
		}
	}

	if len(candidates) == 0 {
		return nil, ErrNotFound
	}

	first := firstSung(candidates[0])
	for _, other := range candidates[1:] {
		if delta := firstSung(other) - first; delta > ambiguityTolerance || delta < -ambiguityTolerance {
			return nil, ErrNotFound
		}
	}

	return candidates[0], nil
}

// usable parses an entry and applies the checks that need no audio: synced,
// not instrumental, enough sung lines, and nothing timed past the end of the
// playing version.
func usable(entry *record, duration time.Duration) (*Lyrics, error) {
	if entry.Instrumental || strings.TrimSpace(entry.SyncedLyrics) == "" {
		return nil, ErrNotFound
	}

	found, err := ParseLRC(entry.SyncedLyrics)
	if err != nil {
		return nil, ErrNotFound
	}

	sung := 0

	for _, line := range found.Lines {
		if line.Text != "" {
			sung++
		}
	}

	if sung < minSungLines || found.Lines[len(found.Lines)-1].At >= duration {
		return nil, ErrNotFound
	}

	return found, nil
}

// closeEnough reports whether an LRCLIB duration (seconds) fits the track.
func closeEnough(seconds float64, duration time.Duration) bool {
	delta := time.Duration(seconds*float64(time.Second)) - duration

	return delta <= durationTolerance && delta >= -durationTolerance
}

// firstSung is when the first non-empty line starts.
func firstSung(found *Lyrics) time.Duration {
	for _, line := range found.Lines {
		if line.Text != "" {
			return line.At
		}
	}

	return 0
}

// primaryArtist is the first of Spotify's comma-joined artists; LRCLIB files
// songs under the main one.
func primaryArtist(artists string) string {
	first, _, _ := strings.Cut(artists, ", ")

	return strings.TrimSpace(first)
}

var (
	// versionSuffix is Spotify's " - Remastered 2011", " - Radio Edit" and the like.
	versionSuffix = regexp.MustCompile(`\s+-\s+.*$`)
	// featuring is "(feat. Someone)", "[with Someone]" and the like.
	featuring = regexp.MustCompile(`(?i)\s*[(\[](?:feat\.?|ft\.?|with)\s[^)\]]*[)\]]`)
)

// baseTitle strips version suffixes and featured artists for the search; the
// duration filter afterwards keeps the right version.
func baseTitle(title string) string {
	cleaned := featuring.ReplaceAllString(versionSuffix.ReplaceAllString(title, ""), "")
	if cleaned = strings.TrimSpace(cleaned); cleaned == "" {
		return title
	}

	return cleaned
}
