package core

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/i18n"
)

// MaxTracksInWarningMessage caps how many tracks a sync warning lists, so the
// message stays readable.
const MaxTracksInWarningMessage = 5

// Shadow Queue Management.
// This module handles shadow queue operations for reliable queue duration tracking.
// The shadow queue maintains our own view of what's in the Spotify queue to avoid
// relying on Spotify's often inaccurate queue duration API.

// getShadowQueueDurationUnsafe returns the total duration of the shadow queue (unsafe - requires lock).
func (d *Dispatcher) getShadowQueueDurationUnsafe() time.Duration {
	var totalDuration time.Duration
	for i := range d.shadowQueue {
		totalDuration += d.shadowQueue[i].Duration
	}
	return totalDuration
}

// GetShadowQueueDuration returns the total duration of the shadow queue (thread-safe).
func (d *Dispatcher) GetShadowQueueDuration() time.Duration {
	d.shadowQueueMutex.RLock()
	defer d.shadowQueueMutex.RUnlock()
	return d.getShadowQueueDurationUnsafe()
}

// GetShadowQueueSize returns the number of tracks in the shadow queue (thread-safe).
func (d *Dispatcher) GetShadowQueueSize() int {
	d.shadowQueueMutex.RLock()
	defer d.shadowQueueMutex.RUnlock()
	return len(d.shadowQueue)
}

// addToShadowQueue records a track we have just handed to Spotify.
//
// anchor is the track that was playing at that moment. Reconciliation later asks
// whether the player has left the track this one goes in behind, which is how it
// tells "not yet" from "already gone" without comparing track IDs between ticks.
//
// With something of ours already waiting, that is not the playing track but
// the last one we queued: Spotify's queue is a line. Anchoring to the playing
// track instead meant that the moment the first entry started, the second
// looked skipped and was dropped while it was still waiting. From then on
// Spotify held one more track than we knew of; every push vanished from the
// room's queue at the next song change and played a song later than shown.
func (d *Dispatcher) addToShadowQueue(track *Track, source, anchor string) {
	d.shadowQueueMutex.Lock()
	defer d.shadowQueueMutex.Unlock()

	if waiting := len(d.shadowQueue); waiting > 0 {
		anchor = d.shadowQueue[waiting-1].TrackID
	}

	d.shadowQueue = append(d.shadowQueue, ShadowQueueItem{
		TrackID:            track.ID,
		Duration:           track.Duration,
		Source:             source,
		AddedAt:            time.Now(),
		QueuedWhilePlaying: anchor,
		Title:              track.Title,
		Artist:             track.Artist,
		ArtworkURL:         track.ArtworkURL,
	})

	d.lastShadowQueueModified = time.Now()

	d.logger.Debug("Added track to shadow queue",
		zap.String("trackID", track.ID),
		zap.String("source", source),
		zap.String("anchor", anchor),
		zap.Int("shadowQueueSize", len(d.shadowQueue)),
		zap.Duration("duration", track.Duration))
}

// shadowHeadVerdict is what reconciliation makes of the oldest track we handed
// to Spotify.
type shadowHeadVerdict int

const (
	headStillQueued shadowHeadVerdict = iota // not reached yet: leave it and stop
	headNowPlaying                           // it has started: drop it and stop
	headPassed                               // played or skipped past: drop it and look again
)

// judgeShadowHead decides what has become of a track we handed to Spotify.
//
// The order of the cases is the whole point. Asking about the anchor first is
// what lets a track be queued behind itself: the IDs match, and that has to mean
// "not yet", not "already gone".
func judgeShadowHead(item *ShadowQueueItem, currentTrackID string) shadowHeadVerdict {
	switch {
	case item.QueuedWhilePlaying == currentTrackID:
		// Still on the track this went in behind, so it is genuinely waiting.
		return headStillQueued
	case item.TrackID == currentTrackID:
		return headNowPlaying
	case item.QueuedWhilePlaying == "":
		// Queued while the player was unreadable, so there is no anchor to
		// leave and nothing to conclude. The age reaper is the backstop.
		return headStillQueued
	default:
		return headPassed
	}
}

