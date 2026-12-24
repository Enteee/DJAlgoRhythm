package webchat

import (
	"testing"

	"djalgorhythm/internal/chat"
)

// roleRoom is a room with one link admin and two guests, all named and
// connected.
type roleRoom struct {
	*testRoom

	admin, alice, bob *client
	aliceCookie       string
}

func newRoleRoom(t *testing.T) *roleRoom {
	t.Helper()

	room := newTestRoom(t, nil)
	aliceCookie := room.join(t, room.frontend.invites.guestToken)

	return &roleRoom{
		testRoom:    room,
		admin:       room.connect(t, room.join(t, room.frontend.invites.adminToken)),
		alice:       room.connect(t, aliceCookie),
		bob:         room.connect(t, room.join(t, room.frontend.invites.guestToken)),
		aliceCookie: aliceCookie,
	}
}

// setRole sends a setRole action from c.
func (c *client) setRole(t *testing.T, target *client, admin bool) {
	t.Helper()

	c.send(t, &clientAction{Type: actionSetRole, UserID: target.self.ID, Admin: admin})
}

// awaitRole waits for c's own hello announcing role.
func (c *client) awaitRole(t *testing.T, role chat.Role) *serverEvent {
	t.Helper()

	return c.await(t, func(e *serverEvent) bool {
		return e.Type == eventHello && e.Self != nil && e.Self.Role == string(role) && e.Invites != nil
	})
}

// awaitError waits for a refusal with the given code.
func (c *client) awaitError(t *testing.T, code string) {
	t.Helper()

	c.await(t, func(e *serverEvent) bool { return e.Type == eventError && e.Code == code })
}

func (r *roleRoom) roleOf(t *testing.T, c *client) chat.Role {
	t.Helper()

	return r.frontend.hub.roleOf(c.self.ID)
}

func TestAdminPromotesAGuestWithoutRevealingTheAdminLink(t *testing.T) {
	r := newRoleRoom(t)

	r.admin.setRole(t, r.alice, true)

	hello := r.alice.awaitRole(t, chat.RoleAdmin)
	if hello.Invites.Admin != "" {
		t.Errorf("A room admin was shown the admin link %q", hello.Invites.Admin)
	}

	if hello.Self.ViaLink {
		t.Error("A room admin is marked as a link admin")
	}

	presence := r.bob.await(t, func(e *serverEvent) bool {
		for _, u := range e.Presence {
			if u.ID == r.alice.self.ID && u.Role == string(chat.RoleAdmin) {
				return true
			}
		}

		return false
	})
	if presence.Type != eventPresence {
		t.Errorf("Promotion reached others as %q, want presence", presence.Type)
	}
}

func TestGuestCannotChangeRoles(t *testing.T) {
	r := newRoleRoom(t)

	r.alice.setRole(t, r.bob, true)
	r.alice.awaitError(t, codeAdminOnly)

	if got := r.roleOf(t, r.bob); got.IsAdmin() {
		t.Errorf("A guest promoted someone: role %q", got)
	}
}

func TestNobodyChangesTheirOwnRole(t *testing.T) {
	r := newRoleRoom(t)

	r.admin.setRole(t, r.admin, false)
	r.admin.awaitError(t, codeOwnRole)

	if got := r.roleOf(t, r.admin); !got.IsAdmin() {
		t.Errorf("An admin demoted themselves: role %q", got)
	}
}

func TestLinkAdminsCannotBeDemoted(t *testing.T) {
	r := newRoleRoom(t)

	r.admin.setRole(t, r.alice, true)
	r.alice.awaitRole(t, chat.RoleAdmin)

	// The room admin tries to demote the admin who has the link.
	r.alice.setRole(t, r.admin, false)
	r.alice.awaitError(t, codeLinkAdmin)

	if got := r.roleOf(t, r.admin); !got.IsAdmin() {
		t.Errorf("A link admin was demoted: role %q", got)
	}
}

