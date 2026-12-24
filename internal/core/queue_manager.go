package core

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/i18n"
)

// Queue Management and Track Addition
// This module handles all queue-related operations including playlist addition,
// priority queue management, queue filling, and queue-fill track logic

// addToPlaylist adds a track to the Spotify playlist or queue based on priority.
func (d *Dispatcher) addToPlaylist(ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message,
	trackID string) {
	msgCtx.SelectedID = trackID

	// Reacting to the request itself is an opinion about this song.
	d.rememberTrackMessage(originalMsg.ID, trackID)

	// Check if this is a priority request from an admin
	isAdmin := d.isUserAdmin(ctx, originalMsg)
	isPriority := d.isPriorityRequest(ctx, isAdmin, originalMsg)

	// Store priority flag in message context for approval workflow
	msgCtx.IsPriority = isPriority

	// What the room keeps out: a blocked artist is refused, an avoided style
	// waits for approval. Admins are trusted, unless they need approval too.
	checked := !isAdmin || d.isAdminNeedsApproval()
	if checked && d.keepOutRequest(ctx, msgCtx, originalMsg, trackID) {
		return
	}

	// Check if admin approval is required
	// If AdminNeedsApproval is enabled, even admins need approval
	// Otherwise, only non-admins need approval when AdminApproval is enabled
	needsApproval := (d.isAdminApprovalRequired() || msgCtx.AvoidedStyle != "") && checked
	if needsApproval {
		d.awaitAdminApproval(ctx, msgCtx, originalMsg, trackID)
		return
	}

	// If it's a priority request from an admin and no approval needed, add to queue for priority playback
	if isAdmin && isPriority {
		d.executePriorityQueue(ctx, msgCtx, originalMsg, trackID)
		return
	}

	d.executePlaylistAddWithReaction(ctx, msgCtx, originalMsg, trackID)
}

// isPriorityRequest reports whether an administrator asked for the song now;
// never for anyone else, and no when the AI cannot tell.
func (d *Dispatcher) isPriorityRequest(ctx context.Context, isAdmin bool, originalMsg *chat.Message) bool {
	if !isAdmin || d.llm == nil {
		return false
	}

	isPriority, err := d.llm.IsPriorityRequest(ctx, originalMsg.Text)
	if err != nil {
		d.logger.Warn("Failed to check priority status, treating as regular request",
			zap.Error(err),
			zap.String("text", originalMsg.Text))
	}

	d.logger.Debug("Priority request check completed",
		zap.Bool("isAdmin", isAdmin),
		zap.Bool("isPriority", isPriority),
		zap.String("text", originalMsg.Text))

	return isPriority
}

// executePriorityQueue adds priority track to queue and playlist.
func (d *Dispatcher) executePriorityQueue(ctx context.Context, msgCtx *MessageContext,
	originalMsg *chat.Message, trackID string) {
	msgCtx.State = StateAddToPlaylist

	// Get track details before adding to queue
	track, err := d.spotify.GetTrack(ctx, trackID)
	if err != nil {
		d.logger.Error("Failed to get track details for priority queue",
			zap.String("trackID", trackID),
			zap.Error(err))
		d.executePlaylistAddWithReaction(ctx, msgCtx, originalMsg, trackID)
		return
	}

	d.rememberRequester(trackID, originalMsg.SenderName, originalMsg.SenderID)

	// Whether this really is next depends on whether we have already handed
	// Spotify something. Its queue is append-only, so a priority request made
	// while one of ours is waiting lands behind it, and the confirmation has to
	// say so rather than promise a position we cannot give.
	playsNext := d.GetShadowQueueSize() == 0

	// Add priority track to queue (will play next)
	queueErr := d.AddToQueueWithShadowTracking(ctx, track, sourcePriority)
	if queueErr != nil {
		d.logger.Warn("Failed to add priority track to queue, proceeding with playlist only",
			zap.String("trackID", trackID),
			zap.Error(queueErr))
		// If queue fails, fall back to regular playlist addition
		d.executePlaylistAddWithReaction(ctx, msgCtx, originalMsg, trackID)
		return
	}

	d.logger.Info("Priority track added to queue",
		zap.String("trackID", trackID))

	// It is on its way to Spotify, so the walk must not offer it again — and it
	// must not move the cursor, which is what kept the playlist from being
	// rewound to the top by two priority requests in one song.
	d.committed.commit(trackID, commitReasonQueued, false)

	// Appended, like every other addition. It used to be inserted at position 0
	// "to avoid replaying later", but position 0 was itself what caused the
	// replay: the walk anchored on the playing track, found the priority copy at
	// the front, and restarted the night from index 1. Keeping it out of the
	// walk is the committed set's job, and the playlist is only history.
	if err := d.spotify.AddToPlaylist(ctx, d.config.Spotify.PlaylistID, trackID); err != nil {
		d.logger.Error("Failed to add priority track to playlist",
			zap.String("trackID", trackID),
			zap.Error(err))
		d.releaseRequest(trackID)
		d.reactError(ctx, msgCtx, originalMsg, i18n.T("error.playlist.add_failed"))
		return
	}

	d.dedup.Add(trackID)
	d.reactPriorityQueued(ctx, msgCtx, originalMsg, trackID, playsNext)
}

