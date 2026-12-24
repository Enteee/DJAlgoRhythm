package webchat

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/core"
	"djalgorhythm/internal/flood"
	"djalgorhythm/internal/i18n"
	"djalgorhythm/pkg/text"
)

const (
	// outboundBuffer is how many events may queue for one connection before
	// the slowest client starts losing updates rather than stalling the room.
	outboundBuffer = 64
	// defaultPresenceGrace keeps someone who just left in the people list and
	// on the big screen for a while: phones lock their screens, sheets close,
	// WiFi hops, and a party should not watch people blink in and out.
	defaultPresenceGrace = 15 * time.Minute
	// maxNameLength bounds a chosen display name.
	maxNameLength = 32
	// maxTextLength bounds a single chat message.
	maxTextLength = 2000
	// maxEmojiLength bounds a reaction, generously enough for ZWJ sequences.
	maxEmojiLength = 32
	// votesPerMinute bounds how often one participant may vote on the queue.
	// Generous for someone working through the list, but a vote is a single
	// click and trivially scriptable, so it needs a ceiling.
	votesPerMinute = 40
)

// Errors returned by hub actions that a client is not allowed to perform.
var (
	errUnknownQuestion = errors.New("webchat: unknown or already answered question")
	errNotYourQuestion = errors.New("webchat: question is addressed to someone else")
	errAdminOnly       = errors.New("webchat: administrators only")
	errInvalidChoice   = errors.New("webchat: not one of the options")
	errEmptyMessage    = errors.New("webchat: message is empty")
	errNameRequired    = errors.New("webchat: choose a display name first")
	errNoQueueControl  = errors.New("webchat: queue control is unavailable")
	errVotingTooFast   = errors.New("webchat: slow down, too many votes")
	// errQueueEntryGone replaces the dispatcher's error for an entry that is no
	// longer pending, which is usually not a mistake: the track was handed to
	// Spotify between the list being drawn and the button being pressed.
	errQueueEntryGone = errors.New("webchat: that track is already queued and can no longer be changed")
	errNoPlayback     = errors.New("webchat: no active Spotify device to control")
	// errUnknownLanguage reports a language code this build does not carry.
	errUnknownLanguage = errors.New("webchat: unsupported language")
	// errQueueActionFailed is the catch-all: the detail is logged, not shown,
	// because the rest is Spotify's wording about our API call.
	errQueueActionFailed = errors.New("webchat: could not change the queue, try again")
	// errNothingToGoOn refuses a fresh start with nothing playing and an
	// empty playlist: the AI DJ has no mood to start from.
	errNothingToGoOn = errors.New("webchat: nothing playing and the playlist is empty")
	// errUnplayable refuses a track the Spotify account cannot play here.
	errUnplayable = errors.New("webchat: this song cannot be played in this country")
)

// hubUser is a participant's mutable room state.
type hubUser struct {
	id   string
	name string
	// named is true once the participant has chosen their own display name.
	named bool
	role  chat.Role
	// viaLink is true for an administrator who joined with the admin link (or
	// owns the room). Only they are shown that link, and only they cannot be
	// demoted from the people list: someone who has seen the link could simply
	// open it again, so demoting them would change nothing.
	viaLink bool
	// lang is the canonical code this person reads the room in. Per user
	// rather than per connection: two tabs in two languages is not worth
	// supporting, and name and role are already per user.
	lang  string
	conns int
	// leftAt is when the last connection closed; zero while connected or for
	// someone who never was (the big screen's own user).
	leftAt time.Time
	// blocks are the people this participant refuses private messages from.
	blocks map[string]bool
	// tags are their emoji labels.
	tags []string
	// drawing is their avatar's canonical JSON, empty without one;
	// drawingLocked keeps them from drawing again after an admin removed it.
	drawing       string
	drawingLocked bool
}

