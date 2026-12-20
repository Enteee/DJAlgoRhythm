package core

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"

	"djalgorhythm/internal/i18n"
)

// commitReasonFreshStart labels the song a cleared playlist starts again from.
const commitReasonFreshStart = "first song of a cleared playlist"

// ClearPlaylist starts the night afresh: the AI DJ picks one song that fits
// what is playing, the playlist becomes just that song, the room's waiting
// requests go, and playback switches to it at once. Callers are responsible for
// checking that the actor is an administrator.
//
// Everything that can fail on its own (no device, nothing to go on, no song
// found) is asked before anything changes, so a refusal leaves the room as it
// was: the playlist is only emptied once there is a song to put in it.
//
// A song already handed to Spotify's queue stays there, because that queue is
// append-only. It is kept in the room's queue too, re-anchored behind the new
// song, so the room is shown what will really play next.
func (d *Dispatcher) ClearPlaylist(ctx context.Context) error {
	// One fresh start at a time, and never in the middle of a skip.
	d.skipMutex.Lock()
	defer d.skipMutex.Unlock()

	track, mood, err := d.replacePlaylistLocked(ctx)
	if err != nil {
		return err
	}

	d.announceFreshStart(ctx, track, mood)

	if err := d.spotify.PlayPlaylistFrom(ctx, d.config.Spotify.PlaylistID, 0); err != nil {
		// The playlist already holds the new song, so the room is not lost: the
		// player reaches it when the playing track ends.
		return fmt.Errorf("cleared the playlist but could not start it: %w", err)
	}

	d.reanchorShadowQueue(track.ID)
	d.reconcileAfterSkip(ctx)

	return nil
}

// replacePlaylistLocked picks the fresh start's song and makes it the whole
// playlist, under the push lock, so no push can land between the old running
// order and the new one.
func (d *Dispatcher) replacePlaylistLocked(ctx context.Context) (track *Track, mood string, err error) {
	d.pushMutex.Lock()
	defer d.pushMutex.Unlock()

	active, err := d.spotify.HasActiveDevice(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("failed to check for an active device: %w", err)
	}

	if !active {
		return nil, "", ErrNoActiveDevice
	}

	track, mood, err = d.pickFreshStart(ctx)
	if err != nil {
		return nil, "", err
	}

	playlistID := d.config.Spotify.PlaylistID
	if err := d.spotify.ReplacePlaylist(ctx, playlistID, track.ID); err != nil {
		return nil, "", err
	}

	d.dropWaitingRequests(ctx)
	d.cancelQueueManagementFlows()

	// Walked: the walk's cursor sits on it and carries on with whatever is
	// added after it.
	d.committed.commit(track.ID, commitReasonFreshStart, true)
	d.dedup.Add(track.ID)

	d.logger.Info("Cleared the playlist for a fresh start",
		zap.String("trackID", track.ID),
		zap.String("artist", track.Artist),
		zap.String("title", track.Title))

	return track, mood, nil
}

// pickFreshStart asks the AI DJ for one song that fits what is playing, or,
// with nothing playing, the playlist's last songs. It never picks a song the
// night has already had.
func (d *Dispatcher) pickFreshStart(ctx context.Context) (*Track, string, error) {
	seeds, err := d.freshStartSeeds(ctx)
	if err != nil {
		return nil, "", err
	}

	exclude := d.committed.ids()
	for i := range seeds {
		exclude[seeds[i].ID] = true
	}

	trackID, _, mood, err := d.spotify.RecommendTrackFor(ctx, seeds, exclude)
	if err != nil {
		return nil, "", fmt.Errorf("could not find a song to start afresh with: %w", err)
	}

	track, err := d.spotify.GetTrack(ctx, trackID)
	if err != nil {
		return nil, "", fmt.Errorf("could not read the song to start afresh with: %w", err)
	}

	return track, mood, nil
}

// freshStartSeeds is what the fresh start takes its mood from.
func (d *Dispatcher) freshStartSeeds(ctx context.Context) ([]Track, error) {
	current, err := d.spotify.GetCurrentTrack(ctx)
	if err == nil && current != nil && current.ID != "" {
		return []Track{*current}, nil
	}

	if err != nil && !errors.Is(err, ErrNothingPlaying) {
		d.logger.Debug("Could not read the playing track for a fresh start", zap.Error(err))
	}

	playlist, err := d.spotify.GetPlaylistTracksWithDetails(ctx, d.config.Spotify.PlaylistID)
	if err != nil {
		return nil, fmt.Errorf("failed to read the playlist: %w", err)
	}

	if len(playlist) == 0 {
		return nil, ErrNothingToGoOn
	}

	start := max(len(playlist)-freshStartSeedTracks, 0)

	return playlist[start:], nil
}

// freshStartSeedTracks is how many of the playlist's last songs seed a fresh
// start when nothing is playing.
const freshStartSeedTracks = 5

// dropWaitingRequests empties the room's queue and lets every song in it be
// asked for again.
func (d *Dispatcher) dropWaitingRequests(ctx context.Context) {
	removed := d.pending.clear()
	for _, entry := range removed {
		d.releaseRequest(entry.Track.ID)
	}

	if len(removed) > 0 {
		d.logger.Info("Dropped the waiting requests", zap.Int("count", len(removed)))
		d.publishQueue(ctx)
	}
}

// cancelQueueManagementFlows forgets every AI DJ suggestion still waiting for
// an answer, so an old one cannot land in the new playlist. A late answer to
// one finds no flow and is ignored.
func (d *Dispatcher) cancelQueueManagementFlows() {
	d.queueManagementMutex.Lock()
	defer d.queueManagementMutex.Unlock()

	for messageID, approvalCtx := range d.pendingApprovalMessages {
		if approvalCtx.cancelFunc != nil {
			approvalCtx.cancelFunc()
		}
		delete(d.pendingApprovalMessages, messageID)
	}

	clear(d.queueManagementFlows)
	d.queueManagementActive = false
}

// reanchorShadowQueue keeps a song already handed to Spotify in the room's
// queue after a fresh start. It went in behind the old playing track, which is
// gone now, so reconciliation would take it for passed; it now waits behind
// the new song, where Spotify really has it.
func (d *Dispatcher) reanchorShadowQueue(trackID string) {
	d.shadowQueueMutex.Lock()
	defer d.shadowQueueMutex.Unlock()

	if len(d.shadowQueue) == 0 {
		return
	}

	d.shadowQueue[0].QueuedWhilePlaying = trackID
}

// announceFreshStart tells the room the playlist starts again from this song.
func (d *Dispatcher) announceFreshStart(ctx context.Context, track *Track, mood string) {
	if d.frontend == nil {
		return
	}

	d.announceArtwork(track)

	groupID := d.roomID()
	if groupID == "" {
		return
	}

	artist, title := d.trackNames(track)
	message := i18n.T("bot.playlist_cleared", artist, title, trackLinkTarget(track), d.trackMoodText(mood))

	if _, err := d.frontend.SendText(ctx, groupID, "", message); err != nil {
		d.logger.Warn("Failed to announce the fresh start", zap.Error(err))
	}
}