// reconcileShadowQueue drops the tracks we handed to Spotify that the player has
// already moved past, and reports how many it dropped.
//
// Progress is measured against each entry's anchor rather than against the track
// seen on the previous tick. The old test asked whether the playing track
// differed from the last one, which is silently false for a track that follows
// itself: the entry never drained, we went on believing we owned what played
// next, and nothing more was pushed until a coarser sweep happened to notice.
//
// An entry whose anchor has stopped playing has either started, or been skipped
// past, or been overtaken by something started by hand in the Spotify app. Only
// the last of those leaves it genuinely queued, and it is by far the rarest;
// dropping it costs one extra track in an append-only queue, where keeping it
// costs the room every further push. This is now only the fallback: whenever
// Spotify's queue can be read, syncShadowQueue (spotify_queue.go) rebuilds the
// shadow queue from it, telling its queue from the playlist playing on after
// it, so a track Spotify still holds is kept however the player moved.
func (d *Dispatcher) reconcileShadowQueue(currentTrackID string) int {
	if currentTrackID == "" {
		// Playback is unavailable, so there is nothing to measure against.
		return 0
	}

	d.shadowQueueMutex.Lock()
	defer d.shadowQueueMutex.Unlock()

	drained := 0

	for len(d.shadowQueue) > 0 {
		head := d.shadowQueue[0]

		verdict := judgeShadowHead(&head, currentTrackID)
		if verdict == headStillQueued {
			break
		}

		d.logger.Debug("Dropping a queued track the player has reached",
			zap.String("trackID", head.TrackID),
			zap.String("source", head.Source),
			zap.String("anchor", head.QueuedWhilePlaying),
			zap.String("currentTrackID", currentTrackID),
			zap.Bool("nowPlaying", verdict == headNowPlaying))

		d.shadowQueue = d.shadowQueue[1:]
		drained++

		if verdict == headNowPlaying {
			break
		}
	}

	if drained > 0 {
		d.lastShadowQueueModified = time.Now()
		d.logger.Debug("Shadow queue reconciled",
			zap.Int("drained", drained),
			zap.Int("remainingItems", len(d.shadowQueue)))
	}

	return drained
}

// AddToQueueWithShadowTracking hands a track to Spotify and records it as ours.
//
// It takes the push lock itself, so it is the entry point for a caller that has
// already decided to queue a track outright, rather than one weighing up whether
// to push anything at all.
func (d *Dispatcher) AddToQueueWithShadowTracking(ctx context.Context, track *Track, source string) error {
	d.pushMutex.Lock()
	defer d.pushMutex.Unlock()

	return d.queueToSpotifyLocked(ctx, track, source)
}

