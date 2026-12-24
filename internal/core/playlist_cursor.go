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

// committedOutsideMaxAge is how long a track that has left the playlist stays
// recorded: a night, so a fresh start does not hand the AI DJ the evening's
// songs again.
const committedOutsideMaxAge = 12 * time.Hour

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
// it whether it has played or not. The dedup store cannot either: it holds only
// what is waiting, queued or playing right now, so a guest can ask for a song
// again once it has played.
//
// A record lasts as long as its track is in the playlist, and it is saved with
// the queue, so neither time nor a restart lets the walk replay the night. It
// used to be forgotten after an hour and a half and on every restart; the
// cursor, derived from it, then moved back and the walk played the evening
// again from there.
type committedTracks struct {
	mu   sync.RWMutex
	seen map[string]commitRecord
	// changed carries "something to save" to the queue's save loop; a full
	// channel already says so.
	changed chan struct{}
}

func newCommittedTracks() *committedTracks {
	return &committedTracks{seen: make(map[string]commitRecord), changed: make(chan struct{}, 1)}
}

// notify tells the save loop there is something to save.
func (c *committedTracks) notify() {
	select {
	case c.changed <- struct{}{}:
	default:
	}
}

// commit records a track as no longer available to the walk. A track already
// recorded keeps its original reason, so "queued" is not overwritten by a later
// bookkeeping pass, but takes the new time: a song asked for again and played
// again starts its wait before a guest may ask for it again anew.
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
		existing.at = time.Now()
		c.seen[trackID] = existing
		c.notify()

		return
	}

	c.seen[trackID] = commitRecord{at: time.Now(), reason: reason, walked: walked}
	c.notify()
}

// saved returns every record, for the queue's save.
func (c *committedTracks) saved() []CommittedTrack {
	c.mu.RLock()
	defer c.mu.RUnlock()

	out := make([]CommittedTrack, 0, len(c.seen))
	for trackID, record := range c.seen {
		out = append(out, CommittedTrack{TrackID: trackID, At: record.at, Reason: record.reason, Walked: record.walked})
	}

	return out
}

// restore merges saved records into the set. A track already recorded (the
// play history is read first) keeps its record, promoted to walked when the
// saved one was, and takes the saved time when all it had was the history's,
// which is the time of the restart rather than of the play.
func (c *committedTracks) restore(tracks []CommittedTrack) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for i := range tracks {
		track := &tracks[i]
		if track.TrackID == "" {
			continue
		}

		if existing, ok := c.seen[track.TrackID]; ok {
			existing.walked = existing.walked || track.Walked
			if existing.reason == commitReasonHistory {
				existing.at = track.At
			}
			c.seen[track.TrackID] = existing

			continue
		}

		c.seen[track.TrackID] = commitRecord{at: track.At, reason: track.Reason, walked: track.Walked}
	}
}

// has reports whether a track has left the running order.
func (c *committedTracks) has(trackID string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	_, ok := c.seen[trackID]

	return ok
}

// committedAt reports when a track last left the running order.
func (c *committedTracks) committedAt(trackID string) (time.Time, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	record, ok := c.seen[trackID]

	return record.at, ok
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

// prune drops the records of tracks that have left the playlist and were
// committed longer than maxAge ago, and returns what it dropped.
//
// A track in the playlist keeps its record whatever its age: forgetting it is
// what let the walk replay the night. Once the walk has used up the playlist
// it yields nothing and the AI DJ adds new songs, which is what a room left
// running for a week should get too. A track no longer in the playlist (a
// fresh start emptied it) is kept for a night, so the AI DJ does not pick it
// again straight away, and then goes, which keeps the set bounded.
//
// keep protects a track that is still in play.
func (c *committedTracks) prune(inPlaylist map[string]bool, maxAge time.Duration, keep func(trackID string) bool) []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()

	var dropped []string

	for trackID, record := range c.seen {
		if inPlaylist[trackID] || now.Sub(record.at) <= maxAge {
			continue
		}

		if keep != nil && keep(trackID) {
			continue
		}

		delete(c.seen, trackID)

		dropped = append(dropped, trackID)
	}

	if len(dropped) > 0 {
		c.notify()
	}

	return dropped
}

// playlistCursor returns the index of the last playlist track the walk has
// consumed, or -1 when it has consumed none.
//
// It is derived from the committed set on every use rather than stored, which is
// why it cannot go stale and cannot disagree with that set. It takes the *last*
// match, not the first, and that is what makes it monotone in playlist index:
// every replay defect this replaces was a case of the position moving backwards.
//
// Only a track's first copy in the playlist counts. A guest may ask for a song
// again, and it is appended again; the walk can never have consumed that later
// copy (the track was committed long before), and counting it would jump the
// cursor to the tail and skip everything in between.
//
// The trade this makes is explicit. Working forward from the furthest point we
// have reached means a cursor that jumps — because somebody reordered the
// playlist in the Spotify app, say — costs skipped tracks rather than replayed
// ones. Skipping is the right direction to fail in: nobody notices a track that
// did not play, and everybody notices one that played twice.
func playlistCursor(playlist []Track, walked map[string]bool) int {
	cursor := -1
	met := make(map[string]bool, len(playlist))

	for i := range playlist {
		id := playlist[i].ID
		if met[id] {
			continue
		}

		met[id] = true

		if walked[id] {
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

// sweepCommittedTracks drops the records of tracks a fresh start has taken out
// of the playlist once they are a night old (committedTracks.prune), given the
// playlist as it stands.
//
// A track still in Spotify's queue is kept whatever its age.
func (d *Dispatcher) sweepCommittedTracks(playlist []Track) {
	inPlaylist := make(map[string]bool, len(playlist))
	for i := range playlist {
		inPlaylist[playlist[i].ID] = true
	}

	queued := d.shadowQueueSnapshot()

	inFlight := make(map[string]bool, len(queued))
	for i := range queued {
		inFlight[queued[i].TrackID] = true
	}

	dropped := d.committed.prune(inPlaylist, committedOutsideMaxAge, func(trackID string) bool {
		return inFlight[trackID]
	})

	if len(dropped) > 0 {
		d.logger.Debug("Forgot tracks that left the playlist a night ago",
			zap.Int("forgotten", len(dropped)),
			zap.Int("stillCommitted", d.committed.size()))
	}
}
