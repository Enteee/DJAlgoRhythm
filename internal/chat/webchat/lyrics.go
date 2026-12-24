package webchat

import (
	"context"
	"errors"
	"sync"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"
	"go.uber.org/zap"

	"djalgorhythm/internal/core"
	"djalgorhythm/internal/lyrics"
	"djalgorhythm/internal/playback"
)

const (
	// lyricsCacheSize is how many tracks' lookups are remembered, found or
	// not: a party replays its favorites, and LRCLIB need not hear about
	// them twice.
	lyricsCacheSize = 256
	// playbackPollInterval is how often the position is read. The source is
	// local on the box (a file the Spotify app's position is written to).
	playbackPollInterval = 500 * time.Millisecond
	// playbackDriftTolerance is how far the read position may stray from the
	// one clients are counting on before they are told again: a seek, or
	// drift.
	playbackDriftTolerance = 150 * time.Millisecond
	// playbackHeartbeat re-sends the position even when nothing changed, so a
	// client that joined or dropped an event is never far off.
	playbackHeartbeat = 5 * time.Second
)

// LyricsFinder looks up synced lyrics; *lyrics.Client is the real one.
type LyricsFinder interface {
	Find(ctx context.Context, query lyrics.Query) (*lyrics.Lyrics, error)
}

// lyricsTracker finds the playing track's lyrics, and tells clients where in
// the track playback is: the big screen shows how far into the song the room
// is, and sings along when there are lyrics.
type lyricsTracker struct {
	finder LyricsFinder
	source playback.Source
	hub    *Hub
	logger *zap.Logger
	// found remembers lookups by track ID; a nil value means none exist.
	found *lru.Cache[string, *lyrics.Lyrics]

	mu sync.Mutex
	// enabled is whether lyrics are shown; an admin can switch it mid-party.
	// While off, nothing is looked up or sent.
	enabled bool
	// current is the playing track's ID, and track the track itself, so
	// switching lyrics on can look it up.
	current string
	track   *core.NowPlaying

	// switchedOn asks run to look the playing track up again, with its own
	// context, after lyrics were switched back on. One slot coalesces.
	switchedOn chan struct{}
	// sent is the last position told to clients and when, to predict where
	// they think playback is now.
	sent   *playback.State
	sentAt time.Time
}

// newLyricsTracker returns nil when it has nothing to do: no lyrics to find
// and no position to read. Either alone is enough to run.
func newLyricsTracker(finder LyricsFinder, source playback.Source, hub *Hub, logger *zap.Logger) *lyricsTracker {
	if finder == nil && source == nil {
		return nil
	}

	found, err := lru.New[string, *lyrics.Lyrics](lyricsCacheSize)
	if err != nil {
		logger.Error("Failed to create the lyrics cache", zap.Error(err))

		return nil
	}

	return &lyricsTracker{
		finder: finder, source: source, hub: hub, logger: logger, found: found,
		enabled: true, switchedOn: make(chan struct{}, 1),
	}
}

// setEnabled switches lyrics on or off. Off clears them from every screen at
// once; on looks up the playing track again (usually from the cache).
func (t *lyricsTracker) setEnabled(on bool) {
	t.mu.Lock()
	changed := t.enabled != on
	t.enabled = on
	id := t.current
	t.mu.Unlock()

	if !changed || id == "" {
		return
	}

	if !on {
		t.hub.publishLyrics(&wireLyrics{TrackID: id, Lines: []wireLyricLine{}})

		return
	}

	select {
	case t.switchedOn <- struct{}{}:
	default:
	}
}

// lookUpPlaying looks the playing track up again, if lyrics are on.
func (t *lyricsTracker) lookUpPlaying(ctx context.Context) {
	t.mu.Lock()
	id, track, enabled := t.current, t.track, t.enabled
	t.mu.Unlock()

	if t.finder == nil || !enabled || track == nil || id == "" || track.Title == "" {
		return
	}

	go t.lookUp(ctx, id, queryFor(track))
}

// queryFor is what LRCLIB is asked about a track.
func queryFor(track *core.NowPlaying) lyrics.Query {
	return lyrics.Query{Artist: track.Artist, Title: track.Title, Album: track.Album, Duration: track.Duration}
}

