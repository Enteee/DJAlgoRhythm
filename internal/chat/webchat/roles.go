package webchat

import (
	"context"
	"errors"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
)

// There are two kinds of administrator. A link admin joined with the admin
// invite link (the appliance's kiosk, or whoever scanned it): they see that
// link and cannot be demoted, because they could simply open it again. A room
// admin was promoted from the people list by another administrator: they have
// every admin control but are never shown the link, which is what makes taking
// the role back mean something. Promotions are remembered with the identities
// (chat.KnownUser.RoomAdmin), so they outlive a restart until another
// administrator takes them back.

// Errors returned when a role change is refused.
var (
	errUnknownUser = errors.New("webchat: no such participant")
	errOwnRole     = errors.New("webchat: you cannot change your own role")
	errLinkAdmin   = errors.New("webchat: admins who joined with the admin link cannot be demoted")
)

// setRole makes targetID an administrator, or a member again, on behalf of
// callerID.
func (h *Hub) setRole(ctx context.Context, callerID, targetID string, admin bool) error {
	changed, err := h.applyRole(callerID, targetID, admin)
	if err != nil || !changed {
		return err
	}

	h.persistIdentities(ctx)

	h.logger.Info("Participant role changed from the people list",
		zap.String("by", callerID),
		zap.String("user", targetID),
		zap.Bool("admin", admin))

	h.announceRole(targetID)

	return nil
}

// applyRole checks and records a role change, reporting whether anything
// changed.
func (h *Hub) applyRole(callerID, targetID string, admin bool) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	caller, ok := h.users[callerID]
	if !ok || !caller.role.IsAdmin() {
		return false, errAdminOnly
	}

	target, ok := h.users[targetID]
	if !ok {
		return false, errUnknownUser
	}

	if targetID == callerID {
		return false, errOwnRole
	}

	if target.role.IsAdmin() == admin {
		return false, nil
	}

	if !admin && (target.viaLink || target.role == chat.RoleOwner) {
		return false, errLinkAdmin
	}

	if admin {
		target.role = chat.RoleAdmin
		target.viaLink = false
	} else {
		target.role = chat.RoleMember
	}

	h.rememberLocked(target)

	return true, nil
}

// announceRole tells userID's open connections what their role now entitles
// them to, so controls appear or disappear without a reload, and tells
// everyone else through presence.
func (h *Hub) announceRole(userID string) {
	h.mu.Lock()

	user, ok := h.users[userID]
	if !ok {
		h.mu.Unlock()

		return
	}

	self := h.selfWireLocked(user)
	invites := h.invitesForLocked(user)
	login := spotifyStatus(h.spotifyLogin, user.role.IsAdmin())
	deviceControl := h.devices != nil && user.role.IsAdmin()
	h.mu.Unlock()

	h.deliver(&serverEvent{
		Type:          eventHello,
		Self:          self,
		Invites:       &invites,
		Spotify:       login,
		DeviceControl: deviceControl,
	}, userID)
	h.broadcast(&serverEvent{Type: eventPresence, Presence: h.presence()})
}

// invitesForLocked returns the invite links user may see: the admin link only
// for a link admin. Guests must never learn it, and neither may room admins,
// or demoting them would not stick. Callers must hold h.mu.
func (h *Hub) invitesForLocked(user *hubUser) inviteLinks {
	invites := h.invites
	if !user.role.IsAdmin() || !user.viaLink {
		invites.Admin = ""
	}

	return invites
}
