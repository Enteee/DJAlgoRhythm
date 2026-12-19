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
}

// Same reports whether two entries hold the same.
func (u *KnownUser) Same(o *KnownUser) bool {
	return u.ID == o.ID && u.Name == o.Name && u.WasAdmin == o.WasAdmin &&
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
