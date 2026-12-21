package webchat

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/core"
)

// voteCall records one accepted vote.
type voteCall struct {
	entryID string
	userID  string
	vote    int
}

// recordingControl is a QueueController that records what reached it, so the
// tests can assert that an unauthorized action never got that far.
type recordingControl struct {
	mu sync.Mutex

	votes      []voteCall
	removed    []string
	playedNext []string
	skips      int
	settings   []core.RoomSettings
	// onSettings stands in for the dispatcher's settings observer.
	onSettings func(core.RoomSettings)

	voteErr     error
	removeErr   error
	playNextErr error
	skipErr     error

	clears   int
	clearErr error

	// exclusions records the avoid-list actions as "kind:argument", and
	// exclusionErr fails them all.
	exclusions   []string
	exclusionErr error
	// clearGate, when set, holds ClearPlaylist until it is closed, the way the
	// AI DJ's pick takes seconds.
	clearGate chan struct{}
}

func (c *recordingControl) ClearPlaylist(_ context.Context) error {
	if c.clearGate != nil {
		<-c.clearGate
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.clearErr != nil {
		return c.clearErr
	}

	c.clears++

	return nil
}

func (c *recordingControl) clearCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.clears
}

func (c *recordingControl) VoteQueueEntry(_ context.Context, entryID, userID string, direction int) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.voteErr != nil {
		return c.voteErr
	}

	c.votes = append(c.votes, voteCall{entryID: entryID, userID: userID, vote: direction})

	return nil
}

func (c *recordingControl) RemoveQueueEntry(_ context.Context, entryID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.removeErr != nil {
		return c.removeErr
	}

	c.removed = append(c.removed, entryID)

	return nil
}

func (c *recordingControl) PlayQueueEntryNext(_ context.Context, entryID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.playNextErr != nil {
		return c.playNextErr
	}

	c.playedNext = append(c.playedNext, entryID)

	return nil
}

func (c *recordingControl) SkipCurrentTrack(_ context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.skipErr != nil {
		return c.skipErr
	}

	c.skips++

	return nil
}

func (c *recordingControl) recordExclusion(call string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.exclusions = append(c.exclusions, call)

	return c.exclusionErr
}

func (c *recordingControl) AvoidStyle(_ context.Context, style string) error {
	return c.recordExclusion("avoid:" + style)
}

func (c *recordingControl) ForgetStyle(_ context.Context, style string) error {
	return c.recordExclusion("forget:" + style)
}

func (c *recordingControl) UnblockArtist(_ context.Context, id string) error {
	return c.recordExclusion("unblock:" + id)
}

func (c *recordingControl) ClearExclusions(_ context.Context) error {
	return c.recordExclusion("clear:")
}

func (c *recordingControl) NotThisMusic(_ context.Context, trackID string) error {
	return c.recordExclusion("notThis:" + trackID)
}

// UpdateSettings checks the bounds as the dispatcher does, records the
// change and tells onSettings, as the dispatcher's observer would.
func (c *recordingControl) UpdateSettings(_ context.Context, settings core.RoomSettings) error {
	if err := settings.Validate(); err != nil {
		return err
	}

	c.mu.Lock()
	c.settings = append(c.settings, settings)
	tell := c.onSettings
	c.mu.Unlock()

	if tell != nil {
		tell(settings)
	}

	return nil
}

// snapshot returns what the controller has seen so far.
func (c *recordingControl) snapshot() (votes []voteCall, removed []string, skips int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]voteCall(nil), c.votes...), append([]string(nil), c.removed...), c.skips
}

