package webchat

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/i18n"
)

const (
	// eventWaitTimeout bounds how long a test waits for an expected event.
	eventWaitTimeout = 5 * time.Second
	// negativeWaitWindow is how long a test waits to be convinced that
	// something it does not want did not happen.
	negativeWaitWindow = 250 * time.Millisecond
)

// testRoom is a frontend wired to an httptest server.
type testRoom struct {
	frontend *Frontend
	server   *httptest.Server
	inbound  chan *chat.Message
}

// newTestRoom starts a web chat served by an httptest server, with the
// dispatcher's message handler replaced by a channel.
func newTestRoom(t *testing.T, config *Config) *testRoom {
	t.Helper()

	if config == nil {
		config = &Config{}
	}

	frontend, err := NewFrontend(config, zap.NewNop())
	if err != nil {
		t.Fatalf("NewFrontend returned error: %v", err)
	}

	mux := http.NewServeMux()
	for _, pattern := range MountPaths() {
		mux.Handle(pattern, frontend.Handler())
	}

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	inbound := make(chan *chat.Message, 16)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	if err := frontend.Start(ctx); err != nil {
		t.Fatalf("Start returned error: %v", err)
	}

	go func() {
		_ = frontend.Listen(ctx, func(msg *chat.Message) { inbound <- msg })
	}()

	// Listen registers the handler before blocking; wait for it to land.
	waitFor(t, frontend.hub.deliverHandlerRegistered, "message handler registration")

	return &testRoom{frontend: frontend, server: server, inbound: inbound}
}

// waitFor polls until done returns true or the timeout expires.
func waitFor(t *testing.T, done func() bool, what string) {
	t.Helper()

	deadline := time.Now().Add(eventWaitTimeout)
	for time.Now().Before(deadline) {
		if done() {
			return
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatalf("Timed out waiting for %s", what)
}

// httpResult is the part of a response the tests care about, captured so the
// body can be closed before returning.
type httpResult struct {
	status  int
	cookies []*http.Cookie
	// rawBody is always captured; body is set by getBody for tests that assert
	// on content.
	rawBody string
	body    string
	// header is the response header, for assertions about how something is
	// served rather than what it contains.
	header http.Header
}

// cookie returns the named cookie value, or "" when absent.
func (res *httpResult) cookie(name string) string {
	for _, c := range res.cookies {
		if c.Name == name {
			return c.Value
		}
	}

	return ""
}

// get performs a GET without following redirects. A non-empty cookie is sent
// as the session cookie, the way a browser would.
func (r *testRoom) get(t *testing.T, path, cookie string) *httpResult {
	t.Helper()

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, r.server.URL+path, http.NoBody)
	if err != nil {
		t.Fatalf("Failed to build request for %s: %v", path, err)
	}

	if cookie != "" {
		// #nosec G124 -- a request cookie carries no attributes; only the
		// server's Set-Cookie needs Secure, HttpOnly and SameSite.
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: cookie})
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Request for %s failed: %v", path, err)
	}

	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("Failed to read the response body for %s: %v", path, err)
	}

	return &httpResult{
		status:  resp.StatusCode,
		cookies: resp.Cookies(),
		rawBody: string(body),
		header:  resp.Header,
	}
}

// getBody performs a GET and keeps the response body for assertions.
func (r *testRoom) getBody(t *testing.T, path, cookie string) *httpResult {
	t.Helper()

	res := r.get(t, path, cookie)
	res.body = res.rawBody

	return res
}

// join exchanges an invite token for a session cookie.
func (r *testRoom) join(t *testing.T, token string) string {
	t.Helper()

	res := r.get(t, joinPath+"?t="+token, "")

	if res.status != http.StatusSeeOther {
		t.Fatalf("Join returned %d, expected %d", res.status, http.StatusSeeOther)
	}

	cookie := res.cookie(sessionCookieName)
	if cookie == "" {
		t.Fatal("Join did not set a session cookie")
	}

	return cookie
}