func TestRoomAdminsCanBeDemotedAndLoseTheirControls(t *testing.T) {
	r := newRoleRoom(t)

	r.admin.setRole(t, r.alice, true)
	r.alice.awaitRole(t, chat.RoleAdmin)
	r.admin.setRole(t, r.bob, true)
	r.bob.awaitRole(t, chat.RoleAdmin)

	// One room admin demotes another.
	r.alice.setRole(t, r.bob, false)
	r.bob.awaitRole(t, chat.RoleMember)

	// And bob's admin actions are refused from then on.
	r.bob.setRole(t, r.alice, false)
	r.bob.awaitError(t, codeAdminOnly)

	if got := r.roleOf(t, r.alice); !got.IsAdmin() {
		t.Errorf("A demoted admin could still demote: alice is %q", got)
	}
}

func TestPromotionSurvivesAReconnect(t *testing.T) {
	r := newRoleRoom(t)

	r.admin.setRole(t, r.alice, true)
	r.alice.awaitRole(t, chat.RoleAdmin)

	// Same browser, same cookie (still saying member), new socket.
	again := r.connectUnnamed(t, r.aliceCookie)
	if again.self.Role != string(chat.RoleAdmin) {
		t.Errorf("After reconnecting the role is %q, want admin", again.self.Role)
	}

	if again.hello.Invites.Admin != "" {
		t.Error("A room admin was shown the admin link after reconnecting")
	}
}

func TestRoomAdminOpeningTheAdminLinkBecomesALinkAdmin(t *testing.T) {
	r := newRoleRoom(t)

	r.admin.setRole(t, r.alice, true)
	r.alice.awaitRole(t, chat.RoleAdmin)

	r.get(t, joinPath+"?t="+r.frontend.invites.adminToken, r.aliceCookie)

	hello := r.alice.await(t, func(e *serverEvent) bool {
		return e.Type == eventHello && e.Self != nil && e.Self.ViaLink
	})
	if hello.Invites == nil || hello.Invites.Admin == "" {
		t.Error("A link admin was not shown the admin link")
	}

	r.bob.setRole(t, r.alice, false)
	r.bob.awaitError(t, codeAdminOnly)
	r.admin.setRole(t, r.alice, false)
	r.admin.awaitError(t, codeLinkAdmin)
}

func TestSetRoleForAnUnknownUserIsRefused(t *testing.T) {
	r := newRoleRoom(t)

	r.admin.send(t, &clientAction{Type: actionSetRole, UserID: "u_nobody", Admin: true})
	r.admin.awaitError(t, codeUnknownUser)
}

// TestAPromotionSurvivesARestartUntilDemoted: an admin promoted from the
// people list is still one after a restart, without the admin link and still
// demotable; a demotion is remembered too, and a link admin is never recorded
// as promoted (the cookie carries that role).
func TestAPromotionSurvivesARestartUntilDemoted(t *testing.T) {
	store := newMemoryIdentities()

	before := newPhoneRoom(t, store)
	adminCookie := before.join(t, before.frontend.invites.adminToken)
	admin := before.connect(t, adminCookie)
	aliceCookie := before.join(t, before.frontend.invites.guestToken)
	alice := before.connect(t, aliceCookie)
	bobCookie := before.join(t, before.frontend.invites.guestToken)
	bob := before.connect(t, bobCookie)

	admin.setRole(t, alice, true)
	alice.awaitRole(t, chat.RoleAdmin)
	admin.setRole(t, bob, true)
	bob.awaitRole(t, chat.RoleAdmin)
	admin.setRole(t, bob, false)
	bob.awaitRole(t, chat.RoleMember)

	if known := store.user(admin.self.ID); known.RoomAdmin || !known.WasAdmin {
		t.Errorf("the link admin was saved as %+v", known)
	}

	after := newPhoneRoom(t, store)

	again := after.connectUnnamed(t, aliceCookie)
	if again.self.Role != string(chat.RoleAdmin) {
		t.Fatalf("after a restart the promoted admin is %q", again.self.Role)
	}

	if again.hello.Invites.Admin != "" {
		t.Error("a promoted admin was shown the admin link after a restart")
	}

	if bobAgain := after.connectUnnamed(t, bobCookie); bobAgain.self.Role != string(chat.RoleMember) {
		t.Errorf("after a restart the demoted admin is %q", bobAgain.self.Role)
	}

	// Still demotable: the link admin takes the role back.
	adminAgain := after.connectUnnamed(t, adminCookie)
	adminAgain.setRole(t, again, false)
	again.awaitRole(t, chat.RoleMember)

	if store.user(again.self.ID).RoomAdmin {
		t.Error("the demotion after the restart was not saved")
	}
}
