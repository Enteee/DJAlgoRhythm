package webchat

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"djalgorhythm/internal/i18n"
)

// joinWithLang joins the room in a chosen language and returns the cookie.
func (r *testRoom) joinWithLang(t *testing.T, token, lang string) string {
	t.Helper()

	res := r.get(t, joinPath+"?t="+token+"&lang="+lang, "")
	if res.status != http.StatusSeeOther {
		t.Fatalf("Join returned %d, want %d", res.status, http.StatusSeeOther)
	}

	cookie := res.cookie(sessionCookieName)
	if cookie == "" {
		t.Fatal("Join did not set a session cookie")
	}

	return cookie
}

// connectInLang joins and connects in a chosen language, choosing a name so the
// client is allowed to post.
func (r *testRoom) connectInLang(t *testing.T, lang string) *client {
	t.Helper()

	c := r.connectUnnamed(t, r.joinWithLang(t, r.frontend.invites.guestToken, lang))
	c.chooseName(t, "member-"+lang)

	return c
}

// TestOneMessageReachesTwoLanguages is the whole point of the exercise.
func TestOneMessageReachesTwoLanguages(t *testing.T) {
	room := newTestRoom(t, nil)

	german := room.connectInLang(t, i18n.German)
	french := room.connectInLang(t, i18n.French)

	// One call, one stored message, two readers.
	if _, err := room.frontend.SendText(context.Background(), RoomID, "", i18n.T("success.duplicate")); err != nil {
		t.Fatalf("SendText: %v", err)
	}

	wantGerman := i18n.For(i18n.German).T("success.duplicate")
	wantFrench := i18n.For(i18n.French).T("success.duplicate")

	if wantGerman == wantFrench {
		t.Fatal("the fixture key reads the same in both languages, so this test would prove nothing")
	}

	gotGerman := german.awaitMessage(t, func(m *wireMessage) bool { return m.Kind == kindBot }).Text
	gotFrench := french.awaitMessage(t, func(m *wireMessage) bool { return m.Kind == kindBot }).Text

	if gotGerman != wantGerman {
		t.Errorf("German reader got %q, want %q", gotGerman, wantGerman)
	}

	if gotFrench != wantFrench {
		t.Errorf("French reader got %q, want %q", gotFrench, wantFrench)
	}
}

func TestJoinNegotiatesTheBrowsersLanguage(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
	}{
		{name: "Swiss browser", header: "de-CH,de;q=0.9,en;q=0.8", want: i18n.SwissGerman},
		{name: "plain French", header: "fr", want: i18n.French},
		{name: "region we do not carry", header: "de-AT,de;q=0.9", want: i18n.German},
		{name: "nothing we carry", header: "ja,pt;q=0.8", want: i18n.DefaultLanguage},
		{name: "no header at all", header: "", want: i18n.DefaultLanguage},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			room := newTestRoom(t, nil)

			// /join is the only handler that sees HTTP headers, which is why
			// the negotiation lives there rather than on the socket.
			cookie := room.joinWithHeader(t, room.frontend.invites.guestToken, tt.header)
			joiner := room.connectUnnamed(t, cookie)

			if joiner.self.Lang != tt.want {
				t.Errorf("Accept-Language %q resolved to %q, want %q", tt.header, joiner.self.Lang, tt.want)
			}
		})
	}
}

func TestSwitchingLanguageReplaysTheBacklog(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connectInLang(t, i18n.German)

	// Posted before the switch, so it is already on screen in German.
	if _, err := room.frontend.SendText(context.Background(), RoomID, "", i18n.T("success.duplicate")); err != nil {
		t.Fatalf("SendText: %v", err)
	}

	posted := guest.awaitMessage(t, func(m *wireMessage) bool { return m.Kind == kindBot })
	if posted.Text != i18n.For(i18n.German).T("success.duplicate") {
		t.Fatalf("message arrived as %q, want German", posted.Text)
	}

	guest.send(t, &clientAction{Type: actionSetLang, Lang: i18n.Italian})

	// Everything already delivered was rendered in the old language, so the
	// switch has to replay the history; otherwise the log stays half-German.
	replay := guest.await(t, func(e *serverEvent) bool {
		return e.Type == eventHello && len(e.History) > 0
	})

	if replay.Self == nil || replay.Self.Lang != i18n.Italian {
		t.Errorf("replayed hello reports language %v, want %q", replay.Self, i18n.Italian)
	}

	wantItalian := i18n.For(i18n.Italian).T("success.duplicate")
	found := false

	for _, msg := range replay.History {
		if msg.ID == posted.ID {
			found = true

			if msg.Text != wantItalian {
				t.Errorf("replayed message = %q, want %q", msg.Text, wantItalian)
			}
		}
	}

	if !found {
		t.Error("the replayed history did not include the message that was already on screen")
	}
}

func TestJoinersHistoryIsInTheirOwnLanguage(t *testing.T) {
	room := newTestRoom(t, nil)

	// Nobody is connected, so this can only reach a joiner through the hello
	// snapshot — which has to render in the joiner's language, not the sender's.
	if _, err := room.frontend.SendText(context.Background(), RoomID, "", i18n.T("success.duplicate")); err != nil {
		t.Fatalf("SendText: %v", err)
	}

	joiner := room.connectUnnamed(t, room.joinWithLang(t, room.frontend.invites.guestToken, i18n.Italian))

	want := i18n.For(i18n.Italian).T("success.duplicate")
	found := false

	for _, msg := range joiner.hello.History {
		if msg.Text == want {
			found = true
		}
	}

	if !found {
		t.Errorf("hello history did not contain %q; got %+v", want, joiner.hello.History)
	}
}

