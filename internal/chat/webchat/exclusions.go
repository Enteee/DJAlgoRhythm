package webchat

import (
	"context"
	"errors"

	"djalgorhythm/internal/core"
)

// What the room keeps out: the avoid list, the blocked artists and an
// administrator's "not this kind of music". The dispatcher keeps them (and
// saves them); the hub only relays an administrator's changes and shows
// everyone the lists as they stand.

var (
	errInvalidExclusion = errors.New("webchat: not a style, or the list is full")
	errSongChanged      = errors.New("webchat: the song changed")
)

// handleExclusionAction applies the actions behind the Mood panel's lists.
// Every one is for administrators only.
func (h *Hub) handleExclusionAction(ctx context.Context, userID string, action *clientAction) error {
	var apply func(QueueController) error

	switch action.Type {
	case actionAvoidStyle:
		apply = func(c QueueController) error { return c.AvoidStyle(ctx, action.Style) }
	case actionForgetStyle:
		apply = func(c QueueController) error { return c.ForgetStyle(ctx, action.Style) }
	case actionUnblockArtist:
		apply = func(c QueueController) error { return c.UnblockArtist(ctx, action.ArtistID) }
	case actionClearExclusions:
		apply = func(c QueueController) error { return c.ClearExclusions(ctx) }
	case actionNotThisMusic:
		apply = func(c QueueController) error { return c.NotThisMusic(ctx, action.TrackID) }
	default:
		return errUnknownAction
	}

	if !h.roleOf(userID).IsAdmin() {
		return errAdminOnly
	}

	control := h.queueControl()
	if control == nil {
		return errNoQueueControl
	}

	return exclusionError(apply(control))
}

// exclusionError turns the dispatcher's refusals into the hub's.
func exclusionError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, core.ErrInvalidExclusion):
		return errInvalidExclusion
	case errors.Is(err, core.ErrSongChanged):
		return errSongChanged
	case errors.Is(err, core.ErrNothingPlaying):
		return errNothingPlaying
	default:
		return queueActionError(err)
	}
}

// UpdateExclusions is told every change to what the room keeps out, and what
// it kept out at startup: it shows everyone the lists as they now stand.
//
// A concrete method rather than part of chat.Frontend, like UpdateSettings.
func (f *Frontend) UpdateExclusions(exclusions core.Exclusions) {
	f.hub.publishExclusions(toWireExclusions(exclusions))
}

// toWireExclusions renders the lists for clients, never as null.
func toWireExclusions(e core.Exclusions) *wireExclusions {
	wire := &wireExclusions{
		Styles:  append([]string{}, e.Styles...),
		Artists: make([]wireArtist, 0, len(e.Artists)),
	}

	for _, artist := range e.Artists {
		wire.Artists = append(wire.Artists, wireArtist{ID: artist.ID, Name: artist.Name})
	}

	return wire
}

// publishExclusions records the lists and sends them to every client,
// serialized like publishSettings.
func (h *Hub) publishExclusions(exclusions *wireExclusions) {
	h.publishMu.Lock()
	defer h.publishMu.Unlock()

	h.mu.Lock()
	h.exclusions = exclusions
	h.mu.Unlock()

	h.broadcast(&serverEvent{Type: eventExclusions, Exclusions: exclusions})
}
