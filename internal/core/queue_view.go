package core

import (
	"context"
	"errors"
	"sync"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
)

// committedCacheTTL is how long the committed head is reused between
// publications.
//
// Voting changes only the pending tail, so republishing on every vote would
// otherwise call Spotify twice per vote. The cost of the cache is that an ETA
// can be this far out of date, which is well inside the rounding the UI shows.
const committedCacheTTL = 3 * time.Second

// CommittedEntry is a track already handed to Spotify's queue.
//
// It is shown so people can see the whole of what is coming, but it carries no
// controls: Spotify's queue is append-only, so a committed track cannot be
// reordered or removed. It can only be skipped once it starts playing.
type CommittedEntry struct {
	Track Track
	// RequestedBy is the display name of whoever asked, empty when unknown.
	RequestedBy string
	// PlaysIn is the estimated wait until this track starts.
	PlaysIn time.Duration
}

// QueueView is what the room shows: an immovable committed head followed by the
// pending tail that voting and removal act on.
type QueueView struct {
	Committed []CommittedEntry
	Pending   []PendingEntry
	// PendingStartsIn is the estimated wait before the first pending entry
	// plays, which is everything committed plus the current track's remainder.
	PendingStartsIn time.Duration
}

// queueState holds the queue observer and the cached committed head.
type queueState struct {
	mu sync.RWMutex
	// observer is nil when nothing wants queue updates.
	observer func(*QueueView)

	committed []CommittedEntry
	startsIn  time.Duration
	fetchedAt time.Time
}

// SetQueueObserver registers a callback invoked whenever the queue changes.
// Passing nil disables publication.
//
// Like SetNowPlayingObserver, this is deliberately not part of chat.Frontend:
// a queue needs a panel to render into, so a mandatory interface method would
// put dead code in any frontend without one, including the test fake.
func (d *Dispatcher) SetQueueObserver(observer func(*QueueView)) {
	d.queue.mu.Lock()
	defer d.queue.mu.Unlock()

	d.queue.observer = observer
}

// queueObserver returns the registered observer, if any.
func (d *Dispatcher) queueObserver() func(*QueueView) {
	d.queue.mu.RLock()
	defer d.queue.mu.RUnlock()

	return d.queue.observer
}

// publishQueue sends the current queue to the observer. Unlike now-playing this
// always publishes rather than diffing, because every caller has just made a
// change the room is waiting to see.
func (d *Dispatcher) publishQueue(ctx context.Context) {
	// Every queue change is a possible taste change: a vote, a request, a song
	// leaving for Spotify.
	defer d.publishTaste(ctx)

	observer := d.queueObserver()
	if observer == nil {
		return
	}

	view := d.QueueSnapshot(ctx)
	if d.QuizOn() {
		// The songs handed to Spotify are the song quiz's coming rounds.
		view.Committed = nil
	}

	observer(view)
}

// QueueSnapshot builds the current queue view.
func (d *Dispatcher) QueueSnapshot(ctx context.Context) *QueueView {
	committed, startsIn := d.committedHead(ctx)

	return &QueueView{
		Committed:       committed,
		Pending:         d.pending.snapshot(),
		PendingStartsIn: startsIn,
	}
}

// committedHead returns what we have already handed to Spotify, plus the wait
// until the pending tail starts. Results are cached for committedCacheTTL.
//
// The head comes from the shadow queue, deliberately NOT from Spotify's queue
// endpoint. That endpoint reports everything Spotify thinks is coming, which
// mixes what we queued with its own autoplay and the rest of the playing
// context -- tracks nobody asked for, and which a request would displace
// anyway. Showing those would fill the panel with rows the room cannot act on
// and that are not really next.
func (d *Dispatcher) committedHead(ctx context.Context) ([]CommittedEntry, time.Duration) {
	if entries, startsIn, ok := d.cachedCommittedHead(); ok {
		return entries, startsIn
	}

	// A paused or stopped player reports no remaining time, which simply makes
	// the estimates start from zero.
	elapsed, err := d.spotify.GetCurrentTrackRemainingTime(ctx)
	if err != nil {
		d.logger.Debug("Could not read the current track's remaining time", zap.Error(err))

		elapsed = 0
	}

	queued := d.shadowQueueSnapshot()
	entries := make([]CommittedEntry, 0, len(queued))

	for i := range queued {
		entries = append(entries, CommittedEntry{
			Track: Track{
				ID:         queued[i].TrackID,
				Title:      queued[i].Title,
				Artist:     queued[i].Artist,
				ArtworkURL: queued[i].ArtworkURL,
				Duration:   queued[i].Duration,
			},
			RequestedBy: d.requesterFor(queued[i].TrackID),
			PlaysIn:     elapsed,
		})

		elapsed += queued[i].Duration
	}

	d.storeCommittedHead(entries, elapsed)

	return entries, elapsed
}