// storedMessage is a message retained in the room history.
type storedMessage struct {
	id         string
	kind       string
	senderID   string
	senderName string
	// text is stored unrendered, so the same message can be handed to five
	// people in five languages and replayed in a sixth after someone switches.
	text      i18n.Text
	replyTo   string
	timestamp time.Time
	// visibleTo, when non-empty, restricts the message to that single user.
	visibleTo string
	// questionID links this message to a pending question, if any.
	questionID string
	// ignored marks a message the bot read and set aside as not meant for it.
	ignored bool
	// artTrack is the track whose cover a bot message shows, if any.
	artTrack string
	// recipient, when non-empty, makes this a guest's private message to
	// that participant: only the two of them see it.
	recipient string
	// recipientName is the recipient's name when it was sent, in case they
	// are no longer known by the time it is shown.
	recipientName string
	// pinnedAt is when an administrator pinned it; zero while it is not
	// (pins.go).
	pinnedAt time.Time
	// rendered is the text in each language, for a pin restored after a
	// restart: what the room keeps unrendered does not survive being
	// written down. Nil for every other message.
	rendered map[string]string
}

// pendingQuestion is a prompt the bot is waiting on.
type pendingQuestion struct {
	id   string
	kind string
	// messageIDs are every message posted for this prompt; admin questions
	// fan out to one private message per administrator.
	messageIDs []string
	// targetUser, when non-empty, is the only user whose answer counts.
	targetUser string
	// adminOnly restricts answering to administrators.
	adminOnly bool
	// options are a choice question's button labels.
	options      []i18n.Text
	boolAnswer   chan bool
	textAnswer   chan string
	choiceAnswer chan int
	resolved     bool
}

// QueueController is the playback control the web chat needs. It is satisfied
// by *core.Dispatcher.
//
// It is an interface rather than a concrete dependency because the dispatcher
// already owns the frontend: taking the type here would make that a cycle, and
// it keeps the hub testable without a Spotify client.
type QueueController interface {
	VoteQueueEntry(ctx context.Context, entryID, userID string, direction int) error
	RemoveQueueEntry(ctx context.Context, entryID string) error
	PlayQueueEntryNext(ctx context.Context, entryID string) error
	SkipCurrentTrack(ctx context.Context) error
	// ClearPlaylist starts the night afresh from one AI DJ song.
	ClearPlaylist(ctx context.Context) error
	// UpdateSettings replaces the settings admins can change mid-party.
	UpdateSettings(ctx context.Context, settings core.RoomSettings) error
	// AvoidStyle, ForgetStyle, UnblockArtist and ClearExclusions change what
	// the room keeps out; NotThisMusic blocks the playing song's artists,
	// avoids its style and skips it.
	AvoidStyle(ctx context.Context, style string) error
	ForgetStyle(ctx context.Context, style string) error
	UnblockArtist(ctx context.Context, idOrName string) error
	ClearExclusions(ctx context.Context) error
	NotThisMusic(ctx context.Context, trackID string) error
}

