package webchat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/core"
	"djalgorhythm/internal/i18n"
)

// register attaches a connection to the room and returns the hello event that
// brings the client up to date. Presence must be broadcast by the caller.
func (h *Hub) register(c *connection, sess session) *serverEvent {
	h.mu.Lock()
	defer h.mu.Unlock()

	user := h.userLocked(c.userID, sess.Role)

	// The big screen is a wall, not someone joining, so it is not
	// remembered as one.
	if !c.screen {
		// Saved by serveConn once the lock is released: an admin link is
		// remembered as such, so the device alone never hands this ID back.
		h.rememberLocked(user)
	}

	// The session carries what /join negotiated from the browser's
	// Accept-Language. A choice already made in the room wins over it, since
	// re-scanning the QR code should not undo a deliberate switch.
	if user.lang == "" {
		user.lang = i18n.Normalize(sess.Lang)
	}
	// A screen sees the room but is not someone in it. The same person's
	// chat, open alongside, still counts, under their own name.
	if !c.screen {
		user.conns++
	}

	c.id = h.nextConnID
	h.nextConnID++
	h.conns[c.id] = c

	invites := h.invitesForLocked(user)

	return &serverEvent{
		Type:     eventHello,
		Self:     h.selfWireLocked(user),
		Room:     h.roomID,
		Invites:  &invites,
		History:  h.historyFor(user.id, c.screen, i18n.For(h.langLocked(user.id))),
		Presence: h.presenceLocked(),
		// Snapshot, so a joining client is not waiting for the next track
		// change, and a client whose buffer dropped an event self-heals on
		// reconnect.
		NowPlaying:      h.nowPlaying,
		NowPlayingKnown: true,
		Queue:           h.queue,
		Taste:           h.taste,
		Look:            h.look,
		Settings:        h.settings,
		Exclusions:      h.exclusions,
		Quiz:            h.quiz,
		LookKnown:       true,
		Spotify:         spotifyStatus(h.spotifyLogin, user.role.IsAdmin()),
		Wifi:            h.wifi,
		Lyrics:          h.lyrics,
		Playback:        h.playback,
		DeviceControl:   h.devices != nil && user.role.IsAdmin(),
		Languages:       i18n.GetSupportedLanguages(),
		Drawings:        h.drawingsLocked(),
		Build:           uiBuild,
	}
}

// unregister detaches a connection from the room.
func (h *Hub) unregister(c *connection) {
	h.mu.Lock()
	delete(h.conns, c.id)

	if user, ok := h.users[c.userID]; ok && !c.screen && user.conns > 0 {
		user.conns--
		if user.conns == 0 {
			user.leftAt = time.Now()
			// They are away now and gone once the grace is over; tell the
			// room then too. A stale timer after a reconnect only re-sends
			// the same list.
			time.AfterFunc(h.presenceGrace, func() {
				h.broadcast(&serverEvent{Type: eventPresence, Presence: h.presence()})
			})
		}
	}
	h.mu.Unlock()

	h.broadcast(&serverEvent{Type: eventPresence, Presence: h.presence()})
}

// truncate clips s to at most limit bytes without splitting a rune.
func truncate(s string, limit int) string {
	if len(s) <= limit {
		return s
	}

	clipped := s[:limit]
	for clipped != "" && !utf8.ValidString(clipped) {
		clipped = clipped[:len(clipped)-1]
	}

	return clipped
}

// postUserMessage records a message from a participant, broadcasts it, and
// hands it to the dispatcher.
func (h *Hub) postUserMessage(userID, text, replyTo string) error {
	text = truncate(strings.TrimSpace(text), maxTextLength)
	if text == "" {
		return errEmptyMessage
	}

	// Everyone picks a name before they can post, so messages always carry a
	// name a human chose. The client shows a dialog for this; the check here is
	// what actually enforces it.
	if !h.hasChosenName(userID) {
		return errNameRequired
	}

	// A message from someone with an outstanding question answers it, rather
	// than entering the pipeline as a new request.
	if h.answerPendingQuestion(userID, text) {
		return nil
	}

	h.mu.Lock()
	user := h.userLocked(userID, chat.RoleMember)
	msg := &storedMessage{
		id:         h.nextID(),
		kind:       kindUser,
		senderID:   user.id,
		senderName: user.name,
		// What a person typed is data, not prose the app owns, so it is
		// stored verbatim and reads the same to everyone.
		text:      i18n.Raw(text),
		replyTo:   replyTo,
		timestamp: time.Now(),
	}
	h.append(msg)

	groups := h.fanoutLocked("", func(l *i18n.Localizer) *serverEvent {
		return &serverEvent{Type: eventMessage, Message: ptr(h.toWire(msg, l))}
	})
	handler := h.handler
	inbound := &chat.Message{
		ID:         msg.id,
		ChatID:     h.roomID,
		SenderID:   msg.senderID,
		SenderName: msg.senderName,
		Text:       text,
		URLs:       h.parser.ExtractURLs(text),
		IsGroup:    true,
	}
	h.mu.Unlock()

	sendGroups(groups)

	if handler != nil {
		handler(inbound)
	}

	return nil
}

