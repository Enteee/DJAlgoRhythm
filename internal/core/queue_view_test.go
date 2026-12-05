package core

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/zap"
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
	}
}

func TestQueueSnapshotEstimatesWaitsAcrossBothZones(t *testing.T) {
	const remaining = 30 * time.Second

	spotify := &spotifyStub{
		queue:     []Track{*track("committed-1", 3), *track("committed-2", 4)},
		remaining: remaining,
	}
	dispatcher := newQueueTestDispatcher(t, spotify)

	dispatcher.rememberRequester("committed-1", "ana")
	dispatcher.pending.add(track("pending-1", 2), "ben")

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

func TestQueueSnapshotStillReportsPendingWhenSpotifyFails(t *testing.T) {
	spotify := &spotifyStub{
		queueErr:  errors.New("spotify is down"),
		remaining: time.Minute,
	}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.pending.add(track("pending-1", 2), "ben")

	view := dispatcher.QueueSnapshot(context.Background())

	// The pending tail is the part people act on, and it does not depend on
	// Spotify answering.
	if len(view.Pending) != 1 {
		t.Fatalf("pending entries = %d, want 1", len(view.Pending))
	}

	if len(view.Committed) != 0 {
		t.Fatalf("committed entries = %d, want 0", len(view.Committed))
	}
}

func TestQueueSnapshotCachesTheCommittedHead(t *testing.T) {
	spotify := &spotifyStub{queue: []Track{*track("committed-1", 3)}}
	dispatcher := newQueueTestDispatcher(t, spotify)

	for range 5 {
		dispatcher.QueueSnapshot(context.Background())
	}

	// Voting republishes the whole queue, so without this cache every vote
	// would cost a Spotify round trip.
	if spotify.queueReads != 1 {
		t.Fatalf("Spotify queue reads = %d, want 1", spotify.queueReads)
	}

	dispatcher.invalidateCommittedHead()
	dispatcher.QueueSnapshot(context.Background())

	if spotify.queueReads != 2 {
		t.Fatalf("Spotify queue reads after invalidation = %d, want 2", spotify.queueReads)
	}
}

func TestVoteQueueEntryPublishesTheNewOrder(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dispatcher.pending.add(track("a", 3), "ana")
	entryB := dispatcher.pending.add(track("b", 3), "ben")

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
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{queue: []Track{*track("committed-1", 3)}})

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
	entry := dispatcher.pending.add(track("a", 3), "ana")
	dispatcher.pending.add(track("b", 3), "ben")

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
	dispatcher.pending.add(track("a", 3), "ana")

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

	entry := dispatcher.enqueueRequest(context.Background(), track("a", 3), "ana")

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
	if dispatcher.enqueueRequest(context.Background(), nil, "ana") != nil {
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
	dispatcher.pending.add(track("a", 3), "ana")

	// Telegram registers no observer, and must not pay for the Spotify reads
	// behind a view nobody will see.
	dispatcher.publishQueue(context.Background())

	if spotify.queueReads != 0 {
		t.Fatalf("Spotify queue reads without an observer = %d, want 0", spotify.queueReads)
	}
}

func TestQueueFillerDrainsRequestsBeforeThePlaylist(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dispatcher.pending.add(track("requested-1", 3), "ana")
	dispatcher.pending.add(track("requested-2", 3), "ben")

	// This is what makes voting affect playback rather than only the display:
	// the one place that decides what to queue next reads the pending order
	// first, and the playlist is never consulted while anything is outstanding.
	got, err := dispatcher.getNextPlaylistTracks(context.Background())
	if err != nil {
		t.Fatalf("getNextPlaylistTracks with outstanding requests: %v", err)
	}

	if len(got) != 2 || got[0].ID != "requested-1" || got[1].ID != "requested-2" {
		t.Fatalf("queued %v, want the requested tracks in order", got)
	}
}

func TestQueueFillerFallsBackToThePlaylistWhenNothingIsRequested(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})

	// Nothing outstanding, so it walks the playlist exactly as it did before
	// the pending queue existed. The stub refuses that call, which is how this
	// asserts the fall-through happened at all.
	_, err := dispatcher.getNextPlaylistTracks(context.Background())
	if !errors.Is(err, errStubNotProgrammed) {
		t.Fatalf("getNextPlaylistTracks fell through to %v, want the playlist lookup", err)
	}
}