// executePlaylistAddWithReaction performs the actual playlist addition with appropriate reaction.
func (d *Dispatcher) executePlaylistAddWithReaction(
	ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message, trackID string) {
	msgCtx.State = StateAddToPlaylist

	// Credit the requester so the now-playing display can name them when this
	// track eventually starts.
	d.rememberRequester(trackID, originalMsg.SenderName, originalMsg.SenderID)

	// Show it in the room's queue, where it can be voted on or removed right up
	// until the filler hands it to Spotify.
	//
	// A request we cannot describe is refused rather than accepted invisibly: it
	// would have no queue row, so nobody could vote on it or remove it, and the
	// claim it holds would stop anyone asking for it again.
	entry := d.enqueueRequest(ctx, d.resolveTrack(ctx, msgCtx, trackID), originalMsg.SenderName, originalMsg.SenderID)
	if entry == nil {
		d.releaseRequest(trackID)
		d.reactError(ctx, msgCtx, originalMsg, i18n.T("error.spotify.not_found"))

		return
	}

	// Add track to playlist and wake up queue manager.
	if err := d.addToPlaylistAndWakeQueueManager(ctx, trackID); err != nil {
		d.withdrawRequest(ctx, entry)
		d.releaseRequest(trackID)
		d.logger.Error("Failed to add to playlist",
			zap.String("trackID", trackID),
			zap.Error(err))
		d.reactError(ctx, msgCtx, originalMsg, i18n.T("error.playlist.add_failed"))
		return
	}

	d.reactAdded(ctx, msgCtx, originalMsg, trackID)
}

// addToPlaylistAndWakeQueueManager adds a track to the playlist, marks it as seen in dedup,
// and wakes up the queue manager to fill the queue from the updated playlist.
// This should be used for all regular playlist additions (not priority tracks).
func (d *Dispatcher) addToPlaylistAndWakeQueueManager(ctx context.Context, trackID string) error {
	// Add track to playlist.
	if err := d.spotify.AddToPlaylist(ctx, d.config.Spotify.PlaylistID, trackID); err != nil {
		return err
	}

	// Mark as seen to prevent duplicates.
	d.dedup.Add(trackID)

	d.wakeQueueManager("playlist addition")

	return nil
}

// wakeQueueManager asks the management loop to look at the queue now rather than
// waiting out its interval.
//
// A dropped signal costs at most one interval: the loop re-reads everything it
// needs when it does wake, so the channel only has to carry "something changed",
// not what.
func (d *Dispatcher) wakeQueueManager(reason string) {
	select {
	case d.queueManagementWakeup <- struct{}{}:
		d.logger.Debug("Sent wake-up signal to queue manager", zap.String("reason", reason))
	default:
		d.logger.Debug("Queue manager already due to wake, skipping signal",
			zap.String("reason", reason))
	}
}

// runQueueAndPlaylistManagement manages queue duration and automatic track filling.
func (d *Dispatcher) runQueueAndPlaylistManagement(ctx context.Context) {
	d.logger.Info("Starting queue and playlist management",
		zap.Duration("interval", time.Duration(d.config.App.QueueCheckIntervalSecs)*time.Second),
		zap.Duration("targetDuration", time.Duration(d.config.App.QueueAheadDurationSecs)*time.Second))

	// Run immediately on startup
	d.checkAndManageQueue(ctx)

	// A timer rather than a ticker, because the interesting moment is the end of
	// the playing track, not a fixed point on the clock. The configured interval
	// is only the ceiling, so a manual skip or seek is still picked up.
	timer := time.NewTimer(d.nextQueueCheckDelay(ctx))
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			d.logger.Info("Queue and playlist management stopped")

			return
		case <-timer.C:
			d.checkAndManageQueue(ctx)
		case <-d.queueManagementWakeup:
			d.logger.Info("Queue manager woken up by playlist update")

			// A new request may need to go in at once, if the push for this
			// track is already due.
			d.checkAndManageQueue(ctx)
		}

		timer.Reset(d.nextQueueCheckDelay(ctx))
	}
}

// nextQueueCheckDelay returns how long to wait before looking at the queue
// again.
//
// It aims at the moment the next track is due to be handed over, so that the
// push can land within seconds of the end of a track rather than wherever a
// fixed tick happens to fall. The configured check interval caps it, which is
// what keeps the loop responsive to a skip nobody told us about.
func (d *Dispatcher) nextQueueCheckDelay(ctx context.Context) time.Duration {
	interval := time.Duration(d.config.App.QueueCheckIntervalSecs) * time.Second

	remaining := d.currentTrackRemaining(ctx)
	if remaining <= 0 {
		// Zero means paused, stopped, or unreadable, and currentTrackRemaining
		// documents that as "due now" — which is how the push path reads it,
		// lining a track up ready for playback to start. This used to read the
		// same sentinel as "no deadline to aim at" and sleep out the whole
		// check interval, so two functions a hundred and fifty lines apart
		// disagreed about one value and the loop went blind for up to
		// forty-five seconds after a resume.
		//
		// Not the two-second floor, which would poll Spotify throughout a
		// pause for no gain. The now-playing display already reads the player
		// at this rate, so looking again this soon costs nothing new.
		return d.stalledQueueCheckDelay()
	}

	// With our track already queued, the next decision is only due once it
	// starts. Aiming at the push moment instead would spin for the whole lead.
	due := remaining - d.queuePushLead()
	if d.GetShadowQueueSize() > 0 {
		due = remaining
	}

	switch {
	case due < minQueueCheckDelay:
		return minQueueCheckDelay
	case due > interval:
		return interval
	default:
		return due
	}
}

// stalledQueueCheckDelay returns how long to wait when the player has no end of
// track to aim at, which is a pause, a stop, or a reading we could not get.
//
// It follows the now-playing refresh, so a resume is noticed about as quickly as
// the display notices it and no extra polling is introduced. The configured
// check interval still caps it, for an installation that has deliberately slowed
// everything down.
func (d *Dispatcher) stalledQueueCheckDelay() time.Duration {
	interval := time.Duration(d.config.App.QueueCheckIntervalSecs) * time.Second

	delay := time.Duration(d.config.App.NowPlayingIntervalSecs) * time.Second
	if delay < minQueueCheckDelay {
		delay = minQueueCheckDelay
	}

	if delay > interval {
		return interval
	}

	return delay
}