// queueToSpotifyLocked hands a track to Spotify and records it as ours. It must
// be called with pushMutex held.
//
// Everything from "do we already own what plays next?" through to recording what
// we pushed has to sit inside one critical section. Spotify's queue is
// append-only, so two callers that both read an empty shadow queue and then both
// post leave behind an extra track nobody can take back — and the duplicate then
// confuses progression detection on top of being audibly wrong.
//
// It deliberately holds the lock across the Spotify calls. That is the point of
// it: the lock guards no other state, and only the management loop and an
// administrator's skip ever contend for it.
func (d *Dispatcher) queueToSpotifyLocked(ctx context.Context, track *Track, source string) error {
	// Read what is playing before posting, so the entry's anchor is the track it
	// really goes in behind.
	anchor, anchorErr := d.spotify.GetCurrentTrackID(ctx)
	if anchorErr != nil {
		d.logger.Debug("Could not read the playing track to anchor a queued one",
			zap.String("trackID", track.ID),
			zap.Error(anchorErr))

		anchor = ""
	}

	// A song by a blocked artist that nobody asked for is never handed over
	// either. It counts as unplayable too, so every loop that moves on past an
	// unplayable track moves on past it.
	if d.keptOut(track, source == sourceRequest || source == sourcePriority) {
		return fmt.Errorf("%w: %w", ErrExcluded, ErrUnplayable)
	}

	// Spotify takes an unplayable track into its queue without a word and then
	// stops dead when it comes up, so it is never handed over.
	if ok, err := d.spotify.IsPlayable(ctx, track.ID); err == nil && !ok {
		d.logger.Warn("Not queueing a track the account cannot play",
			zap.String("trackID", track.ID),
			zap.String("artist", track.Artist),
			zap.String("title", track.Title))

		return ErrUnplayable
	}

	if err := d.spotify.AddToQueue(ctx, track.ID); err != nil {
		return fmt.Errorf("failed to add track to Spotify queue: %w", err)
	}

	d.addToShadowQueue(track, source, anchor)

	// This is the moment a requested track stops being reorderable: Spotify's
	// queue is append-only, so it now leaves the pending list for the
	// committed head of the room's queue.
	d.promotePending(ctx, track.ID)

	// Publish regardless of whether anything was promoted. promotePending
	// returns early for a track that was never pending — which is every
	// priority track and every autodj pick — so those used to reach Spotify
	// without the room being told, and without the committed-head cache being
	// dropped. The panel only caught up on the next playback tick, so an
	// administrator's "play this next" appeared at the top of the queue seconds
	// after the confirmation said it had worked, or not at all if they had
	// stopped looking.
	d.invalidateCommittedHead()
	d.publishQueue(ctx)

	return nil
}

// GetQueueRemainingDurationWithShadow provides reliable queue duration using shadow queue data.
// When shadow queue is empty, returns only current track remaining time (no Spotify fallback).
func (d *Dispatcher) GetQueueRemainingDurationWithShadow(ctx context.Context) (time.Duration, error) {
	// Get shadow queue duration first (more reliable than Spotify API)
	shadowQueueDuration := d.GetShadowQueueDuration()

	// Get current track remaining time to add to shadow queue duration
	currentTrackRemaining, _ := d.spotify.GetCurrentTrackRemainingTime(ctx)

	// If shadow queue has data, prefer it over Spotify API
	if shadowQueueDuration > 0 {
		totalDuration := currentTrackRemaining + shadowQueueDuration

		d.logger.Debug("Using shadow queue for duration calculation",
			zap.Duration("currentTrackRemaining", currentTrackRemaining),
			zap.Duration("shadowQueueDuration", shadowQueueDuration),
			zap.Duration("totalDuration", totalDuration))

		return totalDuration, nil
	}

	// Shadow queue is empty, return only current track remaining time
	// This is more reliable than Spotify's often inaccurate queue duration
	d.logger.Debug("Shadow queue empty, using current track remaining time only",
		zap.Duration("currentTrackRemaining", currentTrackRemaining))

	return currentTrackRemaining, nil
}

