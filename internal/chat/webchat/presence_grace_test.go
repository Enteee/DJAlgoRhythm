package webchat

import (
	"testing"
	"time"

	"github.com/coder/websocket"
)

// awayIn reports whether id is in presence, and whether as away.
func awayIn(presence []wireUser, id string) (listed, away bool) {
	for i := range presence {
		if presence[i].ID == id {
			return true, presence[i].Away
		}
	}

	return false, false
}

// TestSomeoneWhoLeftStaysAwhileAsAway: a phone that locks its screen used to
// blink out of the people list and the big screen at once.
func TestSomeoneWhoLeftStaysAwhileAsAway(t *testing.T) {
	const grace = 300 * time.Millisecond

	room := newTestRoom(t, nil)
	room.frontend.hub.presenceGrace = grace

	watcher := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	leaverCookie := room.join(t, room.frontend.invites.guestToken)
	leaver := room.connect(t, leaverCookie)

	// Before closing: the server's grace starts once it notices, never earlier.
	left := time.Now()

	if err := leaver.socket.Close(websocket.StatusNormalClosure, ""); err != nil {
		t.Fatal(err)
	}

	watcher.await(t, func(e *serverEvent) bool {
		listed, away := awayIn(e.Presence, leaver.self.ID)
		return e.Type == eventPresence && listed && away
	})

	gone := watcher.await(t, func(e *serverEvent) bool {
		listed, _ := awayIn(e.Presence, leaver.self.ID)
		return e.Type == eventPresence && !listed
	})
	if waited := time.Since(left); waited < grace {
		t.Errorf("gone after %v, want at least the %v grace (%+v)", waited, grace, gone.Presence)
	}

	// Coming back is being here again, not away.
	back := room.connectUnnamed(t, leaverCookie)
	if listed, away := awayIn(back.hello.Presence, leaver.self.ID); !listed || away {
		t.Errorf("after coming back: listed %v, away %v; want listed and present", listed, away)
	}
}
