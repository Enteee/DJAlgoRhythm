package core

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/store"
)

// newQueueTestDispatcher builds the smallest dispatcher the queue view needs.
//
// NewDispatcher wants a frontend, an LLM and a config this feature never
// touches, so the struct is built directly rather than stubbing all of that.
func newQueueTestDispatcher(t *testing.T, spotify SpotifyClient) *Dispatcher {
	t.Helper()

	return &Dispatcher{
		// A zero config is enough: the playlist ID is only read on the fallback
		// path, which these tests reach to prove it is the fallback.
		config:     &Config{},
		logger:     zap.NewNop(),
		spotify:    spotify,
		pending:    newPendingQueue(),
		requesters: newRequesterCache(),
		committed:  newCommittedTracks(),
		dedup:      store.NewDedupStore(100, 0.001),
		// Buffered by one, as in production. A nil channel would make every
		// wake-up fall through its select's default and vanish silently, which
		// is exactly the bug these tests are here to catch.
		queueManagementWakeup: make(chan struct{}, 1),
		queueManagementFlows:  make(map[string]*QueueManagementFlow),
		trackMessages:         newTrackMessageCache(),
		votesBeforeQueued:     newBufferedVoteCache(),
		// A stub that never moves on must not hold a skip for seconds.
		trackChangePoll: time.Millisecond,
	}
}

func TestQueueSnapshotEstimatesWaitsAcrossBothZones(t *testing.T) {
	const remaining = 30 * time.Second

	dispatcher := newQueueTestDispatcher(t, &spotifyStub{remaining: remaining})

	// Committed means "we handed it to Spotify", which is what the shadow queue
	// records.
	dispatcher.addToShadowQueue(track("committed-1", 3), sourceWalk, "")
	dispatcher.addToShadowQueue(track("committed-2", 4), sourceWalk, "")
	dispatcher.rememberRequester("committed-1", "ana", "u_ana")
	dispatcher.pending.add(track("pending-1", 2), "ben", "ben")

	view := dispatcher.QueueSnapshot(context.Background())

	if len(view.Committed) != 2 {
		t.Fatalf("committed entries = %d, want 2", len(view.Committed))
	}

	// The first committed track starts when the playing one ends; the second
	// waits for the first as well.
	if view.Committed[0].PlaysIn != remaining {
		t.Fatalf("first committed PlaysIn = %v, want %v", view.Committed[0].PlaysIn, remaining)
	}

	if want := remaining + 3*time.Minute; view.Committed[1].PlaysIn != want {
		t.Fatalf("second committed PlaysIn = %v, want %v", view.Committed[1].PlaysIn, want)
	}

	// The pending tail starts after everything committed.
	if want := remaining + 7*time.Minute; view.PendingStartsIn != want {
		t.Fatalf("PendingStartsIn = %v, want %v", view.PendingStartsIn, want)
	}

	if view.Committed[0].RequestedBy != "ana" {
		t.Fatalf("committed requester = %q, want ana", view.Committed[0].RequestedBy)
	}

	if len(view.Pending) != 1 || view.Pending[0].RequestedBy != "ben" {
		t.Fatalf("pending = %+v, want one entry requested by ben", view.Pending)
	}
}

func TestQueueSnapshotSurvivesAStoppedPlayer(t *testing.T) {
	spotify := &spotifyStub{remainingErr: errors.New("nothing is playing")}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.pending.add(track("pending-1", 2), "ben", "ben")

	view := dispatcher.QueueSnapshot(context.Background())

	// A paused player costs the estimates, not the list.
	if len(view.Pending) != 1 {
		t.Fatalf("pending entries = %d, want 1", len(view.Pending))
	}

	if view.PendingStartsIn != 0 {
		t.Fatalf("PendingStartsIn = %v, want 0 for a stopped player", view.PendingStartsIn)
	}
}

func TestQueueSnapshotCachesTheCommittedHead(t *testing.T) {
	spotify := &spotifyStub{}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.addToShadowQueue(track("committed-1", 3), sourceWalk, "")

	for range 5 {
		dispatcher.QueueSnapshot(context.Background())
	}

	// Voting republishes the whole queue, so without this cache every vote
	// would cost a Spotify round trip.
	if spotify.remainingReads != 1 {
		t.Fatalf("Spotify reads = %d, want 1", spotify.remainingReads)
	}

	dispatcher.invalidateCommittedHead()
	dispatcher.QueueSnapshot(context.Background())

	if spotify.remainingReads != 2 {
		t.Fatalf("Spotify reads after invalidation = %d, want 2", spotify.remainingReads)
	}
}

