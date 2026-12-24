package core

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// Spotify's queue, read rather than remembered.
//
// The shadow queue used to be only our memory of what we handed Spotify, and
// two things broke it. A restart forgot it while the songs stayed in
// Spotify's queue, so every later push went in behind them; and when a track
// we had not expected started, reconciliation took our entry for passed and
// forgot it although Spotify still had it. Each skip then pushed one more
// and played one of the old ones, the room's queue showed songs that never
// came, and the backlog never drained.
//
// So the shadow queue is now rebuilt from Spotify's own listing whenever it
// can be read: on startup, after a skip, on the maintenance tick and before
// every push decision. Our anchors are only the fallback for when it cannot.

const (
	// sourceSpotify marks a track found in Spotify's queue that this run did
	// not hand over: left from before a restart, or queued in the app.
	sourceSpotify = "spotify"
	// commitReasonFound labels such a track, so the walk does not queue it twice.
	commitReasonFound = "found in Spotify's queue"
	// listingLag is how long a track we just handed over may be missing from
	// Spotify's listing before we believe it is gone: the listing can lag the
	// push by a moment.
	listingLag = 5 * time.Second
	// trackChangeTries and trackChangePoll bound how long a skip waits for
	// Spotify to report the new track: it answers with the old one for a
	// moment, and the room's queue then showed the new song as up next for
	// half a minute.
	trackChangeTries = 10
	trackChangePoll  = 300 * time.Millisecond
)

// spotifysQueue picks Spotify's queue out of its listing, which is the queue
// followed by the rest of the playing context with nothing marking where one
// ends.
//
//   - Another context (an album, someone else's playlist), or none (a list of
//     tracks, as a fresh start plays, which Spotify follows with autoplay's
//     picks, listed too): what follows is not ours, so the queue is the
//     leading tracks our playlist holds. Everything we queue is in it.
//   - Our playlist: everything we queue is in it, so nothing in the listing
//     tells a song someone queued from the playlist playing on (which can
//     wrap round, or run on into autoplay). Only what we know we handed over
//     (known) counts, in the order Spotify lists it; nothing is adopted.
func spotifysQueue(upcoming []Track, contextURI, playlistID string, playlist []Track, known map[string]bool) []Track {
	position := make(map[string]int, len(playlist))
	for i := len(playlist) - 1; i >= 0; i-- {
		position[playlist[i].ID] = i
	}

	if contextURI != "spotify:playlist:"+playlistID {
		return leadingOurs(upcoming, position, known)
	}

	return knownOnly(upcoming, known)
}

// knownOnly is the tracks we handed over, each once, in the listing's order.
func knownOnly(upcoming []Track, known map[string]bool) []Track {
	seen := make(map[string]bool, len(known))
	out := make([]Track, 0, len(known))
	for i := range upcoming {
		if known[upcoming[i].ID] && !seen[upcoming[i].ID] {
			seen[upcoming[i].ID] = true
			out = append(out, upcoming[i])
		}
	}

	return out
}

// beforeItself is the listing up to where Spotify's padding starts. With
// nothing queued it fills the listing with one track ten times over: the
// playing one, or the one that played before it. So the listing ends at the
// playing track and at the first track listed more than once.
func beforeItself(upcoming []Track, current string) []Track {
	count := make(map[string]int, len(upcoming))
	for i := range upcoming {
		count[upcoming[i].ID]++
	}

	for i := range upcoming {
		if upcoming[i].ID == current || count[upcoming[i].ID] > 1 {
			return upcoming[:i]
		}
	}

	return upcoming
}

// untilPlayed ends the queue at the first track we did not hand over but have
// already played or handed over before: Spotify's padding is always such a
// track, while a song a restart made us forget has never played. Ours (known)
// are kept whatever.
func untilPlayed(queue []Track, known map[string]bool, played func(string) bool) []Track {
	for i := range queue {
		if !known[queue[i].ID] && played(queue[i].ID) {
			return queue[:i]
		}
	}

	return queue
}

// leadingOurs is the leading tracks of the listing that our playlist holds or
// that we handed over: under another context, the rest is that context's.
func leadingOurs(upcoming []Track, position map[string]int, known map[string]bool) []Track {
	for i := range upcoming {
		if _, ours := position[upcoming[i].ID]; !ours && !known[upcoming[i].ID] {
			return upcoming[:i]
		}
	}

	return upcoming
}

// syncShadowQueue rebuilds the shadow queue from Spotify's listing, under the
// push lock so no push lands between the read and the rebuild. It reports
// whether the shadow queue changed, and whether Spotify could be read at all.
func (d *Dispatcher) syncShadowQueue(ctx context.Context) (changed, read bool) {
	d.pushMutex.Lock()
	defer d.pushMutex.Unlock()

	return d.syncShadowQueueLocked(ctx)
}

