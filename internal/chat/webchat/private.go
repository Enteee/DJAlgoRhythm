package webchat

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"djalgorhythm/internal/i18n"
)

// privatePerConversation is how many private messages two people keep. A
// conversation drops its own oldest, never another's, and never because the
// room got busy: a message waits for someone who is away.
const privatePerConversation = 50

// Refusals of a private message.
var (
	errPrivateOff = errors.New("webchat: private messages are switched off")
	// errPrivateRefused does not say "blocked" on purpose.
	errPrivateRefused = errors.New("webchat: that person is not taking private messages from you")
	errOwnPrivate     = errors.New("webchat: you cannot write privately to yourself")
	errTooFast        = errors.New("webchat: slow down, too many messages")
)

// postDirectMessage records a guest's private message to another guest and
// sends it to the two of them, each in their own language. It never reaches
// the dispatcher and never answers the bot's questions: a private message is
// between people.
func (h *Hub) postDirectMessage(senderID, recipientID, text, replyTo string) error {
	text = truncate(strings.TrimSpace(text), maxTextLength)
	if text == "" {
		return errEmptyMessage
	}

	if !h.hasChosenName(senderID) {
		return errNameRequired
	}

	if err := h.checkDirectMessage(senderID, recipientID); err != nil {
		return err
	}

	if !h.privateFlood.CheckMessage(h.roomID, senderID) {
		return errTooFast
	}

	h.mu.Lock()
	// Checked again under the lock that stores it: the switch or a block may
	// have changed while the floodgate was asked.
	if err := h.directRefusalLocked(senderID, recipientID); err != nil {
		h.mu.Unlock()

		return err
	}

	sender := h.users[senderID]
	recipient := h.users[recipientID]

	// A reply only quotes what the sender can see.
	if quoted := h.messageLocked(replyTo); quoted == nil || !quoted.isVisibleTo(senderID) {
		replyTo = ""
	}

	msg := &storedMessage{
		id:            h.nextID(),
		kind:          kindUser,
		senderID:      sender.id,
		senderName:    sender.name,
		text:          i18n.Raw(text),
		replyTo:       replyTo,
		timestamp:     time.Now(),
		recipient:     recipient.id,
		recipientName: recipient.name,
	}
	h.appendPrivateLocked(msg)

	groups := h.fanoutToLocked(directAudience(msg), func(l *i18n.Localizer) *serverEvent {
		return &serverEvent{Type: eventMessage, Message: ptr(h.toWire(msg, l))}
	})
	h.mu.Unlock()

	sendGroups(groups)

	return nil
}

// checkDirectMessage reports why senderID may not write to recipientID now.
func (h *Hub) checkDirectMessage(senderID, recipientID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.directRefusalLocked(senderID, recipientID)
}

// directRefusalLocked is checkDirectMessage for callers that hold h.mu.
func (h *Hub) directRefusalLocked(senderID, recipientID string) error {
	if !h.privateOn {
		return errPrivateOff
	}

	if recipientID == senderID {
		return errOwnPrivate
	}

	recipient, ok := h.users[recipientID]
	if !ok || recipientID == h.bot.ID {
		return errUnknownUser
	}

	if recipient.blocks[senderID] || slices.Contains(recipient.tags, tagQuiet) {
		return errPrivateRefused
	}

	return nil
}

// directAudience accepts the connections of a private message's two people,
// but never a big screen: the kiosk may run as someone with messages.
func directAudience(msg *storedMessage) func(*connection) bool {
	return func(c *connection) bool {
		return !c.screen && msg.isVisibleTo(c.userID)
	}
}

// appendPrivateLocked keeps a private message, dropping its conversation's
// oldest past privatePerConversation, with its reactions. Callers must hold
// h.mu.
func (h *Hub) appendPrivateLocked(msg *storedMessage) {
	h.private = append(h.private, msg)

	count := 0
	for _, kept := range h.private {
		if sameConversation(kept, msg) {
			count++
		}
	}

	if count <= privatePerConversation {
		return
	}

	for i, kept := range h.private {
		if sameConversation(kept, msg) {
			delete(h.reactions, kept.id)
			h.private = slices.Delete(h.private, i, i+1)

			return
		}
	}
}

