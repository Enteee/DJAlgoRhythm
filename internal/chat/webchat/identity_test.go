package webchat

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"djalgorhythm/internal/chat"
)

const (
	phoneIP  = "10.42.0.150"
	phoneMAC = "a6:3e:51:0c:77:19"
	// testSecret keeps cookies valid across the two frontends of a restart.
	testSecret = "identity-test-secret"
)

// memoryIdentities is an IdentityStore in memory, shared by the frontends of
// a simulated restart.
type memoryIdentities struct {
	mu      sync.Mutex
	users   map[string]chat.KnownUser
	devices map[string]string
}

func newMemoryIdentities() *memoryIdentities {
	return &memoryIdentities{users: map[string]chat.KnownUser{}, devices: map[string]string{}}
}

func (m *memoryIdentities) LoadIdentities(context.Context) (*chat.Identities, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := &chat.Identities{Users: map[string]chat.KnownUser{}, Devices: map[string]string{}}
	for id, user := range m.users {
		out.Users[id] = user
	}

	for mac, id := range m.devices {
		out.Devices[mac] = id
	}

	return out, nil
}

func (m *memoryIdentities) SaveUser(_ context.Context, user *chat.KnownUser) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	user.WasAdmin = user.WasAdmin || m.users[user.ID].WasAdmin
	m.users[user.ID] = *user

	return nil
}

// user is what the store holds for id, waiting briefly for a save that
// follows a hello rather than racing it.
func (m *memoryIdentities) user(id string) chat.KnownUser {
	deadline := time.Now().Add(time.Second)

	for {
		m.mu.Lock()
		user, ok := m.users[id]
		m.mu.Unlock()

		if ok || time.Now().After(deadline) {
			return user
		}

		time.Sleep(time.Millisecond)
	}
}

func (m *memoryIdentities) SaveDevice(_ context.Context, mac, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.devices[mac]; !ok {
		m.devices[mac] = userID
	}

	return nil
}

// newPhoneRoom starts a room whose network helper knows one phone, saving to
// store.
func newPhoneRoom(t *testing.T, store chat.IdentityStore) *testRoom {
	t.Helper()

	room := newTestRoom(t, &Config{
		SessionSecret: testSecret,
		Devices:       &fakeDevices{granted: map[string]bool{}, macs: map[string]string{phoneIP: phoneMAC}},
	})

	if store != nil {
		room.frontend.UseIdentities(t.Context(), store)
	}

	return room
}

// joinFrom joins without a cookie, the way a captive-portal sheet does, as
// the phone at ip behind nginx.
func (r *testRoom) joinFrom(t *testing.T, token, ip string) string {
	t.Helper()

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		r.server.URL+joinPath+"?t="+token, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	req.Header.Set(realIPHeader, ip)

	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = resp.Body.Close() }()

	for _, cookie := range resp.Cookies() {
		if cookie.Name == sessionCookieName {
			return cookie.Value
		}
	}

	t.Fatalf("join from %s set no session cookie (status %d)", ip, resp.StatusCode)

	return ""
}

func TestAPhoneWithoutItsCookieGetsItsGuestBack(t *testing.T) {
	room := newPhoneRoom(t, nil)
	guestToken := room.frontend.invites.guestToken

	first := room.connectUnnamed(t, room.joinFrom(t, guestToken, phoneIP))
	first.chooseName(t, "Ana")

	// The sheet closed and opened again: no cookie, same phone.
	again := room.connectUnnamed(t, room.joinFrom(t, guestToken, phoneIP))

	if again.self.ID != first.self.ID {
		t.Fatalf("the phone came back as %s, want its guest %s", again.self.ID, first.self.ID)
	}

	if !again.self.Named || again.self.Name != "Ana" {
		t.Errorf("came back as %+v, want named Ana", again.self)
	}

	// Another phone is someone else.
	other := room.connectUnnamed(t, room.joinFrom(t, guestToken, "10.42.0.151"))
	if other.self.ID == first.self.ID || other.self.Named {
		t.Errorf("a phone the box does not know became %+v", other.self)
	}
}