// checkAndManageQueue implements the unified queue and playlist management logic.
func (d *Dispatcher) checkAndManageQueue(ctx context.Context) {
	d.logger.Debug("checkAndManageQueue called")

	if !d.checkSpotifyDeviceAvailability(ctx) {
		return
	}

	if !d.acquireQueueManagementLock() {
		return
	}
	defer d.resetQueueManagementFlag()

	d.performQueueManagement(ctx)
}

// checkSpotifyDeviceAvailability checks for active Spotify device and handles warnings.
func (d *Dispatcher) checkSpotifyDeviceAvailability(ctx context.Context) bool {
	hasActiveDevice, err := d.spotify.HasActiveDevice(ctx)
	if err != nil {
		d.logger.Warn("Failed to check for active Spotify device, skipping queue management", zap.Error(err))
		return false
	}

	if !hasActiveDevice {
		d.logger.Debug("No active Spotify device found, skipping queue management")
		d.sendDeviceWarningIfNeeded(ctx)
		return false
	}

	// Device is active - clear any existing device warning
	d.warningManager.ClearWarning(ctx, WarningTypeDevice)
	return true
}

// sendDeviceWarningIfNeeded sends a warning to admins if no device is active.
func (d *Dispatcher) sendDeviceWarningIfNeeded(ctx context.Context) {
	if !d.warningManager.ShouldSendWarning(WarningTypeDevice) {
		return
	}

	groupID := d.roomID()
	if groupID == "" {
		return
	}

	adminUserIDs, err := d.frontend.GetAdminUserIDs(ctx, groupID)
	if err != nil {
		d.logger.Warn("Failed to get admin user IDs for device warning", zap.Error(err))
		return
	}

	if len(adminUserIDs) == 0 {
		return
	}

	deviceWarningMessage := i18n.T("admin.no_active_device")
	if err := d.warningManager.SendWarningToAdmins(ctx, WarningTypeDevice,
		adminUserIDs, deviceWarningMessage); err != nil {
		d.logger.Warn("Failed to send device warning", zap.Error(err))
	}
}

// acquireQueueManagementLock attempts to acquire the queue management lock.
func (d *Dispatcher) acquireQueueManagementLock() bool {
	d.queueManagementMutex.Lock()
	defer d.queueManagementMutex.Unlock()

	if d.queueManagementActive {
		d.logger.Debug("Queue management already active, skipping queue management")
		return false
	}

	d.queueManagementActive = true
	return true
}

// performQueueManagement hands Spotify the next track, as late as it dares.
//
// Spotify's queue is append-only, so everything we push is beyond recall: it
// cannot be reordered, removed, or kept from playing except by skipping. The
// whole point of pushing one track at the last moment is that everything behind
// it stays in our own pending queue, where the room can still vote on it.
func (d *Dispatcher) performQueueManagement(ctx context.Context) {
	// The song quiz plays the AI DJ's songs only, and hidden: no approval
	// prompt, which would name the song to the room.
	if d.QuizOn() {
		d.quizPush(ctx)

		return
	}

	if !d.tryPushNext(ctx) {
		return
	}

	// Nothing requested and the playlist is spent, so ask for a recommendation.
	// This runs on the much longer queue-ahead window rather than the push lead,
	// because an auto-queued track may need an administrator's approval and that
	// round trip needs the time.
	//
	// Deliberately outside the push lock: asking for a recommendation sends a
	// message to the room and resolves later, and there is nothing to push until
	// it does.
	d.prepareAutoQueuedTrack(ctx)
}

// quizPush hands Spotify the AI DJ's next song during the song quiz, at the
// same last moment as any push. Requests wait in the pending queue until the
// quiz ends.
func (d *Dispatcher) quizPush(ctx context.Context) {
	d.pushMutex.Lock()
	defer d.pushMutex.Unlock()

	if d.ownsWhatPlaysNext(ctx) {
		return
	}

	if remaining := d.currentTrackRemaining(ctx); remaining > d.queuePushLead() {
		return
	}

	d.queueRecommendationLocked(ctx)
}

// tryPushNext hands Spotify the next track if one is due, and reports whether
// there was nothing left to hand over.
//
// The push lock spans the whole decision — "do we own what plays next?", picking
// a candidate, posting, and recording it. Spotify's queue is append-only, so an
// administrator's skip deciding the same thing concurrently would otherwise
// queue the track twice over.
func (d *Dispatcher) tryPushNext(ctx context.Context) (exhausted bool) {
	d.pushMutex.Lock()
	defer d.pushMutex.Unlock()

	// A request Spotify already reached through the playlist must not be
	// handed to it a second time. What is playing is also the song a refusal
	// is counted against (see pushFailures).
	currentTrackID := d.settledPlayingTrack(ctx)

	if d.ownsWhatPlaysNext(ctx) {
		d.logger.Debug("Our track is already next, nothing to push")

		return false
	}

	// After settling: a request Spotify reached is the room's, not a song
	// started outside the bot.
	candidates, source, err := d.nextCandidates(ctx, currentTrackID)
	if err != nil {
		// A genuine transport failure, which is the only thing left that can
		// fail here. Pushing nothing is right: we cannot see the playlist, so we
		// cannot tell what has already played.
		d.logger.Warn("Could not work out what to play next", zap.Error(err))

		return false
	}

	if len(candidates) == 0 {
		return true
	}

	next := d.firstUnrefused(candidates, currentTrackID)
	if next == nil {
		// Everything left was refused during this song. Try again at the next
		// one rather than falling through to a recommendation: the requests are
		// still there, Spotify just would not take them a moment ago.
		d.logger.Debug("Every candidate was refused during this song, waiting for the next")

		return false
	}

	d.pushNextTrackLocked(ctx, next, source, currentTrackID)

	return false
}

