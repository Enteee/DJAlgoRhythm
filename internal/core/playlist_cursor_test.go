package core

import (
	"context"
	"errors"
	"testing"
	"time"
)

// trackIDs renders a track slice as IDs, which is what every walk assertion
// here is really about.
func trackIDs(tracks []Track) []string {
	out := make([]string, 0, len(tracks))
	for i := range tracks {
		out = append(out, tracks[i].ID)
	}

	return out
}

// playlistOf builds a playlist in order.
func playlistOf(ids ...string) []Track {
	out := make([]Track, 0, len(ids))
	for _, id := range ids {
		out = append(out, *track(id, 3))
	}

	return out
}

func assertCandidates(t *testing.T, got []Track, want ...string) {
	t.Helper()

	ids := trackIDs(got)
	if len(ids) != len(want) {
		t.Fatalf("candidates = %v, want %v", ids, want)
	}

	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("candidates = %v, want %v", ids, want)
		}
	}
}

// newWalkTestDispatcher builds a dispatcher wired for the playlist walk.
func newWalkTestDispatcher(t *testing.T, spotify *spotifyStub) *Dispatcher {
	t.Helper()

	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.config.App.CommittedTrackMaxAgeHours = DefaultCommittedTrackMaxAgeHours
	dispatcher.config.App.QueuePushLeadSecs = DefaultQueuePushLeadSecs

	return dispatcher
}

// TestTheWalkStillOffersEarlierTracksAfterAVotedOnePlays is the defect that
// started this.
//
// The walk used to take its position from the index of whatever was playing.
// Requests are appended to the playlist, so the moment a voted-up request
// played, the position jumped to the tail and every unplayed track before it
// was abandoned — silently, because the walk then returned nothing and the
// duration gate held until the queue was genuinely short. The room was fed
// entirely by recommendations while the playlist sat there.
func TestTheWalkStillOffersEarlierTracksAfterAVotedOnePlays(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "p2", "p3", "requested")}
	dispatcher := newWalkTestDispatcher(t, spotify)

	// The request was accepted, appended to the playlist, voted to the front,
	// handed to Spotify, and is now playing.
	dispatcher.committed.commit("requested", commitReasonQueued, false)
	spotify.currentTrackID = "requested"

	assertCandidates(t, dispatcher.walkPlaylist(spotify.playlist), "p1", "p2", "p3")
}

// TestAQueuedRequestIsNotAlsoOfferedByTheWalk covers the gap the two sets exist
// to close.
//
// A request lives in the pending queue from the moment it is accepted and in
// the committed set from the moment it is queued, so between them they cover
// its whole life. Without that it would be in the running order twice: once as
// a pending entry and once as the playlist row it was appended as.
func TestAQueuedRequestIsNotAlsoOfferedByTheWalk(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "requested")}
	dispatcher := newWalkTestDispatcher(t, spotify)
	dispatcher.pending.add(track("requested", 3), "ana", "ana")

	assertCandidates(t, dispatcher.walkPlaylist(spotify.playlist), "p1")
}

// TestTwoChainedPriorityRequestsDoNotRewindThePlaylist covers the worst of the
// priority defects.
//
// Priority tracks used to be inserted at playlist position 0, and the walk
// anchored on the playing track — so once a priority track was playing the
// position was index 0 and the night restarted from index 1. A second priority
// request inside the same song made it permanent, because the resume song it
// recorded was itself a priority track.
func TestTwoChainedPriorityRequestsDoNotRewindThePlaylist(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "p2", "p3")}
	dispatcher := newWalkTestDispatcher(t, spotify)

	// The walk has got as far as p2.
	dispatcher.committed.commit("p1", commitReasonQueued, true)
	dispatcher.committed.commit("p2", commitReasonQueued, true)

	// Two priority requests, appended and committed, neither moving the cursor.
	for _, id := range []string{"prio-1", "prio-2"} {
		if err := dispatcher.spotify.AddToPlaylist(context.Background(), "playlist", id); err != nil {
			t.Fatalf("append %s: %v", id, err)
		}

		dispatcher.committed.commit(id, commitReasonQueued, false)
		spotify.currentTrackID = id

		assertCandidates(t, dispatcher.walkPlaylist(spotify.playlist), "p3")
	}
}