func TestAnAdminsPhoneIsNeverHandedBackByMAC(t *testing.T) {
	room := newPhoneRoom(t, nil)

	admin := room.connectUnnamed(t, room.joinFrom(t, room.frontend.invites.adminToken, phoneIP))
	admin.chooseName(t, "Boss")

	// Someone with the admin's MAC, or the admin's own sheet after a
	// reconnect: a fresh guest with the name, never the admin's ID.
	copycat := room.connectUnnamed(t, room.joinFrom(t, room.frontend.invites.guestToken, phoneIP))

	if copycat.self.ID == admin.self.ID {
		t.Fatal("a cookieless join by MAC was handed the admin's identity")
	}

	if copycat.self.Role != string(chat.RoleMember) || copycat.self.Name != "Boss" || !copycat.self.Named {
		t.Errorf("copycat = %+v, want a named member", copycat.self)
	}
}

func TestAPromotedGuestIsNoLongerHandedBackByMAC(t *testing.T) {
	room := newPhoneRoom(t, nil)

	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
	guest := room.connectUnnamed(t, room.joinFrom(t, room.frontend.invites.guestToken, phoneIP))
	guest.chooseName(t, "Cleo")

	admin.setRole(t, guest, true)
	guest.awaitRole(t, chat.RoleAdmin)

	// Demoting again does not make the MAC safe to trust.
	admin.setRole(t, guest, false)
	guest.awaitRole(t, chat.RoleMember)

	again := room.connectUnnamed(t, room.joinFrom(t, room.frontend.invites.guestToken, phoneIP))
	if again.self.ID == guest.self.ID {
		t.Error("a once-promoted guest's ID was handed back by MAC")
	}
}

func TestNamesAndAdminsSurviveARestart(t *testing.T) {
	store := newMemoryIdentities()

	before := newPhoneRoom(t, store)
	admin := before.connectUnnamed(t, before.joinFrom(t, before.frontend.invites.adminToken, phoneIP))
	admin.chooseName(t, "Boss")

	laptopCookie := before.join(t, before.frontend.invites.guestToken)
	before.connectUnnamed(t, laptopCookie).chooseName(t, "Dana")

	after := newPhoneRoom(t, store)

	// A cookie from before the restart: the name is back.
	laptop := after.connectUnnamed(t, laptopCookie)
	if !laptop.self.Named || laptop.self.Name != "Dana" {
		t.Errorf("after a restart the laptop is %+v, want Dana", laptop.self)
	}

	// The admin's phone without a cookie: the restart forgot the role in
	// memory, but not that this ID must not come back by MAC.
	copycat := after.connectUnnamed(t, after.joinFrom(t, after.frontend.invites.guestToken, phoneIP))
	if copycat.self.ID == admin.self.ID {
		t.Fatal("after a restart, the admin's ID was handed back by MAC")
	}

	if copycat.self.Name != "Boss" {
		t.Errorf("copycat name = %q, want the copied Boss", copycat.self.Name)
	}
}

func TestAGuestsPhoneIsKnownAfterARestart(t *testing.T) {
	store := newMemoryIdentities()

	before := newPhoneRoom(t, store)
	guest := before.connectUnnamed(t, before.joinFrom(t, before.frontend.invites.guestToken, phoneIP))
	guest.chooseName(t, "Eli")

	after := newPhoneRoom(t, store)
	again := after.connectUnnamed(t, after.joinFrom(t, after.frontend.invites.guestToken, phoneIP))

	if again.self.ID != guest.self.ID || again.self.Name != "Eli" {
		t.Errorf("after a restart the phone is %+v, want %s named Eli", again.self, guest.self.ID)
	}
}