// sameConversation reports whether two private messages are between the
// same two people, whoever wrote them.
func sameConversation(a, b *storedMessage) bool {
	return (a.senderID == b.senderID && a.recipient == b.recipient) ||
		(a.senderID == b.recipient && a.recipient == b.senderID)
}

// privateFor returns the private messages userID is one of the two people
// of, in posting order. Callers must hold h.mu.
func (h *Hub) privateFor(userID string) []*storedMessage {
	var out []*storedMessage

	for _, msg := range h.private {
		if msg.isVisibleTo(userID) {
			out = append(out, msg)
		}
	}

	return out
}

// postedBefore reports whether a was posted before b. IDs are a sequence.
func postedBefore(a, b *storedMessage) bool {
	return sequenceOf(a.id) < sequenceOf(b.id)
}

// sequenceOf reads a message ID back as the number it was made from.
func sequenceOf(id string) int64 {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return 0
	}

	return n
}

// messageLocked finds a kept message, room or private. Callers must hold h.mu.
func (h *Hub) messageLocked(id string) *storedMessage {
	if id == "" {
		return nil
	}

	for _, list := range [][]*storedMessage{h.history, h.private} {
		for _, msg := range list {
			if msg.id == id {
				return msg
			}
		}
	}

	return nil
}

// reactionAudienceLocked is who hears about a reaction on a message: only its
// two people for a private message (direct), only its reader for one of the
// bot's private replies, everyone otherwise. Callers must hold h.mu.
func (h *Hub) reactionAudienceLocked(messageID string) (audience func(*connection) bool, direct bool) {
	msg := h.messageLocked(messageID)

	switch {
	case msg == nil:
		return everyone, false
	case msg.recipient != "":
		return directAudience(msg), true
	case msg.visibleTo != "":
		return func(c *connection) bool { return c.userID == msg.visibleTo }, false
	default:
		return everyone, false
	}
}

// everyone accepts every connection.
func everyone(*connection) bool {
	return true
}

// recipientNameLocked is the name a private message's recipient goes by now,
// or the one they had when it was sent. Callers must hold h.mu.
func (h *Hub) recipientNameLocked(msg *storedMessage) string {
	if msg.recipient == "" {
		return ""
	}

	if user, ok := h.users[msg.recipient]; ok && user.name != "" {
		return user.name
	}

	return msg.recipientName
}

// setPrivateSettings applies the live switch and the flood limit to private
// messages. Switching them off keeps what was sent, it only stops new ones.
func (h *Hub) setPrivateSettings(on bool, floodLimit int) {
	h.mu.Lock()
	h.privateOn = on
	h.mu.Unlock()

	if floodLimit > 0 {
		h.privateFlood.SetLimit(floodLimit)
	}
}

// setBlock refuses, or again accepts, private messages from otherID. What
// they already sent stays. The person's own pages hear the new list in a
// hello; nobody else learns of it.
func (h *Hub) setBlock(userID, otherID string, block bool) error {
	if userID == otherID {
		return errOwnPrivate
	}

	h.mu.Lock()

	user, ok := h.users[userID]
	if _, known := h.users[otherID]; !ok || !known {
		h.mu.Unlock()

		return errUnknownUser
	}

	if block {
		if user.blocks == nil {
			user.blocks = make(map[string]bool)
		}

		user.blocks[otherID] = true
	} else {
		delete(user.blocks, otherID)
	}

	self := h.selfWireLocked(user)
	h.mu.Unlock()

	h.deliver(&serverEvent{Type: eventHello, Self: self}, userID)

	return nil
}

// selfWireLocked renders a participant for their own hello: what everyone
// sees, and whom they blocked. Callers must hold h.mu.
func (h *Hub) selfWireLocked(user *hubUser) *wireUser {
	self := toWireUser(user)

	for id := range user.blocks {
		self.Blocks = append(self.Blocks, id)
	}

	slices.Sort(self.Blocks)

	return self
}
