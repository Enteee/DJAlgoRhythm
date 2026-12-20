package webchat

import "errors"

// errSocialOff refuses a guest's part in the room while the social playlist
// is off: the DJ plays on its own, and only administrators chat.
var errSocialOff = errors.New("webchat: the social playlist is switched off")

// socialActions are what a guest may not do while the social playlist is
// off: everything that talks to the room or steers the music. Their profile,
// language and blocks stay theirs to change.
var socialActions = map[string]bool{
	actionSend:      true,
	actionReact:     true,
	actionTyping:    true,
	actionVoteQueue: true,
	actionAnswer:    true,
}

// setSocial applies the live social-playlist switch. Off keeps what was said
// and what was asked for: waiting requests still play, in the order they
// have, only no one but an administrator can add to them or vote.
func (h *Hub) setSocial(on bool) {
	h.mu.Lock()
	h.socialOn = on
	h.mu.Unlock()
}

// isSocial reports whether the social playlist is on.
func (h *Hub) isSocial() bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.socialOn
}

// checkSocial refuses actionType from userID while the social playlist is off,
// unless they are an administrator. The role is read live, so someone made an
// admin mid-party may speak at once on the socket they have.
func (h *Hub) checkSocial(userID, actionType string) error {
	if !socialActions[actionType] || h.isSocial() || h.roleOf(userID).IsAdmin() {
		return nil
	}

	return errSocialOff
}