func TestVoteQueueEntryPublishesTheNewOrder(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dispatcher.pending.add(track("a", 3), "ana", "ana")
	entryB := dispatcher.pending.add(track("b", 3), "ben", "ben")

	var published []*QueueView

	dispatcher.SetQueueObserver(func(view *QueueView) {
		published = append(published, view)
	})

	if err := dispatcher.VoteQueueEntry(context.Background(), entryB.ID, "u1", VoteUp); err != nil {
		t.Fatalf("VoteQueueEntry: %v", err)
	}

	if len(published) != 1 {
		t.Fatalf("published %d views, want 1", len(published))
	}

	if got := ids(published[0].Pending); len(got) != 2 || got[0] != "b" {
		t.Fatalf("published order = %v, want b first", got)
	}
}

func TestVoteQueueEntryRejectsCommittedAndUnknownEntries(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dispatcher.addToShadowQueue(track("committed-1", 3), sourceWalk, "")

	// A committed track is no longer in the list being acted on, so it looks
	// exactly like an unknown entry. This is the rule most likely to regress.
	err := dispatcher.VoteQueueEntry(context.Background(), "committed-1", "u1", VoteUp)
	if !errors.Is(err, ErrUnknownQueueEntry) {
		t.Fatalf("vote on a committed track = %v, want ErrUnknownQueueEntry", err)
	}

	if err := dispatcher.RemoveQueueEntry(context.Background(), "committed-1"); !errors.Is(err, ErrUnknownQueueEntry) {
		t.Fatalf("remove of a committed track = %v, want ErrUnknownQueueEntry", err)
	}
}

func TestRemoveQueueEntryDropsItFromPlayback(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	entry := dispatcher.pending.add(track("a", 3), "ana", "ana")
	dispatcher.pending.add(track("b", 3), "ben", "ben")

	if err := dispatcher.RemoveQueueEntry(context.Background(), entry.ID); err != nil {
		t.Fatalf("RemoveQueueEntry: %v", err)
	}

	// Gone from what the filler will queue, not merely hidden.
	tracks := dispatcher.pendingTracks()
	if len(tracks) != 1 || tracks[0].ID != "b" {
		t.Fatalf("remaining tracks = %v, want [b]", tracks)
	}
}

func TestPromotePendingPublishesAndFreesTheEntry(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dispatcher.pending.add(track("a", 3), "ana", "ana")

	var published int

	dispatcher.SetQueueObserver(func(_ *QueueView) { published++ })

	dispatcher.promotePending(context.Background(), "a")

	if published != 1 {
		t.Fatalf("published %d views, want 1", published)
	}

	if got := dispatcher.pendingTracks(); len(got) != 0 {
		t.Fatalf("pending after promotion = %v, want empty", got)
	}

	// A track that was never pending, such as playlist or autodj filler, is
	// simply not there to promote.
	dispatcher.promotePending(context.Background(), "never-requested")

	if published != 1 {
		t.Fatalf("promoting an unknown track published %d views, want 1", published)
	}
}

func TestEnqueueRequestWithdrawsCleanly(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})

	entry := dispatcher.enqueueRequest(context.Background(), track("a", 3), "ana", "ana")

	if entry == nil {
		t.Fatal("enqueueRequest returned nil for a resolved track")
	}

	// A playlist write that fails must not leave a phantom row in the room's
	// queue for a track that will never play.
	dispatcher.withdrawRequest(context.Background(), entry)

	if got := dispatcher.pendingTracks(); len(got) != 0 {
		t.Fatalf("pending after withdrawal = %v, want empty", got)
	}

	// An unresolved track costs a queue row, not the request.
	if dispatcher.enqueueRequest(context.Background(), nil, "ana", "ana") != nil {
		t.Fatal("enqueueRequest(nil) returned an entry")
	}
}

func TestSkipCurrentTrackSurfacesTheMissingDevice(t *testing.T) {
	spotify := &spotifyStub{skipErr: ErrNoActiveDevice}
	dispatcher := newQueueTestDispatcher(t, spotify)

	if err := dispatcher.SkipCurrentTrack(context.Background()); !errors.Is(err, ErrNoActiveDevice) {
		t.Fatalf("SkipCurrentTrack = %v, want ErrNoActiveDevice", err)
	}

	if spotify.skips != 1 {
		t.Fatalf("skip calls = %d, want 1", spotify.skips)
	}
}

func TestQueueObserverIsOptional(t *testing.T) {
	spotify := &spotifyStub{}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.pending.add(track("a", 3), "ana", "ana")

	// A frontend that registers no observer must not pay for the Spotify reads
	// behind a view nobody will see.
	dispatcher.publishQueue(context.Background())

	if spotify.remainingReads != 0 {
		t.Fatalf("Spotify reads without an observer = %d, want 0", spotify.remainingReads)
	}
}

