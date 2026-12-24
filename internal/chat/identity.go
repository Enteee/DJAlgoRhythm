package chat

import (
	"context"
	"slices"
)

// KnownUser is what a frontend remembers about someone between restarts.
type KnownUser struct {
	ID   string
	Name string
	// WasAdmin is sticky: once someone has been an administrator, their
	// identity is never handed back by device alone, since a device address
	// is easy to copy and the role would come with it.
	WasAdmin bool
	// Tags are the lasting emoji labels they picked, as codes.
	Tags []string
	// Drawing is their finger-drawn avatar as the web chat's canonical JSON,
	// empty without one.
	Drawing string
	// RoomAdmin is whether they are an administrator by promotion from the
	// people list, which lasts until another administrator takes it back.
	// Admin-link administrators carry their role in their cookie instead.
	RoomAdmin bool
}

// Same reports whether two entries hold the same.
func (u *KnownUser) Same(o *KnownUser) bool {
	return u.ID == o.ID && u.Name == o.Name && u.WasAdmin == o.WasAdmin && u.RoomAdmin == o.RoomAdmin &&
		u.Drawing == o.Drawing && slices.Equal(u.Tags, o.Tags)
}

// Identities is everything an IdentityStore holds.
type Identities struct {
	// Users maps user IDs to what is known about them.
	Users map[string]KnownUser
	// Devices maps a device's MAC address to the user who first joined from it.
	Devices map[string]string
}

// IdentityStore keeps who is who across restarts and across a captive-portal
// sheet that forgets its cookies.
type IdentityStore interface {
	LoadIdentities(ctx context.Context) (*Identities, error)
	SaveUser(ctx context.Context, user *KnownUser) error
	SaveDevice(ctx context.Context, mac, userID string) error
}

// PinnedMessage is a message an administrator pinned, kept so it comes back
// after a restart although the rest of the history does not. Its text is
// stored rendered, in every language a reader may have, because what the room
// keeps unrendered does not survive being written down.
type PinnedMessage struct {
	ID         string
	Kind       string
	SenderID   string
	SenderName string
	// Texts are the message in each language, by language code. A guest's
	// own words read the same to everyone and are stored once.
	Texts map[string]string
	// ArtTrack is the track whose cover a bot message shows, if any.
	ArtTrack string
	// SentAtMs and PinnedAtMs are Unix milliseconds.
	SentAtMs   int64
	PinnedAtMs int64
}

// PinStore keeps the pinned messages across restarts. A save replaces the
// whole set, which is a handful at most.
type PinStore interface {
	LoadPins(ctx context.Context) ([]PinnedMessage, error)
	SavePins(ctx context.Context, pins []PinnedMessage) error
}
