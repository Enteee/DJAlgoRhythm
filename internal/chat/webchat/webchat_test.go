package webchat

import (
	"strings"
	"testing"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/chat/chattest"
)

// Frontend must satisfy the interface the dispatcher talks to.
var _ chat.Frontend = (*Frontend)(nil)

// newTestFrontend builds a frontend with deterministic configuration.
func newTestFrontend(t *testing.T, config *Config) *Frontend {
	t.Helper()

	if config == nil {
		config = &Config{}
	}

	if config.PublicURL == "" {
		config.PublicURL = "http://127.0.0.1:8080"
	}

	frontend, err := NewFrontend(config, zap.NewNop())
	if err != nil {
		t.Fatalf("NewFrontend returned error: %v", err)
	}

	return frontend
}

func TestWebchatCompliance(t *testing.T) {
	chattest.RunComplianceSuite(t, chattest.Options{
		New: func(t *testing.T) chat.Frontend {
			t.Helper()

			return newTestFrontend(t, nil)
		},
		WantRoomID: RoomID,
	})
}

func TestInviteRoles(t *testing.T) {
	frontend := newTestFrontend(t, nil)

	guestToken := frontend.invites.guestToken
	adminToken := frontend.invites.adminToken

	if guestToken == adminToken {
		t.Fatal("Guest and admin tokens must differ")
	}

	tests := []struct {
		name      string
		token     string
		wantOK    bool
		wantAdmin bool
	}{
		{name: "Guest token", token: guestToken, wantOK: true, wantAdmin: false},
		{name: "Admin token", token: adminToken, wantOK: true, wantAdmin: true},
		{name: "Unknown token", token: "deadbeef", wantOK: false, wantAdmin: false},
		{name: "Empty token", token: "", wantOK: false, wantAdmin: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			role, ok := frontend.invites.roleFor(tt.token)
			if ok != tt.wantOK {
				t.Errorf("roleFor(%q) ok = %v, want %v", tt.token, ok, tt.wantOK)
			}
			if role.IsAdmin() != tt.wantAdmin {
				t.Errorf("roleFor(%q) admin = %v, want %v", tt.token, role.IsAdmin(), tt.wantAdmin)
			}
		})
	}
}

func TestInviteLinksPointAtPublicURL(t *testing.T) {
	frontend := newTestFrontend(t, &Config{PublicURL: "https://dj.party.lan/"})

	guest, admin := frontend.InviteLinks()

	for _, link := range []string{guest, admin} {
		if got := link[:len("https://dj.party.lan/join?t=")]; got != "https://dj.party.lan/join?t=" {
			t.Errorf("Invite link %q does not start with the public URL and join path", link)
		}
	}

	if guest == admin {
		t.Error("Guest and admin links must differ")
	}
}

func TestSessionRoundTrip(t *testing.T) {
	codec := newSessionCodec([]byte("test-secret"), false)
	original := session{UserID: "u_abc", Role: chat.RoleAdmin}

	encoded, err := codec.encode(original)
	if err != nil {
		t.Fatalf("encode returned error: %v", err)
	}

	decoded, err := codec.decode(encoded)
	if err != nil {
		t.Fatalf("decode returned error: %v", err)
	}

	if decoded != original {
		t.Errorf("Round trip changed the session: %+v -> %+v", original, decoded)
	}
}

func TestSessionRejectsTampering(t *testing.T) {
	codec := newSessionCodec([]byte("test-secret"), false)

	encoded, err := codec.encode(session{UserID: "u_abc", Role: chat.RoleMember})
	if err != nil {
		t.Fatalf("encode returned error: %v", err)
	}

	tests := []struct {
		name  string
		value string
	}{
		{name: "Flipped payload byte", value: "X" + encoded[1:]},
		{name: "Missing signature", value: encoded[:len(encoded)-4]},
		{name: "No separator", value: "notasignedcookie"},
		{name: "Empty", value: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := codec.decode(tt.value); err == nil {
				t.Errorf("decode(%q) accepted a tampered cookie", tt.value)
			}
		})
	}
}

func TestSessionRejectsForeignSecret(t *testing.T) {
	encoded, err := newSessionCodec([]byte("secret-a"), false).encode(session{UserID: "u_abc"})
	if err != nil {
		t.Fatalf("encode returned error: %v", err)
	}

	if _, err := newSessionCodec([]byte("secret-b"), false).decode(encoded); err == nil {
		t.Error("A cookie signed with a different secret was accepted")
	}
}

func TestResolvePublicURL(t *testing.T) {
	tests := []struct {
		name       string
		configured string
		host       string
		port       int
		expected   string
	}{
		{
			name:       "Explicit configuration wins",
			configured: "https://dj.party.lan",
			host:       "0.0.0.0",
			port:       8080,
			expected:   "https://dj.party.lan",
		},
		{
			name:       "Trailing slash trimmed",
			configured: "https://dj.party.lan/",
			expected:   "https://dj.party.lan",
		},
		{
			name:     "Concrete host is used as-is",
			host:     "127.0.0.1",
			port:     8080,
			expected: "http://127.0.0.1:8080",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ResolvePublicURL(tt.configured, tt.host, tt.port); got != tt.expected {
				t.Errorf("ResolvePublicURL() = %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestResolvePublicURLAvoidsWildcardHosts(t *testing.T) {
	// A wildcard bind is not reachable from a phone, so it must be replaced
	// with something concrete or the QR code is useless.
	for _, host := range []string{"", "0.0.0.0", "::"} {
		got := ResolvePublicURL("", host, 8080)

		for _, bad := range []string{"0.0.0.0", "[::]", "://:"} {
			if strings.Contains(got, bad) {
				t.Errorf("ResolvePublicURL(host=%q) = %q, which still contains %q", host, got, bad)
			}
		}
	}
}

func TestIsHTTPS(t *testing.T) {
	tests := []struct {
		url      string
		expected bool
	}{
		{url: "https://dj.party.lan", expected: true},
		{url: "HTTPS://dj.party.lan", expected: true},
		{url: "http://127.0.0.1:8080", expected: false},
		{url: "", expected: false},
	}

	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			if got := isHTTPS(tt.url); got != tt.expected {
				t.Errorf("isHTTPS(%q) = %v, want %v", tt.url, got, tt.expected)
			}
		})
	}
}