// Hub owns all room state: connected clients, message history, reactions and
// pending questions. Every exported-to-package method is safe for concurrent
// use; events are delivered to connections without holding the lock.
type Hub struct {
	mu sync.Mutex

	// publishMu serializes recording a now-playing or queue snapshot with
	// sending it, so two publishers cannot record in one order and send in the
	// other. Always taken before mu.
	publishMu sync.Mutex

	logger       *zap.Logger
	roomID       string
	historyLimit int
	// defaultLang is what a participant reads the room in until their browser
	// or their own choice says otherwise.
	defaultLang string
	invites     inviteLinks
	bot         *chat.User
	parser      *text.Parser

	seq       int64
	history   []*storedMessage
	reactions map[string]map[string]map[string]bool

	conns map[int64]*connection
	// nowPlaying is the latest snapshot; nil means nothing is playing. Kept
	// here so that joining clients get it in hello, not just whoever happened
	// to be connected when it changed.
	nowPlaying *wireNowPlaying
	// queue is the latest queue snapshot, kept here for the same reason.
	queue *wireQueue
	// taste is the latest taste map, for the same reason.
	taste *wireTaste
	// look is the admins' choice of look for the playing track, or nil for
	// the track's own (looks.go).
	look *wireLook
	// settings are the latest live settings, for hello.
	settings *wireSettings
	// exclusions are what the room keeps out, for hello.
	exclusions *wireExclusions
	// quiz is how the song quiz stands; quizHidden is the track a round
	// hides and quizMasked its stand-in, for masking the playback position.
	// playbackRaw is the last position as read, before masking.
	quiz        *wireQuiz
	quizHidden  string
	quizMasked  string
	playbackRaw *wirePlayback
	// artKnown reports whether a track's cover was announced, so a bot
	// message about it can carry the cover; nil shows none.
	artKnown func(trackID string) bool
	// lyrics and playback are the latest snapshots, for the same reason.
	lyrics   *wireLyrics
	playback *wirePlayback
	// spotifyLogin is the Spotify consent URL while the bot is not logged in,
	// and empty once it is (or when nobody ever said otherwise).
	spotifyLogin string
	// wifi is the party network offered in hello; nil when none is configured.
	wifi       *wireWifi
	nextConnID int64
	users      map[string]*hubUser
	// known is who is who beyond this run's connections (identity.go).
	known identityBook
	// pins is where the pinned messages are kept (pins.go); pinSaveMu
	// serializes saving them, and is never taken while mu is held.
	pins      pinStore
	pinSaveMu sync.Mutex
	questions map[string]*pendingQuestion
	watchers  map[string][]chan struct{}

	handler func(*chat.Message)
	// devices is the appliance's network helper, or nil where there is none.
	// Set once at construction and never changed, so it needs no lock.
	devices DeviceController
	// control is nil until main.go hands the hub the dispatcher, and stays nil
	// in tests that only exercise chat.
	control QueueController

	// reactionHandler is told when a participant's reactions change, so that
	// reacting to a song request can vote it in the room's queue. The bot's
	// own reactions are never reported: it thumbs-ups every accepted request,
	// which would be a vote for everything.
	reactionHandler func(context.Context, chat.ReactionEvent)

	// presenceGrace is how long someone stays in presence, as away, after
	// their last connection closed. A field so tests need not wait minutes.
	presenceGrace time.Duration

	// votes rate-limits the vote action, which is the only client action cheap
	// enough to be worth spamming.
	votes *flood.Floodgate

	// private holds the guests' private messages, apart from history so a
	// busy room cannot push out one still waiting for its reader.
	private []*storedMessage
	// privateOn is the live switch for private messages.
	privateOn bool
	// socialOn is the live social-playlist switch: off, only administrators
	// may chat, react, vote or answer (social.go).
	socialOn bool
	// privateFlood limits private messages like the dispatcher limits the
	// room's, following the same live flood limit.
	privateFlood *flood.Floodgate
}

// NewHub creates an empty room.
func NewHub(logger *zap.Logger, roomID string, historyLimit int, bot *chat.User, defaultLang string) *Hub {
	return &Hub{
		logger:        logger,
		roomID:        roomID,
		historyLimit:  historyLimit,
		defaultLang:   i18n.Normalize(defaultLang),
		bot:           bot,
		parser:        text.NewParser(),
		reactions:     make(map[string]map[string]map[string]bool),
		conns:         make(map[int64]*connection),
		users:         make(map[string]*hubUser),
		known:         newIdentityBook(),
		questions:     make(map[string]*pendingQuestion),
		watchers:      make(map[string][]chan struct{}),
		votes:         flood.New(votesPerMinute),
		presenceGrace: defaultPresenceGrace,
		privateOn:     true,
		socialOn:      true,
		privateFlood:  flood.New(core.DefaultFloodLimitPerMinute),
	}
}

// setInvites records the join URLs surfaced to clients.
func (h *Hub) setInvites(links inviteLinks) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.invites = links
}