// cachedCommittedHead returns the cached head while it is still fresh.
func (d *Dispatcher) cachedCommittedHead() ([]CommittedEntry, time.Duration, bool) {
	d.queue.mu.RLock()
	defer d.queue.mu.RUnlock()

	if d.queue.fetchedAt.IsZero() || time.Since(d.queue.fetchedAt) > committedCacheTTL {
		return nil, 0, false
	}

	return d.queue.committed, d.queue.startsIn, true
}

// storeCommittedHead caches a freshly read head.
func (d *Dispatcher) storeCommittedHead(entries []CommittedEntry, startsIn time.Duration) {
	d.queue.mu.Lock()
	defer d.queue.mu.Unlock()

	d.queue.committed = entries
	d.queue.startsIn = startsIn
	d.queue.fetchedAt = time.Now()
}

// invalidateCommittedHead drops the cache so the next publication re-reads it.
// Called when something has just changed what Spotify holds.
func (d *Dispatcher) invalidateCommittedHead() {
	d.queue.mu.Lock()
	defer d.queue.mu.Unlock()

	d.queue.fetchedAt = time.Time{}
}

// VoteQueueEntry records a vote on a pending entry and republishes the queue.
// Any participant may vote; the reordering it causes is the point of the
// pending queue existing.
func (d *Dispatcher) VoteQueueEntry(ctx context.Context, entryID, userID string, direction int) error {
	if err := d.pending.vote(entryID, userID, direction); err != nil {
		return err
	}

	d.publishQueue(ctx)

	return nil
}

// RemoveQueueEntry drops a pending entry and republishes the queue. Callers are
// responsible for checking that the actor is an administrator.
//
// Only pending entries can go: a committed track is already with Spotify and
// returns ErrUnknownQueueEntry, which is the honest answer since it is no
// longer in the list being acted on.
//
// It takes the push lock, which is what makes that answer true. The filler reads
// the pending queue and then makes several Spotify calls before posting, so
// without this a removal landing inside that gap succeeded, reported success,
// and the track played anyway. Under the lock the two orderings are the only
// ones possible: the removal wins and the filler never sees the entry, or the
// push wins and the removal is correctly refused as already queued.
func (d *Dispatcher) RemoveQueueEntry(ctx context.Context, entryID string) error {
	d.pushMutex.Lock()
	defer d.pushMutex.Unlock()

	entry, err := d.pending.remove(entryID)
	if err != nil {
		return err
	}

	// The playlist still holds a copy, because that is where requests are
	// recorded. Without this the walk would reach it later and play the track an
	// administrator had just taken out — the removal looked final and was not.
	// It must not move the cursor: a request sits at the tail of the playlist, so
	// treating it as walked would abandon everything before it.
	d.committed.commit(entry.Track.ID, commitReasonRemoved, false)

	d.logger.Info("Removed a queued track",
		zap.String("trackID", entry.Track.ID),
		zap.String("title", entry.Track.Title))

	d.publishQueue(ctx)

	return nil
}

// SkipCurrentTrack advances playback. Callers are responsible for checking that
// the actor is an administrator.
func (d *Dispatcher) SkipCurrentTrack(ctx context.Context) error {
	// One skip at a time, so two administrators pressing together skip one
	// track rather than two.
	d.skipMutex.Lock()
	defer d.skipMutex.Unlock()

	// Put our next track in place first. Skipping with nothing of ours queued
	// hands the floor to Spotify's own autoplay, which would throw away
	// whatever the room voted to the front.
	//
	// Best effort, and the skip goes ahead either way. Whoever pressed the
	// button wants the song gone, and refusing would also hide the real reason
	// when the problem is something else — a missing device reports itself
	// through the skip, not through this.
	if !d.ensureNextTrackQueued(ctx) {
		d.logger.Warn("Skipping with nothing lined up: the room may fall quiet")
	}

	// What it moves on from, so the reconciliation after it can wait until
	// Spotify really has.
	skipped, _ := d.spotify.GetCurrentTrackID(ctx)

	if err := d.spotify.SkipCurrentTrack(ctx); err != nil {
		return err
	}

	// Reconcile immediately rather than waiting for the maintenance tick, so
	// the room's now-playing and queue follow the skip at once.
	d.reconcileAfterSkip(ctx, skipped)

	return nil
}