// sampleQueue is a view with one committed track and two pending entries.
func sampleQueue() *core.QueueView {
	return &core.QueueView{
		Committed: []core.CommittedEntry{{
			Track: core.Track{
				ID:       "committed-1",
				Title:    "Committed",
				Artist:   "Someone",
				Duration: 3 * time.Minute,
			},
			RequestedBy: "Alice",
			PlaysIn:     30 * time.Second,
		}},
		Pending: []core.PendingEntry{
			{
				ID:          "q1",
				Track:       core.Track{ID: "t1", Title: "First", Artist: "A", Duration: 2 * time.Minute},
				RequestedBy: "Bob",
				Score:       1,
				Votes:       map[string]int{"u_someone": core.VoteUp},
			},
			{
				ID:    "q2",
				Track: core.Track{ID: "t2", Title: "Second", Artist: "B", Duration: 4 * time.Minute},
				Score: 0,
			},
		},
		PendingStartsIn: 3*time.Minute + 30*time.Second,
	}
}

// withControl wires a recording controller into a room.
func withControl(room *testRoom) *recordingControl {
	control := &recordingControl{}
	room.frontend.SetQueueController(control)

	return control
}

func TestQueueIsBroadcastWithTheCommittedBoundary(t *testing.T) {
	room := newTestRoom(t, nil)
	listener := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	room.frontend.UpdateQueue(sampleQueue())

	event := listener.await(t, func(e *serverEvent) bool { return e.Type == eventQueue })
	if event.Queue == nil || len(event.Queue.Entries) != 3 {
		t.Fatalf("queue event = %+v, want three entries", event.Queue)
	}

	committed := event.Queue.Entries[0]
	if !committed.Committed {
		t.Error("The Spotify-held track is not marked committed; the UI would offer controls that cannot work")
	}

	if committed.ID != "" {
		t.Errorf("Committed entry carries ID %q; it must not be actionable", committed.ID)
	}

	for _, entry := range event.Queue.Entries[1:] {
		if entry.Committed || entry.ID == "" {
			t.Errorf("Pending entry %+v must be actionable and not committed", entry)
		}
	}

	// Estimates run across both zones, so the list reads as one queue.
	if got := event.Queue.Entries[1].PlaysInMs; got != (3*time.Minute + 30*time.Second).Milliseconds() {
		t.Errorf("First pending entry PlaysInMs = %d", got)
	}

	if got := event.Queue.Entries[2].PlaysInMs; got != (5*time.Minute + 30*time.Second).Milliseconds() {
		t.Errorf("Second pending entry PlaysInMs = %d", got)
	}
}

func TestQueueIsInHelloForJoiners(t *testing.T) {
	room := newTestRoom(t, nil)

	// Published before anyone connects, so only the hello snapshot can carry
	// it. Without that a joiner sees an empty queue until the next change, and
	// a client whose buffer dropped an event never recovers.
	room.frontend.UpdateQueue(sampleQueue())

	joiner := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	if joiner.hello.Queue == nil || len(joiner.hello.Queue.Entries) != 3 {
		t.Fatalf("hello queue = %+v, want three entries", joiner.hello.Queue)
	}
}

func TestQueueCarriesVotesSoEveryClientGetsTheSamePayload(t *testing.T) {
	room := newTestRoom(t, nil)
	listener := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	room.frontend.UpdateQueue(sampleQueue())

	event := listener.await(t, func(e *serverEvent) bool { return e.Type == eventQueue })

	entry := event.Queue.Entries[1]
	if entry.Score != 1 {
		t.Errorf("Pending score = %d, want 1", entry.Score)
	}

	// The voter list travels instead of a per-recipient "my vote" flag, which
	// is how the payload stays identical for everyone.
	if entry.Votes["u_someone"] != core.VoteUp {
		t.Errorf("Votes = %v, want u_someone voted up", entry.Votes)
	}
}

func TestQueueArtworkIsProxied(t *testing.T) {
	room := newTestRoom(t, nil)
	listener := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	view := sampleQueue()
	view.Pending[0].Track.ArtworkURL = "https://i.scdn.co/image/abc123"
	room.frontend.UpdateQueue(view)

	event := listener.await(t, func(e *serverEvent) bool { return e.Type == eventQueue })

	// Same reasoning as now-playing: guests cannot reach Spotify's CDN.
	if got := event.Queue.Entries[1].ArtPath; got != artPrefix+"t1" {
		t.Errorf("Queue artwork path = %q, want %q", got, artPrefix+"t1")
	}
}

