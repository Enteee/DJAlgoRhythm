package webchat

import (
	"context"
	"strconv"
	"sync"
	"testing"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/i18n"
)

// fakePinStore keeps the pins in memory, the way queuedb keeps them on disk.
type fakePinStore struct {
	mu    sync.Mutex
	pins  []chat.PinnedMessage
	saves int
}

func (s *fakePinStore) LoadPins(context.Context) ([]chat.PinnedMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]chat.PinnedMessage(nil), s.pins...), nil
}

func (s *fakePinStore) SavePins(_ context.Context, pins []chat.PinnedMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.pins = append([]chat.PinnedMessage(nil), pins...)
	s.saves++

	return nil
}

func (s *fakePinStore) saved() []chat.PinnedMessage {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]chat.PinnedMessage(nil), s.pins...)
}

func (s *fakePinStore) saveCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.saves
}

// say posts text from c and returns it as everyone sees it.
func (c *client) say(t *testing.T, text string) *wireMessage {
	t.Helper()

	c.send(t, &clientAction{Type: actionSend, Text: text})

	return c.awaitMessage(t, func(m *wireMessage) bool { return m.Text == text })
}

// pin pins, or unpins, a message from c.
func (c *client) pin(t *testing.T, messageID string, pin bool) {
	t.Helper()

	action := actionUnpinMessage
	if pin {
		action = actionPinMessage
	}

	c.send(t, &clientAction{Type: action, MessageID: messageID})
}

// awaitPin waits for the message to arrive again, pinned or not.
func (c *client) awaitPin(t *testing.T, messageID string, pinned bool) *wireMessage {
	t.Helper()

	return c.awaitMessage(t, func(m *wireMessage) bool {
		return m.ID == messageID && (m.PinnedAt != 0) == pinned
	})
}

// historyMessage finds a message in a hello's history.
func historyMessage(history []wireMessage, id string) *wireMessage {
	for i := range history {
		if history[i].ID == id {
			return &history[i]
		}
	}

	return nil
}

func TestAnAdminPinsAMessageForEveryone(t *testing.T) {
	room := newRoleRoom(t)
	screen := room.connectScreen(t, room.join(t, room.frontend.invites.adminToken))
	said := room.alice.say(t, "the cake is in the kitchen")

	room.admin.pin(t, said.ID, true)

	for _, c := range []*client{room.admin, room.alice, room.bob, screen} {
		if got := c.awaitPin(t, said.ID, true); got.Text != said.Text {
			t.Fatalf("the pinned message reads %q, want %q", got.Text, said.Text)
		}
	}

	late := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	if got := historyMessage(late.hello.History, said.ID); got == nil || got.PinnedAt == 0 {
		t.Fatalf("a later hello carries %+v, want the message pinned", got)
	}

	room.admin.pin(t, said.ID, false)

	if got := room.bob.awaitPin(t, said.ID, false); got.PinnedAt != 0 {
		t.Fatalf("after unpinning the message is pinned at %d", got.PinnedAt)
	}
}

func TestOnlyAdminsPin(t *testing.T) {
	room := newRoleRoom(t)
	said := room.bob.say(t, "pin me")

	room.alice.pin(t, said.ID, true)

	room.alice.awaitError(t, codeAdminOnly)
}

func TestOnlyTheRoomsOwnMessagesArePinned(t *testing.T) {
	room := newRoleRoom(t)

	// The bot's reply to one person, and a guest's private message.
	replyID, err := room.frontend.SendDirectMessage(context.Background(), room.alice.self.ID, i18n.Raw("just for alice"))
	if err != nil {
		t.Fatal(err)
	}

	room.alice.send(t, &clientAction{Type: actionSend, To: room.admin.self.ID, Text: "psst"})
	whisper := room.admin.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "psst" })

	for _, id := range []string{replyID, whisper.ID, "no-such-message"} {
		room.admin.pin(t, id, true)
		room.admin.awaitError(t, codeNotPinnable)
	}
}

