package webchat

import (
	"errors"
	"strconv"
	"sync"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/pkg/text"
)

const (
	// outboundBuffer is how many events may queue for one connection before
	// the slowest client starts losing updates rather than stalling the room.
	outboundBuffer = 64
	// maxNameLength bounds a chosen display name.
	maxNameLength = 32
	// maxTextLength bounds a single chat message.
	maxTextLength = 2000
	// maxEmojiLength bounds a reaction, generously enough for ZWJ sequences.
	maxEmojiLength = 32
)

// Errors returned by hub actions that a client is not allowed to perform.
var (
	errUnknownQuestion = errors.New("webchat: unknown or already answered question")
	errNotYourQuestion = errors.New("webchat: question is addressed to someone else")
	errAdminOnly       = errors.New("webchat: administrators only")
	errEmptyMessage    = errors.New("webchat: message is empty")
	errNameRequired    = errors.New("webchat: choose a display name first")
)

// hubUser is a participant's mutable room state.
type hubUser struct {
	id   string
	name string
	// named is true once the participant has chosen their own display name.
	named bool
	role  chat.Role
	conns int
}

// storedMessage is a message retained in the room history.
type storedMessage struct {
	id         string
	kind       string
	senderID   string
	senderName string
	text       string
	replyTo    string
	timestamp  time.Time
	// visibleTo, when non-empty, restricts the message to that single user.
	visibleTo string
	// questionID links this message to a pending question, if any.
	questionID string
}

// pendingQuestion is a prompt the bot is waiting on.
type pendingQuestion struct {
	id     string
	kind   string
	prompt string
	// messageIDs are every message posted for this prompt; admin questions
	// fan out to one private message per administrator.
	messageIDs []string
	// targetUser, when non-empty, is the only user whose answer counts.
	targetUser string
	// adminOnly restricts answering to administrators.
	adminOnly  bool
	boolAnswer chan bool
	textAnswer chan string
	resolved   bool
}

// Hub owns all room state: connected clients, message history, reactions and
// pending questions. Every exported-to-package method is safe for concurrent
// use; events are delivered to connections without holding the lock.
type Hub struct {
	mu sync.Mutex

	logger       *zap.Logger
	roomID       string
	historyLimit int
	invites      inviteLinks
	bot          *chat.User
	parser       *text.Parser

	seq       int64
	history   []*storedMessage
	reactions map[string]map[string]map[string]bool

	conns map[int64]*connection
	// nowPlaying is the latest snapshot; nil means nothing is playing. Kept
	// here so that joining clients get it in hello, not just whoever happened
	// to be connected when it changed.
	nowPlaying *wireNowPlaying
	nextConnID int64
	users      map[string]*hubUser
	questions  map[string]*pendingQuestion
	watchers   map[string][]chan struct{}

	handler func(*chat.Message)
}

// NewHub creates an empty room.
func NewHub(logger *zap.Logger, roomID string, historyLimit int, bot *chat.User) *Hub {
	return &Hub{
		logger:       logger,
		roomID:       roomID,
		historyLimit: historyLimit,
		bot:          bot,
		parser:       text.NewParser(),
		reactions:    make(map[string]map[string]map[string]bool),
		conns:        make(map[int64]*connection),
		users:        make(map[string]*hubUser),
		questions:    make(map[string]*pendingQuestion),
		watchers:     make(map[string][]chan struct{}),
	}
}

// setInvites records the join URLs surfaced to clients.
func (h *Hub) setInvites(links inviteLinks) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.invites = links
}

// setMessageHandler registers the dispatcher callback that inbound user
// messages are routed to.
func (h *Hub) setMessageHandler(handler func(*chat.Message)) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.handler = handler
}

// nextID allocates a message or question ID. Callers must hold h.mu.
func (h *Hub) nextID() string {
	h.seq++

	return strconv.FormatInt(h.seq, 10)
}

// visibleTo reports whether userID may see msg.
func (msg *storedMessage) isVisibleTo(userID string) bool {
	return msg.visibleTo == "" || msg.visibleTo == userID
}

// reactionsFor renders the reactions on a message. Callers must hold h.mu.
func (h *Hub) reactionsFor(messageID string) []wireReaction {
	byEmoji := h.reactions[messageID]
	if len(byEmoji) == 0 {
		return nil
	}

	out := make([]wireReaction, 0, len(byEmoji))
	for emoji, users := range byEmoji {
		reactors := make([]string, 0, len(users))
		for userID := range users {
			reactors = append(reactors, userID)
		}

		out = append(out, wireReaction{MessageID: messageID, Emoji: emoji, Users: reactors})
	}

	return out
}

// questionFor renders a message's pending question. Callers must hold h.mu.
func (h *Hub) questionFor(msg *storedMessage) *wireQuestion {
	if msg.questionID == "" {
		return nil
	}

	question, ok := h.questions[msg.questionID]
	if !ok || question.resolved {
		return nil
	}

	return &wireQuestion{
		ID:        question.id,
		Kind:      question.kind,
		Prompt:    question.prompt,
		TargetID:  question.targetUser,
		AdminOnly: question.adminOnly,
	}
}

