// Package chattest provides a fake chat frontend and a contract test suite
// that every chat.Frontend implementation is expected to satisfy.
package chattest

import (
	"context"
	"strconv"
	"sync"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/i18n"
)

// SentMessage records one outbound message.
type SentMessage struct {
	ChatID    string
	ReplyToID string
	// Text is the message rendered in the default language, for assertions
	// that genuinely care about wording.
	Text string
	// Message is what the producer actually asked for. Asserting on Keys()
	// rather than on Text keeps a test from breaking every time a translation
	// is reworded.
	Message i18n.Text
	// Direct is true when the message was sent via SendDirectMessage.
	Direct bool
	// QueueTrackID is set when the message was sent via SendQueueTrackApproval.
	QueueTrackID string
}

// AppliedReaction records one outbound reaction.
type AppliedReaction struct {
	ChatID   string
	MsgID    string
	Reaction chat.Reaction
}

// EditedMessage records one message edit. An empty Text means the frontend was
// asked to strip interactive controls while leaving the text alone.
type EditedMessage struct {
	ChatID    string
	MessageID string
	Text      string
}

// DeletedMessage records one message deletion.
type DeletedMessage struct {
	ChatID string
	MsgID  string
}

// FakeFrontend is an in-memory chat.Frontend for tests. It records every
// outbound call and returns scripted answers for the blocking ones.
//
// The scripted fields are read under the same lock as the recordings, so they
// may be changed while a test is running. A zero FakeFrontend is not valid;
// use NewFake.
type FakeFrontend struct {
	mu sync.Mutex

	// Room is reported by RoomID.
	Room string
	// Admins maps user IDs to admin status for IsUserAdmin and GetMember.
	Admins map[string]bool
	// Bot is returned by GetMe.
	Bot *chat.User
	// ApproveReply is returned by AwaitApproval.
	ApproveReply bool
	// AdminApproveReply is returned by AwaitAdminApproval.
	AdminApproveReply bool
	// CommunityApproveReply is returned by AwaitCommunityApproval when
	// community approval is active.
	CommunityApproveReply bool
	// SendErr, when non-nil, is returned by every send-style method.
	SendErr error
	// AskReply is returned by AskUser.
	AskReply string
	// ChoiceReply is returned by AwaitChoice; NewFake starts it at
	// chat.NoChoice, a timeout.
	ChoiceReply int

	sent            []SentMessage
	reactions       []AppliedReaction
	ignored         []string
	artwork         []AnnouncedArtwork
	edits           []EditedMessage
	deletions       []DeletedMessage
	canceled        []string
	asked           []AskedQuestion
	choices         []OfferedChoice
	nextID          int
	handler         func(*chat.Message)
	decisionHandler func(ctx context.Context, trackID string, approved bool)
	reactionHandler func(ctx context.Context, ev chat.ReactionEvent)
}

// NewFake returns a FakeFrontend with sensible defaults: no room, approval
// disabled, and a bot user.
func NewFake() *FakeFrontend {
	return &FakeFrontend{
		Admins: make(map[string]bool),
		Bot:    &chat.User{ID: "bot", DisplayName: "DJAlgoRhythm", IsBot: true},

		ChoiceReply: chat.NoChoice,
	}
}

// Start records nothing and always succeeds.
func (f *FakeFrontend) Start(_ context.Context) error {
	return nil
}

// Listen stores the handler and blocks until ctx is canceled, matching the
// contract the dispatcher relies on.
func (f *FakeFrontend) Listen(ctx context.Context, handler func(*chat.Message)) error {
	f.mu.Lock()
	f.handler = handler
	f.mu.Unlock()

	<-ctx.Done()

	return nil
}

// Deliver pushes an inbound message to the handler registered by Listen. It
// reports whether a handler was registered.
func (f *FakeFrontend) Deliver(msg *chat.Message) bool {
	f.mu.Lock()
	handler := f.handler
	f.mu.Unlock()

	if handler == nil {
		return false
	}

	handler(msg)

	return true
}

// RoomID returns the configured room.
func (f *FakeFrontend) RoomID() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.Room
}

// nextMessageID allocates a unique message ID. Callers must hold f.mu.
func (f *FakeFrontend) nextMessageID() string {
	f.nextID++

	return strconv.Itoa(f.nextID)
}

