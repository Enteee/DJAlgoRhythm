package core

import (
	"context"
	"errors"
	"sync"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"
	"go.uber.org/zap"
)

const (
	// requesterHistorySize bounds the trackID -> requester map. A party's worth
	// of requests fits comfortably; the oldest entries fall out, which only
	// costs an attribution line on a very old track.
	requesterHistorySize = 512
	// nowPlayingPollFloor is the shortest poll interval accepted, to stop a
	// misconfigured value hammering the Spotify API.
	nowPlayingPollFloor = 2 * time.Second
)

// NowPlaying describes what is playing right now, for display in a frontend.
// A nil *NowPlaying means nothing is playing.
type NowPlaying struct {
	TrackID string
	Title   string
	Artist  string
	Album   string
	// Year is the release year, 0 when unknown (the song quiz's bonus).
	Year int
	// ArtworkURL is the album cover, empty when the release has none.
	ArtworkURL string
	// Duration is the track's length. Lyrics are matched by it: the versions
	// of one song (radio edit, album, live) differ in length.
	Duration time.Duration
	// RequestedBy is the display name of whoever asked for this track, empty
	// when unknown. It is only known for tracks requested during this run:
	// anything already in the playlist at startup, anything the bot queued
	// itself, and everything after a restart has no requester.
	RequestedBy string
	// RequesterID is their chat user ID, for the big screen to show their
	// profile; empty when unknown, even with a RequestedBy.
	RequesterID string
}

// nowPlayingState is the dispatcher's view of current playback.
type nowPlayingState struct {
	mu sync.RWMutex
	// observer receives every change. Nil when nothing wants updates, which
	// keeps the poll loop from running at all.
	observer func(*NowPlaying)
	// current is the last published value, used to publish only on change.
	current *NowPlaying
}

// SetNowPlayingObserver registers a callback invoked whenever the playing track
// changes. Passing nil disables now-playing entirely, including its poll.
//
// This is deliberately not part of chat.Frontend: it needs a persistent panel
// rather than a chat transcript, so a mandatory interface method would put dead
// code in any frontend that has no such panel, including the test fake.
func (d *Dispatcher) SetNowPlayingObserver(observer func(*NowPlaying)) {
	d.nowPlaying.mu.Lock()
	defer d.nowPlaying.mu.Unlock()

	d.nowPlaying.observer = observer
}

// nowPlayingObserver returns the registered observer, if any.
func (d *Dispatcher) nowPlayingObserver() func(*NowPlaying) {
	d.nowPlaying.mu.RLock()
	defer d.nowPlaying.mu.RUnlock()

	return d.nowPlaying.observer
}

// rememberRequester records who asked for a track, by name and chat user
// ID, so the now-playing display can credit them when it starts, and the big
// screen can show their profile. The ID may be empty (saved by an older
// build); the name may not.
func (d *Dispatcher) rememberRequester(trackID, requesterName, requesterID string) {
	if trackID == "" || requesterName == "" || d.requesters == nil {
		return
	}

	d.requesters.Add(trackID, Requester{TrackID: trackID, Name: requesterName, UserID: requesterID})
	d.pending.notifyChanged() // saved with the queue
}

// requesterFor returns who asked for a track, or "" when unknown.
func (d *Dispatcher) requesterFor(trackID string) string {
	return d.requesterOf(trackID).Name
}

// requesterOf returns who asked for a track, empty when unknown.
func (d *Dispatcher) requesterOf(trackID string) Requester {
	if d.requesters == nil {
		return Requester{}
	}

	requester, _ := d.requesters.Get(trackID)

	return requester
}

// runPlaybackMonitoring polls playback and publishes the playing track and the
// queue.
//
// It exits immediately when neither has an observer, so a frontend that cannot
// display playback pays nothing for it.
func (d *Dispatcher) runPlaybackMonitoring(ctx context.Context) {
	if d.nowPlayingObserver() == nil && d.queueObserver() == nil {
		d.logger.Debug("No playback observer registered, skipping its poll")

		return
	}

	interval := time.Duration(d.config.App.NowPlayingIntervalSecs) * time.Second
	if interval < nowPlayingPollFloor {
		interval = nowPlayingPollFloor
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	d.publishPlayback(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.publishPlayback(ctx)
		}
	}
}

// publishPlayback publishes both playback displays from one tick.
//
// The queue is republished unconditionally rather than on change, because every
// estimated time in it counts down. The reads behind it are shared with
// now-playing and cached for committedCacheTTL, so a tick costs one extra call.
func (d *Dispatcher) publishPlayback(ctx context.Context) {
	d.publishNowPlaying(ctx)
	d.publishQueue(ctx)
}

// publishNowPlaying reads current playback and notifies the observer when it
// differs from what was last published.
func (d *Dispatcher) publishNowPlaying(ctx context.Context) {
	next, ok := d.readNowPlaying(ctx)
	if !ok {
		// A failed request is not evidence that playback stopped, so the last
		// known value is left in place rather than blanking the display.
		return
	}

	// The display poll sees track changes first; a request playing already
	// leaves the "Up next" list here rather than at the next queue tick.
	if next != nil {
		d.settlePlayingRequest(ctx, next.TrackID)
		d.followPlayingClaim(next.TrackID)
		d.skipIfUnwanted(ctx, next.TrackID)
	}

	// Before anything is shown: a new song during the song quiz is a new
	// round, and frontends then see only its stand-in.
	d.quizTrackChanged(ctx, next)

	d.nowPlaying.mu.Lock()
	unchanged := sameNowPlaying(d.nowPlaying.current, next)
	if !unchanged {
		d.nowPlaying.current = next
	}

	observer := d.nowPlaying.observer
	d.nowPlaying.mu.Unlock()

	if unchanged || observer == nil {
		return
	}

	observer(d.quizDisplay(next))
}

// readNowPlaying fetches current playback. The second return is false when the
// request failed, as opposed to nothing being played.
func (d *Dispatcher) readNowPlaying(ctx context.Context) (*NowPlaying, bool) {
	track, err := d.spotify.GetCurrentTrack(ctx)

	switch {
	case errors.Is(err, ErrNothingPlaying):
		return nil, true
	case err != nil:
		d.logger.Debug("Could not read the playing track", zap.Error(err))

		return nil, false
	}

	requester := d.requesterOf(track.ID)

	return &NowPlaying{
		TrackID:     track.ID,
		Title:       track.Title,
		Artist:      track.Artist,
		Album:       track.Album,
		Year:        track.Year,
		ArtworkURL:  track.ArtworkURL,
		Duration:    track.Duration,
		RequestedBy: requester.Name,
		RequesterID: requester.UserID,
	}, true
}

// sameNowPlaying reports whether two values would display identically.
func sameNowPlaying(a, b *NowPlaying) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}

	return *a == *b
}

// newRequesterCache builds the bounded trackID -> requester map. The error is
// impossible for a positive size, so it is discarded rather than propagated
// through the constructor.
func newRequesterCache() *lru.Cache[string, Requester] {
	cache, err := lru.New[string, Requester](requesterHistorySize)
	if err != nil {
		return nil
	}

	return cache
}