// toWire renders a stored message for clients. Callers must hold h.mu.
func (h *Hub) toWire(msg *storedMessage) wireMessage {
	return wireMessage{
		ID:         msg.id,
		Kind:       msg.kind,
		SenderID:   msg.senderID,
		SenderName: msg.senderName,
		Text:       msg.text,
		ReplyTo:    msg.replyTo,
		Timestamp:  msg.timestamp.UnixMilli(),
		Private:    msg.visibleTo != "",
		Reactions:  h.reactionsFor(msg.id),
		Question:   h.questionFor(msg),
	}
}

// append adds a message to the history, trimming the oldest entries past the
// configured limit. Callers must hold h.mu.
func (h *Hub) append(msg *storedMessage) {
	h.history = append(h.history, msg)

	if len(h.history) <= h.historyLimit {
		return
	}

	// Drop the oldest messages along with their reactions so the maps do not
	// grow without bound.
	excess := len(h.history) - h.historyLimit
	for _, dropped := range h.history[:excess] {
		delete(h.reactions, dropped.id)
	}

	h.history = append([]*storedMessage(nil), h.history[excess:]...)
}

// historyFor renders the messages userID is allowed to see. Callers must hold h.mu.
func (h *Hub) historyFor(userID string) []wireMessage {
	out := make([]wireMessage, 0, len(h.history))
	for _, msg := range h.history {
		if msg.isVisibleTo(userID) {
			out = append(out, h.toWire(msg))
		}
	}

	return out
}

// presenceLocked renders the connected users. Callers must hold h.mu.
func (h *Hub) presenceLocked() []wireUser {
	out := make([]wireUser, 0, len(h.users))
	for _, user := range h.users {
		if user.conns > 0 {
			out = append(out, *toWireUser(user))
		}
	}

	return out
}

// userLocked returns the room state for userID, creating it on first sight.
// Callers must hold h.mu.
func (h *Hub) userLocked(userID string, role chat.Role) *hubUser {
	user, ok := h.users[userID]
	if !ok {
		user = &hubUser{id: userID, name: defaultDisplayName(userID), role: role}
		h.users[userID] = user
	}

	// A later join with a stronger role upgrades the user; this is how someone
	// who already joined as a guest becomes an admin by using the admin link.
	if role.IsAdmin() {
		user.role = role
	}

	return user
}

// defaultDisplayName derives a friendly placeholder from an opaque user ID.
func defaultDisplayName(userID string) string {
	const shortIDLength = 6

	trimmed := userID
	if len(trimmed) > len("u_") && trimmed[:2] == "u_" {
		trimmed = trimmed[2:]
	}

	if len(trimmed) > shortIDLength {
		trimmed = trimmed[:shortIDLength]
	}

	return "guest-" + trimmed
}

// deliver sends an event to every connection that should receive it. A nil
// audience means everyone. Callers must NOT hold h.mu.
func (h *Hub) deliver(event *serverEvent, audience string) {
	h.mu.Lock()
	targets := make([]*connection, 0, len(h.conns))
	for _, c := range h.conns {
		if audience == "" || c.userID == audience {
			targets = append(targets, c)
		}
	}
	h.mu.Unlock()

	for _, c := range targets {
		c.send(event)
	}
}

// broadcast delivers an event to every connection.
func (h *Hub) broadcast(event *serverEvent) {
	h.deliver(event, "")
}

// role returns the role recorded for userID.
func (h *Hub) role(userID string) (chat.Role, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	user, ok := h.users[userID]
	if !ok {
		return chat.RoleMember, false
	}

	return user.role, true
}

// adminIDs returns the user IDs currently known to be administrators.
func (h *Hub) adminIDs() []string {
	h.mu.Lock()
	defer h.mu.Unlock()

	out := make([]string, 0, len(h.users))
	for _, user := range h.users {
		if user.role.IsAdmin() {
			out = append(out, user.id)
		}
	}

	return out
}

// presence returns the connected users.
func (h *Hub) presence() []wireUser {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.presenceLocked()
}

// deliverHandlerRegistered reports whether Listen has registered the
// dispatcher's handler yet. Used by tests to avoid racing startup.
func (h *Hub) deliverHandlerRegistered() bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.handler != nil
}

// toWireUser renders a participant for clients.
func toWireUser(user *hubUser) *wireUser {
	return &wireUser{
		ID:    user.id,
		Name:  user.name,
		Role:  string(user.role),
		Named: user.named,
	}
}

// hasChosenName reports whether userID has picked their own display name.
// Posting is gated on it so the requirement is enforced by the server rather
// than only by the client's dialog.
func (h *Hub) hasChosenName(userID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	user, ok := h.users[userID]

	return ok && user.named
}

// setNowPlaying records the latest playback snapshot and returns the event to
// broadcast. A nil track means nothing is playing.
func (h *Hub) setNowPlaying(track *wireNowPlaying) *serverEvent {
	h.mu.Lock()
	h.nowPlaying = track
	h.mu.Unlock()

	return &serverEvent{Type: eventNowPlaying, NowPlaying: track, NowPlayingKnown: true}
}