// reconcileAfterSkip brings the shadow queue and the published state back in
// line with what Spotify is now playing. skipped is the track it moved on
// from ("" when unknown): Spotify reports it for a moment after the skip, and
// reconciling against that left the new song in the room's queue as up next
// until the maintenance tick.
func (d *Dispatcher) reconcileAfterSkip(ctx context.Context, skipped string) {
	currentTrackID := d.awaitTrackChange(ctx, skipped)

	// Spotify's own queue when it can be read; our anchors when it cannot.
	if _, read := d.syncShadowQueue(ctx); !read {
		if currentTrackID == "" {
			// The regular maintenance tick will catch up.
			d.logger.Debug("Could not read the track after skipping")
		} else {
			d.reconcileShadowQueue(currentTrackID)
		}
	}

	// A skip changes when the next push is due, and the loop may be part-way
	// through an interval aimed at the track we just cut short. Skipping onto a
	// track shorter than that remaining interval would otherwise miss its push
	// altogether.
	d.wakeQueueManager("track skipped")

	d.invalidateCommittedHead()
	d.publishNowPlaying(ctx)
	d.publishQueue(ctx)
}

// pendingTracks returns the requested tracks in the order the room voted them
// into, for the queue filler to work through.
//
// Entries are not removed here. They leave the pending queue in promotePending,
// at the point Spotify accepts them, so whatever the filler does not need yet
// stays visible and votable.
func (d *Dispatcher) pendingTracks() []Track {
	return d.pending.tracks()
}

// promotePending moves a track out of the pending queue because it has just
// been handed to Spotify. It is a no-op for tracks that were never pending,
// which is the case for playlist and autodj filler.
func (d *Dispatcher) promotePending(ctx context.Context, trackID string) {
	entry := d.pending.promote(trackID)
	if entry == nil {
		return
	}

	// Its supporters are settled now; the taste map keeps them.
	d.recordTaste(entry, time.Now())

	d.logger.Debug("Queued a requested track",
		zap.String("trackID", trackID),
		zap.String("requestedBy", entry.RequestedBy),
		zap.Int("score", entry.Score))

	d.invalidateCommittedHead()
	d.publishQueue(ctx)
}

// settlePlayingRequest takes a request out of the room's queue once Spotify is
// playing it without having been handed it.
//
// A request is appended to the playlist, and Spotify plays the playlist on
// its own whenever nothing was queued: a request that lands right after the
// playing track is reached that way, before the push lead comes around. It
// used to stay pending regardless, was handed to Spotify at the end of the
// song and played a second time, and while it sat there the queue was never
// empty, so the autodj never stepped in.
func (d *Dispatcher) settlePlayingRequest(ctx context.Context, currentTrackID string) {
	if currentTrackID == "" {
		return
	}

	if _, waiting := d.pending.entryIDForTrack(currentTrackID); !waiting {
		return
	}

	d.committed.commit(currentTrackID, commitReasonReached, false)
	d.promotePending(ctx, currentTrackID)

	d.logger.Info("A requested track started through the playlist; it is no longer waiting",
		zap.String("trackID", currentTrackID))
}

// settledPlayingTrack reads what Spotify is playing and settles it when it is a
// waiting request Spotify reached on its own (settlePlayingRequest). It returns
// "" when nothing is playing or the player cannot be read. Settling comes first
// so that the walk, given the result, sees a reached request as the room's
// rather than as a song started outside the bot (followPlayingTrack).
func (d *Dispatcher) settledPlayingTrack(ctx context.Context) string {
	playing, err := d.spotify.GetCurrentTrackID(ctx)
	if err != nil {
		return ""
	}

	d.settlePlayingRequest(ctx, playing)

	return playing
}

// enqueueRequest records an accepted request in the pending queue so that the
// room can see it, vote on it and reorder it.
//
// The caller still appends the track to the playlist, which is what keeps
// deduplication, play history and playlist position working. The returned entry
// lets a caller whose playlist write then fails withdraw it again; it is nil
// when the track could not be resolved.
func (d *Dispatcher) enqueueRequest(ctx context.Context, track *Track, requestedBy, requesterID string) *PendingEntry {
	if track == nil {
		return nil
	}

	entry := d.pending.add(track, requestedBy, requesterID)

	// Votes cast while the song was still waiting on confirmation or approval
	// land before anyone sees the row, so the queue is already in the right
	// order rather than visibly rearranging itself a moment later.
	d.applyBufferedVotes(entry)

	d.publishQueue(ctx)

	return entry
}

