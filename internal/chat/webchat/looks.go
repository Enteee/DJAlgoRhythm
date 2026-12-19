package webchat

import (
	"errors"
	"regexp"
)

// The big screen's look is the song's own (a hash of the song, chosen in the
// browser by ui/src/lib/visuals/looks.js) unless an admin picks another for
// the song playing now. The server keeps only the name and the track, never a
// list of looks: looks.js is the one registry, and a screen ignores a name it
// does not know, so renaming a look there cannot break anything here.

var (
	errUnknownLook    = errors.New("webchat: not a look")
	errNothingPlaying = errors.New("webchat: nothing is playing")
)

// lookName is what a look's name may look like.
var lookName = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

// setLook picks the big screen's look for the playing track, or with an empty
// name goes back to the track's own. Administrators only; the choice ends
// when the track does (publishNowPlaying).
func (h *Hub) setLook(userID, name string) error {
	if !h.roleOf(userID).IsAdmin() {
		return errAdminOnly
	}

	if name != "" && !lookName.MatchString(name) {
		return errUnknownLook
	}

	h.publishMu.Lock()
	defer h.publishMu.Unlock()

	h.mu.Lock()
	if h.nowPlaying == nil || h.nowPlaying.TrackID == "" {
		h.mu.Unlock()

		return errNothingPlaying
	}

	var look *wireLook
	if name != "" {
		look = &wireLook{Name: name, TrackID: h.nowPlaying.TrackID}
	}

	h.look = look
	h.mu.Unlock()

	h.broadcast(&serverEvent{Type: eventLook, Look: look, LookKnown: true})

	return nil
}