// socketURL renders the room's WebSocket URL.
func (r *testRoom) socketURL() string {
	return strings.Replace(r.server.URL, "http://", "ws://", 1) + socketPath
}

// dial opens a WebSocket carrying the given session cookie.
func (r *testRoom) dial(t *testing.T, cookie string) *websocket.Conn {
	t.Helper()

	socket, resp, err := websocket.Dial(context.Background(), r.socketURL(), &websocket.DialOptions{
		HTTPHeader: http.Header{"Cookie": []string{sessionCookieName + "=" + cookie}},
	})

	// The handshake response carries a body that has to be released even on
	// a successful upgrade.
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}

	if err != nil {
		t.Fatalf("WebSocket dial failed: %v", err)
	}

	t.Cleanup(func() { _ = socket.CloseNow() })

	return socket
}

// client is a connected WebSocket test client.
type client struct {
	socket *websocket.Conn
	hello  *serverEvent
	self   *wireUser
}

// connect dials the room and picks a display name, which the server requires
// before anyone may post. This is what a fully joined participant looks like.
func (r *testRoom) connect(t *testing.T, cookie string) *client {
	t.Helper()

	c := r.connectUnnamed(t, cookie)
	c.chooseName(t, "member-"+strings.TrimPrefix(c.self.ID, "u_")[:4])

	return c
}

// connectUnnamed dials the room and consumes hello without choosing a name,
// for tests that exercise the join-time name requirement itself.
func (r *testRoom) connectUnnamed(t *testing.T, cookie string) *client {
	t.Helper()

	c := &client{socket: r.dial(t, cookie)}
	c.hello = c.await(t, func(e *serverEvent) bool { return e.Type == eventHello && e.Self != nil })
	c.self = c.hello.Self

	return c
}

// chooseName sets the client's display name and waits for confirmation.
func (c *client) chooseName(t *testing.T, name string) {
	t.Helper()

	c.send(t, &clientAction{Type: actionSetName, Name: name})
	c.self = c.await(t, func(e *serverEvent) bool {
		return e.Type == eventHello && e.Self != nil && e.Self.Named
	}).Self
}

// send writes one action.
func (c *client) send(t *testing.T, action *clientAction) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), eventWaitTimeout)
	defer cancel()

	if err := wsjson.Write(ctx, c.socket, action); err != nil {
		t.Fatalf("Failed to send %s: %v", action.Type, err)
	}
}

// await reads events until one matches, or the timeout expires.
func (c *client) await(t *testing.T, match func(*serverEvent) bool) *serverEvent {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), eventWaitTimeout)
	defer cancel()

	for {
		var event serverEvent
		if err := wsjson.Read(ctx, c.socket, &event); err != nil {
			t.Fatalf("Failed to read an expected event: %v", err)
		}

		if match(&event) {
			return &event
		}
	}
}

// awaitMessage waits for a posted message matching the predicate.
func (c *client) awaitMessage(t *testing.T, match func(*wireMessage) bool) *wireMessage {
	t.Helper()

	event := c.await(t, func(e *serverEvent) bool {
		return e.Type == eventMessage && e.Message != nil && match(e.Message)
	})

	return event.Message
}

func TestGuestJoinAndSend(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	if guest.self.Role != string(chat.RoleMember) {
		t.Errorf("Guest role = %q, want %q", guest.self.Role, chat.RoleMember)
	}

	guest.send(t, &clientAction{Type: actionSetName, Name: "Alice"})
	guest.await(t, func(e *serverEvent) bool {
		return e.Type == eventPresence && len(e.Presence) == 1 && e.Presence[0].Name == "Alice"
	})

	guest.send(t, &clientAction{Type: actionSend, Text: "play some arctic monkeys"})

	posted := guest.awaitMessage(t, func(m *wireMessage) bool { return m.Kind == kindUser })

	if posted.Text != "play some arctic monkeys" {
		t.Errorf("Posted text = %q", posted.Text)
	}

	if posted.SenderName != "Alice" {
		t.Errorf("Posted sender = %q, want Alice", posted.SenderName)
	}

	assertDispatcherGot(t, room, guest.self.ID)
}