// TestAnUnreadablePlayerDoesNotMoveTheCursor is the other half of the priority
// defect: one failed read of the playing track used to erase a priority track's
// resume information, after which it was found at playlist index 0 and the
// playlist replayed from the top.
//
// The cursor is derived from our own commit history, so what the player is doing
// cannot move it at all.
func TestAnUnreadablePlayerDoesNotMoveTheCursor(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "p2", "p3")}
	dispatcher := newWalkTestDispatcher(t, spotify)
	dispatcher.committed.commit("p1", commitReasonQueued, true)

	readable := trackIDs(dispatcher.walkPlaylist(spotify.playlist))

	spotify.currentTrackErr = errors.New("nothing playing")
	spotify.currentTrackID = ""

	unreadable := trackIDs(dispatcher.walkPlaylist(spotify.playlist))

	if len(readable) != len(unreadable) || readable[0] != unreadable[0] {
		t.Fatalf("candidates changed when the player went quiet: %v then %v", readable, unreadable)
	}

	assertCandidates(t, dispatcher.walkPlaylist(spotify.playlist), "p2", "p3")
}

// TestAnAdminRemovedTrackIsNeverOfferedAgain closes the removal that was not
// final: the pending entry went, the appended playlist copy stayed, and the walk
// reached it later and played the track anyway.
func TestAnAdminRemovedTrackIsNeverOfferedAgain(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "unwanted")}
	dispatcher := newWalkTestDispatcher(t, spotify)

	entry := dispatcher.pending.add(track("unwanted", 3), "ana", "ana")

	if err := dispatcher.RemoveQueueEntry(context.Background(), entry.ID); err != nil {
		t.Fatalf("RemoveQueueEntry: %v", err)
	}

	assertCandidates(t, dispatcher.walkPlaylist(spotify.playlist), "p1")
}

// TestRemovingATrackDoesNotAbandonThePlaylist guards the flag on that removal.
//
// A request sits at the tail of the playlist. If a removal were recorded as
// walked, the cursor would jump to the tail and everything before it would be
// skipped — turning one removal into an abandoned playlist.
func TestRemovingATrackDoesNotAbandonThePlaylist(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("p1", "p2", "unwanted")}
	dispatcher := newWalkTestDispatcher(t, spotify)

	entry := dispatcher.pending.add(track("unwanted", 3), "ana", "ana")
	if err := dispatcher.RemoveQueueEntry(context.Background(), entry.ID); err != nil {
		t.Fatalf("RemoveQueueEntry: %v", err)
	}

	assertCandidates(t, dispatcher.walkPlaylist(spotify.playlist), "p1", "p2")
}

// TestAnExhaustedWalkOffersNothingRatherThanFailing covers the defect that made
// the bot permanently mute.
//
// An unresolvable position used to be returned as an *error*, and queue
// management returned on it before reaching the recommendation path. An empty
// playlist, or playback that had drifted onto something else, meant nothing was
// ever queued again — a fresh install could not start at all.
func TestAnExhaustedWalkOffersNothingRatherThanFailing(t *testing.T) {
	for name, playlist := range map[string][]Track{
		"an empty playlist":        {},
		"every track used up":      playlistOf("p1"),
		"playing something else":   playlistOf("p1"),
		"a playlist of only a nil": nil,
	} {
		t.Run(name, func(t *testing.T) {
			spotify := &spotifyStub{playlist: playlist, currentTrackID: "something-off-playlist"}
			dispatcher := newWalkTestDispatcher(t, spotify)

			for i := range playlist {
				dispatcher.committed.commit(playlist[i].ID, commitReasonQueued, true)
			}

			candidates, source, err := dispatcher.nextCandidates(context.Background())
			if err != nil {
				t.Fatalf("nextCandidates returned an error, which stops the bot reaching autodj: %v", err)
			}

			if len(candidates) != 0 {
				t.Fatalf("candidates = %v, want none so autodj is reached", trackIDs(candidates))
			}

			if source != sourceWalk {
				t.Fatalf("source = %q, want %q", source, sourceWalk)
			}
		})
	}
}

// TestOnlyThePlaylistReadCanStillFail keeps the one remaining failure honest: we
// cannot see the playlist, so we cannot tell what has played, so pushing nothing
// is right.
func TestOnlyThePlaylistReadCanStillFail(t *testing.T) {
	spotify := &spotifyStub{playlistErr: errors.New("spotify is down")}
	dispatcher := newWalkTestDispatcher(t, spotify)

	if _, _, err := dispatcher.nextCandidates(context.Background()); err == nil {
		t.Fatal("a failed playlist read was not reported")
	}
}

// TestTheCursorTakesTheFurthestTrackNotTheFirst is what makes the cursor
// monotone, and monotonicity is what every replay defect violated.
func TestTheCursorTakesTheFurthestTrackNotTheFirst(t *testing.T) {
	playlist := playlistOf("p1", "p2", "p3", "p4")

	committed := newCommittedTracks()
	committed.commit("p3", commitReasonQueued, true)
	committed.commit("p1", commitReasonQueued, true)

	if got := playlistCursor(playlist, committed.walked()); got != 2 {
		t.Fatalf("cursor = %d, want 2 (the furthest walked track, not the first)", got)
	}
}