// firstUnrefused returns the first candidate Spotify has not refused during
// the song playing now, or nil when it refused them all.
//
// This is what keeps one refused track from blocking the room: the push used
// to take candidates[0] unconditionally, so the same refusal repeated at every
// song change while everything voted in behind it waited.
func (d *Dispatcher) firstUnrefused(candidates []Track, playing string) *Track {
	for i := range candidates {
		if !d.refusals().failedDuring(candidates[i].ID, playing) {
			return &candidates[i]
		}
	}

	return nil
}

// refusals returns the record of tracks Spotify refused to queue. Called with
// pushMutex held, which is also what makes the lazy start safe.
func (d *Dispatcher) refusals() *pushFailures {
	if d.pushFailures == nil {
		d.pushFailures = newPushFailures()
	}

	return d.pushFailures
}

// pushCandidateLocked hands one track to Spotify and records the outcome: used
// up on success, a refusal on failure. Both push paths go through it (the
// management loop and an administrator's skip), so they count refusals the
// same way. It must be called with pushMutex held.
func (d *Dispatcher) pushCandidateLocked(ctx context.Context, track *Track, source, playing string) error {
	if err := d.queueToSpotifyLocked(ctx, track, source); err != nil {
		if errors.Is(err, ErrExcluded) {
			// Kept out on purpose, not refused: used up quietly.
			d.committed.commit(track.ID, commitReasonRefused, source == sourceWalk)
		} else if errors.Is(err, ErrUnplayable) {
			// No point trying again at the next song: it will never play here.
			d.giveUpOnTrackLocked(ctx, track, source)
		} else {
			d.noteRefusalLocked(ctx, track, source, playing)
		}

		return err
	}

	d.refusals().accept(track.ID)

	// Recorded only now that Spotify has taken it. Marking it on selection would
	// silently skip a playlist track whenever the push failed.
	d.committed.commit(track.ID, commitReasonQueued, source == sourceWalk)

	return nil
}

// noteRefusalLocked counts a failed push against the track, once per song, and
// gives up on a track pushFailures finds to blame.
//
// A failure with no active device says nothing about the track, so it is not
// counted: the device dropping out is what the admin warning is for.
func (d *Dispatcher) noteRefusalLocked(ctx context.Context, track *Track, source, playing string) {
	if active, err := d.spotify.HasActiveDevice(ctx); err != nil || !active {
		return
	}

	if !d.refusals().record(track.ID, playing) {
		return
	}

	d.giveUpOnTrackLocked(ctx, track, source)
}

// giveUpOnTrackLocked takes a track Spotify keeps refusing out of the running
// order. A request leaves the room's queue, can be asked for again (another
// version may well play), and the room is told why; a playlist track is only
// marked used up, since nobody asked for it.
func (d *Dispatcher) giveUpOnTrackLocked(ctx context.Context, track *Track, source string) {
	d.refusals().clear(track.ID)

	d.logger.Warn("Giving up on a track Spotify keeps refusing",
		zap.String("trackID", track.ID),
		zap.String("artist", track.Artist),
		zap.String("title", track.Title),
		zap.String("source", source),
		zap.Int("songs", maxPushFailures))

	if source != sourceRequest {
		d.committed.commit(track.ID, commitReasonRefused, source == sourceWalk)

		return
	}

	if d.pending.promote(track.ID) == nil {
		// Removed meanwhile, by an administrator: nothing left to give up on.
		return
	}

	// Not walked: a request sits at the tail of the playlist, and treating it as
	// walked would abandon everything before it (see RemoveQueueEntry).
	d.committed.commit(track.ID, commitReasonRefused, false)
	d.releaseRequest(track.ID)
	d.publishQueue(ctx)

	if groupID := d.roomID(); groupID != "" {
		artist, title := d.trackNames(track)
		notice := i18n.T("bot.track_refused", artist, title, track.URL)
		if _, err := d.frontend.SendText(ctx, groupID, "", notice); err != nil {
			d.logger.Warn("Failed to tell the room about a refused track", zap.Error(err))
		}
	}
}

// ownsWhatPlaysNext reports whether we have already handed Spotify the track
// that plays after this one.
func (d *Dispatcher) ownsWhatPlaysNext(ctx context.Context) bool {
	// Spotify's own queue settles it when it can be read: it also knows the
	// songs a restart made us forget, which play before anything we add.
	if _, read := d.syncShadowQueueLocked(ctx); read {
		return d.GetShadowQueueSize() > 0
	}

	if d.GetShadowQueueSize() == 0 {
		return false
	}

	// Reconcile before believing it: a track that has already started playing
	// has to leave the shadow queue, or we would never push its successor. The
	// maintenance loop does this too, but on a coarser tick than the push lead.
	if currentTrackID, err := d.spotify.GetCurrentTrackID(ctx); err == nil {
		d.reconcileShadowQueue(currentTrackID)
	}

	return d.GetShadowQueueSize() > 0
}

// pushNextTrackLocked hands one track to Spotify once the current one is nearly
// over. It must be called with pushMutex held.
func (d *Dispatcher) pushNextTrackLocked(ctx context.Context, track *Track, source, playing string) {
	remaining := d.currentTrackRemaining(ctx)
	lead := d.queuePushLead()

	if remaining > lead {
		d.logger.Debug("Too early to hand the next track to Spotify",
			zap.Duration("remaining", remaining),
			zap.Duration("lead", lead))

		return
	}

	if err := d.pushCandidateLocked(ctx, track, source, playing); err != nil {
		d.logger.Warn("Failed to add track to queue",
			zap.String("trackID", track.ID), zap.Error(err))

		return
	}

	d.logger.Info("Handed the next track to Spotify",
		zap.String("trackID", track.ID),
		zap.String("artist", track.Artist),
		zap.String("title", track.Title),
		zap.String("source", source),
		zap.Duration("remaining", remaining))
}

