package webchat

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/i18n"
)

// An administrator can pin a few of the room's messages. A pinned message
// stays at the top of everyone's chat and on the big screen until it is
// unpinned, and it never falls out of the history: trimming passes it over
// (Hub.append), so every hello carries it. The pins are kept in the store when
// there is one, rendered in every language, because the rest of the history
// is not and what the room keeps unrendered does not survive being written
// down.

// maxPins is how many messages can be pinned at once; pinning another unpins
// the oldest.
const maxPins = 3

// errNotPinnable refuses a pin on a message that is gone, private, or a
// prompt, which leaves as soon as it is answered.
var errNotPinnable = errors.New("webchat: that message cannot be pinned")

// pinStore is where the pins are kept; nil keeps them for this run only.
// Guarded by Hub.mu.
type pinStore struct {
	store chat.PinStore
}

// pinned reports whether the message is pinned.
func (msg *storedMessage) pinned() bool {
	return !msg.pinnedAt.IsZero()
}

// pinnable reports whether the message may be pinned: one everyone sees, and
// not a prompt.
func (msg *storedMessage) pinnable() bool {
	return msg.recipient == "" && msg.visibleTo == "" && msg.questionID == ""
}

// setPin pins or unpins a message of the room's history. Administrators only.
// Pinning a message beyond maxPins unpins the oldest pin, and everyone gets
// every message whose pin changed again, which the client takes as an update
// in place.
func (h *Hub) setPin(ctx context.Context, userID, messageID string, pin bool) error {
	if !h.roleOf(userID).IsAdmin() {
		return errAdminOnly
	}

	h.mu.Lock()

	msg := h.historyMessageLocked(messageID)
	if msg == nil || !msg.pinnable() {
		h.mu.Unlock()

		return errNotPinnable
	}

	if msg.pinned() == pin {
		h.mu.Unlock()

		return nil
	}

	changed := []*storedMessage{msg}

	if pin {
		msg.pinnedAt = time.Now()

		if pins := h.pinnedLocked(); len(pins) > maxPins {
			pins[0].pinnedAt = time.Time{}
			changed = append(changed, pins[0])
		}
	} else {
		msg.pinnedAt = time.Time{}
	}

	var groups []langGroup
	for _, target := range changed {
		groups = append(groups, h.fanoutLocked("", func(l *i18n.Localizer) *serverEvent {
			return &serverEvent{Type: eventMessage, Message: ptr(h.toWire(target, l))}
		})...)
	}
	h.mu.Unlock()

	sendGroups(groups)
	h.savePins(ctx)

	return nil
}

// historyMessageLocked finds a message of the room's history, never a
// private one. Callers must hold h.mu.
func (h *Hub) historyMessageLocked(id string) *storedMessage {
	for _, msg := range h.history {
		if msg.id == id {
			return msg
		}
	}

	return nil
}

// pinnedLocked returns the pinned messages, oldest pin first. Callers must
// hold h.mu.
func (h *Hub) pinnedLocked() []*storedMessage {
	var pins []*storedMessage

	for _, msg := range h.history {
		if msg.pinned() {
			pins = append(pins, msg)
		}
	}

	slices.SortStableFunc(pins, func(a, b *storedMessage) int {
		return a.pinnedAt.Compare(b.pinnedAt)
	})

	return pins
}

// textFor renders a message in one language. A pin restored after a restart
// brings its text rendered: in the reader's language, or else the default.
func (msg *storedMessage) textFor(l *i18n.Localizer) string {
	if msg.rendered == nil {
		return l.Render(msg.text)
	}

	if text, ok := msg.rendered[l.Lang()]; ok {
		return text
	}

	return msg.rendered[i18n.DefaultLanguage]
}