// TestADuplicateInThePlaylistAnchorsOnTheLaterCopy covers a case first-match
// indexing gets wrong on its own: Spotify serves the same recording under
// several IDs, and a playlist may hold one ID twice.
func TestADuplicateInThePlaylistAnchorsOnTheLaterCopy(t *testing.T) {
	playlist := playlistOf("p1", "dup", "p2", "dup", "p3")

	committed := newCommittedTracks()
	committed.commit("dup", commitReasonQueued, true)

	if got := playlistCursor(playlist, committed.walked()); got != 3 {
		t.Fatalf("cursor = %d, want 3 (the later copy, so nothing replays)", got)
	}
}

// TestACursorTrackRemovedFromThePlaylistCostsNothing covers somebody deleting
// tracks in the Spotify app. A single stored cursor ID would be unresolvable;
// the derived one simply falls back to the next furthest commit.
func TestACursorTrackRemovedFromThePlaylistCostsNothing(t *testing.T) {
	committed := newCommittedTracks()
	committed.commit("p1", commitReasonQueued, true)
	committed.commit("p2", commitReasonQueued, true)

	// p2, which was the cursor, has been deleted from the playlist.
	playlist := playlistOf("p1", "p3", "p4")

	if got := playlistCursor(playlist, committed.walked()); got != 0 {
		t.Fatalf("cursor = %d, want 0 (fall back to p1, not to the top)", got)
	}

	assertCandidatesFrom(t, playlist, committed, "p3", "p4")
}

func assertCandidatesFrom(t *testing.T, playlist []Track, committed *committedTracks, want ...string) {
	t.Helper()

	assertCandidates(t, walkCandidates(playlist, committed, nil, maxTracksToFetch), want...)
}

// TestOnlyAWalkedCommitMovesTheCursor is the invariant the source labels exist
// for. A request, a priority track and a removal are all appended to the tail;
// if any of them counted as walked, the cursor would jump there.
func TestOnlyAWalkedCommitMovesTheCursor(t *testing.T) {
	playlist := playlistOf("p1", "p2", "requested")

	committed := newCommittedTracks()
	committed.commit("requested", commitReasonQueued, false)

	if got := playlistCursor(playlist, committed.walked()); got != -1 {
		t.Fatalf("cursor = %d, want -1: a request must not move it", got)
	}

	assertCandidatesFrom(t, playlist, committed, "p1", "p2")
}

// TestCommittedTracksComeRoundAgainEventually covers the venue that leaves this
// running for longer than a party. Without eviction the walk eventually has
// nothing left for ever and the room is on recommendations permanently.
func TestCommittedTracksComeRoundAgainEventually(t *testing.T) {
	spotify := &spotifyStub{playlist: playlistOf("old", "playing", "queued")}
	dispatcher := newWalkTestDispatcher(t, spotify)

	for _, id := range []string{"old", "playing", "queued"} {
		dispatcher.committed.commit(id, commitReasonQueued, true)
	}

	// Backdate everything past the ceiling.
	dispatcher.committed.mu.Lock()
	for id, record := range dispatcher.committed.seen {
		record.at = time.Now().Add(-time.Duration((DefaultCommittedTrackMaxAgeHours + 1) * float64(time.Hour)))
		dispatcher.committed.seen[id] = record
	}
	dispatcher.committed.mu.Unlock()

	// "queued" is still with Spotify and "playing" is playing, so neither may be
	// forgotten however old the record is: the walk would offer them again.
	dispatcher.addToShadowQueue(track("queued", 3), sourceWalk, "playing")
	dispatcher.sweepCommittedTracks("playing")

	if dispatcher.committed.has("old") {
		t.Fatal("an old committed track was never forgotten, so the playlist can never come round")
	}

	for _, id := range []string{"playing", "queued"} {
		if !dispatcher.committed.has(id) {
			t.Fatalf("%q was forgotten while still in play, so the walk can offer it again", id)
		}
	}
}

// TestAnUnreadablePlayerSweepsNothing is the guard the priority registry got
// wrong: it treated an unreadable player as "nothing is playing, clean up
// freely". Not knowing what is playing is a reason to do nothing.
func TestAnUnreadablePlayerSweepsNothing(t *testing.T) {
	dispatcher := newWalkTestDispatcher(t, &spotifyStub{})
	dispatcher.committed.commit("old", commitReasonQueued, true)

	dispatcher.committed.mu.Lock()
	dispatcher.committed.seen["old"] = commitRecord{at: time.Time{}, walked: true}
	dispatcher.committed.mu.Unlock()

	dispatcher.sweepCommittedTracks("")

	if !dispatcher.committed.has("old") {
		t.Fatal("swept with no readable player, which is exactly when we know least")
	}
}