// prepareAutoQueuedTrack asks for a recommendation when there is nothing left
// to play, early enough that an approval can still be answered in time.
func (d *Dispatcher) prepareAutoQueuedTrack(ctx context.Context) {
	targetDuration := d.calculateTargetQueueDuration()

	currentDuration, err := d.GetQueueRemainingDurationWithShadow(ctx)
	if err != nil {
		d.logger.Warn("Failed to get current queue duration, skipping queue management", zap.Error(err))

		return
	}

	if currentDuration >= targetDuration {
		d.logger.Debug("Still enough music to play, not asking for a recommendation yet",
			zap.Duration("currentDuration", currentDuration),
			zap.Duration("targetDuration", targetDuration))

		return
	}

	d.fillQueueToTargetDuration(ctx, targetDuration, currentDuration)
}

// currentTrackRemaining returns how much of the playing track is left.
//
// A paused or stopped player reports zero, which reads as "due now" and lines a
// track up ready for playback to start. That is also what an unreadable player
// state falls back to, because a track queued early only costs the room some
// control, where a track queued late costs it the choice entirely.
func (d *Dispatcher) currentTrackRemaining(ctx context.Context) time.Duration {
	remaining, err := d.spotify.GetCurrentTrackRemainingTime(ctx)
	if err != nil {
		d.logger.Debug("Could not read the current track's remaining time", zap.Error(err))

		return 0
	}

	return remaining
}

// queuePushLead returns how long before the end of a track its successor is
// handed over, floored so that a misconfigured value cannot land after Spotify
// has already picked something itself.
func (d *Dispatcher) queuePushLead() time.Duration {
	lead := time.Duration(d.config.App.QueuePushLeadSecs) * time.Second
	if lead < minQueuePushLead {
		return minQueuePushLead
	}

	return lead
}

// calculateTargetQueueDuration calculates the target queue duration including approval overhead.
func (d *Dispatcher) calculateTargetQueueDuration() time.Duration {
	baseDuration := time.Duration(d.config.App.QueueAheadDurationSecs) * time.Second

	// Approval overhead: single approval timeout (we only need buffer for one approval at a time)
	approvalOverhead := time.Duration(d.config.App.QueueTrackApprovalTimeoutSecs) * time.Second

	targetDuration := baseDuration + approvalOverhead

	d.logger.Debug("Calculated target queue duration",
		zap.Duration("baseDuration", baseDuration),
		zap.Duration("approvalOverhead", approvalOverhead),
		zap.Duration("targetDuration", targetDuration))

	return targetDuration
}

// nextCandidates returns what should play next, and where it came from.
//
// The source matters because only a track the playlist walk consumed may move
// the cursor. It is returned rather than inferred so that the one place which
// records the commit cannot get it wrong.
//
// playingID is what Spotify is playing, read by the caller under the push lock;
// a playlist song playing without the bot then counts before the walk
// (followPlayingTrack). "" follows nothing, which is what a read-only caller
// passes.
func (d *Dispatcher) nextCandidates(ctx context.Context, playingID string) (tracks []Track, source string, err error) {
	// Outstanding requests come first, in the order the room voted them into.
	// This is the one place that decides what plays next, so reading the pending
	// queue here is what makes voting actually affect playback.
	if requested := d.pendingTracks(); len(requested) > 0 {
		return requested, sourceRequest, nil
	}

	// Nothing requested: fall back to walking the playlist, which is exactly
	// the behavior of a room where nobody has asked for anything.
	playlist, err := d.spotify.GetPlaylistTracksWithDetails(ctx, d.config.Spotify.PlaylistID)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read the playlist: %w", err)
	}

	d.followPlayingTrack(playlist, playingID)

	return d.walkPlaylist(playlist), sourceWalk, nil
}

// walkPlaylist returns the playlist tracks that have not been used up and are
// not already waiting in the room's queue.
//
// It cannot fail. An empty result means the playlist is spent, and that is the
// signal to ask for a recommendation. The old code returned an *error* when it
// could not place the playing track in the playlist, and queue management
// returned on that error before it ever reached the recommendation path — so an
// empty playlist, or playback that had drifted onto something else, left the bot
// permanently mute. A fresh install could not start at all.
func (d *Dispatcher) walkPlaylist(playlist []Track) []Track {
	if len(playlist) == 0 {
		d.logger.Debug("The playlist is empty, so there is nothing to walk")

		return nil
	}

	pending := make(map[string]bool)
	waiting := d.pendingTracks()
	for i := range waiting {
		pending[waiting[i].ID] = true
	}

	d.sweepCommittedTracks(playlist)

	candidates := walkCandidates(playlist, d.committed, pending, maxTracksToFetch)

	d.logger.Debug("Walked the playlist for candidates",
		zap.Int("playlistTracks", len(playlist)),
		zap.Int("cursor", playlistCursor(playlist, d.committed.walked())),
		zap.Int("committed", d.committed.size()),
		zap.Int("candidates", len(candidates)))

	return candidates
}