// setWifi records the party network offered to clients. An empty SSID
// offers none.
func (h *Hub) setWifi(ssid, psk string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if ssid == "" {
		h.wifi = nil

		return
	}

	h.wifi = &wireWifi{SSID: ssid, PSK: psk}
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
	if msg.recipient != "" {
		return userID == msg.senderID || userID == msg.recipient
	}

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
//
// The prompt is not carried: it is the message's own text, and neither client
// ever read the duplicate copy this used to send.
func (h *Hub) questionFor(msg *storedMessage, l *i18n.Localizer) *wireQuestion {
	if msg.questionID == "" {
		return nil
	}

	question, ok := h.questions[msg.questionID]
	if !ok || question.resolved {
		return nil
	}

	var options []string
	for _, option := range question.options {
		options = append(options, l.Render(option))
	}

	return &wireQuestion{
		ID:        question.id,
		Kind:      question.kind,
		TargetID:  question.targetUser,
		AdminOnly: question.adminOnly,
		Options:   options,
	}
}

// toWire renders a stored message in one language. Callers must hold h.mu.
//
// This is the single place a stored message becomes something a client sees,
// which is why taking a localizer here is enough to make the whole room
// per-viewer.
func (h *Hub) toWire(msg *storedMessage, l *i18n.Localizer) wireMessage {
	senderName := msg.senderName
	if msg.kind == kindBot {
		// Resolved per viewer rather than frozen at startup, so the bot is
		// named in the reader's own language.
		senderName = l.T("bot.name")
	}

	return wireMessage{
		ID:            msg.id,
		Kind:          msg.kind,
		SenderID:      msg.senderID,
		SenderName:    senderName,
		Text:          msg.textFor(l),
		ReplyTo:       msg.replyTo,
		Timestamp:     msg.timestamp.UnixMilli(),
		Private:       msg.visibleTo != "" || msg.recipient != "",
		RecipientID:   msg.recipient,
		RecipientName: h.recipientNameLocked(msg),
		Reactions:     h.reactionsFor(msg.id),
		Question:      h.questionFor(msg, l),
		Ignored:       msg.ignored,
		ArtPath:       artPathOf(msg.artTrack),
		PinnedAt:      pinnedAtOf(msg),
	}
}

// pinnedAtOf is when a message was pinned, in Unix milliseconds; zero while
// it is not.
func pinnedAtOf(msg *storedMessage) int64 {
	if !msg.pinned() {
		return 0
	}

	return msg.pinnedAt.UnixMilli()
}

// artPathOf is a message's cover path, empty without one.
func artPathOf(trackID string) string {
	if trackID == "" {
		return ""
	}

	return artPathFor(trackID)
}

// append adds a message to the history, trimming the oldest entries past the
// configured limit. Callers must hold h.mu.
func (h *Hub) append(msg *storedMessage) {
	h.history = append(h.history, msg)

	// The pinned messages do not count, and are never dropped: they stay
	// until an administrator unpins them.
	excess := len(h.history) - h.historyLimit - len(h.pinnedLocked())
	if excess <= 0 {
		return
	}

	// Drop the oldest messages along with their reactions so the maps do not
	// grow without bound.
	kept := make([]*storedMessage, 0, len(h.history)-excess)

	for _, old := range h.history {
		if excess > 0 && !old.pinned() {
			delete(h.reactions, old.id)
			excess--

			continue
		}

		kept = append(kept, old)
	}

	h.history = kept
}

// historyFor renders the messages userID is allowed to see, in their language
// and in the order they were posted. The big screen (screen) gets none of the
// guests' private messages, even when it runs as someone who has some.
// Callers must hold h.mu.
func (h *Hub) historyFor(userID string, screen bool, l *i18n.Localizer) []wireMessage {
	out := make([]wireMessage, 0, len(h.history))

	var private []*storedMessage
	if !screen {
		private = h.privateFor(userID)
	}

	for _, msg := range h.history {
		for len(private) > 0 && postedBefore(private[0], msg) {
			out = append(out, h.toWire(private[0], l))
			private = private[1:]
		}

		if msg.isVisibleTo(userID) {
			out = append(out, h.toWire(msg, l))
		}
	}

	for _, msg := range private {
		out = append(out, h.toWire(msg, l))
	}

	return out
}

// presenceLocked renders the connected users, and as away those who left
// within presenceGrace. Callers must hold h.mu.
func (h *Hub) presenceLocked() []wireUser {
	out := make([]wireUser, 0, len(h.users))
	for _, user := range h.users {
		away := user.conns == 0
		if away && (user.leftAt.IsZero() || time.Since(user.leftAt) >= h.presenceGrace) {
			continue
		}

		wire := toWireUser(user)
		wire.Away = away
		out = append(out, *wire)
	}

	return out
}

// userLocked returns the room state for userID, creating it on first sight.
// Callers must hold h.mu.
func (h *Hub) userLocked(userID string, role chat.Role) *hubUser {
	user, ok := h.users[userID]
	if !ok {
		user = &hubUser{id: userID, name: defaultDisplayName(userID), role: role}
		h.restoreNameLocked(user)

		// Promoted from the people list before a restart: still an admin,
		// still without the link, still demotable.
		if known, remembered := h.known.users[userID]; remembered && known.RoomAdmin && !role.IsAdmin() {
			user.role = chat.RoleAdmin
		}

		h.users[userID] = user
	}

	// A later join with a stronger role upgrades the user; this is how someone
	// who already joined as a guest becomes an admin by using the admin link.
	// A session only ever carries an admin role because of that link.
	if role.IsAdmin() {
		user.role = role
		user.viaLink = true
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
	h.deliverTo(event, func(c *connection) bool {
		return audience == "" || c.userID == audience
	})
}

// deliverTo sends an event to every connection audience accepts.
func (h *Hub) deliverTo(event *serverEvent, audience func(*connection) bool) {
	h.mu.Lock()
	targets := make([]*connection, 0, len(h.conns))
	for _, c := range h.conns {
		if audience(c) {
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
		ID:      user.id,
		Name:    user.name,
		Role:    string(user.role),
		Named:   user.named,
		Lang:    user.lang,
		ViaLink: user.viaLink,
		Tags:    slices.Clone(user.tags),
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

// promote raises a participant to an administrator through the admin link and
// tells their open connections. It is a no-op for someone who has never
// connected; register picks the role up when they do.
func (h *Hub) promote(ctx context.Context, userID string, role chat.Role) {
	h.mu.Lock()

	user, ok := h.users[userID]
	// Only ever upwards, so re-scanning a guest QR code cannot demote anyone.
	// A room admin opening the link still goes on: they become a link admin
	// and are shown the link from now on.
	if !ok || user.viaLink {
		h.mu.Unlock()

		return
	}

	if !user.role.IsAdmin() {
		user.role = role
	}
	user.viaLink = true
	h.rememberLocked(user)
	h.mu.Unlock()

	h.persistIdentities(ctx)
	h.announceRole(userID)
}

// setQueueControl hands the hub the playback control its queue actions need.
func (h *Hub) setQueueControl(control QueueController) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.control = control
}

// queueControl returns the registered controller, or nil.
func (h *Hub) queueControl() QueueController {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.control
}

// publishQueue records the latest queue snapshot and sends it to every client.
//
// Recording and sending are two steps, and two publishers interleaving them used
// to leave the room looking at the older of the two snapshots: both recorded,
// then they sent in the opposite order. What the hub had stored was right and
// what was on screen was wrong, so a row an administrator had just removed came
// back and stayed there until something else happened to change the queue.
//
// publishMu makes the pair atomic with respect to other publications, so
// whichever snapshot is recorded last is also the one sent last. It is taken
// before h.mu and never the other way round, and the delivery it covers copies
// its targets and releases h.mu before writing to any client.
func (h *Hub) publishQueue(queue *wireQueue) {
	h.publishMu.Lock()
	defer h.publishMu.Unlock()

	h.mu.Lock()
	h.queue = queue
	h.mu.Unlock()

	h.broadcast(&serverEvent{Type: eventQueue, Queue: queue})
}

// publishSettings records the live settings and sends them to every client,
// serialized like publishQueue.
func (h *Hub) publishSettings(settings *wireSettings) {
	h.publishMu.Lock()
	defer h.publishMu.Unlock()

	h.mu.Lock()
	h.settings = settings
	h.mu.Unlock()

	h.broadcast(&serverEvent{Type: eventSettings, Settings: settings})
}

// publishTaste records the latest taste map and sends it to every client,
// serialized like publishQueue.
func (h *Hub) publishTaste(taste *wireTaste) {
	h.publishMu.Lock()
	defer h.publishMu.Unlock()

	h.mu.Lock()
	h.taste = taste
	h.mu.Unlock()

	h.broadcast(&serverEvent{Type: eventTaste, Taste: taste})
}

// spotifyStatus renders the login state for one viewer.
func spotifyStatus(loginURL string, admin bool) *wireSpotify {
	status := &wireSpotify{Connected: loginURL == ""}
	if admin {
		status.LoginURL = loginURL
	}

	return status
}

// publishSpotifyLogin records the login state and tells every client, giving
// the consent URL to administrators only.
func (h *Hub) publishSpotifyLogin(loginURL string) {
	h.publishMu.Lock()
	defer h.publishMu.Unlock()

	type target struct {
		conn  *connection
		admin bool
	}

	h.mu.Lock()
	h.spotifyLogin = loginURL

	targets := make([]target, 0, len(h.conns))
	for _, c := range h.conns {
		user, ok := h.users[c.userID]
		targets = append(targets, target{conn: c, admin: ok && user.role.IsAdmin()})
	}
	h.mu.Unlock()

	for _, t := range targets {
		t.conn.send(&serverEvent{Type: eventSpotify, Spotify: spotifyStatus(loginURL, t.admin)})
	}
}

// publishNowPlaying records the latest playback snapshot and sends it to every
// client. A nil track means nothing is playing.
//
// Serialized for the same reason as publishQueue: the display must not end up
// showing an earlier track than the one the hub has recorded, which is what a
// joining client would then be told.
func (h *Hub) publishNowPlaying(track *wireNowPlaying) {
	h.publishMu.Lock()
	defer h.publishMu.Unlock()

	h.mu.Lock()
	h.nowPlaying = track
	// A look was picked for one song; the next one gets its own again.
	lookEnded := h.look != nil && (track == nil || track.TrackID != h.look.TrackID)
	if lookEnded {
		h.look = nil
	}
	h.mu.Unlock()

	h.broadcast(&serverEvent{Type: eventNowPlaying, NowPlaying: track, NowPlayingKnown: true})

	if lookEnded {
		h.broadcast(&serverEvent{Type: eventLook, LookKnown: true})
	}
}

// publishLyrics records the playing track's lyrics and sends them to every
// client.
func (h *Hub) publishLyrics(lyrics *wireLyrics) {
	h.mu.Lock()
	h.lyrics = lyrics
	h.mu.Unlock()

	h.broadcast(&serverEvent{Type: eventLyrics, Lyrics: lyrics})
}

// publishPlayback records a moment of playback and sends it to every client.
func (h *Hub) publishPlayback(state *wirePlayback) {
	h.mu.Lock()
	h.playbackRaw = state
	state = h.maskPlaybackLocked(state)
	h.playback = state
	h.mu.Unlock()

	h.broadcast(&serverEvent{Type: eventPlayback, Playback: state})
}

// maskPlaybackLocked names a song quiz round's stand-in instead of the track
// it hides. Callers hold h.mu.
func (h *Hub) maskPlaybackLocked(state *wirePlayback) *wirePlayback {
	if state == nil || h.quizMasked == "" || state.TrackID != h.quizHidden {
		return state
	}

	masked := *state
	masked.TrackID = h.quizMasked

	return &masked
}