// withdrawRequest removes an entry that never reached the playlist.
func (d *Dispatcher) withdrawRequest(ctx context.Context, entry *PendingEntry) {
	if entry == nil {
		return
	}

	if _, err := d.pending.remove(entry.ID); err != nil {
		return
	}

	d.publishQueue(ctx)
}

// resolveTrack returns the full track for an ID, preferring the candidates the
// disambiguation step already fetched over a fresh API call.
//
// It returns nil when the details cannot be had, and callers refuse the request
// at that point. This used to be documented as costing "a queue row rather than
// the request itself", on the reasoning that the track was appended to the
// playlist and so would still play. It would not: with no pending entry it was
// invisible, unvotable, unremovable, and the walk skips it once it is committed
// — while the dedup claim it held meant nobody could ask for it again. Refusing
// is both honest and recoverable.
func (d *Dispatcher) resolveTrack(ctx context.Context, msgCtx *MessageContext, trackID string) *Track {
	if msgCtx != nil {
		for i := range msgCtx.Candidates {
			if msgCtx.Candidates[i].ID == trackID {
				return &msgCtx.Candidates[i]
			}
		}
	}

	track, err := d.spotify.GetTrack(ctx, trackID)
	if err != nil {
		d.logger.Warn("Could not read track details for the queue",
			zap.String("trackID", trackID),
			zap.Error(err))

		return nil
	}

	return track
}

// ensureNextTrackQueued hands Spotify something to play after the current
// track, and reports whether anything of ours will.
//
// It asks the same question the management loop asks — requests first, then the
// playlist walk — rather than reading only the pending queue. Reading only
// pending meant an empty room queue counted as "nothing to play" even with a
// playlist full of unplayed songs, so a skip handed the floor to Spotify, and
// at the end of the playing context that is not autoplay but silence.
//
// "Is something of ours already queued?" goes through ownsWhatPlaysNext rather
// than reading the shadow queue's size, because the size alone is wrong for a
// window of up to a maintenance tick. The loop hands Spotify the next track
// seconds before the current one ends; when it starts playing, its entry sits
// in the shadow queue until something reconciles. A skip in that window saw a
// non-empty queue, concluded it already owned what played next, queued nothing
// — and skipped into whatever Spotify had, which is not what the room is
// looking at in the queue panel. ownsWhatPlaysNext reconciles first, so the
// question is answered about what is actually still waiting.
func (d *Dispatcher) ensureNextTrackQueued(ctx context.Context) bool {
	// The same lock the management loop pushes under. Without it both can read
	// an empty shadow queue and both post, and Spotify's append-only queue then
	// plays the track twice with no way to take either back.
	d.pushMutex.Lock()
	defer d.pushMutex.Unlock()

	if d.ownsWhatPlaysNext(ctx) {
		// Already ours, and Spotify's queue is append-only, so adding more
		// would only push the room's choice further away.
		return true
	}

	// The song quiz's next round is the AI DJ's pick, never a request.
	if d.QuizOn() {
		return d.queueRecommendationLocked(ctx)
	}

	// The same rules as the loop's own push: a track Spotify refused during
	// this song is passed over, and a refusal counts against the track. And a
	// playlist song somebody started by hand before pressing skip counts, so
	// the skip carries on after it.
	playing := d.settledPlayingTrack(ctx)

	candidates, source, err := d.nextCandidates(ctx, playing)
	if err != nil {
		d.logger.Warn("Could not work out what to play after a skip", zap.Error(err))

		return false
	}

	if len(candidates) == 0 {
		// Nothing requested and the playlist spent, which is exactly what the
		// autodj is for. Reached directly rather than through the approval
		// prompt: see queueRecommendationLocked.
		return d.queueRecommendationLocked(ctx)
	}

	// A track the account cannot play is given up on and the next one tried,
	// down to the autodj, so a skip never lands on silence because of one.
	for range maxUnplayableTries {
		next := d.firstUnrefused(candidates, playing)
		if next == nil {
			d.logger.Warn("Every candidate was refused during this song: skipping with nothing lined up")

			return false
		}

		// Recorded as used up on success, exactly as the loop's own push does.
		// Without that the walk would offer the same song again later.
		err := d.pushCandidateLocked(ctx, next, source, playing)
		if err == nil {
			return true
		}

		if !errors.Is(err, ErrUnplayable) {
			d.logger.Warn("Could not queue the next track before skipping",
				zap.String("trackID", next.ID),
				zap.Error(err))

			return false
		}

		candidates = withoutTrack(candidates, next.ID)
		if len(candidates) == 0 {
			return d.queueRecommendationLocked(ctx)
		}
	}

	return false
}