func TestAnyoneMayVote(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	guest.send(t, &clientAction{Type: actionVoteQueue, EntryID: "q1", Vote: core.VoteUp})

	waitFor(t, func() bool {
		votes, _, _ := control.snapshot()

		return len(votes) == 1
	}, "the vote to reach playback")

	votes, _, _ := control.snapshot()
	if votes[0].entryID != "q1" || votes[0].vote != core.VoteUp {
		t.Errorf("Recorded vote = %+v, want q1 up", votes[0])
	}

	// Votes are attributed to the connection's user, never to a client-supplied
	// ID, so nobody can vote on someone else's behalf.
	if votes[0].userID != guest.self.ID {
		t.Errorf("Vote attributed to %q, want %q", votes[0].userID, guest.self.ID)
	}
}

func TestGuestsCannotRemoveOrSkip(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	for _, action := range []*clientAction{
		{Type: actionRemoveQueue, EntryID: "q1"},
		{Type: actionSkipTrack},
	} {
		guest.send(t, action)

		event := guest.await(t, func(e *serverEvent) bool { return e.Type == eventError })
		if event.Reason != errAdminOnly.Error() {
			t.Errorf("%s as a guest was refused with %q, want %q", action.Type, event.Reason, errAdminOnly)
		}
	}

	// Refused before reaching playback, not merely hidden in the UI.
	_, removed, skips := control.snapshot()
	if len(removed) != 0 || skips != 0 {
		t.Errorf("A guest's actions reached playback: removed=%v skips=%d", removed, skips)
	}
}

func TestAdminsMayRemoveAndSkip(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))

	admin.send(t, &clientAction{Type: actionRemoveQueue, EntryID: "q2"})
	waitFor(t, func() bool {
		_, removed, _ := control.snapshot()

		return len(removed) == 1
	}, "the removal to reach playback")

	admin.send(t, &clientAction{Type: actionSkipTrack})
	waitFor(t, func() bool {
		_, _, skips := control.snapshot()

		return skips == 1
	}, "the skip to reach playback")

	_, removed, _ := control.snapshot()
	if removed[0] != "q2" {
		t.Errorf("Removed %q, want q2", removed[0])
	}
}

func TestQueueActionsExplainAVanishedEntry(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	control.voteErr = core.ErrUnknownQueueEntry

	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	guest.send(t, &clientAction{Type: actionVoteQueue, EntryID: "q-gone", Vote: core.VoteUp})

	event := guest.await(t, func(e *serverEvent) bool { return e.Type == eventError })
	if event.Reason != errQueueEntryGone.Error() {
		t.Errorf("Vote on a vanished entry reported %q, want %q", event.Reason, errQueueEntryGone)
	}
}

func TestSkipWithoutAPlayerIsExplained(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	control.skipErr = core.ErrNoActiveDevice

	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
	admin.send(t, &clientAction{Type: actionSkipTrack})

	event := admin.await(t, func(e *serverEvent) bool { return e.Type == eventError })
	if event.Reason != errNoPlayback.Error() {
		t.Errorf("Skip with no device reported %q, want %q", event.Reason, errNoPlayback)
	}
}

func TestQueueActionsHideSpotifyWording(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	control.skipErr = errors.New("failed to skip: 502 Bad Gateway from api.spotify.com")

	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
	admin.send(t, &clientAction{Type: actionSkipTrack})

	event := admin.await(t, func(e *serverEvent) bool { return e.Type == eventError })
	if event.Reason != errQueueActionFailed.Error() {
		t.Errorf("An upstream failure reported %q, want %q", event.Reason, errQueueActionFailed)
	}
}

func TestQueueActionsWithoutAControllerAreRefused(t *testing.T) {
	// A room whose queue control was never wired up has to fail these actions
	// rather than panic, which is also what tests see by default.
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	guest.send(t, &clientAction{Type: actionVoteQueue, EntryID: "q1", Vote: core.VoteUp})

	event := guest.await(t, func(e *serverEvent) bool { return e.Type == eventError })
	if event.Reason != errNoQueueControl.Error() {
		t.Errorf("Vote without a controller reported %q, want %q", event.Reason, errNoQueueControl)
	}
}