// ptr returns a pointer to v. Used to inline wire values into event structs.
func ptr[T any](v T) *T {
	return &v
}

// postBot records a message from the bot and broadcasts it.
func (h *Hub) postBot(replyTo string, text i18n.Text) string {
	return h.postInternal("", replyTo, text, "")
}

// postPrivate records a message only userID can see.
func (h *Hub) postPrivate(userID string, text i18n.Text) string {
	return h.postInternal(userID, "", text, "")
}

// postInternal records a bot message and broadcasts it to its audience, in
// whatever language each recipient reads.
func (h *Hub) postInternal(visibleTo, replyTo string, text i18n.Text, questionID string) string {
	h.mu.Lock()
	msg := &storedMessage{
		id:       h.nextID(),
		kind:     kindBot,
		senderID: h.bot.ID,
		// senderName is left empty on purpose: toWire names the bot per
		// viewer, so it is not frozen into every stored message.
		text:       text,
		replyTo:    replyTo,
		timestamp:  time.Now(),
		visibleTo:  visibleTo,
		questionID: questionID,
		artTrack:   h.artTrackFor(text),
	}
	h.append(msg)

	groups := h.fanoutLocked(visibleTo, func(l *i18n.Localizer) *serverEvent {
		return &serverEvent{Type: eventMessage, Message: ptr(h.toWire(msg, l))}
	})
	h.mu.Unlock()

	sendGroups(groups)

	return msg.id
}

// questionSpec describes a prompt to post.
type questionSpec struct {
	kind   string
	prompt i18n.Text
	// targetUser restricts answering to one user.
	targetUser string
	// adminOnly restricts answering to administrators.
	adminOnly bool
	// replyTo quotes an existing message.
	replyTo string
	// recipients, when non-empty, posts one private copy per user instead of a
	// single public message, which keeps admin approval out of the room's view.
	recipients []string
	// options are a choice question's button labels.
	options []i18n.Text
}

// postQuestion records a prompt awaiting an answer and posts the message(s)
// carrying it. The returned IDs are every message created for the prompt.
func (h *Hub) postQuestion(spec *questionSpec) (question *pendingQuestion, messageIDs []string) {
	h.mu.Lock()
	question = &pendingQuestion{
		id:           "q" + h.nextID(),
		kind:         spec.kind,
		targetUser:   spec.targetUser,
		adminOnly:    spec.adminOnly,
		options:      spec.options,
		boolAnswer:   make(chan bool, 1),
		textAnswer:   make(chan string, 1),
		choiceAnswer: make(chan int, 1),
	}
	h.questions[question.id] = question
	h.mu.Unlock()

	if len(spec.recipients) == 0 {
		messageIDs = append(messageIDs, h.postInternal("", spec.replyTo, spec.prompt, question.id))
	} else {
		for _, recipient := range spec.recipients {
			messageIDs = append(messageIDs,
				h.postInternal(recipient, spec.replyTo, spec.prompt, question.id))
		}
	}

	h.mu.Lock()
	question.messageIDs = messageIDs
	h.mu.Unlock()

	return question, messageIDs
}

// retireQuestion stops a question accepting answers and removes the prompts it
// created, which is how a resolved or timed-out prompt disappears.
func (h *Hub) retireQuestion(question *pendingQuestion) {
	h.mu.Lock()
	messageIDs := append([]string(nil), question.messageIDs...)
	h.mu.Unlock()

	h.resolveQuestion(question.id)

	for _, messageID := range messageIDs {
		h.deleteMessage(messageID)
	}

	h.forgetQuestion(question.id)
}