// assertDispatcherGot checks the next inbound message carries the room and
// sender the dispatcher needs to act on it.
func assertDispatcherGot(t *testing.T, room *testRoom, senderID string) {
	t.Helper()

	select {
	case inbound := <-room.inbound:
		if inbound.ChatID != RoomID {
			t.Errorf("Inbound ChatID = %q, want %q", inbound.ChatID, RoomID)
		}

		if inbound.SenderID != senderID {
			t.Errorf("Inbound SenderID = %q, want %q", inbound.SenderID, senderID)
		}

		if !inbound.IsGroup {
			t.Error("Inbound message should be marked as a group message")
		}
	case <-time.After(eventWaitTimeout):
		t.Fatal("The dispatcher never received the message")
	}
}

func TestReactionsToggle(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	guest.send(t, &clientAction{Type: actionSend, Text: "a track"})
	posted := guest.awaitMessage(t, func(m *wireMessage) bool { return m.Kind == kindUser })

	guest.send(t, &clientAction{Type: actionReact, MessageID: posted.ID, Emoji: "🔥"})
	guest.await(t, func(e *serverEvent) bool {
		return e.Type == eventReaction && e.Reaction.Emoji == "🔥" && len(e.Reaction.Users) == 1
	})

	// Reacting again removes it, which is what makes an un-react lower a
	// community-approval count immediately.
	guest.send(t, &clientAction{Type: actionReact, MessageID: posted.ID, Emoji: "🔥"})
	guest.await(t, func(e *serverEvent) bool {
		return e.Type == eventReaction && e.Reaction.Emoji == "🔥" && len(e.Reaction.Users) == 0
	})
}

func TestURLsReachTheDispatcher(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	guest.send(t, &clientAction{
		Type: actionSend,
		Text: "this one https://open.spotify.com/track/4uLU6hMCjMI75M1A2tKUQC please",
	})

	select {
	case inbound := <-room.inbound:
		// Without URLs the dispatcher classifies the message as free text and
		// sends it to the LLM instead of treating it as a Spotify link.
		if len(inbound.URLs) != 1 {
			t.Fatalf("Inbound URLs = %v, want exactly one", inbound.URLs)
		}
		if !strings.Contains(inbound.URLs[0], "open.spotify.com") {
			t.Errorf("Inbound URL = %q", inbound.URLs[0])
		}
	case <-time.After(eventWaitTimeout):
		t.Fatal("The dispatcher never received the message")
	}
}

func TestJoinRejectsUnknownToken(t *testing.T) {
	room := newTestRoom(t, nil)

	res := room.get(t, joinPath+"?t=not-a-real-token", "")

	if res.status != http.StatusForbidden {
		t.Errorf("Join with a bad token returned %d, want %d", res.status, http.StatusForbidden)
	}
}

func TestSocketRequiresASession(t *testing.T) {
	room := newTestRoom(t, nil)

	socket, resp, err := websocket.Dial(context.Background(), room.socketURL(), nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}

	if err == nil {
		_ = socket.CloseNow()

		t.Error("Dialing without a session cookie succeeded; the room must require an invite")
	}
}

func TestAdminInviteGrantsAdminRole(t *testing.T) {
	room := newTestRoom(t, nil)
	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))

	if admin.self.Role != string(chat.RoleAdmin) {
		t.Fatalf("Admin role = %q, want %q", admin.self.Role, chat.RoleAdmin)
	}

	isAdmin, err := room.frontend.IsUserAdmin(context.Background(), RoomID, admin.self.ID)
	if err != nil {
		t.Fatalf("IsUserAdmin returned error: %v", err)
	}

	if !isAdmin {
		t.Error("IsUserAdmin should report true for a user who joined via the admin link")
	}
}

func TestGuestIsNotAdmin(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	isAdmin, err := room.frontend.IsUserAdmin(context.Background(), RoomID, guest.self.ID)
	if err != nil {
		t.Fatalf("IsUserAdmin returned error: %v", err)
	}

	if isAdmin {
		t.Error("A guest must not be an admin; this gates priority requests")
	}
}