func TestVotingIsRateLimited(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	// A vote is one click and trivially scriptable, so the server has to cap it
	// rather than trusting the UI.
	for range votesPerMinute + 1 {
		guest.send(t, &clientAction{Type: actionVoteQueue, EntryID: "q1", Vote: core.VoteUp})
	}

	event := guest.await(t, func(e *serverEvent) bool { return e.Type == eventError })
	if event.Reason != errVotingTooFast.Error() {
		t.Errorf("Vote flood reported %q, want %q", event.Reason, errVotingTooFast)
	}

	votes, _, _ := control.snapshot()
	if len(votes) > votesPerMinute {
		t.Errorf("%d votes reached playback, want at most %d", len(votes), votesPerMinute)
	}
}

func TestAdminUpgradeTakesEffectOnAnOpenSocket(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)

	cookie := room.join(t, room.frontend.invites.guestToken)
	guest := room.connect(t, cookie)

	guest.send(t, &clientAction{Type: actionSkipTrack})
	guest.await(t, func(e *serverEvent) bool { return e.Type == eventError })

	// Opening the admin link in the same browser upgrades the user. The role is
	// looked up per action rather than cached on the connection, so the socket
	// that is already open gains the controls. The existing cookie has to go
	// with the request, or the server rightly mints a second identity.
	room.get(t, joinPath+"?t="+room.frontend.invites.adminToken, cookie)

	// The open tab is told, so its controls appear without a reload.
	upgraded := guest.await(t, func(e *serverEvent) bool {
		return e.Type == eventHello && e.Self != nil && e.Self.Role == string(chat.RoleAdmin)
	})

	if upgraded.Invites == nil || upgraded.Invites.Admin == "" {
		t.Error("The upgrade withheld the admin invite link, which only administrators may see")
	}

	guest.send(t, &clientAction{Type: actionSkipTrack})
	waitFor(t, func() bool {
		_, _, skips := control.snapshot()

		return skips == 1
	}, "the upgraded user's skip to reach playback")
}

// TestConcurrentQueuePublicationsEndUpAgreeing covers publications applied out
// of order.
//
// Recording a snapshot and sending it were two steps, so two publishers could
// record in one order and send in the other. Clients then ended up showing the
// earlier of the two while the hub had stored the later one, which is how a row
// an administrator had just removed came back and stayed until something else
// changed the queue.
//
// The invariant to hold is that the last snapshot sent is the one the hub has
// stored, because that is also what a joining client is told.
func TestConcurrentQueuePublicationsEndUpAgreeing(t *testing.T) {
	room := newTestRoom(t, nil)
	watcher := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	const publishers = 8

	var wait sync.WaitGroup

	wait.Add(publishers)

	for i := range publishers {
		go func() {
			defer wait.Done()

			room.frontend.hub.publishQueue(&wireQueue{
				Entries: []wireQueueEntry{{ID: "q" + strconv.Itoa(i), Title: "Track " + strconv.Itoa(i)}},
			})
		}()
	}

	wait.Wait()

	room.frontend.hub.mu.Lock()
	stored := room.frontend.hub.queue
	room.frontend.hub.mu.Unlock()

	if stored == nil || len(stored.Entries) != 1 {
		t.Fatalf("stored queue = %+v, want one entry", stored)
	}

	// Exactly one event per publication, and the buffer is far larger than
	// that, so none are dropped. The last one is what the room is showing.
	var last *wireQueue

	for range publishers {
		last = watcher.await(t, func(e *serverEvent) bool { return e.Type == eventQueue }).Queue
	}

	if last == nil || len(last.Entries) != 1 {
		t.Fatalf("last queue event = %+v, want one entry", last)
	}

	if last.Entries[0].ID != stored.Entries[0].ID {
		t.Fatalf("the room is showing %q while the hub has stored %q, so a joining client "+
			"and an open client disagree", last.Entries[0].ID, stored.Entries[0].ID)
	}
}