// authorizeAnswer reports whether userID may answer question.
func (h *Hub) authorizeAnswer(question *pendingQuestion, userID string, role chat.Role) error {
	if question.targetUser != "" && question.targetUser != userID {
		return errNotYourQuestion
	}

	if question.adminOnly && !role.IsAdmin() {
		return errAdminOnly
	}

	return nil
}

// answerQuestion records a client's answer to a pending question.
func (h *Hub) answerQuestion(userID, questionID string, action *clientAction) error {
	h.mu.Lock()
	question, ok := h.questions[questionID]
	if !ok || question.resolved {
		h.mu.Unlock()

		return errUnknownQuestion
	}

	role := chat.RoleMember
	if user, known := h.users[userID]; known {
		role = user.role
	}

	if err := h.authorizeAnswer(question, userID, role); err != nil {
		h.mu.Unlock()

		return err
	}

	if !question.accepts(action) {
		h.mu.Unlock()

		return errInvalidChoice
	}

	question.resolved = true
	h.mu.Unlock()

	question.deliver(action)

	h.broadcast(&serverEvent{Type: eventResolved, QuestionID: questionID})

	return nil
}

// accepts reports whether action is a well-formed answer to question: a choice
// question needs one of its options' indexes.
func (question *pendingQuestion) accepts(action *clientAction) bool {
	if question.kind != questionChoice {
		return true
	}

	return action.Choice != nil && *action.Choice >= 0 && *action.Choice < len(question.options)
}

// deliver hands an accepted answer to whoever waits on the question. The
// channels are buffered, so no send can block even if the waiter is gone.
func (question *pendingQuestion) deliver(action *clientAction) {
	switch question.kind {
	case questionText:
		question.textAnswer <- action.Answer
	case questionChoice:
		question.choiceAnswer <- *action.Choice
	default:
		question.boolAnswer <- action.Approved
	}
}

// resolveQuestion marks a question answered without an answer, which is what
// a timeout or a cancellation looks like to clients.
func (h *Hub) resolveQuestion(questionID string) {
	h.mu.Lock()
	question, ok := h.questions[questionID]
	if ok {
		question.resolved = true
	}
	h.mu.Unlock()

	if !ok {
		return
	}

	h.broadcast(&serverEvent{Type: eventResolved, QuestionID: questionID})
}

// forgetQuestion drops a question's bookkeeping once nobody is waiting.
func (h *Hub) forgetQuestion(questionID string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	delete(h.questions, questionID)
}

// setReaction adds or removes one user's reaction. Callers must hold h.mu.
func (h *Hub) setReaction(messageID, emoji, userID string, on bool) {
	byEmoji, ok := h.reactions[messageID]
	if !ok {
		if !on {
			return
		}

		byEmoji = make(map[string]map[string]bool)
		h.reactions[messageID] = byEmoji
	}

	users, ok := byEmoji[emoji]
	if !ok {
		if !on {
			return
		}

		users = make(map[string]bool)
		byEmoji[emoji] = users
	}

	if on {
		users[userID] = true
	} else {
		delete(users, userID)
	}

	if len(users) == 0 {
		delete(byEmoji, emoji)
	}
}

// toggleReaction flips one user's reaction on a message and broadcasts the result.
func (h *Hub) toggleReaction(ctx context.Context, messageID, emoji, userID string) error {
	emoji = truncate(strings.TrimSpace(emoji), maxEmojiLength)
	if emoji == "" {
		return errEmptyMessage
	}

	h.mu.Lock()

	audience, direct := h.reactionAudienceLocked(messageID)
	if direct && !audience(&connection{userID: userID}) {
		h.mu.Unlock()

		return errPrivateRefused
	}

	already := h.reactions[messageID][emoji][userID]
	h.setReaction(messageID, emoji, userID, !already)

	event := &serverEvent{
		Type:     eventReaction,
		Reaction: ptr(h.reactionFor(messageID, emoji)),
	}

	// Read inside the same lock as the change, so the set reported is the one
	// this click produced rather than whatever a later click left behind.
	mine := h.reactionsByLocked(messageID, userID)
	h.mu.Unlock()

	h.deliverTo(event, audience)
	h.notifyReactionWatchers(messageID)

	// A private message is never a song request, so it is never a vote.
	if direct {
		return nil
	}

	h.notifyReaction(ctx, chat.ReactionEvent{
		MessageID: messageID,
		UserID:    userID,
		Emoji:     emoji,
		Emojis:    mine,
	})

	return nil
}

