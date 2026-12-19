package webchat

import (
	"djalgorhythm/internal/i18n"
)

// langGroup is one language's rendered event and the connections that get it.
type langGroup struct {
	event *serverEvent
	conns []*connection
}

// fanoutLocked renders one event per language present among the audience, so
// that the same bot message reaches a German guest in German and a French one
// in French.
//
// render is called once per distinct language — at most as many times as there
// are supported languages — and must be pure formatting: it runs while h.mu is
// held, because the hub state it reads (reactions, questions, names) would
// otherwise need a snapshot. No I/O.
//
// Callers must hold h.mu, and must pass the result to sendGroups after
// unlocking. An empty audience means everyone.
func (h *Hub) fanoutLocked(audience string, render func(*i18n.Localizer) *serverEvent) []langGroup {
	return h.fanoutToLocked(func(c *connection) bool {
		return audience == "" || c.userID == audience
	}, render)
}

// fanoutToLocked is fanoutLocked for the connections audience accepts.
func (h *Hub) fanoutToLocked(audience func(*connection) bool, render func(*i18n.Localizer) *serverEvent) []langGroup {
	byLang := map[string][]*connection{}

	for _, c := range h.conns {
		if !audience(c) {
			continue
		}

		lang := h.connLangLocked(c)
		byLang[lang] = append(byLang[lang], c)
	}

	groups := make([]langGroup, 0, len(byLang))
	for lang, conns := range byLang {
		groups = append(groups, langGroup{event: render(i18n.For(lang)), conns: conns})
	}

	return groups
}

// sendGroups delivers prepared groups. Callers must NOT hold h.mu.
func sendGroups(groups []langGroup) {
	for _, group := range groups {
		for _, c := range group.conns {
			c.send(group.event)
		}
	}
}

// langLocked returns the language a participant reads the room in, falling back
// to the room's configured default for anyone not yet known. Callers must hold
// h.mu.
func (h *Hub) langLocked(userID string) string {
	if user, ok := h.users[userID]; ok && user.lang != "" {
		return user.lang
	}

	return h.defaultLang
}

// connLangLocked returns the language one page reads the room in: its own
// choice, or else its person's. Callers must hold h.mu.
func (h *Hub) connLangLocked(c *connection) string {
	if c.lang != "" {
		return c.lang
	}

	return h.langLocked(c.userID)
}

// setLang records the language a page reads the room in and replays its view
// of it. The person's language follows too, as the default for pages they
// open later and for what reaches them outside the room view, but their other
// open pages keep theirs and get no replay: answering that replay with their
// own language is how two pages used to argue without end. The big screen is
// the exception: its rotation changes its own page only.
//
// The replay is a hello carrying self and history: everything already on their
// screen was rendered in the old language, and re-sending the backlog is the
// only way it follows the switch. The client replaces its message list wholesale
// when a hello carries history, so this needs no new event type.
func (h *Hub) setLang(c *connection, lang string) error {
	canonical, ok := i18n.NormalizeOK(lang)
	if !ok {
		return errUnknownLanguage
	}

	h.mu.Lock()

	user, known := h.users[c.userID]
	if !known {
		h.mu.Unlock()

		return errUnknownLanguage
	}

	// The big screen rotates through languages on its own; it reads its own
	// page in each, but the person behind the kiosk keeps theirs, or their
	// admin chat would switch every minute with it.
	if !c.screen {
		user.lang = canonical
	}
	c.lang = canonical
	localizer := i18n.For(canonical)

	replay := &serverEvent{
		Type:    eventHello,
		Self:    h.selfWireLocked(user),
		History: h.historyFor(c.userID, c.screen, localizer),
	}
	h.mu.Unlock()

	c.send(replay)

	return nil
}
