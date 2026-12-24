package webchat

import (
	"context"
	"slices"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
)

// Who is who beyond a cookie.
//
// A session cookie is the only thing that says who a browser is, and two
// things lose it: a restart forgets the room's names (they live in the hub),
// and a phone's captive-portal sheet throws its cookies away every time it
// closes, so every WiFi reconnect used to be a stranger asked for a name.
//
// The hub therefore remembers names per user ID, and on the appliance which
// user first joined from which device (MAC, found through the network
// helper). The cookie always comes first; a join with one only claims a
// device nobody has claimed yet, for the cookie's user, so the phone's sheet
// later finds the browser's user. A phone without a cookie gets its user back by MAC: same name,
// same votes, same dot on the big screen. Never so for anyone who has been an
// administrator, though: a MAC is easy to copy on the party WiFi and the role
// would come with the ID. Their phone gets a fresh guest with the name copied,
// and the admin link restores the role.

// identityTimeout bounds one save or the load at startup; the store is a
// local SQLite file.
const identityTimeout = 5 * time.Second

// identityBook is what the hub remembers about people. Guarded by Hub.mu.
type identityBook struct {
	// store persists the book; nil keeps it in memory for this run.
	store   chat.IdentityStore
	users   map[string]chat.KnownUser
	devices map[string]string
	// dirty are the users whose entry changed since the last save.
	dirty map[string]bool
}

func newIdentityBook() identityBook {
	return identityBook{
		users:   map[string]chat.KnownUser{},
		devices: map[string]string{},
		dirty:   map[string]bool{},
	}
}

// saveContext bounds one store call. It is detached from ctx's cancellation:
// a socket that closes mid-save must not lose the name it just set.
func saveContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), identityTimeout)
}

// loadIdentities fills the book from store and keeps saving to it. A store
// that cannot be read is logged and the room starts with an empty book; it
// is still saved to, so the next start has it.
func (h *Hub) loadIdentities(ctx context.Context, store chat.IdentityStore) {
	ctx, cancel := context.WithTimeout(ctx, identityTimeout)
	defer cancel()

	identities, err := store.LoadIdentities(ctx)

	h.mu.Lock()
	defer h.mu.Unlock()

	h.known.store = store

	if err != nil {
		h.logger.Warn("Could not load who is who; everyone picks a name again", zap.Error(err))

		return
	}

	for id, user := range identities.Users {
		h.known.users[id] = user
	}

	for mac, userID := range identities.Devices {
		h.known.devices[mac] = userID
	}
}

// restoreNameLocked gives a user who has not chosen a name in this run the
// one remembered for them. Callers must hold h.mu.
func (h *Hub) restoreNameLocked(user *hubUser) {
	if user.named {
		return
	}

	if known, ok := h.known.users[user.id]; ok && known.Name != "" {
		user.name = known.Name
		user.named = true
		user.tags = knownLabels(known.Tags)
		user.drawing = known.Drawing
	}
}

// rememberLocked records a user's chosen name and whether they are an
// administrator, marking the entry for the next persistIdentities when that
// changed anything. WasAdmin never goes back to false; RoomAdmin follows a
// promotion from the people list both ways (an admin-link administrator's
// cookie carries the role instead). Callers must hold h.mu.
func (h *Hub) rememberLocked(user *hubUser) {
	known := h.known.users[user.id]

	next := chat.KnownUser{
		ID: user.id, Name: known.Name, WasAdmin: known.WasAdmin || user.role.IsAdmin(),
		RoomAdmin: user.role.IsAdmin() && !user.viaLink,
		Tags:      slices.Clone(user.tags), Drawing: user.drawing,
	}
	if user.named {
		next.Name = user.name
	}

	if !next.Same(&known) {
		h.known.users[user.id] = next
		h.known.dirty[user.id] = true
	}
}

// persistIdentities saves every entry rememberLocked changed. Called without
// h.mu; a failed save is logged and never shown to anyone.
func (h *Hub) persistIdentities(ctx context.Context) {
	h.mu.Lock()

	store := h.known.store
	if store == nil || len(h.known.dirty) == 0 {
		clear(h.known.dirty)
		h.mu.Unlock()

		return
	}

	users := make([]chat.KnownUser, 0, len(h.known.dirty))
	for id := range h.known.dirty {
		users = append(users, h.known.users[id])
	}

	clear(h.known.dirty)
	h.mu.Unlock()

	for _, user := range users {
		saveCtx, cancel := saveContext(ctx)
		if err := store.SaveUser(saveCtx, &user); err != nil {
			h.logger.Warn("Could not save a name", zap.String("user", user.ID), zap.Error(err))
		}
		cancel()
	}
}

// deviceIdentity says who joins from a device without a cookie. A user who
// first joined from it comes back as userID, unless they have ever been an
// administrator: then userID is empty and adopt is what to copy to a fresh
// guest (name, labels and drawing, never the role). Both empty means the
// device is new.
func (h *Hub) deviceIdentity(mac string) (userID string, adopt chat.KnownUser) {
	h.mu.Lock()
	defer h.mu.Unlock()

	owner, ok := h.known.devices[mac]
	if !ok {
		return "", chat.KnownUser{}
	}

	known := h.known.users[owner]
	live, online := h.users[owner]

	if known.WasAdmin || (online && live.role.IsAdmin()) {
		return "", chat.KnownUser{Name: known.Name, Tags: slices.Clone(known.Tags), Drawing: known.Drawing}
	}

	return owner, chat.KnownUser{}
}

// claimDevice records that userID joined from mac, unless someone already
// did, and saves it (which also marks the device as seen, for retention).
func (h *Hub) claimDevice(ctx context.Context, mac, userID string) {
	h.mu.Lock()

	owner, ok := h.known.devices[mac]
	if !ok {
		owner = userID
		h.known.devices[mac] = owner
	}

	store := h.known.store
	h.mu.Unlock()

	if store == nil {
		return
	}

	saveCtx, cancel := saveContext(ctx)
	defer cancel()

	if err := store.SaveDevice(saveCtx, mac, owner); err != nil {
		h.logger.Warn("Could not save a device", zap.Error(err))
	}
}

// adoptName gives a fresh user the name, labels and drawing of another
// identity, for a former administrator's phone that is not handed its old ID
// back.
func (h *Hub) adoptName(ctx context.Context, userID string, from *chat.KnownUser) {
	if from.Name == "" {
		return
	}

	h.mu.Lock()
	h.known.users[userID] = chat.KnownUser{ID: userID, Name: from.Name, Tags: from.Tags, Drawing: from.Drawing}
	h.known.dirty[userID] = true
	h.mu.Unlock()

	h.persistIdentities(ctx)
}