func TestOnlyTheRequesterCanConfirmTheirTrack(t *testing.T) {
	room := newTestRoom(t, nil)

	requester := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	bystander := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	origin := &chat.Message{ID: "1", ChatID: RoomID, SenderID: requester.self.ID, SenderName: "Alice"}

	approved := make(chan bool, 1)
	go func() {
		ok, _ := room.frontend.AwaitApproval(context.Background(), origin, i18n.Raw("Is this the one?"), 30)
		approved <- ok
	}()

	prompt := requester.awaitMessage(t, func(m *wireMessage) bool { return m.Question != nil })

	if prompt.Question.TargetID != requester.self.ID {
		t.Errorf("Question target = %q, want the requester %q", prompt.Question.TargetID, requester.self.ID)
	}

	// A bystander's answer must be refused rather than resolving the prompt.
	bystander.send(t, &clientAction{Type: actionAnswer, QuestionID: prompt.Question.ID, Approved: true})
	bystander.await(t, func(e *serverEvent) bool { return e.Type == eventError })

	select {
	case <-approved:
		t.Fatal("A bystander's answer resolved the requester's prompt")
	case <-time.After(negativeWaitWindow):
	}

	requester.send(t, &clientAction{Type: actionAnswer, QuestionID: prompt.Question.ID, Approved: true})

	select {
	case ok := <-approved:
		if !ok {
			t.Error("AwaitApproval returned false after the requester approved")
		}
	case <-time.After(eventWaitTimeout):
		t.Fatal("AwaitApproval never returned")
	}
}

func TestGuestCannotAnswerAnAdminQuestion(t *testing.T) {
	room := newTestRoom(t, nil)

	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	origin := &chat.Message{ID: "1", ChatID: RoomID, SenderID: guest.self.ID, SenderName: "Bob"}

	approved := make(chan bool, 1)
	go func() {
		ok, _ := room.frontend.AwaitAdminApproval(context.Background(), origin,
			"Arctic Monkeys - Do I Wanna Know?", "https://example.invalid", "indie", 30)
		approved <- ok
	}()

	prompt := admin.awaitMessage(t, func(m *wireMessage) bool { return m.Question != nil })

	if !prompt.Question.AdminOnly {
		t.Error("An admin approval prompt must be marked admin-only")
	}

	if !prompt.Private {
		t.Error("An admin approval prompt should be private, keeping the decision out of the room's view")
	}

	guest.send(t, &clientAction{Type: actionAnswer, QuestionID: prompt.Question.ID, Approved: true})
	guest.await(t, func(e *serverEvent) bool { return e.Type == eventError })

	select {
	case <-approved:
		t.Fatal("A guest approved a track through an admin-only prompt")
	case <-time.After(negativeWaitWindow):
	}

	admin.send(t, &clientAction{Type: actionAnswer, QuestionID: prompt.Question.ID, Approved: true})

	select {
	case ok := <-approved:
		if !ok {
			t.Error("AwaitAdminApproval returned false after an admin approved")
		}
	case <-time.After(eventWaitTimeout):
		t.Fatal("AwaitAdminApproval never returned")
	}
}

func TestCommunityApprovalIgnoresTheRequester(t *testing.T) {
	room := newTestRoom(t, &Config{CommunityApproval: 1})

	requester := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	other := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	messageID, err := room.frontend.SendText(context.Background(), RoomID, "", i18n.Raw("React to approve"))
	if err != nil {
		t.Fatalf("SendText returned error: %v", err)
	}

	approved := make(chan bool, 1)
	go func() {
		ok, _ := room.frontend.AwaitCommunityApproval(context.Background(), messageID, 1, 10, requester.self.ID)
		approved <- ok
	}()

	thumbsUp := string(chat.ReactionThumbsUp)

	// The requester's own reaction must not count, or anyone could approve
	// their own track.
	requester.send(t, &clientAction{Type: actionReact, MessageID: messageID, Emoji: thumbsUp})
	requester.await(t, func(e *serverEvent) bool { return e.Type == eventReaction })

	select {
	case <-approved:
		t.Fatal("The requester's own reaction approved their track")
	case <-time.After(negativeWaitWindow):
	}

	other.send(t, &clientAction{Type: actionReact, MessageID: messageID, Emoji: thumbsUp})

	select {
	case ok := <-approved:
		if !ok {
			t.Error("AwaitCommunityApproval returned false after the threshold was met")
		}
	case <-time.After(eventWaitTimeout):
		t.Fatal("AwaitCommunityApproval never returned")
	}
}