// TestGuestsCannotPlayNext keeps the new control enforced on the server rather
// than only hidden in the interface.
func TestGuestsCannotPlayNext(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	guest.send(t, &clientAction{Type: actionPlayNext, EntryID: "q1"})

	event := guest.await(t, func(e *serverEvent) bool { return e.Type == eventError })
	if event.Reason != errAdminOnly.Error() {
		t.Errorf("playNext as a guest was refused with %q, want %q", event.Reason, errAdminOnly)
	}

	control.mu.Lock()
	reached := len(control.playedNext)
	control.mu.Unlock()

	if reached != 0 {
		t.Errorf("a guest's playNext reached playback: %d call(s)", reached)
	}
}

func TestAdminsCanPlayNext(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))

	admin.send(t, &clientAction{Type: actionPlayNext, EntryID: "q7"})

	waitFor(t, func() bool {
		control.mu.Lock()
		defer control.mu.Unlock()

		return len(control.playedNext) == 1
	}, "the play-next to reach playback")

	control.mu.Lock()
	defer control.mu.Unlock()

	if control.playedNext[0] != "q7" {
		t.Errorf("played next = %q, want q7", control.playedNext[0])
	}
}

// TestPlayNextOnACommittedEntryIsRefusedKindly covers pressing the control on a
// row that reached Spotify between the panel being drawn and the click. That is
// not a mistake, so the client gets the "already queued" code rather than a
// generic failure.
func TestPlayNextOnACommittedEntryIsRefusedKindly(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	control.playNextErr = core.ErrUnknownQueueEntry

	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
	admin.send(t, &clientAction{Type: actionPlayNext, EntryID: "gone"})

	event := admin.await(t, func(e *serverEvent) bool { return e.Type == eventError })
	if event.Reason != errQueueEntryGone.Error() {
		t.Errorf("playNext on a committed entry = %q, want %q", event.Reason, errQueueEntryGone)
	}
}

// TestReactionsAreReportedWithTheReactorsWholeSet covers the hub's half of
// reaction voting.
//
// The dispatcher needs both the emoji that changed and the set it left behind:
// the first decides whether the change is about a song at all, the second says
// what the person now means.
func TestReactionsAreReportedWithTheReactorsWholeSet(t *testing.T) {
	room := newTestRoom(t, nil)

	events := make(chan chat.ReactionEvent, 8)
	room.frontend.SetReactionHandler(func(_ context.Context, ev chat.ReactionEvent) {
		events <- ev
	})

	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	guest.send(t, &clientAction{Type: actionSend, Text: "play something"})

	posted := guest.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "play something" })

	guest.send(t, &clientAction{Type: actionReact, MessageID: posted.ID, Emoji: "🔥"})

	added := <-events
	if added.Emoji != "🔥" || len(added.Emojis) != 1 || added.Emojis[0] != "🔥" {
		t.Fatalf("add reported %+v, want 🔥 both as the change and the set", added)
	}

	if added.UserID != guest.self.ID {
		t.Errorf("reaction attributed to %q, want %q", added.UserID, guest.self.ID)
	}

	// Toggling it off reports the same emoji with an empty set, which is what
	// tells the dispatcher to clear the vote rather than leave it standing.
	guest.send(t, &clientAction{Type: actionReact, MessageID: posted.ID, Emoji: "🔥"})

	removed := <-events
	if removed.Emoji != "🔥" || len(removed.Emojis) != 0 {
		t.Fatalf("removal reported %+v, want 🔥 with an empty set", removed)
	}
}