func TestBotIsNamedInTheReadersLanguage(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connectInLang(t, i18n.French)

	if _, err := room.frontend.SendText(context.Background(), RoomID, "", i18n.T("success.duplicate")); err != nil {
		t.Fatalf("SendText: %v", err)
	}

	msg := guest.awaitMessage(t, func(m *wireMessage) bool { return m.Kind == kindBot })

	// The name is resolved per viewer rather than frozen into every stored
	// message at startup. It happens to be a proper noun in every language, so
	// what this really guards is that the resolution happens at all.
	if msg.SenderName != i18n.For(i18n.French).T("bot.name") {
		t.Errorf("bot name = %q, want the French catalog's", msg.SenderName)
	}
}

func TestUserMessagesAreNotTranslated(t *testing.T) {
	room := newTestRoom(t, nil)

	author := room.connectInLang(t, i18n.German)
	reader := room.connectInLang(t, i18n.Italian)

	const typed = "play some Stromae"

	author.send(t, &clientAction{Type: actionSend, Text: typed})

	// What a person typed is data. It must reach everyone exactly as written,
	// whatever language they read the room in.
	for name, c := range map[string]*client{"author": author, "reader": reader} {
		got := c.awaitMessage(t, func(m *wireMessage) bool { return m.Kind == kindUser }).Text
		if got != typed {
			t.Errorf("%s saw %q, want the typed text %q", name, got, typed)
		}
	}
}

func TestSetLangRejectsALanguageWeDoNotCarry(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connectInLang(t, i18n.German)

	guest.send(t, &clientAction{Type: actionSetLang, Lang: "klingon"})

	event := guest.await(t, func(e *serverEvent) bool { return e.Type == eventError })
	if event.Code != codeUnsupportedLang {
		t.Errorf("error code = %q, want %q", event.Code, codeUnsupportedLang)
	}
}

func TestHelloAdvertisesTheSupportedLanguages(t *testing.T) {
	room := newTestRoom(t, nil)
	joiner := room.connectUnnamed(t, room.join(t, room.frontend.invites.guestToken))

	// The picker is driven by the server, so a language added to the registry
	// shows up without the client being changed.
	if strings.Join(joiner.hello.Languages, ",") != strings.Join(i18n.GetSupportedLanguages(), ",") {
		t.Errorf("hello languages = %v, want %v", joiner.hello.Languages, i18n.GetSupportedLanguages())
	}
}

func TestRefusedActionsCarryACode(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connectInLang(t, i18n.German)

	// A code rather than a sentence, so the interface can phrase it in the
	// reader's language and a notice on screen survives a language switch.
	guest.send(t, &clientAction{Type: "noSuchAction"})

	event := guest.await(t, func(e *serverEvent) bool { return e.Type == eventError })
	if event.Code != codeUnknownAction {
		t.Errorf("error code = %q, want %q", event.Code, codeUnknownAction)
	}

	if event.Reason == "" {
		t.Error("the English reason should still travel as a diagnostic")
	}
}

// joinWithHeader joins the room with a given Accept-Language and returns the
// cookie, so the negotiation at /join can be exercised as a browser would.
func (r *testRoom) joinWithHeader(t *testing.T, token, acceptLanguage string) string {
	t.Helper()

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		r.server.URL+joinPath+"?t="+token, http.NoBody)
	if err != nil {
		t.Fatalf("build join request: %v", err)
	}

	if acceptLanguage != "" {
		req.Header.Set("Accept-Language", acceptLanguage)
	}

	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("join: %v", err)
	}
	defer func() { _ = res.Body.Close() }()

	for _, c := range res.Cookies() {
		if c.Name == sessionCookieName {
			return c.Value
		}
	}

	t.Fatal("join did not set a session cookie")

	return ""
}

// TestTwoPagesOfOnePersonKeepTheirOwnLanguages is the kiosk's flicker. The big
// screen and the admin chat, or two chat windows, are one person in one
// browser. With one language per person, a page that asked for its own
// switched every other page of that person, each answered with its own, and
// the room was re-rendered back and forth without end.
func TestTwoPagesOfOnePersonKeepTheirOwnLanguages(t *testing.T) {
	room := newTestRoom(t, nil)

	cookie := room.joinWithLang(t, room.frontend.invites.guestToken, i18n.German)
	first := room.connectUnnamed(t, cookie)
	first.chooseName(t, "kiosk")
	second := room.connectUnnamed(t, cookie)

	isReplay := func(e *serverEvent) bool { return e.Type == eventHello && e.Self != nil }

	second.send(t, &clientAction{Type: actionSetLang, Lang: i18n.Italian})
	second.await(t, isReplay)
	first.send(t, &clientAction{Type: actionSetLang, Lang: i18n.French})
	first.await(t, isReplay)

	if _, err := room.frontend.SendText(context.Background(), RoomID, "", i18n.T("success.duplicate")); err != nil {
		t.Fatalf("SendText: %v", err)
	}

	// The second page reads on to the new message. A replay before it would
	// be the first page's switch reaching it, which it would answer with its
	// own language: the start of the argument.
	onSecond := second.await(t, func(e *serverEvent) bool {
		if isReplay(e) {
			t.Fatalf("the other page's switch replayed this page's room in %q", e.Self.Lang)
		}

		return e.Type == eventMessage && e.Message != nil && e.Message.Kind == kindBot
	}).Message.Text
	onFirst := first.awaitMessage(t, func(m *wireMessage) bool { return m.Kind == kindBot }).Text

	if want := i18n.For(i18n.Italian).T("success.duplicate"); onSecond != want {
		t.Errorf("second page got %q, want Italian %q", onSecond, want)
	}

	if want := i18n.For(i18n.French).T("success.duplicate"); onFirst != want {
		t.Errorf("first page got %q, want French %q", onFirst, want)
	}
}