// botReact adds the bot's own reaction, which is idempotent so repeated calls
// do not toggle it off.
func (h *Hub) botReact(messageID, emoji string) {
	h.mu.Lock()
	h.setReaction(messageID, emoji, h.bot.ID, true)
	event := &serverEvent{
		Type:     eventReaction,
		Reaction: ptr(h.reactionFor(messageID, emoji)),
	}
	audience, _ := h.reactionAudienceLocked(messageID)
	h.mu.Unlock()

	h.deliverTo(event, audience)
	h.notifyReactionWatchers(messageID)
}

// reactionFor renders one emoji's reactors on a message. Callers must hold h.mu.
func (h *Hub) reactionFor(messageID, emoji string) wireReaction {
	users := h.reactions[messageID][emoji]
	reactors := make([]string, 0, len(users))
	for userID := range users {
		reactors = append(reactors, userID)
	}

	return wireReaction{MessageID: messageID, Emoji: emoji, Users: reactors}
}

// countReactors counts distinct users who reacted to messageID with emoji,
// ignoring the bot's own seed reaction and the excluded user.
func (h *Hub) countReactors(messageID, emoji, exclude string) int {
	h.mu.Lock()
	defer h.mu.Unlock()

	count := 0
	for userID := range h.reactions[messageID][emoji] {
		if userID == h.bot.ID || userID == exclude {
			continue
		}

		count++
	}

	return count
}

// watchReactions returns a channel signaled whenever reactions on messageID
// change, plus a function that stops watching.
func (h *Hub) watchReactions(messageID string) (changed <-chan struct{}, stop func()) {
	signal := make(chan struct{}, 1)

	h.mu.Lock()
	h.watchers[messageID] = append(h.watchers[messageID], signal)
	h.mu.Unlock()

	return signal, func() {
		h.mu.Lock()
		defer h.mu.Unlock()

		remaining := h.watchers[messageID][:0]
		for _, existing := range h.watchers[messageID] {
			if existing != signal {
				remaining = append(remaining, existing)
			}
		}

		if len(remaining) == 0 {
			delete(h.watchers, messageID)

			return
		}

		h.watchers[messageID] = remaining
	}
}

// notifyReactionWatchers wakes anyone counting reactions on messageID.
func (h *Hub) notifyReactionWatchers(messageID string) {
	h.mu.Lock()
	signals := append([]chan struct{}(nil), h.watchers[messageID]...)
	h.mu.Unlock()

	for _, signal := range signals {
		select {
		case signal <- struct{}{}:
		default:
			// A signal is already pending; the watcher will re-read the count.
		}
	}
}

// setName changes a participant's display name and announces the new presence.
func (h *Hub) setName(ctx context.Context, userID, name string) error {
	name = truncate(strings.TrimSpace(name), maxNameLength)
	if name == "" {
		return errEmptyMessage
	}

	h.mu.Lock()
	user := h.userLocked(userID, chat.RoleMember)
	// Someone naming themselves for the first time ever gets the "how it
	// works" card. A rename, or a name remembered from before a restart or
	// handed back with a device, is not a first.
	first := !user.named && h.known.users[userID].Name == ""
	user.name = name
	user.named = true
	h.rememberLocked(user)
	self := h.selfWireLocked(user)
	h.mu.Unlock()

	h.persistIdentities(ctx)

	h.deliver(&serverEvent{Type: eventHello, Self: self, Welcome: first}, userID)
	h.broadcast(&serverEvent{Type: eventPresence, Presence: h.presence()})

	return nil
}

// signalTyping tells the room that userID is composing.
func (h *Hub) signalTyping(userID string) {
	h.mu.Lock()
	user, ok := h.users[userID]
	if !ok {
		h.mu.Unlock()

		return
	}

	typing := toWireUser(user)
	h.mu.Unlock()

	h.broadcast(&serverEvent{Type: eventTyping, Typing: typing})
}

// deleteMessage drops a message from the room, and reports whether it was
// pinned, so the pins are saved again. A prompt is never pinned, which is why
// retiring a question need not save anything.
func (h *Hub) deleteMessage(messageID string) (wasPinned bool) {
	h.mu.Lock()
	remaining := make([]*storedMessage, 0, len(h.history))
	for _, msg := range h.history {
		if msg.id != messageID {
			remaining = append(remaining, msg)
		} else if msg.pinned() {
			wasPinned = true
		}
	}

	h.history = remaining
	delete(h.reactions, messageID)
	h.mu.Unlock()

	h.broadcast(&serverEvent{Type: eventDeleted, MessageID: messageID})

	return wasPinned
}

