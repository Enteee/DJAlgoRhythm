// Package chat provides the interface every chat frontend implements.
package chat

import (
	"context"

	"djalgorhythm/internal/i18n"
)

// Message represents a normalized chat message from any frontend.
type Message struct {
	ID         string
	ChatID     string
	SenderID   string
	SenderName string
	Text       string
	URLs       []string
	IsGroup    bool
}

// Reaction represents standard emoji reactions.
type Reaction string

// Standard reaction emojis used for user confirmations.
const (
	ReactionThumbsUp   Reaction = "👍"
	ReactionThumbsDown Reaction = "👎"
	ReactionYawning    Reaction = "🥱"
)

// NoChoice is what AwaitChoice returns when the question timed out.
const NoChoice = -1

// Role describes a member's privilege level within a chat room.
type Role string

// Member roles, ordered from most to least privileged.
const (
	RoleOwner  Role = "owner"
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
)

// IsAdmin reports whether the role carries administrative privileges.
func (r Role) IsAdmin() bool {
	return r == RoleOwner || r == RoleAdmin
}

// User represents a chat participant.
type User struct {
	ID          string
	DisplayName string
	IsBot       bool
}

// Member represents a chat participant together with their role in a room.
type Member struct {
	User *User
	Role Role
}

// Frontend defines the unified interface for all chat integrations.
//
// Every method must be implemented: the dispatcher calls them directly rather
// than probing for support, so an unimplemented approval method would silently
// let tracks through unapproved.
type Frontend interface {
	// Start initializes the chat frontend and begins listening for updates.
	Start(ctx context.Context) error

	// Listen routes each incoming message to handler. It blocks until ctx is canceled.
	Listen(ctx context.Context, handler func(*Message)) error

	// RoomID returns the room the bot broadcasts to. An empty string means no
	// room is configured, and callers skip broadcasting rather than erroring.
	RoomID() string

	// SendText sends a message to the specified chat, optionally as a reply.
	//
	// The text arrives unrendered: the frontend decides what language each
	// person who sees it reads it in, which the producer cannot know.
	SendText(ctx context.Context, chatID, replyToID string, text i18n.Text) (string, error)

	// SendDirectMessage sends a message visible only to the given user and returns its ID.
	SendDirectMessage(ctx context.Context, userID string, text i18n.Text) (string, error)

	// RemoveMessageControls retires a message's interactive controls while leaving
	// its text in place, so the room keeps the record of what was asked.
	RemoveMessageControls(ctx context.Context, chatID, messageID string) error

	// DeleteMessage deletes a message by its ID.
	DeleteMessage(ctx context.Context, chatID, msgID string) error

	// React adds an emoji reaction to a message.
	React(ctx context.Context, chatID, msgID string, r Reaction) error

	// MarkIgnored flags a message the bot read and set aside as not meant for
	// it, so the frontend can show that plainly rather than only through a
	// reaction that is easy to miss.
	MarkIgnored(ctx context.Context, chatID, msgID string) error

	// AnnounceArtwork tells the frontend a track's album cover, just before a
	// message about that track, so it can show the cover with it. A frontend
	// that shows no pictures ignores it.
	AnnounceArtwork(trackID, artworkURL string)

	// IsUserAdmin reports whether a user is an administrator in the chat.
	IsUserAdmin(ctx context.Context, chatID, userID string) (bool, error)

	// GetAdminUserIDs returns the non-bot admin user IDs for the given chat.
	GetAdminUserIDs(ctx context.Context, chatID string) ([]string, error)

	// GetMe returns information about the bot user.
	GetMe(ctx context.Context) (*User, error)

	// GetMember returns a chat member together with their role in the room.
	GetMember(ctx context.Context, chatID, userID string) (*Member, error)

	// AwaitApproval asks the origin message's sender to confirm a track.
	// Only that sender's answer counts. Returns false on timeout.
	AwaitApproval(ctx context.Context, origin *Message, prompt i18n.Text, timeoutSec int) (approved bool, err error)

	// AwaitChoice asks the origin message's sender to pick one of options,
	// shown as buttons under prompt. Only that sender's answer counts. Returns
	// the chosen option's index, or NoChoice on timeout.
	AwaitChoice(ctx context.Context, origin *Message, prompt i18n.Text, options []i18n.Text,
		timeoutSec int) (choice int, err error)

	// AwaitAdminApproval asks the room's admins to approve a track; the first
	// answer wins. Returns false on timeout.
	AwaitAdminApproval(ctx context.Context, origin *Message, songInfo, songURL, trackMood string,
		timeoutSec int) (approved bool, err error)

	// CancelAdminApproval aborts an in-flight admin approval for origin and
	// cleans up any messages it created.
	CancelAdminApproval(ctx context.Context, origin *Message)

	// AwaitCommunityApproval waits for enough community 👍 reactions to bypass admin
	// approval. Reactions from requesterUserID are ignored so that a requester
	// cannot approve their own track.
	AwaitCommunityApproval(ctx context.Context, msgID string, requiredReactions, timeoutSec int,
		requesterUserID string) (approved bool, err error)

	// AskUser puts a question to one specific user and waits for their free-text
	// answer. An empty answer means the question timed out.
	//
	// While a question is outstanding, that user's next message is consumed as
	// the answer rather than being delivered as a new message, so the reply is
	// not also processed as a fresh request.
	AskUser(ctx context.Context, chatID, userID string, prompt i18n.Text, timeoutSec int) (answer string, err error)

	// SendQueueTrackApproval sends a queue track prompt carrying approve/deny
	// controls and returns the message ID used to track the response.
	SendQueueTrackApproval(ctx context.Context, chatID, trackID string, message i18n.Text) (string, error)

	// SetQueueTrackDecisionHandler sets the handler for queue track approval decisions.
	SetQueueTrackDecisionHandler(handler func(ctx context.Context, trackID string, approved bool))

	// SetReactionHandler sets the handler called when a participant adds or
	// removes a reaction. The bot's own reactions are not reported.
	SetReactionHandler(handler func(ctx context.Context, ev ReactionEvent))
}

// ReactionEvent describes one participant's reactions on one message changing.
type ReactionEvent struct {
	MessageID string
	UserID    string
	// Emoji is the single reaction that was just added or removed.
	Emoji string
	// Emojis is that participant's whole set on the message afterwards.
	//
	// Both are reported because a consumer needs the two separately: the one
	// that changed decides whether to act at all, and the resulting set decides
	// what the participant now means. Without the former, reacting with
	// something unrelated would read as "no opinion" and undo an opinion given
	// some other way.
	Emojis []string
}