// maxUnplayableTries bounds how many unplayable tracks one push passes over.
const maxUnplayableTries = 5

// withoutTrack is the tracks without the one given.
func withoutTrack(tracks []Track, trackID string) []Track {
	out := make([]Track, 0, len(tracks))
	for i := range tracks {
		if tracks[i].ID != trackID {
			out = append(out, tracks[i])
		}
	}

	return out
}

// releaseRequest lets a track be asked for again, because the request for it
// came to nothing or the track has played.
//
// Reserve and release are a pair. Reserve is what stops two people's requests
// for the same track both getting through an approval round trip, so anything
// that abandons a request has to give the claim back — otherwise a track
// somebody was refused, or that failed to reach the playlist, is unrequestable
// for the rest of the night with nothing to show why. A track that has
// finished playing gives its claim back too (followPlayingClaim).
func (d *Dispatcher) releaseRequest(trackID string) {
	if trackID == "" {
		return
	}

	d.dedup.Remove(trackID)

	d.logger.Debug("Released a claimed track, so it can be asked for again",
		zap.String("trackID", trackID))
}

// claimRequest claims a track for a request and reports whether it may go
// ahead, telling the requester why not when it may not. Refused while the
// track is waiting, queued or playing, and for a guest while it played less
// than --committed-track-max-age-hours ago; an admin need not wait. Claimed,
// not merely checked: between asking and recording lies an approval round
// trip, and two people asking for the same track both got through that gap.
func (d *Dispatcher) claimRequest(ctx context.Context, msgCtx *MessageContext, msg *chat.Message, trackID string) bool {
	if wait := d.requestAgainWait(trackID); wait > 0 && !d.isUserAdmin(ctx, msg) {
		d.reactPlayedRecently(ctx, msgCtx, msg, wait)

		return false
	}

	if !d.dedup.Reserve(trackID) {
		d.reactDuplicate(ctx, msgCtx, msg)

		return false
	}

	return true
}

// requestAgainWait is how long until a guest may ask again for a track that
// has played, 0 when they may now.
func (d *Dispatcher) requestAgainWait(trackID string) time.Duration {
	at, played := d.committed.committedAt(trackID)
	if !played {
		return 0
	}

	cooldown := time.Duration(d.config.App.CommittedTrackMaxAgeHours * float64(time.Hour))

	return max(0, time.Until(at.Add(cooldown)))
}

// playingClaim is the track last seen playing.
type playingClaim struct {
	mu      sync.Mutex
	trackID string
}

// followPlayingClaim keeps the dedup store to what is waiting, queued or
// playing: the playing track is claimed, and the one before it goes back once
// another has started, unless it is waiting or queued again. So a guest can
// ask for a song the night already had once it has played, and not while it
// plays. Called from the now-playing poll and the maintenance tick alike; a
// track change is acted on once.
func (d *Dispatcher) followPlayingClaim(currentTrackID string) {
	if currentTrackID == "" || d.dedup == nil {
		return
	}

	d.playingClaim.mu.Lock()
	previous := d.playingClaim.trackID
	d.playingClaim.trackID = currentTrackID
	d.playingClaim.mu.Unlock()

	if previous == currentTrackID {
		return
	}

	d.dedup.Add(currentTrackID)

	if previous == "" || d.stillInFlight(previous) {
		return
	}

	d.releaseRequest(previous)
}

// stillInFlight reports whether a track is waiting in the room's queue or
// handed to Spotify and not played yet.
func (d *Dispatcher) stillInFlight(trackID string) bool {
	if _, waiting := d.pending.entryIDForTrack(trackID); waiting {
		return true
	}

	queued := d.shadowQueueSnapshot()
	for i := range queued {
		if queued[i].TrackID == trackID {
			return true
		}
	}

	return false
}