// TestTheBotsOwnReactionsAreNotReported matters because the bot thumbs-ups
// every accepted request. Counting that as a vote would be a vote for
// everything, which is the same as a vote for nothing.
func TestTheBotsOwnReactionsAreNotReported(t *testing.T) {
	room := newTestRoom(t, nil)

	events := make(chan chat.ReactionEvent, 4)
	room.frontend.SetReactionHandler(func(_ context.Context, ev chat.ReactionEvent) {
		events <- ev
	})

	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	guest.send(t, &clientAction{Type: actionSend, Text: "play something"})

	posted := guest.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "play something" })

	room.frontend.hub.botReact(posted.ID, "👍")

	// Then a real one, so the test distinguishes "the bot was filtered out"
	// from "nothing is reported at all".
	guest.send(t, &clientAction{Type: actionReact, MessageID: posted.ID, Emoji: "🎉"})

	ev := <-events
	if ev.UserID == room.frontend.hub.bot.ID {
		t.Fatal("the bot's own reaction was reported as a vote")
	}

	if ev.Emoji != "🎉" {
		t.Fatalf("first reported reaction was %q, want the guest's 🎉", ev.Emoji)
	}
}

// TestAFailedQueueActionKeepsItsCauseForTheLog: the room gets the generic
// message, but the log has to say what Spotify actually answered.
func TestAFailedQueueActionKeepsItsCauseForTheLog(t *testing.T) {
	cause := errors.New("failed to skip: Bad gateway")
	err := queueActionError(cause)

	if !errors.Is(err, errQueueActionFailed) || !errors.Is(err, cause) {
		t.Fatalf("queueActionError(%v) = %v, want both the generic failure and its cause", cause, err)
	}

	if event := errorEvent(err); event.Reason != errQueueActionFailed.Error() {
		t.Fatalf("the room was told %q, want only %q", event.Reason, errQueueActionFailed)
	}
}

func TestOnlyAdminsMayClearThePlaylist(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)

	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	guest.send(t, &clientAction{Type: actionClearPlaylist})

	event := guest.await(t, func(e *serverEvent) bool { return e.Type == eventError })
	if event.Reason != errAdminOnly.Error() {
		t.Errorf("a guest's clear was refused with %q, want %q", event.Reason, errAdminOnly)
	}

	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
	admin.send(t, &clientAction{Type: actionClearPlaylist})
	waitFor(t, func() bool { return control.clearCount() == 1 }, "the admin's clear to reach playback")
}

// TestClearingThePlaylistDoesNotHoldTheConnection: the AI DJ's pick takes
// seconds, and the admin's chat must keep working meanwhile.
func TestClearingThePlaylistDoesNotHoldTheConnection(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	control.clearGate = make(chan struct{})
	defer close(control.clearGate)

	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
	admin.send(t, &clientAction{Type: actionClearPlaylist})
	admin.send(t, &clientAction{Type: actionSkipTrack})

	waitFor(t, func() bool {
		_, _, skips := control.snapshot()

		return skips == 1
	}, "the skip to go through while the clear is still working")
}

func TestClearingThePlaylistExplainsARefusal(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want error
	}{
		"nothing to go on": {core.ErrNothingToGoOn, errNothingToGoOn},
		"no device":        {core.ErrNoActiveDevice, errNoPlayback},
		"upstream failure": {errors.New("502 from api.spotify.com"), errQueueActionFailed},
	} {
		t.Run(name, func(t *testing.T) {
			room := newTestRoom(t, nil)
			control := withControl(room)
			control.clearErr = tc.err

			admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
			admin.send(t, &clientAction{Type: actionClearPlaylist})

			event := admin.await(t, func(e *serverEvent) bool { return e.Type == eventError })
			if event.Reason != tc.want.Error() {
				t.Errorf("reported %q, want %q", event.Reason, tc.want)
			}
		})
	}
}

func TestPlayingNextAnUnplayableSongIsExplained(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	control.playNextErr = core.ErrUnplayable

	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
	admin.send(t, &clientAction{Type: actionPlayNext, EntryID: "q1"})

	event := admin.await(t, func(e *serverEvent) bool { return e.Type == eventError })
	if event.Code != codeUnplayable {
		t.Errorf("play next on an unplayable song reported %q, want %q", event.Code, codeUnplayable)
	}
}
