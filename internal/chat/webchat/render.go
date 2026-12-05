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
	byLang := map[string][]*connection{}

	for _, c := range h.conns {
		if audience != "" && c.userID != audience {
			continue
		}

		lang := h.langLocked(c.userID)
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

// setLang records the language a participant reads the room in and replays
// their view of it.
//
// The replay is a hello carrying self and history: everything already on their
// screen was rendered in the old language, and re-sending the backlog is the
// only way it follows the switch. The client replaces its message list wholesale
// when a hello carries history, so this needs no new event type.
func (h *Hub) setLang(userID, lang string) error {
	canonical, ok := i18n.NormalizeOK(lang)
	if !ok {
		return errUnknownLanguage
	}

	h.mu.Lock()

	user, known := h.users[userID]
	if !known {
		h.mu.Unlock()

		return errUnknownLanguage
	}

	user.lang = canonical
	localizer := i18n.For(canonical)

	replay := &serverEvent{
		Type:    eventHello,
		Self:    toWireUser(user),
		History: h.historyFor(userID, localizer),
	}
	h.mu.Unlock()

	h.deliver(replay, userID)

	return nil
}