func TestPrivateMessagesStayPrivate(t *testing.T) {
	room := newTestRoom(t, nil)

	recipient := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	other := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	if _, err := room.frontend.SendDirectMessage(context.Background(), recipient.self.ID, i18n.Raw("just for you")); err != nil {
		t.Fatalf("SendDirectMessage returned error: %v", err)
	}

	got := recipient.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "just for you" })

	if !got.Private {
		t.Error("A direct message must be marked private")
	}

	// Prove the other client does not receive it: a later broadcast must be
	// the first message it sees.
	if _, err := room.frontend.SendText(context.Background(), RoomID, "", i18n.Raw("everyone sees this")); err != nil {
		t.Fatalf("SendText returned error: %v", err)
	}

	next := other.awaitMessage(t, func(*wireMessage) bool { return true })

	if next.Text != "everyone sees this" {
		t.Errorf("Another client saw %q; direct messages leaked", next.Text)
	}
}

func TestGuestsNeverSeeTheAdminInvite(t *testing.T) {
	room := newTestRoom(t, nil)

	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	if guest.hello.Invites == nil {
		t.Fatal("Hello carried no invite links")
	}

	if guest.hello.Invites.Guest == "" {
		t.Error("A guest should receive the guest invite link")
	}

	if guest.hello.Invites.Admin != "" {
		t.Errorf("A guest received the admin invite link: %q", guest.hello.Invites.Admin)
	}
}

func TestAdminSeesBothInvites(t *testing.T) {
	room := newTestRoom(t, nil)

	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))

	if admin.hello.Invites == nil {
		t.Fatal("Hello carried no invite links")
	}

	if admin.hello.Invites.Guest == "" || admin.hello.Invites.Admin == "" {
		t.Errorf("An admin should receive both links, got %+v", admin.hello.Invites)
	}
}

func TestHistoryIsReplayedOnReconnect(t *testing.T) {
	room := newTestRoom(t, nil)

	cookie := room.join(t, room.frontend.invites.guestToken)
	first := room.connect(t, cookie)

	first.send(t, &clientAction{Type: actionSend, Text: "remember me"})
	first.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "remember me" })

	// Reconnecting with the same cookie keeps the identity and replays history.
	again := room.connectUnnamed(t, cookie)

	if again.self.ID != first.self.ID {
		t.Errorf("Reconnect changed the identity: %q then %q", first.self.ID, again.self.ID)
	}

	found := false

	for _, msg := range again.hello.History {
		if msg.Text == "remember me" {
			found = true

			break
		}
	}

	if !found {
		t.Error("History was not replayed to the reconnecting client")
	}
}

func TestAdminLinkUpgradesAnExistingGuest(t *testing.T) {
	room := newTestRoom(t, nil)

	guestCookie := room.join(t, room.frontend.invites.guestToken)
	guest := room.connect(t, guestCookie)

	// Opening the admin link in the same browser must promote that identity
	// rather than minting a second user.
	upgraded := room.get(t, joinPath+"?t="+room.frontend.invites.adminToken, guestCookie).cookie(sessionCookieName)

	if upgraded == "" {
		t.Fatal("The admin link did not set a session cookie")
	}

	admin := room.connect(t, upgraded)

	if admin.self.ID != guest.self.ID {
		t.Errorf("The admin link minted a new identity %q instead of upgrading %q",
			admin.self.ID, guest.self.ID)
	}

	if admin.self.Role != string(chat.RoleAdmin) {
		t.Errorf("Role after using the admin link = %q, want %q", admin.self.Role, chat.RoleAdmin)
	}
}

