package chat

import "context"

// KnownUser is what a frontend remembers about someone between restarts.
type KnownUser struct {
	ID   string
	Name string
	// WasAdmin is sticky: once someone has been an administrator, their
	// identity is never handed back by device alone, since a device address
	// is easy to copy and the role would come with it.
	WasAdmin bool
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
	SaveUser(ctx context.Context, user KnownUser) error
	SaveDevice(ctx context.Context, mac, userID string) error
}
