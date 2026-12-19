package core

import (
	"context"
	"errors"
	"sync"

	"go.uber.org/zap"
)

// Bounds on what an administrator may set mid-party.
const (
	// MaxCommunityApproval is the most 👍 a request can be made to need. More
	// than a party's worth of guests would only switch the feature off quietly.
	MaxCommunityApproval = 20
	// MinFloodLimit and MaxFloodLimit bound the messages per person per minute.
	MinFloodLimit = 1
	MaxFloodLimit = 60
)

// ErrInvalidSettings reports a setting outside its bounds.
var ErrInvalidSettings = errors.New("invalid settings")

// RoomSettings are the few things an administrator can change during a party,
// from the chat. The startup flags only give their first values; a change
// lasts until the next restart, on purpose: next weekend starts from the
// flags again.
type RoomSettings struct {
	// AdminApproval makes every request wait for an administrator's OK.
	AdminApproval bool
	// CommunityApproval is how many 👍 let a request past admin approval; 0
	// turns that off.
	CommunityApproval int
	// FloodLimitPerMinute is how many messages one person may send a minute.
	FloodLimitPerMinute int
	// Lyrics shows time-synced lyrics on the big screen.
	Lyrics bool
}

// Validate reports whether every setting is within its bounds.
func (s RoomSettings) Validate() error {
	if s.CommunityApproval < 0 || s.CommunityApproval > MaxCommunityApproval {
		return ErrInvalidSettings
	}

	if s.FloodLimitPerMinute < MinFloodLimit || s.FloodLimitPerMinute > MaxFloodLimit {
		return ErrInvalidSettings
	}

	return nil
}

// settingsState is the live settings and who wants to hear about changes.
type settingsState struct {
	mu sync.Mutex
	// seeded is false until the settings were first taken from the config,
	// which happens on first use so every way of building a Dispatcher gets it.
	seeded   bool
	current  RoomSettings
	observer func(RoomSettings)
}

// seedSettingsLocked takes the starting values from the config. Callers hold
// d.settings.mu.
func (d *Dispatcher) seedSettingsLocked() {
	if d.settings.seeded {
		return
	}

	d.settings.seeded = true

	if d.config == nil {
		d.settings.current = RoomSettings{FloodLimitPerMinute: DefaultFloodLimitPerMinute}

		return
	}

	d.settings.current = RoomSettings{
		AdminApproval:       d.config.Chat.AdminApproval,
		CommunityApproval:   d.config.Chat.CommunityApproval,
		FloodLimitPerMinute: d.config.App.FloodLimitPerMinute,
		Lyrics:              d.config.Webchat.Lyrics,
	}
}

// Settings returns the settings as they stand now.
func (d *Dispatcher) Settings() RoomSettings {
	d.settings.mu.Lock()
	defer d.settings.mu.Unlock()

	d.seedSettingsLocked()

	return d.settings.current
}

// SetSettingsObserver registers a callback told about every change, and
// called once at once with the current settings so the frontend starts in
// step. Like the queue observer it is not part of chat.Frontend: only a
// frontend with settings to show needs it.
func (d *Dispatcher) SetSettingsObserver(observer func(RoomSettings)) {
	d.settings.mu.Lock()
	d.seedSettingsLocked()
	d.settings.observer = observer
	current := d.settings.current
	d.settings.mu.Unlock()

	if observer != nil {
		observer(current)
	}
}

// UpdateSettings replaces the settings, after checking them, and applies
// what needs applying: the flood limit takes effect from the next message,
// and the observer (the frontend, for the lyrics and the admins' panel)
// hears about it. Callers are responsible for checking the actor is an
// administrator.
func (d *Dispatcher) UpdateSettings(_ context.Context, next RoomSettings) error {
	if err := next.Validate(); err != nil {
		return err
	}

	d.settings.mu.Lock()
	d.seedSettingsLocked()
	d.settings.current = next
	observer := d.settings.observer
	d.settings.mu.Unlock()

	if d.floodgate != nil {
		d.floodgate.SetLimit(next.FloodLimitPerMinute)
	}

	d.logger.Info("Room settings changed",
		zap.Bool("adminApproval", next.AdminApproval),
		zap.Int("communityApproval", next.CommunityApproval),
		zap.Int("floodLimitPerMinute", next.FloodLimitPerMinute),
		zap.Bool("lyrics", next.Lyrics))

	if observer != nil {
		observer(next)
	}

	return nil
}