func TestReplyToIsCarriedOnTheMessage(t *testing.T) {
	room := newTestRoom(t, nil)

	first := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	second := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	first.send(t, &clientAction{Type: actionSend, Text: "anyone got requests?"})
	original := first.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "anyone got requests?" })

	// The inline reply box posts with replyTo set; clients render the quote
	// from it, so it has to survive the round trip to every recipient.
	second.send(t, &clientAction{
		Type:    actionSend,
		Text:    "arctic monkeys please",
		ReplyTo: original.ID,
	})

	reply := second.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "arctic monkeys please" })

	if reply.ReplyTo != original.ID {
		t.Errorf("Reply carries replyTo %q, want %q", reply.ReplyTo, original.ID)
	}

	// And the other client sees it too, not just the sender.
	seen := first.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "arctic monkeys please" })
	if seen.ReplyTo != original.ID {
		t.Errorf("Other client sees replyTo %q, want %q", seen.ReplyTo, original.ID)
	}
}

func TestReplyToSurvivesHistoryReplay(t *testing.T) {
	room := newTestRoom(t, nil)

	cookie := room.join(t, room.frontend.invites.guestToken)
	client := room.connect(t, cookie)

	client.send(t, &clientAction{Type: actionSend, Text: "original"})
	original := client.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "original" })

	client.send(t, &clientAction{Type: actionSend, Text: "quoted reply", ReplyTo: original.ID})
	client.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "quoted reply" })

	// Reconnecting must still render the quote, so replyTo has to be stored
	// rather than only broadcast.
	again := room.connectUnnamed(t, cookie)

	for _, msg := range again.hello.History {
		if msg.Text == "quoted reply" {
			if msg.ReplyTo != original.ID {
				t.Errorf("Replayed reply carries replyTo %q, want %q", msg.ReplyTo, original.ID)
			}

			return
		}
	}

	t.Error("The reply was not present in the replayed history")
}

func TestNewMemberIsNotNamedUntilTheyChoose(t *testing.T) {
	room := newTestRoom(t, nil)

	cookie := room.join(t, room.frontend.invites.guestToken)
	client := room.connectUnnamed(t, cookie)

	// Clients prompt for a name on this flag, so a fresh member must report
	// false even though they already have a generated placeholder.
	if client.self.Named {
		t.Error("A fresh member reports Named=true; clients would skip the name prompt")
	}

	if client.self.Name == "" {
		t.Error("A fresh member should still have a usable placeholder name")
	}

	client.send(t, &clientAction{Type: actionSetName, Name: "Alice"})

	self := client.await(t, func(e *serverEvent) bool {
		return e.Type == eventHello && e.Self != nil
	}).Self

	if self.Name != "Alice" {
		t.Errorf("Name after choosing = %q, want Alice", self.Name)
	}

	if !self.Named {
		t.Error("Named should be true once a member has chosen a name")
	}
}

func TestChosenNameSurvivesReconnect(t *testing.T) {
	room := newTestRoom(t, nil)

	cookie := room.join(t, room.frontend.invites.guestToken)
	first := room.connect(t, cookie)

	first.send(t, &clientAction{Type: actionSetName, Name: "Alice"})
	first.await(t, func(e *serverEvent) bool {
		return e.Type == eventPresence && len(e.Presence) == 1 && e.Presence[0].Name == "Alice"
	})

	// Reconnecting must not re-prompt someone who already chose a name, so this
	// deliberately does not set one.
	again := room.connectUnnamed(t, cookie)

	if again.self.Name != "Alice" {
		t.Errorf("Name after reconnect = %q, want Alice", again.self.Name)
	}

	if !again.self.Named {
		t.Error("Named should survive a reconnect; the prompt would reappear otherwise")
	}
}

