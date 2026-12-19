package webchat

import (
	"context"
	"strconv"
	"testing"

	"djalgorhythm/internal/i18n"
)

// privateRoom is three guests: two who talk privately and one who must not
// overhear.
type privateRoom struct {
	*testRoom

	mia, jonas, third *client
	miaCookie         string
}

func newPrivateRoom(t *testing.T, config *Config) *privateRoom {
	t.Helper()

	room := newTestRoom(t, config)
	miaCookie := room.join(t, room.frontend.invites.guestToken)

	return &privateRoom{
		testRoom:  room,
		mia:       room.connect(t, miaCookie),
		jonas:     room.connect(t, room.join(t, room.frontend.invites.guestToken)),
		third:     room.connect(t, room.join(t, room.frontend.invites.guestToken)),
		miaCookie: miaCookie,
	}
}

// whisper sends a private message from one client to another.
func (c *client) whisper(t *testing.T, to *client, text string) {
	t.Helper()

	c.send(t, &clientAction{Type: actionSend, To: to.self.ID, Text: text})
}

// firstMessageIs proves c never got anything before a public message: the
// next message it sees is that one.
func (r *privateRoom) firstMessageIs(t *testing.T, c *client) {
	t.Helper()

	if _, err := r.frontend.SendText(context.Background(), RoomID, "", i18n.Raw("everyone sees this")); err != nil {
		t.Fatal(err)
	}

	if next := c.awaitMessage(t, func(*wireMessage) bool { return true }); next.Text != "everyone sees this" {
		t.Fatalf("%s overheard %q", c.self.Name, next.Text)
	}
}

func TestAPrivateMessageReachesOnlyItsTwoPeople(t *testing.T) {
	room := newPrivateRoom(t, nil)

	room.mia.whisper(t, room.jonas, "meet me at the bar")

	got := room.jonas.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "meet me at the bar" })
	if !got.Private || got.RecipientID != room.jonas.self.ID || got.RecipientName != room.jonas.self.Name {
		t.Fatalf("the recipient got %+v", got)
	}

	room.mia.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "meet me at the bar" })
	room.firstMessageIs(t, room.third)

	// It is between people: the dispatcher never reads it.
	select {
	case msg := <-room.inbound:
		t.Fatalf("the dispatcher got a private message: %+v", msg)
	default:
	}

	// History tells the same story to a late joiner and to the two.
	late := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	if historyHas(late.hello.History, "meet me at the bar") {
		t.Fatal("a late joiner sees someone else's private message")
	}

	again := room.connect(t, room.miaCookie)
	if !historyHas(again.hello.History, "meet me at the bar") {
		t.Fatal("the sender lost their own private message")
	}
}

func TestThePrivateMessagesNeverReachTheBigScreen(t *testing.T) {
	room := newTestRoom(t, nil)
	kiosk := room.join(t, room.frontend.invites.adminToken)
	admin := room.connect(t, kiosk)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	screen := room.connectScreen(t, kiosk)

	guest.whisper(t, admin, "psst")
	admin.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "psst" })

	if _, err := room.frontend.SendText(context.Background(), RoomID, "", i18n.Raw("everyone sees this")); err != nil {
		t.Fatal(err)
	}

	if next := screen.awaitMessage(t, func(*wireMessage) bool { return true }); next.Text != "everyone sees this" {
		t.Fatalf("the big screen showed %q", next.Text)
	}

	if historyHas(room.connectScreen(t, kiosk).hello.History, "psst") {
		t.Fatal("the big screen's backlog has a private message")
	}
}

func TestAPrivateMessageDoesNotAnswerTheBotsQuestion(t *testing.T) {
	room := newPrivateRoom(t, nil)
	ctx := context.Background()

	answered := make(chan string, 1)

	go func() {
		answer, err := room.frontend.AskUser(ctx, RoomID, room.mia.self.ID, i18n.Raw("which song?"), 1)
		if err == nil && answer != "" {
			answered <- answer
		}

		close(answered)
	}()

	room.mia.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "which song?" })
	room.mia.whisper(t, room.jonas, "not for the bot")
	room.jonas.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "not for the bot" })

	if answer, ok := <-answered; ok {
		t.Fatalf("the private message answered the bot: %q", answer)
	}
}

