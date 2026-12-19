package webchat

import (
	"context"
	"testing"
	"time"

	"github.com/coder/websocket/wsjson"
)

// next reads one event, or reports false when none arrives within wait.
func (c *client) next(t *testing.T, wait time.Duration) (*serverEvent, bool) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()

	var event serverEvent
	if err := wsjson.Read(ctx, c.socket, &event); err != nil {
		return nil, false
	}

	return &event, true
}

// nameAndWelcome sets c's name and reports whether the hello that confirms it
// carries the welcome.
func (c *client) nameAndWelcome(t *testing.T, name string) bool {
	t.Helper()

	c.send(t, &clientAction{Type: actionSetName, Name: name})
	hello := c.await(t, func(e *serverEvent) bool {
		return e.Type == eventHello && e.Self != nil && e.Self.Named && e.Self.Name == name
	})
	c.self = hello.Self

	return hello.Welcome
}

// sawWelcome reports whether any event reaching c within a moment carries the
// welcome.
func (c *client) sawWelcome(t *testing.T) bool {
	t.Helper()

	seen := false
	deadline := time.Now().Add(200 * time.Millisecond)

	for time.Now().Before(deadline) {
		event, ok := c.next(t, time.Until(deadline))
		if !ok {
			break
		}

		if event.Welcome {
			seen = true
		}
	}

	return seen
}

func TestTheFirstNameBringsTheWelcomeAndNothingElseDoes(t *testing.T) {
	room := newTestRoom(t, nil)
	bystander := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	cookie := room.join(t, room.frontend.invites.guestToken)
	newcomer := room.connectUnnamed(t, cookie)
	if newcomer.hello.Welcome {
		t.Fatal("the hello on connect carries the welcome; it belongs after the name")
	}

	if !newcomer.nameAndWelcome(t, "Gil") {
		t.Error("the first name did not bring the welcome")
	}

	if bystander.sawWelcome(t) {
		t.Error("someone else's welcome reached a bystander")
	}

	if newcomer.nameAndWelcome(t, "Gilbert") {
		t.Error("a rename brought the welcome again")
	}

	if again := room.connectUnnamed(t, cookie); again.hello.Welcome {
		t.Error("a reconnect brought the welcome again")
	}
}

func TestAReloadBeforeNamingStillGetsTheWelcome(t *testing.T) {
	room := newTestRoom(t, nil)
	cookie := room.join(t, room.frontend.invites.guestToken)

	// Opened, closed before typing a name, opened again.
	room.connectUnnamed(t, cookie)

	if !room.connectUnnamed(t, cookie).nameAndWelcome(t, "Ivy") {
		t.Error("connecting first used the welcome up")
	}
}

func TestTheBigScreenNeverGetsTheWelcomeButItsAdminDoes(t *testing.T) {
	room := newTestRoom(t, nil)
	kiosk := room.join(t, room.frontend.invites.adminToken)

	screen := room.connectScreen(t, kiosk)
	if screen.hello.Welcome {
		t.Error("the screen's hello carries the welcome")
	}

	if !room.connectUnnamed(t, kiosk).nameAndWelcome(t, "Host") {
		t.Error("the kiosk admin's chat did not get the welcome when it named itself")
	}
}

func TestSomeoneKnownBeforeARestartIsNotWelcomedAgain(t *testing.T) {
	store := newMemoryIdentities()

	before := newPhoneRoom(t, store)
	cookie := before.join(t, before.frontend.invites.guestToken)
	before.connectUnnamed(t, cookie).nameAndWelcome(t, "Hal")

	after := newPhoneRoom(t, store)
	back := after.connectUnnamed(t, cookie)

	if !back.self.Named || back.hello.Welcome {
		t.Fatalf("after a restart: named %v, welcome %v; want the name back and no welcome", back.self.Named, back.hello.Welcome)
	}

	if back.nameAndWelcome(t, "Hal B") {
		t.Error("renaming after a restart brought the welcome")
	}
}
