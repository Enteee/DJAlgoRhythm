package webchat

import (
	"context"
	"testing"

	"djalgorhythm/internal/i18n"
)

// TestTheBigScreenReadsItsOwnLanguage: the screen's rotation changes the
// language its own page is rendered in, backlog included, and leaves the
// person behind the kiosk (and their admin chat) in theirs.
func TestTheBigScreenReadsItsOwnLanguage(t *testing.T) {
	room := newTestRoom(t, nil)
	ctx := context.Background()

	kiosk := room.joinWithLang(t, room.frontend.invites.adminToken, i18n.German)
	chat := room.connectUnnamed(t, kiosk)
	chat.chooseName(t, "kiosk")
	screen := room.connectScreen(t, kiosk)

	if _, err := room.frontend.SendText(ctx, RoomID, "", i18n.T("success.duplicate")); err != nil {
		t.Fatal(err)
	}

	german := i18n.For(i18n.German).T("success.duplicate")
	french := i18n.For(i18n.French).T("success.duplicate")

	screen.awaitMessage(t, func(m *wireMessage) bool { return m.Text == german })
	chat.awaitMessage(t, func(m *wireMessage) bool { return m.Text == german })

	// The rotation turns to French: the backlog comes back in French.
	screen.send(t, &clientAction{Type: actionSetLang, Lang: i18n.French})

	replay := screen.await(t, func(e *serverEvent) bool { return e.Type == eventHello && e.History != nil })
	if !historyHas(replay.History, french) {
		t.Fatalf("the screen's backlog stayed untranslated: %+v", replay.History)
	}

	if replay.Self.Lang != i18n.German {
		t.Fatalf("the screen changed the person's language to %q", replay.Self.Lang)
	}

	// The next message: French on the screen, still German in the chat.
	if _, err := room.frontend.SendText(ctx, RoomID, "", i18n.T("success.duplicate")); err != nil {
		t.Fatal(err)
	}

	screen.awaitMessage(t, func(m *wireMessage) bool { return m.Text == french })
	chat.awaitMessage(t, func(m *wireMessage) bool { return m.Text == german })
}

// historyHas reports whether any message in history reads text.
func historyHas(history []wireMessage, text string) bool {
	for i := range history {
		if history[i].Text == text {
			return true
		}
	}

	return false
}