func TestAPrivateMessageWaitsForSomeoneAway(t *testing.T) {
	const historyLimit = 5

	room := newPrivateRoom(t, &Config{HistoryLimit: historyLimit})
	_ = room.mia.socket.CloseNow()

	room.jonas.whisper(t, room.mia, "are you still here?")
	room.jonas.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "are you still here?" })

	// A busy room meanwhile.
	for i := range historyLimit * 2 {
		if _, err := room.frontend.SendText(context.Background(), RoomID, "", i18n.Raw("busy "+strconv.Itoa(i))); err != nil {
			t.Fatal(err)
		}
	}

	back := room.connect(t, room.miaCookie)
	if !historyHas(back.hello.History, "are you still here?") {
		t.Fatalf("the waiting message was pushed out: %+v", back.hello.History)
	}
}

func TestAConversationKeepsItsLastMessages(t *testing.T) {
	room := newPrivateRoom(t, nil)
	hub := room.frontend.hub

	hub.mu.Lock()
	for i := range privatePerConversation + 3 {
		sender, recipient := room.mia.self.ID, room.jonas.self.ID
		if i%2 == 1 {
			sender, recipient = recipient, sender
		}

		hub.appendPrivateLocked(&storedMessage{
			id: hub.nextID(), kind: kindUser, senderID: sender, recipient: recipient,
			text: i18n.Raw("line " + strconv.Itoa(i)),
		})
	}

	// Another conversation is never pushed out by this one.
	hub.appendPrivateLocked(&storedMessage{
		id: hub.nextID(), kind: kindUser, senderID: room.third.self.ID, recipient: room.mia.self.ID,
		text: i18n.Raw("hi"),
	})
	hub.mu.Unlock()

	history := room.connect(t, room.miaCookie).hello.History
	if historyHas(history, "line 2") || !historyHas(history, "line 3") || !historyHas(history, "hi") {
		t.Fatalf("kept the wrong messages: %d of them", len(history))
	}
}

func TestPrivateMessagesCanBeRefused(t *testing.T) {
	room := newPrivateRoom(t, nil)

	// Not to yourself, nor to nobody.
	room.mia.whisper(t, room.mia, "me")
	room.mia.awaitError(t, codeOwnPrivate)

	room.mia.send(t, &clientAction{Type: actionSend, To: "u_nobody", Text: "hello?"})
	room.mia.awaitError(t, codeUnknownUser)

	// Jonas blocks Mia; his own hello says so, and her message is refused.
	room.jonas.send(t, &clientAction{Type: actionSetBlock, UserID: room.mia.self.ID, Block: true})

	told := room.jonas.await(t, func(e *serverEvent) bool { return e.Type == eventHello && e.Self != nil })
	if len(told.Self.Blocks) != 1 || told.Self.Blocks[0] != room.mia.self.ID {
		t.Fatalf("blocks = %v", told.Self.Blocks)
	}

	room.mia.whisper(t, room.jonas, "hey")
	room.mia.awaitError(t, codePrivateRefused)

	// Unblocked, it goes through again.
	room.jonas.send(t, &clientAction{Type: actionSetBlock, UserID: room.mia.self.ID, Block: false})
	room.jonas.await(t, func(e *serverEvent) bool { return e.Type == eventHello && e.Self != nil && len(e.Self.Blocks) == 0 })
	room.mia.whisper(t, room.jonas, "hey again")
	room.jonas.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "hey again" })

	// An admin switches them off.
	room.frontend.hub.setPrivateSettings(false, 0)
	room.mia.whisper(t, room.jonas, "still there?")
	room.mia.awaitError(t, codePrivateOff)
}

func TestPrivateMessagesFollowTheFloodLimit(t *testing.T) {
	room := newPrivateRoom(t, nil)
	room.frontend.hub.setPrivateSettings(true, 2)

	room.mia.whisper(t, room.jonas, "one")
	room.mia.whisper(t, room.jonas, "two")
	room.mia.whisper(t, room.jonas, "three")
	room.mia.awaitError(t, codeTooFast)
}

func TestOnlyItsTwoPeopleReactToAPrivateMessage(t *testing.T) {
	room := newPrivateRoom(t, nil)

	room.mia.whisper(t, room.jonas, "🍕?")
	msg := room.jonas.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "🍕?" })

	room.third.send(t, &clientAction{Type: actionReact, MessageID: msg.ID, Emoji: "👍"})
	room.third.awaitError(t, codePrivateRefused)

	room.jonas.send(t, &clientAction{Type: actionReact, MessageID: msg.ID, Emoji: "👍"})
	room.mia.await(t, func(e *serverEvent) bool {
		return e.Type == eventReaction && e.Reaction != nil && e.Reaction.MessageID == msg.ID
	})

	room.firstMessageIs(t, room.third)
}