func TestPresenceReportsChosenNames(t *testing.T) {
	room := newTestRoom(t, nil)

	alice := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	bob := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	alice.send(t, &clientAction{Type: actionSetName, Name: "Alice"})

	// Bob sees Alice's chosen name, and that she has chosen one.
	presence := bob.await(t, func(e *serverEvent) bool {
		if e.Type != eventPresence {
			return false
		}

		for _, user := range e.Presence {
			if user.Name == "Alice" {
				return true
			}
		}

		return false
	})

	for _, user := range presence.Presence {
		if user.ID == alice.self.ID && !user.Named {
			t.Error("Presence reports Named=false for a member who chose their name")
		}
	}
}

func TestPostingRequiresAChosenName(t *testing.T) {
	room := newTestRoom(t, nil)

	client := room.connectUnnamed(t, room.join(t, room.frontend.invites.guestToken))

	// The dialog is only a prompt; the server is what makes a name mandatory,
	// so a client that skips the dialog still cannot post.
	client.send(t, &clientAction{Type: actionSend, Text: "sneaking in unnamed"})
	client.await(t, func(e *serverEvent) bool { return e.Type == eventError })

	select {
	case inbound := <-room.inbound:
		t.Fatalf("An unnamed member reached the dispatcher with %q", inbound.Text)
	case <-time.After(negativeWaitWindow):
	}

	// Once named, the same message goes through.
	client.chooseName(t, "Alice")
	client.send(t, &clientAction{Type: actionSend, Text: "properly introduced"})

	posted := client.awaitMessage(t, func(m *wireMessage) bool { return m.Kind == kindUser })
	if posted.SenderName != "Alice" {
		t.Errorf("Posted message sender = %q, want Alice", posted.SenderName)
	}

	select {
	case inbound := <-room.inbound:
		if inbound.Text != "properly introduced" {
			t.Errorf("Dispatcher received %q", inbound.Text)
		}
	case <-time.After(eventWaitTimeout):
		t.Fatal("A named member's message never reached the dispatcher")
	}
}

// TestTheGoodbyeReachesOpenBrowsers covers the message the room never saw.
//
// Sending is asynchronous: a message is queued per connection and written by
// that connection's own goroutine. The process used to shut the web server
// down and only then compose its farewell, so every socket was already closed
// and the last thing the room was told was nothing at all.
func TestTheGoodbyeReachesOpenBrowsers(t *testing.T) {
	room := newTestRoom(t, nil)
	listener := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	if _, err := room.frontend.SendText(
		context.Background(), room.frontend.RoomID(), "", i18n.Raw("going offline"),
	); err != nil {
		t.Fatalf("SendText: %v", err)
	}

	// What shutdown now waits on before letting the server go.
	room.frontend.WaitForDelivery(context.Background(), time.Second)

	if queued := room.frontend.hub.pendingDeliveries(); queued != 0 {
		t.Fatalf("%d message(s) still queued after waiting for delivery", queued)
	}

	got := listener.awaitMessage(t, func(m *wireMessage) bool { return m.Text == "going offline" })
	if got == nil {
		t.Fatal("the goodbye never arrived")
	}
}

// TestWaitingForDeliveryGivesUp keeps a browser that has wandered off from
// holding the shutdown open: the wait is bounded, not hopeful.
func TestWaitingForDeliveryGivesUp(t *testing.T) {
	room := newTestRoom(t, nil)

	// A connection that never drains, which is what a frozen tab looks like.
	stuck := newConnection("u_frozen", func() {})
	stuck.out <- &serverEvent{Type: eventMessage}

	room.frontend.hub.mu.Lock()
	room.frontend.hub.conns[999] = stuck
	room.frontend.hub.mu.Unlock()

	started := time.Now()
	room.frontend.WaitForDelivery(context.Background(), 150*time.Millisecond)

	if waited := time.Since(started); waited > time.Second {
		t.Fatalf("waited %v for a connection that never drains, want it bounded", waited)
	}

	if queued := room.frontend.hub.pendingDeliveries(); queued == 0 {
		t.Fatal("the test did not actually leave anything queued")
	}
}
