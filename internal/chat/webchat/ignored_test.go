package webchat

import (
	"context"
	"testing"
)

func TestAnIgnoredMessageArrivesMarked(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	joiner := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	guest.send(t, &clientAction{Type: actionSend, Text: "hoi zäme"})
	posted := joiner.await(t, func(e *serverEvent) bool { return e.Type == eventMessage && e.Message.Text == "hoi zäme" })

	if posted.Message.Ignored {
		t.Fatal("a new message arrived already marked as ignored")
	}

	if err := room.frontend.MarkIgnored(context.Background(), RoomID, posted.Message.ID); err != nil {
		t.Fatal(err)
	}

	update := joiner.await(t, func(e *serverEvent) bool {
		return e.Type == eventMessage && e.Message.ID == posted.Message.ID && e.Message.Ignored
	})
	if update.Message.Text != "hoi zäme" {
		t.Fatalf("the update changed the text to %q", update.Message.Text)
	}

	// And it stays marked for whoever joins later.
	late := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	for _, msg := range late.hello.History {
		if msg.ID == posted.Message.ID && !msg.Ignored {
			t.Fatal("history lost the mark")
		}
	}
}