// fillQueueToTargetDuration adds tracks to reach the target queue duration if insufficient.
func (d *Dispatcher) fillQueueToTargetDuration(ctx context.Context, targetDuration, currentDuration time.Duration) {
	if currentDuration >= targetDuration {
		d.logger.Debug("Queue duration sufficient")
		return
	}

	neededDuration := targetDuration - currentDuration
	d.logger.Debug("Queue still needs more duration, adding tracks to fill gap",
		zap.Duration("neededDuration", neededDuration),
		zap.Duration("currentDuration", currentDuration),
		zap.Duration("targetDuration", targetDuration))

	d.logger.Info("Need to add tracks to fill queue duration",
		zap.Duration("neededDuration", neededDuration))

	// One recommendation in flight at a time, held for the whole approval round
	// trip rather than for one tick of the loop.
	flow := d.beginQueueManagementFlow()
	if flow == nil {
		d.logger.Debug("A recommendation is already waiting for an answer, not asking for another")

		return
	}

	// Check if we've exceeded the rejection limit for auto-approval
	autoApprove := flow.RejectionCount >= d.config.App.MaxQueueTrackReplacements

	// Always use the unified approval workflow
	trackID, searchQuery, newTrackMood, err := d.spotify.GetRecommendedTrack(ctx, d.steering())
	if err != nil {
		d.logger.Warn("Failed to get queue-filling track", zap.Error(err))
		// Nothing was ever suggested, so the flow would otherwise sit there
		// holding the guard until the sweep noticed.
		d.removeQueueManagementFlow(flow.FlowID)

		return
	}

	// Get track info for the approval message
	track, trackErr := d.spotify.GetTrack(ctx, trackID)
	if trackErr != nil {
		d.logger.Warn("Could not get track info for queue-filling track approval", zap.Error(trackErr))
		// Names left empty on purpose: trackNames fills the gaps from the
		// catalog, in each reader's own language. The ID is kept because it
		// is enough to build a working link, and the message carries one.
		track = &Track{ID: trackID}
	}

	// Track this queue-filling track for approval (DO NOT add to queue/playlist yet in auto-approve case)
	trackName := fmt.Sprintf("%s - %s", track.Artist, track.Title)

	// Add track to flow-specific registry
	d.queueManagementMutex.Lock()
	flow.PendingTracks[trackID] = trackName
	d.queueManagementMutex.Unlock()

	// Send approval message to group (will auto-approve if rejection limit exceeded)
	messageKey := getQueueApprovalMessageKey("bot.queue_management", autoApprove)
	d.sendQueueTrackApprovalMessage(ctx, trackID, track, messageKey, "queue management track",
		autoApprove, searchQuery, newTrackMood)

	if autoApprove {
		d.logger.Info("Auto-approving queue-filling track after rejection limit",
			zap.String("trackID", trackID),
			zap.String("trackName", trackName),
			zap.String("flowID", flow.FlowID),
			zap.Int("rejectionCount", flow.RejectionCount),
			zap.Int("maxRejections", d.config.App.MaxQueueTrackReplacements))
	} else {
		d.logger.Info("Requesting approval for queue-filling track",
			zap.String("trackID", trackID),
			zap.String("trackName", trackName),
			zap.String("flowID", flow.FlowID),
			zap.Int("currentRejections", flow.RejectionCount),
			zap.Duration("stillNeeded", targetDuration-currentDuration))
	}
}

// addApprovedQueueTrack adds an approved queue track to the playlist.
// The track will be queued by the queue manager when it detects the playlist update.
func (d *Dispatcher) addApprovedQueueTrack(ctx context.Context, trackID string) error {
	// Get track details for logging.
	track, err := d.spotify.GetTrack(ctx, trackID)
	if err != nil {
		d.logger.Error("Failed to get track details for approved queue track",
			zap.String("trackID", trackID),
			zap.Error(err))
		return err
	}

	// Show it in the room's queue with no requester, which is how the UI tells
	// the bot's own picks apart from what people asked for. Nobody asked for it,
	// so it is the first thing a downvote should sink.
	entry := d.enqueueRequest(ctx, track, "", "")

	// Add the approved track to playlist and wake up queue manager.
	// The queue manager will pick it up and add it to the queue via tryFillFromPlaylistTracks.
	if err := d.addToPlaylistAndWakeQueueManager(ctx, trackID); err != nil {
		d.withdrawRequest(ctx, entry)
		d.logger.Error("Failed to add approved queue track to playlist",
			zap.String("trackID", trackID),
			zap.Error(err))
		return err
	}

	d.logger.Info("Approved queue track added to playlist",
		zap.String("trackID", trackID),
		zap.String("artist", track.Artist),
		zap.String("title", track.Title))

	// Find and remove the flow that handled this track
	d.queueManagementMutex.Lock()
	var flowToRemove *QueueManagementFlow
	for _, flow := range d.queueManagementFlows {
		if _, exists := flow.PendingTracks[trackID]; exists {
			flowToRemove = flow
			break
		}
	}
	d.queueManagementMutex.Unlock()

	if flowToRemove != nil {
		d.removeQueueManagementFlow(flowToRemove.FlowID)
		d.logger.Debug("Flow completed successfully - track approved",
			zap.String("flowID", flowToRemove.FlowID),
			zap.String("trackID", trackID))
	}

	// Queue workflow is complete, reset the flag
	d.resetQueueManagementFlag()

	d.logger.Info("Queue track approved and added successfully",
		zap.String("trackID", trackID))
	return nil
}

// handleQueueTrackDecision handles admin decisions on queue track suggestions.
func (d *Dispatcher) handleQueueTrackDecision(ctx context.Context, trackID string, approved bool) {
	flow, trackName, exists, messageToCancel := d.cleanupTrackFromFlow(trackID)
	if !exists {
		d.logger.Warn("Received queue decision for unknown track", zap.String("trackID", trackID))
		return
	}

	d.logCanceledTimeout(trackID, messageToCancel)

	if approved {
		d.handleApprovedQueueTrack(ctx, trackID, trackName)
	} else {
		d.handleRejectedQueueTrack(ctx, trackID, trackName, flow)
	}
}

