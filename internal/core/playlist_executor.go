package core

import (
	"context"

	"go.uber.org/zap"
)

// Playlist Snapshot Loading
// This module works out, at startup, where in the playlist the walk should
// pick up. The dedup store is not loaded from the playlist: it holds only what
// is waiting, queued or playing, so a guest can ask again for a song the night
// already had.

// playHistoryLookback is how far back into Spotify's play history a fresh start
// looks. Fifty is all Spotify keeps, so asking for more gains nothing.
const playHistoryLookback = 50

// loadPlaylistSnapshot loads existing tracks from the playlist.
func (d *Dispatcher) loadPlaylistSnapshot(ctx context.Context) error {
	tracks, err := d.spotify.GetPlaylistTracksWithDetails(ctx, d.config.Spotify.PlaylistID)
	if err != nil {
		return err
	}

	d.logger.Info("Loaded playlist snapshot", zap.Int("tracks", len(tracks)))

	d.seedCommittedFromHistory(ctx, tracks)

	return nil
}

// seedCommittedFromHistory works out what the room has already heard, so that a
// restart mid-party does not replay the evening.
//
// The committed set is saved with the queue (restoreQueue merges it after
// this), but the box may have been off while Spotify played on, and the queue
// database is optional. Spotify's play history is exactly the right evidence
// and needs no state of our own: whatever of it is in the playlist has been
// used up, and because the cursor is the *last* such track, the cursor falls
// out of that with no separate seeding rule.
//
// The history call needs an OAuth scope that tokens issued before this feature
// will not carry, so a failure here is expected rather than exceptional. It falls
// back to the playing track, which is correct at that moment — anchoring once on
// what is playing was never the bug; re-deriving the position from it for ever
// was.
//
// Failing to seed at all is also survivable, and that matters more than getting
// it exactly right: an over-full committed set costs skipped tracks and, at
// worst, recommendations instead of the playlist, while an empty one costs a
// replay. The walk falling through to recommendations is what keeps a bad seed
// from ever being fatal.
func (d *Dispatcher) seedCommittedFromHistory(ctx context.Context, playlist []Track) {
	inPlaylist := make(map[string]bool, len(playlist))
	for i := range playlist {
		inPlaylist[playlist[i].ID] = true
	}

	seeded := 0

	played, err := d.spotify.GetRecentlyPlayedTrackIDs(ctx, playHistoryLookback)
	if err != nil {
		d.logger.Info("Could not read Spotify's play history, so the playlist starts from what is playing",
			zap.Error(err))
	}

	for _, trackID := range played {
		if !inPlaylist[trackID] {
			// Played from somewhere else entirely, so it says nothing about
			// where we are in this playlist.
			continue
		}

		d.committed.commit(trackID, commitReasonHistory, true)
		seeded++
	}

	// Whatever is playing right now has plainly been used up, history or not.
	// Without this the very first push can offer the track already playing.
	if currentTrackID, currentErr := d.spotify.GetCurrentTrackID(ctx); currentErr == nil && inPlaylist[currentTrackID] {
		d.committed.commit(currentTrackID, commitReasonHistory, true)
		seeded++
	}

	d.logger.Info("Seeded the playlist cursor from what has already played",
		zap.Int("tracksSeeded", seeded),
		zap.Int("playlistTracks", len(playlist)),
		zap.Int("cursor", playlistCursor(playlist, d.committed.walked())))
}
