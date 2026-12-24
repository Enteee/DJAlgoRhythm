package webchat

import (
	"context"
	"errors"

	"djalgorhythm/internal/core"
)

// errInvalidSettings reports settings outside their bounds, or none at all.
var errInvalidSettings = errors.New("webchat: those settings are out of range")

// setSettings replaces the live settings. Administrators only; the
// dispatcher checks the bounds and tells everyone back through
// Frontend.UpdateSettings, so every admin's panel shows the same.
func (h *Hub) setSettings(ctx context.Context, userID string, settings *wireSettings) error {
	if !h.roleOf(userID).IsAdmin() {
		return errAdminOnly
	}

	if settings == nil {
		return errInvalidSettings
	}

	control := h.queueControl()
	if control == nil {
		return errNoQueueControl
	}

	next := fromWireSettings(settings)
	if settings.SocialPlaylist == nil {
		next.SocialPlaylist = h.isSocial()
	}
	h.keepScreenSettings(settings, &next)

	err := control.UpdateSettings(ctx, next)
	if errors.Is(err, core.ErrInvalidSettings) {
		return errInvalidSettings
	}

	return err
}

// UpdateSettings is told every change to the live settings, and their
// starting values once at startup: it switches lyrics on or off and shows
// everyone the settings as they now stand.
//
// A concrete method rather than part of chat.Frontend, like UpdateQueue.
func (f *Frontend) UpdateSettings(settings core.RoomSettings) {
	if f.lyrics != nil {
		f.lyrics.setEnabled(settings.Lyrics)
	}

	f.hub.setPrivateSettings(settings.PrivateMessages, settings.FloodLimitPerMinute)
	f.hub.setSocial(settings.SocialPlaylist)
	f.hub.publishSettings(toWireSettings(settings))
}

// toWireSettings renders the live settings for clients.
func toWireSettings(s core.RoomSettings) *wireSettings {
	return &wireSettings{
		AdminApproval:     s.AdminApproval,
		CommunityApproval: s.CommunityApproval,
		FloodLimit:        s.FloodLimitPerMinute,
		Lyrics:            s.Lyrics,
		ScreenLanguages:   nonNil(s.ScreenLanguages),
		PrivateMessages:   s.PrivateMessages,
		Mood:              string(s.Mood),
		SocialPlaylist:    &s.SocialPlaylist,
		BigScreen:         boolRef(!s.ScreenOff),
		Visuals:           boolRef(!s.VisualsOff),
		SongQuiz:          boolRef(s.SongQuiz),
	}
}

// fromWireSettings reads settings a client sent.
func fromWireSettings(s *wireSettings) core.RoomSettings {
	return core.RoomSettings{
		AdminApproval:       s.AdminApproval,
		CommunityApproval:   s.CommunityApproval,
		FloodLimitPerMinute: s.FloodLimit,
		Lyrics:              s.Lyrics,
		ScreenLanguages:     s.ScreenLanguages,
		PrivateMessages:     s.PrivateMessages,
		Mood:                core.Mood(s.Mood),
		SocialPlaylist:      s.SocialPlaylist != nil && *s.SocialPlaylist,
		ScreenOff:           s.BigScreen != nil && !*s.BigScreen,
		VisualsOff:          s.Visuals != nil && !*s.Visuals,
		SongQuiz:            s.SongQuiz != nil && *s.SongQuiz,
	}
}

// boolRef is a pointer to a copy of v.
func boolRef(v bool) *bool { return &v }

// keepScreenSettings leaves the big screen's switches as they are when a
// client sent none: a page from before them would otherwise switch them.
func (h *Hub) keepScreenSettings(sent *wireSettings, next *core.RoomSettings) {
	h.mu.Lock()
	current := h.settings
	h.mu.Unlock()

	if current == nil {
		return
	}
	if sent.BigScreen == nil && current.BigScreen != nil {
		next.ScreenOff = !*current.BigScreen
	}
	if sent.Visuals == nil && current.Visuals != nil {
		next.VisualsOff = !*current.Visuals
	}
	if sent.SongQuiz == nil && current.SongQuiz != nil {
		next.SongQuiz = *current.SongQuiz
	}
}