// cleanupTrackFromFlow removes the track from its flow and cancels any pending timeouts.
func (d *Dispatcher) cleanupTrackFromFlow(trackID string) (
	flow *QueueManagementFlow, trackName string, exists bool, messageToCancel string,
) {
	d.queueManagementMutex.Lock()
	defer d.queueManagementMutex.Unlock()

	// Find and clean up the track from its flow
	for _, f := range d.queueManagementFlows {
		name, trackExists := f.PendingTracks[trackID]
		if !trackExists {
			continue
		}
		delete(f.PendingTracks, trackID)
		flow = f
		trackName = name
		exists = true
		break
	}

	// Cancel any pending timeout for this track
	for messageID, approvalCtx := range d.pendingApprovalMessages {
		if approvalCtx.trackID == trackID {
			approvalCtx.cancelFunc() // Cancel the timeout
			delete(d.pendingApprovalMessages, messageID)
			messageToCancel = messageID
			break
		}
	}

	return
}

// logCanceledTimeout logs if a timeout was canceled.
func (d *Dispatcher) logCanceledTimeout(trackID, messageToCancel string) {
	if messageToCancel != "" {
		d.logger.Debug("Canceled queue approval timeout",
			zap.String("trackID", trackID),
			zap.String("messageID", messageToCancel))
	}
}

// handleApprovedQueueTrack handles the logic for an approved queue track.
func (d *Dispatcher) handleApprovedQueueTrack(ctx context.Context, trackID, trackName string) {
	d.logger.Info("Queue track approved, adding to queue and playlist",
		zap.String("trackID", trackID),
		zap.String("trackName", trackName))

	if err := d.addApprovedQueueTrack(ctx, trackID); err != nil {
		d.logger.Error("Failed to add manually approved queue track",
			zap.String("trackID", trackID),
			zap.Error(err))
	}
}

// handleRejectedQueueTrack handles the logic for a rejected queue track.
func (d *Dispatcher) handleRejectedQueueTrack(ctx context.Context, trackID, trackName string,
	flow *QueueManagementFlow) {
	d.logger.Info("Queue track denied, will not be added",
		zap.String("trackID", trackID),
		zap.String("trackName", trackName))

	if flow == nil {
		d.logger.Warn("Could not find flow for rejected track", zap.String("trackID", trackID))
		return
	}

	currentCount := d.incrementFlowRejectionCount(flow)
	d.logger.Info("Track rejected, incremented flow rejection counter",
		zap.String("flowID", flow.FlowID),
		zap.Int("rejectionCount", currentCount),
		zap.Int("maxRejections", d.config.App.MaxQueueTrackReplacements))

	// Track was never added to anything, so nothing to remove
	// Try to get a new queue-filling track to replace the denied one
	go d.findAndSuggestReplacementTrack(ctx, flow)
}

// incrementFlowRejectionCount safely increments the rejection count for a flow.
func (d *Dispatcher) incrementFlowRejectionCount(flow *QueueManagementFlow) int {
	d.queueManagementMutex.Lock()
	defer d.queueManagementMutex.Unlock()

	flow.RejectionCount++
	return flow.RejectionCount
}

// resetQueueManagementFlag resets the queue management active flag.
func (d *Dispatcher) resetQueueManagementFlag() {
	d.queueManagementMutex.Lock()
	d.queueManagementActive = false
	d.queueManagementMutex.Unlock()
}

// findAndSuggestReplacementTrack finds a suitable track and suggests it to admin for queue addition.
func (d *Dispatcher) findAndSuggestReplacementTrack(ctx context.Context, flow *QueueManagementFlow) {
	d.logger.Debug("Finding replacement track for queue", zap.String("flowID", flow.FlowID))

	if d.standDownIfTheRoomHasMusic(ctx, flow) {
		return
	}

	// Check if we've exceeded the rejection limit for auto-approval
	d.queueManagementMutex.RLock()
	rejectionCount := flow.RejectionCount
	d.queueManagementMutex.RUnlock()

	autoApprove := rejectionCount >= d.config.App.MaxQueueTrackReplacements

	// Always use the unified approval workflow
	newTrackID, newSearchQuery, newTrackMood, err := d.spotify.GetRecommendedTrack(ctx, d.steering())
	if err != nil {
		d.logger.Warn("Failed to get replacement queue track", zap.Error(err))
		// There is nothing more to answer, so the flow has to go or it holds the
		// recommendation guard until the sweep expires it.
		d.removeQueueManagementFlow(flow.FlowID)
		d.resetQueueManagementFlag()

		return
	}

	// Get track info for the replacement message
	track, err := d.spotify.GetTrack(ctx, newTrackID)
	if err != nil {
		d.logger.Warn("Could not get track info for replacement queue track", zap.Error(err))
		// Left empty on purpose: trackNames fills the gaps from the catalog, in
		// each reader's own language. Putting English literals here froze
		// "Unknown" and "Track" into a message everyone else reads translated.
		track = &Track{ID: newTrackID}
	}

	// Track this replacement for approval (DO NOT add to playlist yet)
	trackName := fmt.Sprintf("%s - %s", track.Artist, track.Title)

	// Add track to flow-specific registry
	d.queueManagementMutex.Lock()
	flow.PendingTracks[newTrackID] = trackName
	d.queueManagementMutex.Unlock()

	// Send message to chat about the replacement track (will auto-approve if rejection limit exceeded)
	messageKey := getQueueApprovalMessageKey("bot.queue_replacement", autoApprove)
	d.sendQueueTrackApprovalMessage(ctx, newTrackID, track, messageKey, "replacement queue track",
		autoApprove, newSearchQuery, newTrackMood)

	if autoApprove {
		d.logger.Info("Auto-approving replacement track after rejection limit",
			zap.String("trackID", newTrackID),
			zap.String("trackName", trackName),
			zap.String("flowID", flow.FlowID),
			zap.Int("rejectionCount", rejectionCount),
			zap.Int("maxRejections", d.config.App.MaxQueueTrackReplacements))
	} else {
		d.logger.Info("Requesting approval for replacement track",
			zap.String("trackID", newTrackID),
			zap.String("trackName", trackName),
			zap.String("flowID", flow.FlowID),
			zap.Int("currentRejections", rejectionCount))
	}
}