func TestAFourthPinUnpinsTheOldest(t *testing.T) {
	room := newRoleRoom(t)

	ids := make([]string, 0, maxPins+1)
	for i := range maxPins + 1 {
		ids = append(ids, room.alice.say(t, "notice "+strconv.Itoa(i)).ID)
	}

	for _, id := range ids[:maxPins] {
		room.admin.pin(t, id, true)
		room.bob.awaitPin(t, id, true)
	}

	room.admin.pin(t, ids[maxPins], true)
	room.bob.awaitPin(t, ids[0], false)

	late := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	for i, id := range ids {
		got := historyMessage(late.hello.History, id)
		if want := i > 0; got == nil || (got.PinnedAt != 0) != want {
			t.Fatalf("message %d is %+v, want pinned %v", i, got, want)
		}
	}
}

func TestAPinnedMessageOutlivesTheHistory(t *testing.T) {
	const historyLimit = 3

	room := newTestRoom(t, &Config{HistoryLimit: historyLimit})
	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
	pinned := admin.say(t, "doors close at two")

	admin.pin(t, pinned.ID, true)
	admin.awaitPin(t, pinned.ID, true)

	for i := range historyLimit * 2 {
		admin.say(t, "chatter "+strconv.Itoa(i))
	}

	history := room.connect(t, room.join(t, room.frontend.invites.guestToken)).hello.History
	if got := historyMessage(history, pinned.ID); got == nil || got.PinnedAt == 0 {
		t.Fatalf("the pinned message fell out of the history: %+v", history)
	}

	if len(history) != historyLimit+1 {
		t.Fatalf("history holds %d messages, want %d and the pin", len(history), historyLimit)
	}
}

func TestDeletingAPinnedMessageForgetsThePin(t *testing.T) {
	room := newRoleRoom(t)
	store := &fakePinStore{}
	room.frontend.UsePins(context.Background(), store)

	said := room.alice.say(t, "soon gone")
	room.admin.pin(t, said.ID, true)
	room.admin.awaitPin(t, said.ID, true)
	waitFor(t, func() bool { return len(store.saved()) == 1 }, "the pin to be saved")

	if err := room.frontend.DeleteMessage(context.Background(), RoomID, said.ID); err != nil {
		t.Fatal(err)
	}

	waitFor(t, func() bool { return len(store.saved()) == 0 && store.saveCount() == 2 }, "the pin to be forgotten")
}

// pinBeforeARestart pins a bot message and a person's in a room that keeps
// its pins in store, and returns both as they were sent.
func pinBeforeARestart(t *testing.T, store *fakePinStore) (botID string, said *wireMessage) {
	t.Helper()

	before := newTestRoom(t, nil)
	before.frontend.UsePins(context.Background(), store)
	admin := before.connect(t, before.join(t, before.frontend.invites.adminToken))

	botID, err := before.frontend.SendText(context.Background(), RoomID, "", i18n.T("success.duplicate"))
	if err != nil {
		t.Fatal(err)
	}

	said = admin.say(t, "taxis at three")
	for _, id := range []string{botID, said.ID} {
		admin.pin(t, id, true)
		admin.awaitPin(t, id, true)
	}

	waitFor(t, func() bool { return len(store.saved()) == 2 }, "both pins to be saved")

	return botID, said
}

func TestPinsComeBackAfterARestart(t *testing.T) {
	store := &fakePinStore{}
	botID, said := pinBeforeARestart(t, store)

	after := newTestRoom(t, nil)
	after.frontend.UsePins(context.Background(), store)
	reader := after.connect(t, after.join(t, after.frontend.invites.guestToken))

	if got := historyMessage(reader.hello.History, said.ID); got == nil || got.PinnedAt == 0 || got.Text != said.Text {
		t.Fatalf("after a restart the guest's pin is %+v", got)
	}

	// The bot's pin follows the reader's language, as it did before.
	reader.send(t, &clientAction{Type: actionSetLang, Lang: "de"})
	replay := reader.await(t, func(e *serverEvent) bool { return e.Type == eventHello && e.History != nil })

	want := i18n.For("de").Render(i18n.T("success.duplicate"))
	if got := historyMessage(replay.History, botID); got == nil || got.Text != want || got.Kind != kindBot {
		t.Fatalf("the bot's pin reads %+v, want %q", got, want)
	}

	// New messages are numbered after the pins.
	if fresh := reader.say(t, "hello again"); sequenceOf(fresh.ID) <= sequenceOf(said.ID) {
		t.Fatalf("a new message got ID %s, not after the restored %s", fresh.ID, said.ID)
	}
}
