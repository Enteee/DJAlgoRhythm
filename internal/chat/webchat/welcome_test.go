package webchat

import (
	"slices"
	"strings"
	"testing"
)

// welcomesFor counts the welcome messages in the room's history addressed to
// userID, and reports whether any went to the whole room.
func welcomesFor(h *Hub, userID string) (mine int, leaked bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, msg := range h.history {
		if !slices.Contains(msg.text.Keys(), "bot.welcome") {
			continue
		}

		switch msg.visibleTo {
		case userID:
			mine++
		case "":
			leaked = true
		}
	}

	return mine, leaked
}

func TestSomeoneNewIsWelcomedPrivatelyOnce(t *testing.T) {
	room := newTestRoom(t, nil)
	hub := room.frontend.hub
	bystander := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	bystanderWelcomes, _ := welcomesFor(hub, bystander.self.ID)

	cookie := room.join(t, room.frontend.invites.guestToken)
	newcomer := room.connectUnnamed(t, cookie)

	welcome := newcomer.awaitMessage(t, func(m *wireMessage) bool { return m.Private && m.SenderID == botUserID })
	if !strings.Contains(welcome.Text, "Welcome to the party") {
		t.Errorf("the first private message is %q, want the welcome", welcome.Text)
	}

	// Coming back is not joining: a reconnect gets no second welcome. Naming
	// is a round trip through the read loop, which starts after the point
	// where a welcome would have been posted.
	room.connectUnnamed(t, cookie).chooseName(t, "Gil")

	if mine, leaked := welcomesFor(hub, newcomer.self.ID); mine != 1 || leaked {
		t.Errorf("welcomes for the newcomer: %d (leaked %v), want exactly 1 for them alone", mine, leaked)
	}

	if after, _ := welcomesFor(hub, bystander.self.ID); after != bystanderWelcomes {
		t.Errorf("the bystander was welcomed again (%d -> %d)", bystanderWelcomes, after)
	}
}

func TestTheBigScreenIsNotWelcomedButItsAdminIs(t *testing.T) {
	room := newTestRoom(t, nil)
	kiosk := room.join(t, room.frontend.invites.adminToken)

	screen := room.connectScreen(t, kiosk)
	chat := room.connectUnnamed(t, kiosk)
	chat.chooseName(t, "Host")

	if mine, _ := welcomesFor(room.frontend.hub, screen.self.ID); mine != 1 {
		t.Errorf("welcomes for the kiosk admin: %d, want 1, for their chat and not the wall", mine)
	}
}

func TestSomeoneKnownBeforeARestartIsNotWelcomedAgain(t *testing.T) {
	store := newMemoryIdentities()

	before := newPhoneRoom(t, store)
	cookie := before.join(t, before.frontend.invites.guestToken)
	guest := before.connectUnnamed(t, cookie)
	guest.chooseName(t, "Hal")

	after := newPhoneRoom(t, store)
	after.connectUnnamed(t, cookie).chooseName(t, "Hal")

	if mine, _ := welcomesFor(after.frontend.hub, guest.self.ID); mine != 0 {
		t.Errorf("a known guest was welcomed again after a restart (%d)", mine)
	}
}
