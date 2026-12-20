package core

import (
	"sync"
	"time"

	"go.uber.org/zap"
)

// Playlist Cursor
//
// Where the autodj has got to in the playlist, and what it has already used up.
//
// The walk used to take its bearings from the index of whatever was playing,
// which is only a valid cursor while play order equals playlist order. Votes,
// priority requests and a human reordering the playlist in the Spotify app each
// break that equality, and when they did the walk jumped to wherever the playing
// track happened to sit — usually the tail, because requests are appended there
// — and abandoned everything before it.

// commitReason labels why a track left the running order. It is only ever
// logged, but it is what makes a log line answer "why is this not playing?".
const (
	commitReasonQueued  = "queued to Spotify"
	commitReasonRemoved = "removed by an administrator"
	commitReasonHistory = "played before this run"
	commitReasonReached = "reached by Spotify through the playlist"
	commitReasonRefused = "refused by Spotify"
)

// commitRecord is why and when a track left the running order.
type commitRecord struct {
	at     time.Time
	reason string

	// walked marks a track the playlist walk consumed, and only those move the
	// cursor. A request is appended to the tail of the playlist, so letting one
	// move the cursor would jump it to the end and abandon everything in
	// between — which is the defect this whole mechanism replaces.
	walked bool
}

// committedTracks remembers what we have handed to Spotify, and what has been
// deliberately taken out of the running order.
//
// Nothing else can answer "has this played?". The playlist cannot: a track is in
// it whether it has played or not. The dedup store cannot either, because it is
// seeded from the entire playlist at startup, so it means "is in the playlist" —
// a different question that happens to look the same on the first night.
type committedTracks struct {
	mu   sync.RWMutex
	seen map[string]commitRecord
}

func newCommittedTracks() *committedTracks {
	return &committedTracks{seen: make(map[string]commitRecord)}
}

// commit records a track as no longer available to the walk. A track already
// recorded keeps its original reason, so "queued" is not overwritten by a later
// bookkeeping pass.
func (c *committedTracks) commit(trackID, reason string, walked bool) {
	if trackID == "" {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if existing, ok := c.seen[trackID]; ok {
		// Promote to walked if it was not already: the same track can be
		// recorded first as a request and later consumed by the walk.
		existing.walked = existing.walked || walked
		c.seen[trackID] = existing

		return
	}

	c.seen[trackID] = commitRecord{at: time.Now(), reason: reason, walked: walked}
}

// has reports whether a track has left the running order.
func (c *committedTracks) has(trackID string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	_, ok := c.seen[trackID]

	return ok
}

// walked returns the tracks the playlist walk has consumed, which is what the
// cursor is derived from.
func (c *committedTracks) walked() map[string]bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	out := make(map[string]bool, len(c.seen))

	for trackID, record := range c.seen {
		if record.walked {
			out[trackID] = true
		}
	}

	return out
}

// ids returns every recorded track.
func (c *committedTracks) ids() map[string]bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	out := make(map[string]bool, len(c.seen))
	for trackID := range c.seen {
		out[trackID] = true
	}

	return out
}

// size reports how many tracks are recorded.
func (c *committedTracks) size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return len(c.seen)
}

// forget drops records older than maxAge and returns what it dropped.
//
// Without this a long-running instance eventually commits every track in the
// playlist, after which the walk yields nothing for ever and the room is fed
// entirely by recommendations — correct for one party, wrong for a venue leaving
// it running for a week. Eviction is by age rather than by count because the
// bound being expressed is "this party", not a number of tracks.
//
// keep protects a track that is still in play. Evicting one of those would let
// the walk propose something that is queued or playing right now.
func (c *committedTracks) forget(maxAge time.Duration, keep func(trackID string) bool) []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()

	var forgotten []string

	for trackID, record := range c.seen {
		if now.Sub(record.at) <= maxAge {
			continue
		}

		if keep != nil && keep(trackID) {
			continue
		}

		delete(c.seen, trackID)

		forgotten = append(forgotten, trackID)
	}

	return forgotten
}

// playlistCursor returns the index of the last playlist track the walk has
// consumed, or -1 when it has consumed none.
//
// It is derived from the committed set on every use rather than stored, which is
// why it cannot go stale and cannot disagree with that set. It takes the *last*
// match, not the first, and that is what makes it monotone in playlist index:
// every replay defect this replaces was a case of the position moving backwards.
//
// The trade this makes is explicit. Working forward from the furthest point we
// have reached means a cursor that jumps — because somebody reordered the
// playlist in the Spotify app, say — costs skipped tracks rather than replayed
// ones. Skipping is the right direction to fail in: nobody notices a track that
// did not play, and everybody notices one that played twice.
func playlistCursor(playlist []Track, walked map[string]bool) int {
	cursor := -1

	for i := range playlist {
		if walked[playlist[i].ID] {
			cursor = i
		}
	}

	return cursor
}

// walkCandidates returns the playlist tracks that may still be played, in
// playlist order, up to limit of them.
//
// A track is skipped when it has already left the running order, or when it is
// sitting in the room's pending queue. Those two sets between them cover a
// request's whole life — pending from the moment it is accepted, committed from
// the moment it is queued — which is what stops a request being in the running
// order twice over despite also being appended to the playlist.
func walkCandidates(playlist []Track, committed *committedTracks, pending map[string]bool, limit int) []Track {
	if limit <= 0 {
		return nil
	}

	cursor := playlistCursor(playlist, committed.walked())

	candidates := make([]Track, 0, limit)

	for i := cursor + 1; i < len(playlist); i++ {
		if committed.has(playlist[i].ID) || pending[playlist[i].ID] {
			continue
		}

		candidates = append(candidates, playlist[i])

		if len(candidates) == limit {
			break
		}
	}

	return candidates
}

// sweepCommittedTracks forgets tracks committed long enough ago that the
// playlist may be offered round again.
//
// A track still queued or playing is kept whatever its age. An unreadable player
// means we do not know what is playing, and the safe response to that is to
// sweep nothing — the opposite of the mistake the priority registry made, where
// an unreadable player was treated as "nothing is playing, clean up freely".
func (d *Dispatcher) sweepCommittedTracks(currentTrackID string) {
	if currentTrackID == "" {
		return
	}

	maxAge := time.Duration(d.config.App.CommittedTrackMaxAgeHours * float64(time.Hour))

	queued := d.shadowQueueSnapshot()

	inFlight := make(map[string]bool, len(queued))
	for i := range queued {
		inFlight[queued[i].TrackID] = true
	}

	forgotten := d.committed.forget(maxAge, func(trackID string) bool {
		return trackID == currentTrackID || inFlight[trackID]
	})

	if len(forgotten) > 0 {
		d.logger.Debug("Playlist tracks are available again",
			zap.Int("forgotten", len(forgotten)),
			zap.Duration("maxAge", maxAge),
			zap.Int("stillCommitted", d.committed.size()))
	}
}
