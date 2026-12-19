package webchat

import (
	"strings"
	"testing"
	"time"

	"djalgorhythm/internal/core"
)

// play reports a track as playing, the way the dispatcher does.
func (r *testRoom) play(trackID string) {
	r.frontend.UpdateNowPlaying(&core.NowPlaying{TrackID: trackID, Title: trackID, Duration: 3 * time.Minute})
}

// awaitLook waits for a look event and returns its look, nil for the song's own.
func (c *client) awaitLook(t *testing.T) *wireLook {
	t.Helper()

	return c.await(t, func(e *serverEvent) bool { return e.Type == eventLook && e.LookKnown }).Look
}

func (c *client) setLook(t *testing.T, name string) {
	t.Helper()

	c.send(t, &clientAction{Type: actionSetLook, Look: name})
}

func TestAnAdminPicksTheLookForThePlayingSong(t *testing.T) {
	room := newRoleRoom(t)
	room.play("t1")

	room.admin.setLook(t, "julia")

	for _, c := range []*client{room.admin, room.alice} {
		if look := c.awaitLook(t); look == nil || look.Name != "julia" || look.TrackID != "t1" {
			t.Fatalf("look event = %+v, want julia for t1", look)
		}
	}

	// A screen reloading mid-song keeps it.
	screen := room.connectScreen(t, room.join(t, room.frontend.invites.adminToken))
	if look := screen.hello.Look; !screen.hello.LookKnown || look == nil || look.Name != "julia" {
		t.Errorf("hello look = %+v (known %v), want julia", look, screen.hello.LookKnown)
	}

	// The same song reported again keeps it; the next song ends it.
	room.play("t1")
	room.play("t2")

	if look := room.alice.awaitLook(t); look != nil {
		t.Errorf("after the song changed the look is %+v, want the song's own", look)
	}

	if late := room.connect(t, room.join(t, room.frontend.invites.guestToken)); late.hello.Look != nil {
		t.Errorf("a later hello still carries %+v", late.hello.Look)
	}
}

func TestAnEmptyLookGoesBackToTheSongsOwn(t *testing.T) {
	room := newRoleRoom(t)
	room.play("t1")

	room.admin.setLook(t, "tunnel")
	room.alice.awaitLook(t)

	room.admin.setLook(t, "")

	if look := room.alice.awaitLook(t); look != nil {
		t.Errorf("look = %+v, want the song's own", look)
	}
}

func TestOnlyAdminsPickLooksAndOnlyLookNames(t *testing.T) {
	room := newRoleRoom(t)

	room.admin.setLook(t, "julia")
	room.admin.awaitError(t, codeNothingPlaying)

	room.play("t1")

	room.alice.setLook(t, "julia")
	room.alice.awaitError(t, codeAdminOnly)

	for _, name := range []string{"Tunnel!", strings.Repeat("a", 40)} {
		room.admin.setLook(t, name)
		room.admin.awaitError(t, codeUnknownLook)
	}

	hub := room.frontend.hub
	hub.mu.Lock()
	kept := hub.look
	hub.mu.Unlock()

	if kept != nil {
		t.Errorf("a refused pick was kept: %+v", kept)
	}
}
