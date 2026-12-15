package webchat

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"djalgorhythm/internal/chat"
)

func TestJoinWithoutTokenIsRefusedByDefault(t *testing.T) {
	room := newTestRoom(t, nil)

	res := room.get(t, joinPath, "")

	if res.status != http.StatusForbidden {
		t.Errorf("Join without a token returned %d, want %d", res.status, http.StatusForbidden)
	}
}

func TestOpenJoinAdmitsGuestsWithoutAToken(t *testing.T) {
	room := newTestRoom(t, &Config{OpenJoin: true})

	guest := room.connect(t, room.join(t, ""))

	if guest.self.Role != string(chat.RoleMember) {
		t.Errorf("Open-join role = %q, want %q", guest.self.Role, chat.RoleMember)
	}
}

func TestOpenJoinStillNeedsTheAdminToken(t *testing.T) {
	room := newTestRoom(t, &Config{OpenJoin: true})

	if res := room.get(t, joinPath+"?t=not-the-admin-token", ""); res.status != http.StatusForbidden {
		t.Errorf("Join with a wrong token returned %d, want %d", res.status, http.StatusForbidden)
	}

	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
	if admin.self.Role != string(chat.RoleAdmin) {
		t.Errorf("Admin role = %q, want %q", admin.self.Role, chat.RoleAdmin)
	}
}

func TestOpenJoinGuestLinkCarriesNoToken(t *testing.T) {
	frontend := newTestFrontend(t, &Config{PublicURL: "http://10.42.0.1/", OpenJoin: true})

	guest, admin := frontend.InviteLinks()

	if guest != "http://10.42.0.1/join" {
		t.Errorf("Guest link = %q, want the bare join path", guest)
	}

	if !strings.Contains(admin, "?t=") {
		t.Errorf("Admin link %q must still carry its token", admin)
	}
}

func TestJoinHonoursNextOnlyWithinTheRoom(t *testing.T) {
	room := newTestRoom(t, nil)
	token := room.frontend.invites.guestToken

	tests := []struct {
		next string
		want string
	}{
		{next: "", want: chatPath},
		{next: "/chat/screen", want: "/chat/screen"},
		{next: "/chat", want: chatPath},
		{next: "/chat/../metrics", want: chatPath},
		{next: "//evil.example/chat", want: chatPath},
		{next: "https://evil.example/", want: chatPath},
		{next: "/chat\\@evil.example", want: chatPath},
		{next: "/elsewhere", want: chatPath},
	}

	for _, tt := range tests {
		t.Run(tt.next, func(t *testing.T) {
			res := room.get(t, joinPath+"?t="+token+"&next="+url.QueryEscape(tt.next), "")

			if res.status != http.StatusSeeOther {
				t.Fatalf("Join returned %d, want %d", res.status, http.StatusSeeOther)
			}

			if got := res.header.Get("Location"); got != tt.want {
				t.Errorf("Join with next=%q redirected to %q, want %q", tt.next, got, tt.want)
			}
		})
	}
}