// checkQueueSyncStatus warns administrators when a track we handed to Spotify
// appears to be stuck.
//
// A shadow queue entry lives for about one track, so an entry that has been
// sitting there with nothing else changing means reconciliation has lost track of
// the player and the room's queue is no longer describing reality.
//
// Two further cases used to be checked here and both were dead: a count of
// consecutive sync removals that was reset on every tick that removed nothing,
// and a last-successful-sync timestamp that was refreshed by a sync which had
// done nothing at all. Neither could ever fire. They went with the Spotify queue
// sync they measured.
func (d *Dispatcher) checkQueueSyncStatus(ctx context.Context) {
	d.shadowQueueMutex.RLock()
	shadowQueueSize := len(d.shadowQueue)
	lastModified := d.lastShadowQueueModified
	d.shadowQueueMutex.RUnlock()

	if shadowQueueSize == 0 {
		d.warningManager.ClearWarning(ctx, WarningTypeQueueSync)

		return
	}

	timeoutDuration := time.Duration(d.config.App.QueueSyncWarningTimeoutMinutes) * time.Minute
	timeSinceLastModified := time.Since(lastModified)

	if timeSinceLastModified <= timeoutDuration {
		d.warningManager.ClearWarning(ctx, WarningTypeQueueSync)

		return
	}

	if !d.warningManager.ShouldSendWarning(WarningTypeQueueSync) {
		return
	}

	d.logger.Warn("Queue sync issue detected",
		zap.String("reason", "no queue activity"),
		zap.Int("shadowQueueSize", shadowQueueSize),
		zap.Duration("timeSinceLastModified", timeSinceLastModified))

	d.sendQueueSyncWarning(ctx)
}

// sendQueueSyncWarning sends a warning to admins about queue sync issues.
func (d *Dispatcher) sendQueueSyncWarning(ctx context.Context) {
	groupID := d.roomID()
	if groupID == "" {
		return
	}

	// Get admin user IDs
	adminUserIDs, err := d.frontend.GetAdminUserIDs(ctx, groupID)
	if err != nil {
		d.logger.Warn("Failed to get admin user IDs for queue sync warning", zap.Error(err))
		return
	}

	if len(adminUserIDs) == 0 {
		d.logger.Debug("No admin users found for queue sync warning")
		return
	}

	// Generate warning message with current queue tracks
	warningMessage := d.generateQueueSyncWarningMessage(ctx)

	// Send warning to admins
	if err := d.warningManager.SendWarningToAdmins(ctx, WarningTypeQueueSync, adminUserIDs, warningMessage); err != nil {
		d.logger.Warn("Failed to send queue sync warning", zap.Error(err))
	}
}

// generateQueueSyncWarningMessage creates a warning message with current queue tracks.
func (d *Dispatcher) generateQueueSyncWarningMessage(ctx context.Context) i18n.Text {
	d.shadowQueueMutex.RLock()
	shadowQueue := make([]ShadowQueueItem, len(d.shadowQueue))
	copy(shadowQueue, d.shadowQueue)
	d.shadowQueueMutex.RUnlock()

	if len(shadowQueue) == 0 {
		return i18n.T("admin.queue_sync_warning", i18n.T("format.no_tracks_queued"))
	}

	// The list is itself a Text, nested into the warning as an argument, so
	// each line follows the reader's language rather than being baked in here.
	var lines []i18n.Text

	for i := range shadowQueue {
		if i >= MaxTracksInWarningMessage { // Keep the message readable.
			lines = append(lines, i18n.T("format.more_tracks", len(shadowQueue)-i))

			break
		}

		track, err := d.spotify.GetTrack(ctx, shadowQueue[i].TrackID)
		if err != nil {
			lines = append(lines, i18n.T("format.unknown_track", shadowQueue[i].TrackID))

			continue
		}

		artist, title := d.trackNames(track)
		lines = append(lines, i18n.T("format.track_line", artist, title, trackLinkTarget(track)))
	}

	return i18n.T("admin.queue_sync_warning", i18n.Concat(lines...))
}

// runShadowQueueMaintenance performs periodic maintenance on the shadow queue.
func (d *Dispatcher) runShadowQueueMaintenance(ctx context.Context) {
	maintenanceInterval := time.Duration(d.config.App.ShadowQueueMaintenanceIntervalSecs) * time.Second

	d.logger.Info("Starting shadow queue maintenance routine",
		zap.Int("intervalSecs", d.config.App.ShadowQueueMaintenanceIntervalSecs),
		zap.Duration("interval", maintenanceInterval))

	// Run immediately on startup
	d.performShadowQueueMaintenance(ctx)

	ticker := time.NewTicker(maintenanceInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			d.logger.Info("Shadow queue maintenance stopped")
			return
		case <-ticker.C:
			d.performShadowQueueMaintenance(ctx)
		}
	}
}