// renderedTexts is a message in every language a reader may have. A person's
// own words read the same to everyone and are kept once.
func (msg *storedMessage) renderedTexts() map[string]string {
	if msg.rendered != nil {
		return msg.rendered
	}

	if msg.kind != kindBot {
		return map[string]string{i18n.DefaultLanguage: i18n.For(i18n.DefaultLanguage).Render(msg.text)}
	}

	texts := map[string]string{}
	for _, lang := range i18n.GetSupportedLanguages() {
		texts[lang] = i18n.For(lang).Render(msg.text)
	}

	return texts
}

// pinsLocked is what the store keeps of the pins. Callers must hold h.mu.
func (h *Hub) pinsLocked() []chat.PinnedMessage {
	pins := h.pinnedLocked()
	out := make([]chat.PinnedMessage, 0, len(pins))

	for _, msg := range pins {
		out = append(out, chat.PinnedMessage{
			ID:         msg.id,
			Kind:       msg.kind,
			SenderID:   msg.senderID,
			SenderName: msg.senderName,
			Texts:      msg.renderedTexts(),
			ArtTrack:   msg.artTrack,
			SentAtMs:   msg.timestamp.UnixMilli(),
			PinnedAtMs: msg.pinnedAt.UnixMilli(),
		})
	}

	return out
}

// savePins writes the pins to the store, if there is one. Taking the
// snapshot and writing it are one step under pinSaveMu, so the last change is
// also the last one written. A failure is logged: the pin stands for this run.
func (h *Hub) savePins(ctx context.Context) {
	h.pinSaveMu.Lock()
	defer h.pinSaveMu.Unlock()

	h.mu.Lock()
	store := h.pins.store
	if store == nil {
		h.mu.Unlock()

		return
	}

	pins := h.pinsLocked()
	h.mu.Unlock()

	ctx, cancel := saveContext(ctx)
	defer cancel()

	if err := store.SavePins(ctx, pins); err != nil {
		h.logger.Warn("Could not save the pinned messages; they last until the next restart", zap.Error(err))
	}
}

// loadPins puts the pins kept in store back at the start of the history and
// keeps saving to it. New messages are numbered after them, so no ID is ever
// used twice. A store that cannot be read is logged, and the room starts
// without pins.
func (h *Hub) loadPins(ctx context.Context, store chat.PinStore) {
	ctx, cancel := context.WithTimeout(ctx, identityTimeout)
	defer cancel()

	pins, err := store.LoadPins(ctx)

	h.mu.Lock()
	defer h.mu.Unlock()

	h.pins.store = store

	if err != nil {
		h.logger.Warn("Could not load the pinned messages", zap.Error(err))

		return
	}

	restored := make([]*storedMessage, 0, len(pins))

	for i := range pins {
		msg := restoredPin(&pins[i])
		if msg == nil || h.historyMessageLocked(msg.id) != nil {
			continue
		}

		restored = append(restored, msg)
		h.seq = max(h.seq, sequenceOf(msg.id))
	}

	// In the order they were posted, ahead of anything said in this run.
	slices.SortFunc(restored, func(a, b *storedMessage) int {
		return cmp.Compare(sequenceOf(a.id), sequenceOf(b.id))
	})

	h.history = append(restored, h.history...)
}

// restoredPin is a kept pin as a message of the history, or nil for one that
// cannot be: without a numeric ID it could collide with a new message. What
// it quoted and the question it asked are gone with the run that had them.
func restoredPin(pin *chat.PinnedMessage) *storedMessage {
	if _, err := strconv.ParseInt(pin.ID, 10, 64); err != nil || len(pin.Texts) == 0 || pin.PinnedAtMs == 0 {
		return nil
	}

	return &storedMessage{
		id:         pin.ID,
		kind:       pin.Kind,
		senderID:   pin.SenderID,
		senderName: pin.SenderName,
		rendered:   pin.Texts,
		artTrack:   pin.ArtTrack,
		timestamp:  time.UnixMilli(pin.SentAtMs),
		pinnedAt:   time.UnixMilli(pin.PinnedAtMs),
	}
}