// SendText records an outbound message and returns its ID.
func (f *FakeFrontend) SendText(_ context.Context, chatID, replyToID string, text i18n.Text) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.SendErr != nil {
		return "", f.SendErr
	}

	id := f.nextMessageID()
	f.sent = append(f.sent, SentMessage{
		ChatID: chatID, ReplyToID: replyToID, Text: text.String(), Message: text,
	})

	return id, nil
}

// SendDirectMessage records an outbound direct message and returns its ID.
func (f *FakeFrontend) SendDirectMessage(_ context.Context, userID string, text i18n.Text) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.SendErr != nil {
		return "", f.SendErr
	}

	id := f.nextMessageID()
	f.sent = append(f.sent, SentMessage{ChatID: userID, Text: text.String(), Message: text, Direct: true})

	return id, nil
}

// RemoveMessageControls records that a prompt's controls were retired.
func (f *FakeFrontend) RemoveMessageControls(_ context.Context, chatID, messageID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.edits = append(f.edits, EditedMessage{ChatID: chatID, MessageID: messageID})

	return nil
}

// DeleteMessage records a deletion.
func (f *FakeFrontend) DeleteMessage(_ context.Context, chatID, msgID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.deletions = append(f.deletions, DeletedMessage{ChatID: chatID, MsgID: msgID})

	return nil
}

// React records a reaction.
func (f *FakeFrontend) React(_ context.Context, chatID, msgID string, r chat.Reaction) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.reactions = append(f.reactions, AppliedReaction{ChatID: chatID, MsgID: msgID, Reaction: r})

	return nil
}

// AnnounceArtwork records a track's announced cover.
func (f *FakeFrontend) AnnounceArtwork(trackID, artworkURL string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.artwork = append(f.artwork, AnnouncedArtwork{TrackID: trackID, URL: artworkURL})
}

// Artwork returns every announced cover, in order.
func (f *FakeFrontend) Artwork() []AnnouncedArtwork {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]AnnouncedArtwork(nil), f.artwork...)
}

// AnnouncedArtwork is one AnnounceArtwork call.
type AnnouncedArtwork struct {
	TrackID string
	URL     string
}

// MarkIgnored records a message flagged as ignored.
func (f *FakeFrontend) MarkIgnored(_ context.Context, _, msgID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.ignored = append(f.ignored, msgID)

	return nil
}

// IgnoredMessages returns the IDs of every message flagged as ignored, in order.
func (f *FakeFrontend) IgnoredMessages() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.ignored...)
}

// IsUserAdmin reports the scripted admin status for userID.
func (f *FakeFrontend) IsUserAdmin(_ context.Context, _, userID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.Admins[userID], nil
}

// GetAdminUserIDs returns every user ID scripted as an admin.
func (f *FakeFrontend) GetAdminUserIDs(_ context.Context, _ string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	ids := make([]string, 0, len(f.Admins))
	for id, isAdmin := range f.Admins {
		if isAdmin {
			ids = append(ids, id)
		}
	}

	return ids, nil
}

// GetMe returns the scripted bot user.
func (f *FakeFrontend) GetMe(_ context.Context) (*chat.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.Bot, nil
}

// GetMember returns a member whose role follows the scripted admin status.
func (f *FakeFrontend) GetMember(_ context.Context, _, userID string) (*chat.Member, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	role := chat.RoleMember
	if f.Admins[userID] {
		role = chat.RoleAdmin
	}

	return &chat.Member{
		User: &chat.User{ID: userID, DisplayName: userID},
		Role: role,
	}, nil
}

// AwaitApproval returns the scripted sender answer.
func (f *FakeFrontend) AwaitApproval(_ context.Context, _ *chat.Message, _ i18n.Text, _ int) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.ApproveReply, nil
}

// OfferedChoice is one AwaitChoice call: who was asked, what, and with which
// options.
type OfferedChoice struct {
	UserID  string
	Prompt  i18n.Text
	Options []i18n.Text
}

// AwaitChoice records the question and returns the scripted choice.
func (f *FakeFrontend) AwaitChoice(_ context.Context, origin *chat.Message, prompt i18n.Text,
	options []i18n.Text, _ int) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.choices = append(f.choices, OfferedChoice{
		UserID: origin.SenderID, Prompt: prompt, Options: append([]i18n.Text(nil), options...),
	})

	return f.ChoiceReply, nil
}