// removeOldShadowQueueItems drops entries that have outlived any plausible stay
// in Spotify's queue, and reports how many it dropped.
//
// This is a backstop for a leak, not a mechanism: an entry we handed over lives
// for roughly one track, so anything much older than that means reconciliation
// missed it. While it leaks we believe we own what plays next and push nothing,
// so the ceiling here is also the longest the room can be left to Spotify's own
// autoplay. It used to be two hours.
//
// The tension is a paused player: nothing drains while the music is stopped, so a
// pause longer than the maximum age costs one duplicate push when it resumes.
// That is the better way round — a duplicate is one audible track, where a leak
// is the rest of the night.
func (d *Dispatcher) removeOldShadowQueueItems() int {
	d.shadowQueueMutex.Lock()
	defer d.shadowQueueMutex.Unlock()

	maxAge := time.Duration(d.config.App.ShadowQueueMaxAgeMinutes) * time.Minute
	now := time.Now()
	cleanedQueue := make([]ShadowQueueItem, 0, len(d.shadowQueue))

	removedCount := 0

	for i := range d.shadowQueue {
		item := &d.shadowQueue[i]

		age := now.Sub(item.AddedAt)
		if age > maxAge {
			d.logger.Warn("Dropping a stuck shadow queue item",
				zap.String("trackID", item.TrackID),
				zap.String("source", item.Source),
				zap.Duration("age", age),
				zap.Duration("maxAge", maxAge))

			removedCount++

			continue
		}

		cleanedQueue = append(cleanedQueue, *item)
	}

	d.shadowQueue = cleanedQueue

	if removedCount > 0 {
		d.lastShadowQueueModified = time.Now()
	}

	return removedCount
}

// performShadowQueueMaintenance performs cleanup and validation of the shadow queue.
func (d *Dispatcher) performShadowQueueMaintenance(ctx context.Context) {
	// Skip maintenance if dispatcher is shutting down
	if ctx.Err() != nil {
		return
	}

	// One read of the playing track serves the whole tick. This used to be
	// fetched twice per tick, microseconds apart.
	currentTrackID, err := d.spotify.GetCurrentTrackID(ctx)
	if err != nil {
		currentTrackID = ""
	}

	// Follow Spotify's own queue when it can be read; otherwise drop what the
	// player has moved past by our anchors. Either way drop anything that has
	// outstayed any plausible welcome in Spotify's queue.
	drained := 0
	if changed, read := d.syncShadowQueue(ctx); read {
		if changed {
			drained = 1
		}
	} else {
		drained = d.reconcileShadowQueue(currentTrackID)
	}
	drained += d.removeOldShadowQueueItems()

	// Let the playlist come round again for a venue that leaves this running for
	// longer than a party.
	d.sweepCommittedTracks(currentTrackID)

	// And drop any recommendation nobody is going to answer, which is what keeps
	// the one-in-flight guard from becoming a permanent silence.
	d.reapStaleQueueManagementFlows()

	if drained > 0 {
		// We no longer own what plays next, and the management loop may be
		// sitting out a long interval believing otherwise.
		d.wakeQueueManager("shadow queue drained")
		d.publishQueue(ctx)
	}

	// Check for queue sync issues and warn admins if needed
	d.checkQueueSyncStatus(ctx)
}

// shadowQueueSnapshot returns a copy of what we have handed to Spotify and that
// has not played yet.
func (d *Dispatcher) shadowQueueSnapshot() []ShadowQueueItem {
	d.shadowQueueMutex.RLock()
	defer d.shadowQueueMutex.RUnlock()

	out := make([]ShadowQueueItem, len(d.shadowQueue))
	copy(out, d.shadowQueue)

	return out
}