func TestAJoinGoesThroughWhenTheHelperIsDown(t *testing.T) {
	room := newTestRoom(t, &Config{Devices: &fakeDevices{granted: map[string]bool{}, fail: true}})

	c := room.connectUnnamed(t, room.joinFrom(t, room.frontend.invites.guestToken, phoneIP))
	if c.self.ID == "" || c.self.Named {
		t.Errorf("joined as %+v, want a new unnamed guest", c.self)
	}
}

func TestOnlyNginxIsBelievedAboutTheClientAddress(t *testing.T) {
	cases := []struct {
		remote, header, want string
	}{
		{"127.0.0.1:50000", phoneIP, phoneIP},
		{"[::1]:50000", phoneIP, phoneIP},
		// A guest talking to us directly claims whatever it likes.
		{"10.42.0.151:50000", phoneIP, ""},
		// The kiosk: loopback, no header.
		{"127.0.0.1:50000", "", ""},
		{"127.0.0.1:50000", "not-an-ip", ""},
	}

	for _, tc := range cases {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, joinPath, http.NoBody)
		req.RemoteAddr = tc.remote

		if tc.header != "" {
			req.Header.Set(realIPHeader, tc.header)
		}

		if got := clientIP(req); got != tc.want {
			t.Errorf("clientIP(%s, %q) = %q, want %q", tc.remote, tc.header, got, tc.want)
		}
	}
}

// joinWithCookieFrom re-joins with a session cookie, as the phone at ip.
func (r *testRoom) joinWithCookieFrom(t *testing.T, token, cookie, ip string) {
	t.Helper()

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		r.server.URL+joinPath+"?t="+token, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	req.Header.Set(realIPHeader, ip)
	// #nosec G124 -- a request cookie carries no attributes.
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: cookie})

	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("join with a cookie returned %d", resp.StatusCode)
	}
}

// TestTheBrowsersCookieWinsAndLendsItsUserToTheSheet: someone joined in
// their browser with a cookie from before the phone was ever seen. Scanning
// the QR code again from that browser keeps the cookie's user and claims the
// phone for it, so the portal sheet, which has no cookies, finds the same
// person.
func TestTheBrowsersCookieWinsAndLendsItsUserToTheSheet(t *testing.T) {
	room := newPhoneRoom(t, nil)
	guestToken := room.frontend.invites.guestToken

	// A cookie minted without any device (an older join, or another network).
	browserCookie := room.join(t, guestToken)
	browser := room.connectUnnamed(t, browserCookie)
	browser.chooseName(t, "Fay")

	room.joinWithCookieFrom(t, guestToken, browserCookie, phoneIP)

	if again := room.connectUnnamed(t, browserCookie); again.self.ID != browser.self.ID {
		t.Fatalf("the cookie's user changed to %s", again.self.ID)
	}

	sheet := room.connectUnnamed(t, room.joinFrom(t, guestToken, phoneIP))
	if sheet.self.ID != browser.self.ID || sheet.self.Name != "Fay" {
		t.Errorf("the sheet is %+v, want the browser's user %s", sheet.self, browser.self.ID)
	}
}

// TestACookieNeverTakesOverAClaimedDevice: the device stays with whoever
// claimed it first, whatever cookie shows up from it later.
func TestACookieNeverTakesOverAClaimedDevice(t *testing.T) {
	room := newPhoneRoom(t, nil)
	guestToken := room.frontend.invites.guestToken

	owner := room.connectUnnamed(t, room.joinFrom(t, guestToken, phoneIP))

	otherCookie := room.join(t, guestToken)
	other := room.connectUnnamed(t, otherCookie)
	room.joinWithCookieFrom(t, guestToken, otherCookie, phoneIP)

	sheet := room.connectUnnamed(t, room.joinFrom(t, guestToken, phoneIP))
	if sheet.self.ID != owner.self.ID || sheet.self.ID == other.self.ID {
		t.Errorf("the sheet is %s, want the first owner %s", sheet.self.ID, owner.self.ID)
	}
}