// Choices returns a copy of every recorded AwaitChoice call.
func (f *FakeFrontend) Choices() []OfferedChoice {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]OfferedChoice(nil), f.choices...)
}

// AwaitAdminApproval returns the scripted admin answer.
func (f *FakeFrontend) AwaitAdminApproval(_ context.Context, _ *chat.Message, _, _, _ string,
	_ int) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.AdminApproveReply, nil
}

// CancelAdminApproval records the canceled origin message ID.
func (f *FakeFrontend) CancelAdminApproval(_ context.Context, origin *chat.Message) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.canceled = append(f.canceled, origin.ID)
}

// AwaitCommunityApproval returns the scripted community answer, honoring the
// documented contract that a non-positive threshold disables it.
func (f *FakeFrontend) AwaitCommunityApproval(_ context.Context, _ string, requiredReactions, _ int,
	_ string) (bool, error) {
	if requiredReactions <= 0 {
		return false, nil
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	return f.CommunityApproveReply, nil
}

// SendQueueTrackApproval records a queue approval prompt and returns its ID.
func (f *FakeFrontend) SendQueueTrackApproval(_ context.Context, chatID, trackID string,
	message i18n.Text,
) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.SendErr != nil {
		return "", f.SendErr
	}

	id := f.nextMessageID()
	f.sent = append(f.sent, SentMessage{
		ChatID: chatID, Text: message.String(), Message: message, QueueTrackID: trackID,
	})

	return id, nil
}

// SetQueueTrackDecisionHandler stores the decision handler.
func (f *FakeFrontend) SetQueueTrackDecisionHandler(handler func(ctx context.Context, trackID string, approved bool)) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.decisionHandler = handler
}

// DecideQueueTrack invokes the handler registered by
// SetQueueTrackDecisionHandler. It reports whether a handler was registered.
func (f *FakeFrontend) DecideQueueTrack(ctx context.Context, trackID string, approved bool) bool {
	f.mu.Lock()
	handler := f.decisionHandler
	f.mu.Unlock()

	if handler == nil {
		return false
	}

	handler(ctx, trackID, approved)

	return true
}

// Sent returns a copy of every recorded outbound message.
func (f *FakeFrontend) Sent() []SentMessage {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]SentMessage(nil), f.sent...)
}

// Reactions returns a copy of every recorded reaction.
func (f *FakeFrontend) Reactions() []AppliedReaction {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]AppliedReaction(nil), f.reactions...)
}

// Edits returns a copy of every recorded edit.
func (f *FakeFrontend) Edits() []EditedMessage {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]EditedMessage(nil), f.edits...)
}

// Deletions returns a copy of every recorded deletion.
func (f *FakeFrontend) Deletions() []DeletedMessage {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]DeletedMessage(nil), f.deletions...)
}

// CancelledApprovals returns the origin message IDs passed to CancelAdminApproval.
func (f *FakeFrontend) CancelledApprovals() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.canceled...)
}

// AskedQuestion records one directed question.
type AskedQuestion struct {
	ChatID string
	UserID string
	Prompt string
	// Question is what was actually asked, for assertions on keys rather than
	// on wording.
	Question i18n.Text
}

// AskUser records the question and returns the scripted answer.
func (f *FakeFrontend) AskUser(_ context.Context, chatID, userID string, prompt i18n.Text, _ int) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.asked = append(f.asked, AskedQuestion{
		ChatID: chatID, UserID: userID, Prompt: prompt.String(), Question: prompt,
	})

	return f.AskReply, nil
}

// Asked returns a copy of every recorded directed question.
func (f *FakeFrontend) Asked() []AskedQuestion {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]AskedQuestion(nil), f.asked...)
}

// SetReactionHandler stores the reaction handler.
func (f *FakeFrontend) SetReactionHandler(handler func(ctx context.Context, ev chat.ReactionEvent)) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.reactionHandler = handler
}

// Reacted invokes the handler registered by SetReactionHandler, as a
// participant adding or removing a reaction would. It reports whether a handler
// was registered.
func (f *FakeFrontend) Reacted(ctx context.Context, ev chat.ReactionEvent) bool {
	f.mu.Lock()
	handler := f.reactionHandler
	f.mu.Unlock()

	if handler == nil {
		return false
	}

	handler(ctx, ev)

	return true
}