// syncShadowQueueLocked is syncShadowQueue for a caller holding pushMutex.
func (d *Dispatcher) syncShadowQueueLocked(ctx context.Context) (changed, read bool) {
	current, upcoming, contextURI, err := d.spotify.GetQueue(ctx)
	if err != nil {
		d.logger.Debug("Could not read Spotify's queue, going by our own record", zap.Error(err))

		return false, false
	}
	if current == "" {
		d.logger.Debug("Spotify is not playing, so it lists no queue; going by our own record")

		return false, false
	}

	playlist, err := d.spotify.GetPlaylistTracksWithDetails(ctx, d.config.Spotify.PlaylistID)
	if err != nil {
		d.logger.Debug("Could not read the playlist to place Spotify's queue", zap.Error(err))

		return false, false
	}

	upcoming = beforeItself(upcoming, current)

	before := d.shadowQueueSnapshot()
	known := make(map[string]bool, len(before))
	for i := range before {
		known[before[i].TrackID] = true
	}

	queue := spotifysQueue(upcoming, contextURI, d.config.Spotify.PlaylistID, playlist, known)
	queue = untilPlayed(queue, known, d.committed.has)
	after, adopted := rebuildShadowQueue(before, queue, current, time.Now())
	after = d.handBackLostLocked(ctx, after, lostTracks(before, after, current), current)

	for i := range adopted {
		d.committed.commit(adopted[i], commitReasonFound, false)
		// Queued, so not to be asked for again until it has played.
		d.dedup.Add(adopted[i])
	}

	d.shadowQueueMutex.Lock()
	changed = !sameTracks(d.shadowQueue, after)
	d.shadowQueue = after
	if changed {
		d.lastShadowQueueModified = time.Now()
	}
	d.shadowQueueMutex.Unlock()

	if changed {
		d.invalidateCommittedHead()
		d.logger.Info("Shadow queue follows Spotify's queue",
			zap.Int("before", len(before)),
			zap.Int("after", len(after)),
			zap.Strings("adopted", adopted),
			zap.String("playing", current),
			zap.String("context", contextURI),
			zap.Int("listed", len(upcoming)))
	}

	return changed, true
}

// lostTracks are the songs we handed over that Spotify dropped without playing
// them: missing from its listing while the track our queue went in behind is
// still playing, so none of ours can have come up yet. Spotify's app does that
// when it reconnects after the box lost its uplink: it puts back the queue it
// had before, and a song handed over in the meantime is simply gone.
func lostTracks(before, after []ShadowQueueItem, current string) []ShadowQueueItem {
	if len(before) == 0 || before[0].QueuedWhilePlaying != current {
		return nil
	}

	kept := make(map[string]bool, len(after))
	for i := range after {
		kept[after[i].TrackID] = true
	}

	var lost []ShadowQueueItem
	for i := range before {
		if !kept[before[i].TrackID] && before[i].TrackID != current {
			lost = append(lost, before[i])
		}
	}

	return lost
}

// handBackLostLocked hands Spotify the songs it lost again, behind the rest
// of the shadow queue, and returns the shadow queue with them. Each song is
// handed back once at most: should Spotify keep dropping one, or someone have
// taken it out in the app, it is not pushed over and over. It must be called
// with pushMutex held.
func (d *Dispatcher) handBackLostLocked(ctx context.Context, after, lost []ShadowQueueItem, current string) []ShadowQueueItem {
	if d.handedBack == nil {
		d.handedBack = make(map[string]bool)
	}

	for i := range lost {
		item := lost[i]
		if d.handedBack[item.TrackID] {
			continue
		}
		if err := d.spotify.AddToQueue(ctx, item.TrackID); err != nil {
			d.logger.Warn("Spotify lost a song we handed over, and taking it back failed",
				zap.String("trackID", item.TrackID), zap.Error(err))

			continue
		}
		d.handedBack[item.TrackID] = true

		item.QueuedWhilePlaying = current
		if len(after) > 0 {
			item.QueuedWhilePlaying = after[len(after)-1].TrackID
		}
		item.AddedAt = time.Now()
		after = append(after, item)

		d.logger.Warn("Spotify lost a song we handed over; handed it over again",
			zap.String("trackID", item.TrackID),
			zap.String("artist", item.Artist),
			zap.String("title", item.Title))
	}

	return after
}

// rebuildShadowQueue is the shadow queue for what Spotify has queued: our
// entries where we have them (their source and details kept), new ones for
// what we did not hand over, and anything we handed over too recently to be
// listed yet. Anchors chain from the playing track. It also returns the IDs
// it adopted.
func rebuildShadowQueue(before []ShadowQueueItem, queue []Track, current string, now time.Time) (
	after []ShadowQueueItem, adopted []string,
) {
	used := make([]bool, len(before))
	anchor := current

	take := func(item ShadowQueueItem) {
		item.QueuedWhilePlaying = anchor
		anchor = item.TrackID
		after = append(after, item)
	}

	for i := range queue {
		found := false
		for j := range before {
			if !used[j] && before[j].TrackID == queue[i].ID {
				used[j] = true
				found = true
				take(before[j])

				break
			}
		}
		if found {
			continue
		}

		adopted = append(adopted, queue[i].ID)
		take(ShadowQueueItem{
			TrackID:    queue[i].ID,
			Duration:   queue[i].Duration,
			Source:     sourceSpotify,
			AddedAt:    now,
			Title:      queue[i].Title,
			Artist:     queue[i].Artist,
			ArtworkURL: queue[i].ArtworkURL,
		})
	}

	for j := range before {
		if !used[j] && before[j].TrackID != current && now.Sub(before[j].AddedAt) < listingLag {
			take(before[j])
		}
	}

	return after, adopted
}

// sameTracks reports whether two shadow queues hold the same tracks in order.
func sameTracks(a, b []ShadowQueueItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].TrackID != b[i].TrackID {
			return false
		}
	}

	return true
}

// awaitTrackChange asks Spotify what is playing until it is no longer from,
// for a few seconds at most, and returns the last answer ("" when it could
// not be read). With from unknown it asks once.
func (d *Dispatcher) awaitTrackChange(ctx context.Context, from string) string {
	poll := d.trackChangePoll
	if poll == 0 {
		poll = trackChangePoll
	}

	current := ""
	for range trackChangeTries {
		id, err := d.spotify.GetCurrentTrackID(ctx)
		if err == nil {
			current = id
			if from == "" || id != from {
				return id
			}
		}

		select {
		case <-ctx.Done():
			return current
		case <-time.After(poll):
		}
	}

	d.logger.Debug("Spotify still reports the skipped track", zap.String("trackID", from))

	return current
}
