package webchat

import (
	"context"
	"net/http"
	"testing"

	"github.com/coder/websocket"
)

// connectScreen dials the room the way the big screen does.
func (r *testRoom) connectScreen(t *testing.T, cookie string) *client {
	t.Helper()

	socket, resp, err := websocket.Dial(context.Background(), r.socketURL()+"?screen=1", &websocket.DialOptions{
		HTTPHeader: http.Header{"Cookie": []string{sessionCookieName + "=" + cookie}},
	})
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}

	if err != nil {
		t.Fatalf("WebSocket dial failed: %v", err)
	}

	t.Cleanup(func() { _ = socket.CloseNow() })

	c := &client{socket: socket}
	c.hello = c.await(t, func(e *serverEvent) bool { return e.Type == eventHello && e.Self != nil })
	c.self = c.hello.Self

	return c
}

// presentIDs is who a presence list names.
func presentIDs(users []wireUser) map[string]bool {
	out := make(map[string]bool, len(users))
	for _, user := range users {
		out[user.ID] = true
	}

	return out
}

// TestTheBigScreenIsNotAGuest: the wall used to list itself as an unnamed
// "guest-…", because it joins like any phone.
func TestTheBigScreenIsNotAGuest(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	kiosk := room.join(t, room.frontend.invites.adminToken)
	screen := room.connectScreen(t, kiosk)

	present := presentIDs(screen.hello.Presence)
	if present[screen.self.ID] {
		t.Fatalf("presence %v lists the screen", screen.hello.Presence)
	}

	if !present[guest.self.ID] {
		t.Fatalf("presence %v lost the guest", screen.hello.Presence)
	}

	// The same person opening the chat beside the screen is someone in the
	// room, and stays so when the screen goes away.
	chat := room.connect(t, kiosk)

	if err := screen.socket.Close(websocket.StatusNormalClosure, ""); err != nil {
		t.Fatal(err)
	}

	event := guest.await(t, func(e *serverEvent) bool {
		return e.Type == eventPresence && len(e.Presence) == 2
	})
	if !presentIDs(event.Presence)[chat.self.ID] {
		t.Fatalf("presence %v, want the admin's chat in it", event.Presence)
	}
}
