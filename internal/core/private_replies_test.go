package core

import (
	"context"
	"testing"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/chat/chattest"
	"djalgorhythm/internal/i18n"
)

// newReplyTestDispatcher builds a dispatcher able to answer one person.
func newReplyTestDispatcher(t *testing.T) (*Dispatcher, *chattest.FakeFrontend) {
	t.Helper()

	frontend := chattest.NewFake()

	return &Dispatcher{
		config:   &Config{Chat: ChatConfig{CommunityApproval: 3}},
		logger:   zap.NewNop(),
		frontend: frontend,
	}, frontend
}

func requestFrom(userID string) *chat.Message {
	return &chat.Message{ID: "m1", ChatID: "room", SenderID: userID, SenderName: "ana", Text: "play something"}
}

// assertOnlySentPrivately fails unless everything the bot said went to one
// person.
func assertOnlySentPrivately(t *testing.T, frontend *chattest.FakeFrontend, recipient string) {
	t.Helper()

	sent := frontend.Sent()
	if len(sent) == 0 {
		t.Fatal("the bot said nothing at all")
	}

	for _, msg := range sent {
		if !msg.Direct {
			t.Errorf("%q went to the whole room, but only %s can act on it", msg.Text, recipient)
		}

		if msg.ChatID != recipient {
			t.Errorf("message addressed to %q, want %q", msg.ChatID, recipient)
		}
	}
}

// TestRepliesOnlyTheirAddresseeCanActOnStayPrivate covers the clutter the room
// used to see.
//
// A clarification, a duplicate notice, a failed lookup and a denial are all
// addressed to one person and actionable by nobody else. Posting them to the
// room put messages in front of everybody that they could only scroll past —
// and several of them are deleted again moments later, so the room watched
// text appear and vanish for no reason.
func TestRepliesOnlyTheirAddresseeCanActOnStayPrivate(t *testing.T) {
	for name, reply := range map[string]func(*Dispatcher, *chat.Message){
		"a duplicate notice": func(d *Dispatcher, msg *chat.Message) {
			d.reactDuplicate(context.Background(), &MessageContext{}, msg)
		},
		"a failed lookup": func(d *Dispatcher, msg *chat.Message) {
			d.reactError(context.Background(), &MessageContext{}, msg, i18n.T("error.spotify.not_found"))
		},
		"the help text": func(d *Dispatcher, msg *chat.Message) {
			d.replyHelp(context.Background(), msg)
		},
	} {
		t.Run(name, func(t *testing.T) {
			dispatcher, frontend := newReplyTestDispatcher(t)

			reply(dispatcher, requestFrom("u_ana"))

			assertOnlySentPrivately(t, frontend, "u_ana")
		})
	}
}

// TestAPrivateReplyDoesNotNameItsReader. A message only one person can see has
// no one else to distinguish them from.
func TestAPrivateReplyDoesNotNameItsReader(t *testing.T) {
	dispatcher, frontend := newReplyTestDispatcher(t)

	dispatcher.reactDuplicate(context.Background(), &MessageContext{}, requestFrom("u_ana"))

	sent := frontend.Sent()
	if len(sent) != 1 {
		t.Fatalf("sent %d messages, want 1", len(sent))
	}

	for _, key := range sent[0].Message.Keys() {
		if key == "format.mention" {
			t.Error("a private reply still opens by naming the only person who can read it")
		}
	}
}

// TestWhatTheRoomAddedStaysPublic is the other half of the rule, and the one
// worth guarding hardest.
//
// The confirmation that a song joined the queue is the room's business: it is
// how everyone learns what is coming, and it is one of the two messages people
// react to in order to vote. Making it private would quietly take the vote away
// from everybody except the person who asked.
func TestWhatTheRoomAddedStaysPublic(t *testing.T) {
	dispatcher, frontend := newReplyTestDispatcher(t)
	// The stub refuses GetTrack, so this also covers a track we cannot
	// describe still being announced to the room.
	dispatcher.spotify = &spotifyStub{}
	dispatcher.pending = newPendingQueue()
	dispatcher.trackMessages = newTrackMessageCache()

	dispatcher.reactAdded(context.Background(), &MessageContext{}, requestFrom("u_ana"), "wanted")

	sent := frontend.Sent()
	if len(sent) == 0 {
		t.Fatal("nothing was sent for an added track")
	}

	for _, msg := range sent {
		if msg.Direct {
			t.Fatalf("%q was sent privately; the room cannot see what was added, "+
				"and nobody but the requester could react to vote on it", msg.Text)
		}
	}
}