// Flow management helper functions

// beginQueueManagementFlow starts a flow for a new recommendation, or returns
// nil because one is already waiting for an answer.
//
// The claim and the flow are taken together under one lock, so the guard spans
// the whole approval round trip rather than one tick of the management loop. It
// used to be released by a deferred call at the end of every tick, which meant
// an exhausted playlist produced a flow, a recommendation call and a message to
// the room every two seconds for the entire thirty-second approval window — the
// loop aims at the end of the playing track, and with the push already due the
// delay floors at two seconds.
//
// Being "a flow exists" rather than a separate flag is deliberate: there is then
// no second piece of state to get out of step, and the TTL sweep that bounds the
// flows bounds the guard with it.
func (d *Dispatcher) beginQueueManagementFlow() *QueueManagementFlow {
	d.queueManagementMutex.Lock()
	defer d.queueManagementMutex.Unlock()

	if len(d.queueManagementFlows) > 0 {
		return nil
	}

	flowID := fmt.Sprintf("fill-%d", time.Now().UnixNano())
	flow := &QueueManagementFlow{
		FlowID:         flowID,
		RejectionCount: 0,
		PendingTracks:  make(map[string]string),
		CreatedAt:      time.Now(),
	}

	d.queueManagementFlows[flowID] = flow

	d.logger.Debug("Created new queue management flow", zap.String("flowID", flowID))

	return flow
}

// queueManagementFlowTTL is how long a flow may live before it is assumed that
// no answer is coming.
//
// Derived rather than configured, because what it has to outlast is already
// configured: a flow legitimately spans one approval window per rejection,
// plus the first one. The generous multiplier is because the cost of reaping too
// early is a duplicate suggestion, where the cost of reaping too late is only
// delay.
func (d *Dispatcher) queueManagementFlowTTL() time.Duration {
	rounds := d.config.App.MaxQueueTrackReplacements + 1
	seconds := d.config.App.QueueTrackApprovalTimeoutSecs * rounds * flowTTLSlack

	ttl := time.Duration(seconds) * time.Second
	if ttl < minFlowTTL {
		return minFlowTTL
	}

	return ttl
}

// reapStaleQueueManagementFlows drops flows that no answer is ever coming for,
// and reports how many it dropped.
//
// This is what makes a guard spanning the approval round trip safe to have. A
// flow left behind by a missed cleanup would otherwise block every further
// recommendation for good and the bot would go quiet — strictly worse than the
// flood the guard exists to stop. It is also the first reader CreatedAt has had.
func (d *Dispatcher) reapStaleQueueManagementFlows() int {
	ttl := d.queueManagementFlowTTL()

	d.queueManagementMutex.Lock()
	defer d.queueManagementMutex.Unlock()

	reaped := 0

	for flowID, flow := range d.queueManagementFlows {
		age := time.Since(flow.CreatedAt)
		if age <= ttl {
			continue
		}

		delete(d.queueManagementFlows, flowID)

		reaped++

		d.logger.Warn("Dropping a queue management flow nobody answered",
			zap.String("flowID", flowID),
			zap.Duration("age", age),
			zap.Duration("ttl", ttl),
			zap.Int("tracksStillPending", len(flow.PendingTracks)))
	}

	return reaped
}

// removeQueueManagementFlow removes a flow from the registry.
func (d *Dispatcher) removeQueueManagementFlow(flowID string) {
	d.queueManagementMutex.Lock()
	_, exists := d.queueManagementFlows[flowID]
	if exists {
		delete(d.queueManagementFlows, flowID)
	}
	d.queueManagementMutex.Unlock()

	d.logger.Debug("Removed queue management flow",
		zap.String("flowID", flowID),
		zap.Bool("existed", exists))
}

// standDownIfTheRoomHasMusic ends a recommendation flow when there is something
// real to play again, and reports whether it did.
//
// The autodj exists for one situation: nothing requested and the playlist spent.
// That was true when the first suggestion went out, but an approval round trip
// is thirty seconds in which somebody can ask for a song or add to the playlist
// — and rejecting a suggestion used to go straight to another one without ever
// looking again. The room would be answering "no, not that" while the answer it
// actually wanted was already in the queue behind the prompt.
//
// It stands down rather than suggesting something quieter: real music beats a
// recommendation every time, and the loop asks again by itself once the playlist
// runs low. The rejection count goes with the flow, which is right — the
// escalation to auto-approval exists to end one "we need something now" episode,
// and this is no longer that episode.
func (d *Dispatcher) standDownIfTheRoomHasMusic(ctx context.Context, flow *QueueManagementFlow) bool {
	// Read-only: this asks the same question the push path asks, without the
	// push lock, because nothing is being claimed. A candidate appearing a
	// moment later simply means the loop picks it up on its next tick.
	candidates, source, err := d.nextCandidates(ctx, "")
	if err != nil {
		// We cannot see the playlist, so we cannot say the room has music.
		// Carrying on with the recommendation is the safer way to be wrong.
		d.logger.Debug("Could not check for new music before suggesting a replacement",
			zap.Error(err))

		return false
	}

	if len(candidates) == 0 {
		return false
	}

	d.logger.Info("Standing down: the room has music again",
		zap.String("flowID", flow.FlowID),
		zap.String("source", source),
		zap.Int("candidates", len(candidates)),
		zap.String("next", candidates[0].ID))

	d.removeQueueManagementFlow(flow.FlowID)
	d.resetQueueManagementFlag()

	// The loop may be sitting out a long interval on the assumption that there
	// was nothing to queue.
	d.wakeQueueManager("the room has music again")

	return true
}