func TestQueueFillerDrainsRequestsBeforeThePlaylist(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dispatcher.pending.add(track("requested-1", 3), "ana", "ana")
	dispatcher.pending.add(track("requested-2", 3), "ben", "ben")

	// This is what makes voting affect playback rather than only the display:
	// the one place that decides what to queue next reads the pending order
	// first, and the playlist is never consulted while anything is outstanding.
	got, source, err := dispatcher.nextCandidates(context.Background(), "")
	if err != nil {
		t.Fatalf("nextCandidates with outstanding requests: %v", err)
	}

	if len(got) != 2 || got[0].ID != "requested-1" || got[1].ID != "requested-2" {
		t.Fatalf("queued %v, want the requested tracks in order", got)
	}

	// The source is what decides whether the playlist cursor moves, and a
	// request must never move it: requests sit at the tail of the playlist, so
	// treating one as walked would abandon everything before it.
	if source != sourceRequest {
		t.Fatalf("source = %q, want %q", source, sourceRequest)
	}
}

func TestQueueFillerFallsBackToThePlaylistWhenNothingIsRequested(t *testing.T) {
	spotify := &spotifyStub{playlist: []Track{*track("p1", 3), *track("p2", 3)}}
	dispatcher := newQueueTestDispatcher(t, spotify)

	// Nothing outstanding, so it walks the playlist exactly as it did before
	// the pending queue existed.
	got, source, err := dispatcher.nextCandidates(context.Background(), "")
	if err != nil {
		t.Fatalf("nextCandidates with nothing requested: %v", err)
	}

	if len(got) != 2 || got[0].ID != "p1" {
		t.Fatalf("candidates = %v, want the playlist in order", trackIDs(got))
	}

	if source != sourceWalk {
		t.Fatalf("source = %q, want %q", source, sourceWalk)
	}

	// One playlist read per decision. It used to take two: one to place the
	// playing track, and a second inside the position lookup.
	if spotify.playlistReads != 1 {
		t.Fatalf("playlist reads = %d, want 1 per decision", spotify.playlistReads)
	}
}

func TestCommittedHeadShowsOnlyWhatWeQueued(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{remaining: time.Minute})
	dispatcher.addToShadowQueue(track("ours", 3), sourceWalk, "")
	dispatcher.pending.add(track("requested", 3), "ana", "ana")

	view := dispatcher.QueueSnapshot(context.Background())

	// Spotify always has something lined up of its own: autoplay, and the rest
	// of the playing context. Those are not in the room's queue -- nobody asked
	// for them, and a request displaces them -- so the committed zone comes
	// from the shadow queue, never from Spotify's queue endpoint. Reading that
	// endpoint here once filled the panel with rows nobody could act on.
	if len(view.Committed) != 1 || view.Committed[0].Track.ID != "ours" {
		t.Fatalf("committed = %+v, want only the track we queued", view.Committed)
	}

	if view.Committed[0].Track.Title == "" || view.Committed[0].Track.Artist == "" {
		t.Error("The committed entry has no title or artist; the shadow queue must carry them")
	}
}

func TestSkipQueuesTheRoomsChoiceBeforeAdvancing(t *testing.T) {
	spotify := &spotifyStub{activeDevice: true}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.pending.add(track("voted-up", 3), "ana", "ana")

	if err := dispatcher.SkipCurrentTrack(context.Background()); err != nil {
		t.Fatalf("SkipCurrentTrack: %v", err)
	}

	// Order matters: skipping first would hand the floor to Spotify's autoplay
	// and throw away what the room voted to the front.
	if len(spotify.queued) != 1 || spotify.queued[0] != "voted-up" {
		t.Fatalf("queued %v before skipping, want [voted-up]", spotify.queued)
	}

	if spotify.skips != 1 {
		t.Fatalf("skips = %d, want 1", spotify.skips)
	}

	// It left the pending list, because it is now with Spotify.
	if got := dispatcher.pendingTracks(); len(got) != 0 {
		t.Fatalf("pending after the skip = %v, want empty", got)
	}
}

func TestSkipDoesNotStackTracksOnTheQueue(t *testing.T) {
	spotify := &spotifyStub{activeDevice: true}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.addToShadowQueue(track("already-queued", 3), sourceWalk, "")
	dispatcher.pending.add(track("requested", 3), "ana", "ana")

	if err := dispatcher.SkipCurrentTrack(context.Background()); err != nil {
		t.Fatalf("SkipCurrentTrack: %v", err)
	}

	// Spotify's queue is append-only, so pushing another track when ours is
	// already next would only push the room's choice further away.
	if len(spotify.queued) != 0 {
		t.Fatalf("queued %v, want nothing added when our track is already next", spotify.queued)
	}
}