// trackChanged is called with every now-playing update. On a new track the
// old lyrics go at once, and the new ones are looked up in the background.
func (t *lyricsTracker) trackChanged(ctx context.Context, track *core.NowPlaying) {
	id := ""
	if track != nil {
		id = track.TrackID
	}

	t.mu.Lock()
	if id == t.current {
		t.mu.Unlock()

		return
	}

	t.current = id
	t.track = track
	t.sent = nil
	enabled := t.enabled
	t.mu.Unlock()

	t.hub.publishLyrics(&wireLyrics{TrackID: id, Lines: []wireLyricLine{}})

	if track == nil || id == "" {
		return
	}

	// The new track's position right away, for the progress bar.
	go t.poll(ctx)

	// A song quiz round's stand-in has no title: nothing to look up, and
	// nothing that would give the song away.
	if t.finder == nil || !enabled || track.Title == "" {
		return
	}

	go t.lookUp(ctx, id, queryFor(track))
}

// lookUp finds a track's lyrics and publishes them if it is still playing.
func (t *lyricsTracker) lookUp(ctx context.Context, id string, query lyrics.Query) {
	found, cached := t.found.Get(id)
	if !cached {
		var err error

		found, err = t.finder.Find(ctx, query)

		switch {
		case errors.Is(err, lyrics.ErrNotFound):
			t.logger.Debug("No synced lyrics", zap.String("trackID", id), zap.String("title", query.Title))
			t.found.Add(id, nil)
		case err != nil:
			// Not remembered: the next time it plays, LRCLIB may answer.
			t.logger.Debug("Could not look up lyrics", zap.String("trackID", id), zap.Error(err))

			return
		default:
			t.found.Add(id, found)
		}
	}

	t.mu.Lock()
	stillPlaying := t.current == id
	enabled := t.enabled
	t.mu.Unlock()

	// Switched off while the lookup was out: found, but not shown.
	if !stillPlaying || !enabled || found == nil {
		return
	}

	t.logger.Debug("Found synced lyrics", zap.String("trackID", id), zap.Int("lines", len(found.Lines)))
	t.hub.publishLyrics(toWireLyrics(id, found))
}

// run reads the position while something is playing, until ctx ends.
func (t *lyricsTracker) run(ctx context.Context) {
	ticker := time.NewTicker(playbackPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			t.poll(ctx)
		case <-t.switchedOn:
			t.lookUpPlaying(ctx)
		}
	}
}

// poll reads the position once and tells clients when it is news.
func (t *lyricsTracker) poll(ctx context.Context) {
	t.mu.Lock()
	active := t.current != "" && t.source != nil
	t.mu.Unlock()

	if !active {
		return
	}

	state, err := t.source.Position(ctx)
	if err != nil {
		return
	}

	now := time.Now()

	t.mu.Lock()
	news := t.isNewsLocked(state, now)
	if news {
		t.sent = &state
		t.sentAt = now
	}
	t.mu.Unlock()

	if news {
		t.hub.publishPlayback(&wirePlayback{
			TrackID: state.TrackID, PositionMs: state.Position.Milliseconds(), Playing: state.Playing,
			SampledAtMs: now.UnixMilli(),
		})
	}
}

// isNewsLocked reports whether clients, counting on from the last position
// they were told, would now be wrong enough or long enough unconfirmed.
func (t *lyricsTracker) isNewsLocked(state playback.State, now time.Time) bool {
	last := t.sent
	if last == nil || last.TrackID != state.TrackID || last.Playing != state.Playing {
		return true
	}

	elapsed := now.Sub(t.sentAt)
	if elapsed >= playbackHeartbeat {
		return true
	}

	predicted := last.Position
	if last.Playing {
		predicted += elapsed
	}

	drift := state.Position - predicted

	return drift > playbackDriftTolerance || drift < -playbackDriftTolerance
}

// toWireLyrics converts found lyrics for clients.
func toWireLyrics(id string, found *lyrics.Lyrics) *wireLyrics {
	lines := make([]wireLyricLine, 0, len(found.Lines))
	for _, line := range found.Lines {
		lines = append(lines, wireLyricLine{AtMs: line.At.Milliseconds(), Text: line.Text})
	}

	return &wireLyrics{TrackID: id, Lines: lines}
}