// markIgnored flags a message as set aside by the bot and sends it again to
// whoever can see it, which the client takes as an update in place. A message
// already trimmed from the history is left alone.
func (h *Hub) markIgnored(messageID string) {
	h.mu.Lock()

	var target *storedMessage

	for _, msg := range h.history {
		if msg.id == messageID {
			target = msg

			break
		}
	}

	if target == nil || target.ignored {
		h.mu.Unlock()

		return
	}

	target.ignored = true
	groups := h.fanoutLocked(target.visibleTo, func(l *i18n.Localizer) *serverEvent {
		return &serverEvent{Type: eventMessage, Message: ptr(h.toWire(target, l))}
	})
	h.mu.Unlock()

	sendGroups(groups)
}

// removeControls retires a message's interactive controls, leaving its text in
// place so the room keeps the record of what was asked.
//
// This used to be a general editMessage that could also replace the text, but
// its only caller always passed an empty replacement. Narrowing it removes a
// problem by construction: a stored message now carries the key it was posted
// with, and replacing its text would leave that key describing something else.
func (h *Hub) removeControls(messageID string) {
	h.mu.Lock()

	var questionID string

	for _, msg := range h.history {
		if msg.id == messageID {
			questionID = msg.questionID

			break
		}
	}
	h.mu.Unlock()

	if questionID != "" {
		h.resolveQuestion(questionID)
	}
}

// closeAll disconnects every client. Used on shutdown, because the HTTP
// server's own graceful shutdown does not close hijacked connections.
func (h *Hub) closeAll() {
	h.mu.Lock()
	conns := make([]*connection, 0, len(h.conns))
	for _, c := range h.conns {
		conns = append(conns, c)
	}
	h.mu.Unlock()

	for _, c := range conns {
		c.close()
	}

	// Guarded, because shutdown reaches this both through Listen returning and
	// through the HTTP server's shutdown hook.
	// Floodgate.Stop is idempotent, so the hub no longer needs its own guard.
	h.votes.Stop()
	h.privateFlood.Stop()
}

// answerPendingQuestion routes text to an outstanding free-text question aimed
// at userID. It reports whether a question consumed the text.
func (h *Hub) answerPendingQuestion(userID, text string) bool {
	h.mu.Lock()

	var pending *pendingQuestion

	for _, question := range h.questions {
		if question.kind == questionText && !question.resolved && question.targetUser == userID {
			pending = question

			break
		}
	}

	if pending == nil {
		h.mu.Unlock()

		return false
	}

	pending.resolved = true
	h.mu.Unlock()

	pending.textAnswer <- text
	h.broadcast(&serverEvent{Type: eventResolved, QuestionID: pending.id})

	return true
}

// roleOf returns the role recorded for userID, defaulting to member.
//
// The role is always read live rather than cached on the connection, so that
// someone who opens the admin link in an existing session gains the admin
// controls on the socket they already have.
func (h *Hub) roleOf(userID string) chat.Role {
	h.mu.Lock()
	defer h.mu.Unlock()

	if user, ok := h.users[userID]; ok {
		return user.role
	}

	return chat.RoleMember
}

// voteQueueEntry records one participant's vote on a pending entry.
//
// Anyone may vote. The dispatcher publishes the reordered queue, so there is
// nothing to broadcast here.
func (h *Hub) voteQueueEntry(ctx context.Context, userID, entryID string, direction int) error {
	control := h.queueControl()
	if control == nil {
		return errNoQueueControl
	}

	if !h.votes.CheckMessage(h.roomID, userID) {
		return errVotingTooFast
	}

	return queueActionError(control.VoteQueueEntry(ctx, entryID, userID, direction))
}

// removeQueueEntry drops a pending entry on an administrator's behalf.
func (h *Hub) removeQueueEntry(ctx context.Context, userID, entryID string) error {
	control := h.queueControl()
	if control == nil {
		return errNoQueueControl
	}

	if !h.roleOf(userID).IsAdmin() {
		return errAdminOnly
	}

	return queueActionError(control.RemoveQueueEntry(ctx, entryID))
}