// TestARestartLearnsWhatAlreadyPlayed covers cold start. Nothing is persisted,
// so Spotify's play history is the only bearing a fresh process has.
func TestARestartLearnsWhatAlreadyPlayed(t *testing.T) {
	spotify := &spotifyStub{
		playlist:       playlistOf("p1", "p2", "p3", "p4"),
		recentlyPlayed: []string{"p2", "p1", "played-somewhere-else"},
		currentTrackID: "p2",
	}
	dispatcher := newWalkTestDispatcher(t, spotify)
	dispatcher.dedup = newDedupRecorder()

	if err := dispatcher.loadPlaylistSnapshot(context.Background()); err != nil {
		t.Fatalf("loadPlaylistSnapshot: %v", err)
	}

	// p1 and p2 have played, so the night resumes at p3 rather than replaying.
	assertCandidates(t, dispatcher.walkPlaylist(spotify.playlist), "p3", "p4")

	// A track played from somewhere else says nothing about this playlist.
	if dispatcher.committed.has("played-somewhere-else") {
		t.Fatal("history from outside the playlist was treated as playlist progress")
	}
}

// TestARestartWithoutPlayHistoryFallsBackToWhatIsPlaying covers the token issued
// before the recently-played scope was requested. Failing to read history must
// cost accuracy, never the ability to start.
func TestARestartWithoutPlayHistoryFallsBackToWhatIsPlaying(t *testing.T) {
	spotify := &spotifyStub{
		playlist:          playlistOf("p1", "p2", "p3"),
		recentlyPlayedErr: errors.New("insufficient client scope"),
		currentTrackID:    "p2",
	}
	dispatcher := newWalkTestDispatcher(t, spotify)
	dispatcher.dedup = newDedupRecorder()

	if err := dispatcher.loadPlaylistSnapshot(context.Background()); err != nil {
		t.Fatalf("loadPlaylistSnapshot: %v", err)
	}

	// Anchoring once on the playing track is sound; it was re-deriving the
	// position from it for ever that was the defect.
	assertCandidates(t, dispatcher.walkPlaylist(spotify.playlist), "p3")
}

// dedupRecorder is the smallest DedupStore the walk tests need: they only care
// that loading the playlist snapshot does not panic on a nil store.
type dedupRecorder struct {
	seen map[string]bool
}

func newDedupRecorder() *dedupRecorder {
	return &dedupRecorder{seen: make(map[string]bool)}
}

func (d *dedupRecorder) Has(trackID string) bool { return d.seen[trackID] }

func (d *dedupRecorder) Reserve(trackID string) bool {
	if d.seen[trackID] {
		return false
	}

	d.seen[trackID] = true

	return true
}

func (d *dedupRecorder) Add(trackID string)    { d.seen[trackID] = true }
func (d *dedupRecorder) Remove(trackID string) { delete(d.seen, trackID) }
func (d *dedupRecorder) Size() int             { return len(d.seen) }
func (d *dedupRecorder) Clear()                { d.seen = make(map[string]bool) }

func (d *dedupRecorder) Load(trackIDs []string) {
	for _, trackID := range trackIDs {
		d.seen[trackID] = true
	}
}

// TestPushingARequestDoesNotMoveTheCursor drives the real push path, which is
// where the walked flag is actually decided.
//
// Asserting it on committedTracks alone would not catch pushNextTrackLocked
// marking everything as walked — and that single boolean is the difference
// between the playlist carrying on and being abandoned at its tail.
func TestPushingARequestDoesNotMoveTheCursor(t *testing.T) {
	for _, tc := range []struct {
		source     string
		want       []string
		wantCursor int
	}{
		{source: sourceRequest, want: []string{"p1", "p2"}, wantCursor: -1},
		{source: sourcePriority, want: []string{"p1", "p2"}, wantCursor: -1},
		{source: sourceWalk, want: nil, wantCursor: 2},
	} {
		t.Run(tc.source, func(t *testing.T) {
			spotify := &spotifyStub{
				playlist:  playlistOf("p1", "p2", "pushed"),
				remaining: time.Second,
			}
			dispatcher := newWalkTestDispatcher(t, spotify)

			dispatcher.pushMutex.Lock()
			dispatcher.pushNextTrackLocked(context.Background(), track("pushed", 3), tc.source, "")
			dispatcher.pushMutex.Unlock()

			if len(spotify.queued) != 1 {
				t.Fatalf("queued %v, want the track handed over once", spotify.queued)
			}

			if got := playlistCursor(spotify.playlist, dispatcher.committed.walked()); got != tc.wantCursor {
				t.Fatalf("cursor after a %s push = %d, want %d", tc.source, got, tc.wantCursor)
			}

			assertCandidates(t, dispatcher.walkPlaylist(spotify.playlist), tc.want...)
		})
	}
}
