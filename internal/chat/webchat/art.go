package webchat

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"
	"go.uber.org/zap"

	"djalgorhythm/internal/netx"
)

const (
	// artCacheSize is how many covers are held in memory. The playing track and
	// everything in the queue panel are requested, so this comfortably covers a
	// full queue plus recent history.
	artCacheSize = 128
	// artFetchTimeout bounds one upstream image fetch.
	artFetchTimeout = 10 * time.Second
	// artMaxBytes caps a cover download. Spotify's 300px covers are tens of
	// kilobytes; this is generous and stops a surprise from filling memory.
	artMaxBytes = 2 << 20
	// artClientCacheSeconds is how long browsers may keep a cover. Artwork for
	// a given track never changes, so this can be long.
	artClientCacheSeconds = 86400
)

// errArtworkUnknown reports a track whose artwork was never announced, which is
// what stops this route being usable as a general-purpose proxy.
var errArtworkUnknown = errors.New("webchat: no artwork announced for that track")

// artwork is a cached cover image.
type artwork struct {
	contentType string
	data        []byte
}

// artStore proxies album covers so that guests never have to reach Spotify's
// CDN themselves. At a LAN party only the host machine has internet, so a
// direct i.scdn.co URL would render nothing on everyone's phone. It also keeps
// the chat page same-origin and stops guest IPs leaking to Spotify.
type artStore struct {
	logger *zap.Logger
	client *http.Client

	// allowed maps a track ID to the one upstream URL this server will fetch
	// for it, populated only from now-playing updates.
	//
	// This is the whole security model of the route: without it, a client could
	// hand us any URL and turn the app into an open proxy into whatever network
	// the host can reach.
	allowed *lru.Cache[string, string]

	mu     sync.Mutex
	cached *lru.Cache[string, *artwork]
}

// newArtStore creates an empty artwork proxy.
func newArtStore(logger *zap.Logger) *artStore {
	allowed, allowedErr := lru.New[string, string](artCacheSize)
	cached, cachedErr := lru.New[string, *artwork](artCacheSize)

	if allowedErr != nil || cachedErr != nil {
		// Only possible with a non-positive size, which is a compile-time
		// constant here.
		logger.Error("Failed to create the artwork caches")

		return nil
	}

	return &artStore{
		logger:  logger,
		client:  netx.NewHTTPClient(artFetchTimeout),
		allowed: allowed,
		cached:  cached,
	}
}

// announce records the upstream URL permitted for a track and returns the
// same-origin path clients should use. It returns "" when there is no artwork.
func (s *artStore) announce(trackID, upstreamURL string) string {
	if s == nil || trackID == "" || upstreamURL == "" {
		return ""
	}

	// Only ever talk to HTTPS hosts. The URL comes from our own Spotify client,
	// so this is belt-and-braces rather than a real expectation.
	if !strings.HasPrefix(strings.ToLower(upstreamURL), "https://") {
		s.logger.Warn("Ignoring non-HTTPS artwork URL", zap.String("trackID", trackID))

		return ""
	}

	s.allowed.Add(trackID, upstreamURL)

	return artPathFor(trackID)
}

// known reports whether a track's cover was announced, and so can be served.
func (s *artStore) known(trackID string) bool {
	return s != nil && s.allowed.Contains(trackID)
}

// artPathFor renders the same-origin path for a track's cover.
func artPathFor(trackID string) string {
	return artPrefix + trackID
}

// get returns a track's cover, fetching and caching it on first use.
func (s *artStore) get(ctx context.Context, trackID string) (*artwork, error) {
	if s == nil {
		return nil, errArtworkUnknown
	}

	if found, ok := s.cached.Get(trackID); ok {
		return found, nil
	}

	upstreamURL, ok := s.allowed.Get(trackID)
	if !ok {
		return nil, errArtworkUnknown
	}

	// One fetch per track serves the whole room; the lock keeps a burst of
	// joining clients from each starting their own.
	s.mu.Lock()
	defer s.mu.Unlock()

	if found, ok := s.cached.Get(trackID); ok {
		return found, nil
	}

	fetched, err := s.fetch(ctx, upstreamURL)
	if err != nil {
		return nil, err
	}

	s.cached.Add(trackID, fetched)

	return fetched, nil
}

// fetch downloads one cover image.
//
// gosec flags this as SSRF because upstreamURL reaches it from a lookup the
// client can trigger. The client never supplies the URL: it picks a track ID,
// and only IDs this server itself announced resolve to anything, to a URL that
// came from Spotify's own API response via our client. On top of that the URL
// must be HTTPS, the response must carry an image content type, and the body is
// truncated at artMaxBytes. There is no path by which a caller chooses the host.
func (s *artStore) fetch(ctx context.Context, upstreamURL string) (*artwork, error) {
	// #nosec G704 -- URL is server-supplied and allowlisted; see above.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, upstreamURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("webchat: bad artwork URL: %w", err)
	}

	// #nosec G704 -- see the note on fetch.
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("webchat: failed to fetch artwork: %w", err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("webchat: artwork fetch returned %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, artMaxBytes))
	if err != nil {
		return nil, fmt.Errorf("webchat: failed to read artwork: %w", err)
	}

	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "image/") {
		// Refuse to echo back something that is not an image, so this route
		// cannot be used to relay arbitrary content.
		return nil, fmt.Errorf("webchat: artwork had unexpected content type %q", contentType)
	}

	return &artwork{contentType: contentType, data: data}, nil
}

// handleArt serves a proxied album cover.
func (f *Frontend) handleArt(w http.ResponseWriter, r *http.Request) {
	if _, err := f.sessions.read(r); err != nil {
		http.Error(w, "join through an invite link first", http.StatusUnauthorized)

		return
	}

	trackID := strings.TrimPrefix(r.URL.Path, artPrefix)
	if trackID == "" || strings.Contains(trackID, "/") {
		http.NotFound(w, r)

		return
	}

	image, err := f.art.get(r.Context(), trackID)
	if err != nil {
		if !errors.Is(err, errArtworkUnknown) {
			f.logger.Debug("Could not serve artwork",
				zap.String("trackID", trackID), zap.Error(err))
		}

		http.NotFound(w, r)

		return
	}

	w.Header().Set("Content-Type", image.contentType)
	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d, immutable", artClientCacheSeconds))

	if _, err := w.Write(image.data); err != nil {
		f.logger.Debug("Failed to write artwork", zap.Error(err))
	}
}