// playQueueEntryNext pushes a waiting entry to Spotify on an administrator's
// behalf, so that it plays as soon as the current track ends.
func (h *Hub) playQueueEntryNext(ctx context.Context, userID, entryID string) error {
	control := h.queueControl()
	if control == nil {
		return errNoQueueControl
	}

	if !h.roleOf(userID).IsAdmin() {
		return errAdminOnly
	}

	return queueActionError(control.PlayQueueEntryNext(ctx, entryID))
}

// skipTrack skips the playing track on an administrator's behalf.
func (h *Hub) skipTrack(ctx context.Context, userID string) error {
	control := h.queueControl()
	if control == nil {
		return errNoQueueControl
	}

	if !h.roleOf(userID).IsAdmin() {
		return errAdminOnly
	}

	return queueActionError(control.SkipCurrentTrack(ctx))
}

// clearPlaylistTimeout bounds a fresh start: an AI DJ pick and a few Spotify
// calls.
const clearPlaylistTimeout = 2 * time.Minute

// clearPlaylist starts the night afresh on an administrator's behalf.
//
// It runs in the background: the AI DJ's pick takes seconds, and the
// connection's read loop must not wait for it, nor a closed tab cancel it
// halfway. A refusal reaches the admin who pressed the button; success reaches
// everyone as the new song, the empty queue and the bot's message.
func (h *Hub) clearPlaylist(ctx context.Context, c *connection) error {
	control := h.queueControl()
	if control == nil {
		return errNoQueueControl
	}

	if !h.roleOf(c.userID).IsAdmin() {
		return errAdminOnly
	}

	go func() {
		clearCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), clearPlaylistTimeout)
		defer cancel()

		err := control.ClearPlaylist(clearCtx)
		if errors.Is(err, core.ErrNothingToGoOn) {
			err = errNothingToGoOn
		} else {
			err = queueActionError(err)
		}

		if err != nil {
			h.logger.Warn("Could not clear the playlist",
				zap.String("userID", c.userID),
				zap.Error(err))
			c.send(errorEvent(err))

			return
		}

		h.logger.Info("An administrator cleared the playlist", zap.String("userID", c.userID))
	}()

	return nil
}

// queueActionError turns the dispatcher's errors into something worth showing
// a participant, and keeps Spotify's own wrapped messages out of the room.
//
// The cause stays wrapped inside, for the log: errorEvent only ever sends the
// sentinel's own text, so the room still never sees Spotify's words, but a
// skip that failed no longer leaves nothing behind to say why.
func queueActionError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, core.ErrUnknownQueueEntry):
		return errQueueEntryGone
	case errors.Is(err, core.ErrNoActiveDevice):
		return errNoPlayback
	case errors.Is(err, core.ErrUnplayable):
		return errUnplayable
	case errors.Is(err, core.ErrInvalidVote):
		return err
	default:
		return fmt.Errorf("%w: %w", errQueueActionFailed, err)
	}
}

// setReactionHandler registers the callback told about reaction changes.
func (h *Hub) setReactionHandler(handler func(context.Context, chat.ReactionEvent)) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.reactionHandler = handler
}

// reactionsBy returns every emoji one participant has on a message. Callers
// must hold h.mu.
func (h *Hub) reactionsByLocked(messageID, userID string) []string {
	var emojis []string

	for emoji, users := range h.reactions[messageID] {
		if users[userID] {
			emojis = append(emojis, emoji)
		}
	}

	return emojis
}

// notifyReaction tells the dispatcher that someone's reactions changed.
//
// Delivered on its own goroutine: the handler reaches the queue and may publish
// to every connection, and none of that belongs on the path of the click that
// caused it.
func (h *Hub) notifyReaction(ctx context.Context, ev chat.ReactionEvent) {
	h.mu.Lock()
	handler := h.reactionHandler
	h.mu.Unlock()

	if handler == nil {
		return
	}

	// WithoutCancel, not the connection context itself: that one ends when the
	// socket does, and a vote the room has already accepted must still reach
	// the queue if the person closes the tab a moment later.
	go handler(context.WithoutCancel(ctx), ev)
}

// pendingDeliveries counts events queued for connections but not yet handed to
// a socket.
func (h *Hub) pendingDeliveries() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	queued := 0
	for _, c := range h.conns {
		queued += len(c.out)
	}

	return queued
}