// PlayQueueEntryNext hands a waiting entry to Spotify straight away, so that it
// plays as soon as the current track ends. Callers are responsible for checking
// that the actor is an administrator.
//
// This is the deliberate, button-shaped twin of a "prio:" chat request. It needs
// no language model, so where the chat route depends on a model call succeeding,
// this one cannot silently decline.
//
// "Next" is as literal as Spotify allows. Its queue is append-only, so if we
// have already handed over a track this one goes behind it — the room's queue
// then shows it second in the locked zone, which is the honest answer and
// visibly so. Skipping to make it truly next would throw away a track the room
// is already expecting, so that is left to the administrator's own judgement and
// the skip control.
func (d *Dispatcher) PlayQueueEntryNext(ctx context.Context, entryID string) error {
	// The same lock the filler and the skip path push under: without it this
	// could post between the filler choosing a track and posting it, and
	// Spotify's queue is append-only, so the extra track could not be taken back.
	d.pushMutex.Lock()
	defer d.pushMutex.Unlock()

	entry, waiting := d.pending.entry(entryID)
	if !waiting {
		// Already with Spotify, or already removed. Either way it is no longer
		// in the list being acted on.
		return ErrUnknownQueueEntry
	}

	track := entry.Track

	if err := d.queueToSpotifyLocked(ctx, &track, sourcePriority); err != nil {
		return err
	}

	// Out of the walk's reach, and without moving the cursor: this sits at the
	// tail of the playlist like any other request, so counting it as walked
	// would abandon everything before it.
	d.committed.commit(track.ID, commitReasonQueued, false)

	d.logger.Info("An administrator pushed a track to play next",
		zap.String("entryID", entryID),
		zap.String("trackID", track.ID),
		zap.String("title", track.Title),
		zap.String("requestedBy", entry.RequestedBy))

	return nil
}

// queueOneRecommendationLocked asks the autodj for one track and hands it to
// Spotify. A track the account cannot play comes back as ErrUnplayable,
// recorded so it is not picked again.
func (d *Dispatcher) queueOneRecommendationLocked(ctx context.Context) (*Track, error) {
	trackID, _, _, err := d.spotify.GetRecommendedTrack(ctx, d.steering())
	if err != nil {
		d.logger.Warn("Could not find a track to fill the gap after a skip", zap.Error(err))

		return nil, err
	}

	track, err := d.spotify.GetTrack(ctx, trackID)
	if err != nil {
		d.logger.Warn("Could not read the details of a recommended track",
			zap.String("trackID", trackID),
			zap.Error(err))

		return nil, err
	}

	if err := d.queueToSpotifyLocked(ctx, track, sourceAutodj); err != nil {
		if errors.Is(err, ErrUnplayable) {
			d.committed.commit(trackID, commitReasonRefused, false)
		}
		d.logger.Warn("Could not queue a recommended track before skipping",
			zap.String("trackID", trackID),
			zap.Error(err))

		return nil, err
	}

	return track, nil
}

// queueRecommendationLocked asks for a track to fill a gap and hands it over.
// It must be called with pushMutex held.
//
// This is the autodj reached directly, without the approval prompt the queue
// loop uses. The loop can afford to ask because it works a minute ahead of the
// music; a skip cannot, because somebody is standing there having just pressed
// the button, and the gap they are filling is the one they created. Asking an
// administrator to approve the track that replaces the one they just skipped
// would be a round trip to confirm their own decision.
func (d *Dispatcher) queueRecommendationLocked(ctx context.Context) bool {
	// A pick the account cannot play is passed over for another.
	var track *Track
	for range maxUnplayableTries {
		picked, err := d.queueOneRecommendationLocked(ctx)
		if err == nil {
			track = picked
			break
		}
		if !errors.Is(err, ErrUnplayable) {
			return false
		}
	}
	if track == nil {
		return false
	}
	trackID := track.ID

	// Not walked: this did not come from the playlist, so it must not move the
	// cursor past anything still waiting there.
	d.committed.commit(trackID, commitReasonQueued, false)

	// Appended for the same reasons every other addition is: it is the record
	// of what the night played, it is what stops the track being requested as
	// though it were new, and the recommender seeds itself from the tail of
	// the playlist. Best effort — the track is already queued, so a failed
	// append costs history, not music.
	if err := d.spotify.AddToPlaylist(ctx, d.config.Spotify.PlaylistID, trackID); err != nil {
		d.logger.Warn("Queued a recommended track but could not add it to the playlist",
			zap.String("trackID", trackID),
			zap.Error(err))
	} else {
		d.dedup.Add(trackID)
	}

	d.logger.Info("Filled the gap after a skip with a recommendation",
		zap.String("trackID", trackID),
		zap.String("artist", track.Artist),
		zap.String("title", track.Title))

	return true
}
