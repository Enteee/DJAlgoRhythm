package core

import (
	"context"
	"errors"
	"slices"
	"sync"

	"go.uber.org/zap"

	"djalgorhythm/internal/i18n"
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
// from the chat. The startup flags give their first values; with a settings
// store (--queue-db) a change outlives a restart, except where a flag was
// edited since: that setting takes the new flag (settings_store.go). The JSON
// names are what the store keeps, so a field keeps its saved value when
// renamed in Go; one missing from a save follows its flag.
type RoomSettings struct {
	// CommunityApproval is how many 👍 let a request past admin approval; 0
	// turns that off.
	CommunityApproval int `json:"communityApproval"`
	// FloodLimitPerMinute is how many messages one person may send a minute.
	FloodLimitPerMinute int `json:"floodLimitPerMinute"`
	// ScreenLanguages are the languages the big screen rotates through, in
	// menu order; one means it stays in that language.
	ScreenLanguages []string `json:"screenLanguages"`
	// Mood steers the AI DJ's picks and the big screen's looks and energy.
	Mood Mood `json:"mood"`
	// AdminApproval makes every request wait for an administrator's OK.
	AdminApproval bool `json:"adminApproval"`
	// Lyrics shows time-synced lyrics on the big screen.
	Lyrics bool `json:"lyrics"`
	// PrivateMessages lets guests write to each other privately.
	PrivateMessages bool `json:"privateMessages"`
	// SocialPlaylist lets guests take part: chat, request and vote, with the
	// social side on the big screen. Off, the DJ plays on its own, guests
	// only read along, and only administrators chat.
	SocialPlaylist bool `json:"socialPlaylist"`
	// ScreenOff blacks out the big screen. Off rather than on, so settings
	// built without it (a test, a tool) show the screen.
	ScreenOff bool `json:"screenOff"`
	// VisualsOff leaves out the big screen's music-reactive background.
	VisualsOff bool `json:"visualsOff"`
	// SongQuiz plays the song quiz: the AI DJ picks hidden songs and the
	// room guesses them in the chat (quiz.go).
	SongQuiz bool `json:"songQuiz"`
}

// Equal reports whether two sets of settings are the same.
func (s RoomSettings) Equal(o RoomSettings) bool {
	return s.CommunityApproval == o.CommunityApproval &&
		s.FloodLimitPerMinute == o.FloodLimitPerMinute &&
		s.Mood == o.Mood &&
		slices.Equal(s.ScreenLanguages, o.ScreenLanguages) &&
		s.sameSwitches(o)
}

// sameSwitches reports whether two sets of settings have every switch alike.
func (s RoomSettings) sameSwitches(o RoomSettings) bool {
	return s.AdminApproval == o.AdminApproval &&
		s.Lyrics == o.Lyrics &&
		s.PrivateMessages == o.PrivateMessages &&
		s.SocialPlaylist == o.SocialPlaylist &&
		s.ScreenOff == o.ScreenOff &&
		s.VisualsOff == o.VisualsOff &&
		s.SongQuiz == o.SongQuiz
}

// clone returns a copy that shares no slice with s.
func (s RoomSettings) clone() RoomSettings {
	s.ScreenLanguages = slices.Clone(s.ScreenLanguages)

	return s
}

// ScreenLanguagesFrom turns any list of language spellings into the big
// screen's rotation: canonical codes, each once, in menu order. Unknown codes
// are dropped and returned separately, so the caller can say so; an empty
// result is left to the caller to fill.
func ScreenLanguagesFrom(codes []string) (languages, unknown []string) {
	wanted := make(map[string]bool, len(codes))

	for _, code := range codes {
		canonical, ok := i18n.NormalizeOK(code)
		if !ok {
			unknown = append(unknown, code)

			continue
		}

		wanted[canonical] = true
	}

	for _, code := range i18n.GetSupportedLanguages() {
		if wanted[code] {
			languages = append(languages, code)
		}
	}

	return languages, unknown
}

// Validate reports whether every setting is within its bounds.
func (s RoomSettings) Validate() error {
	if s.CommunityApproval < 0 || s.CommunityApproval > MaxCommunityApproval {
		return ErrInvalidSettings
	}

	if s.FloodLimitPerMinute < MinFloodLimit || s.FloodLimitPerMinute > MaxFloodLimit {
		return ErrInvalidSettings
	}

	// No mood keeps the one there is: a tab open from before moods existed
	// sends none.
	if s.Mood != "" && !ValidMood(s.Mood) {
		return ErrInvalidSettings
	}

	// The wall has to speak something, and only languages it carries.
	if languages, unknown := ScreenLanguagesFrom(s.ScreenLanguages); len(languages) == 0 || len(unknown) > 0 {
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
	// flags are the values the config gave, kept to tell a flag edited
	// since a save from one that was not.
	flags RoomSettings
	// store keeps the settings across restarts; nil keeps them in memory.
	store SettingsStore
}

// seedSettingsLocked takes the starting values from the config. Callers hold
// d.settings.mu.
func (d *Dispatcher) seedSettingsLocked() {
	if d.settings.seeded {
		return
	}

	d.settings.seeded = true

	if d.config == nil {
		defer func() { d.settings.flags = d.settings.current.clone() }()

		d.settings.current = RoomSettings{
			FloodLimitPerMinute: DefaultFloodLimitPerMinute,
			ScreenLanguages:     i18n.GetSupportedLanguages(),
			PrivateMessages:     true,
			SocialPlaylist:      true,
			Mood:                DefaultMood,
		}

		return
	}

	mood := d.config.App.Mood
	if !ValidMood(mood) {
		mood = DefaultMood
	}

	// Every language unless the flag named some it carries.
	languages, _ := ScreenLanguagesFrom(d.config.Webchat.ScreenLanguages)
	if len(languages) == 0 {
		languages = i18n.GetSupportedLanguages()
	}

	defer func() { d.settings.flags = d.settings.current.clone() }()

	d.settings.current = RoomSettings{
		AdminApproval:       d.config.Chat.AdminApproval,
		CommunityApproval:   d.config.Chat.CommunityApproval,
		FloodLimitPerMinute: d.config.App.FloodLimitPerMinute,
		Lyrics:              d.config.Webchat.Lyrics,
		ScreenLanguages:     languages,
		PrivateMessages:     d.config.Webchat.PrivateMessages,
		SocialPlaylist:      d.config.Webchat.SocialPlaylist,
		ScreenOff:           d.config.Webchat.ScreenOff,
		VisualsOff:          d.config.Webchat.VisualsOff,
		SongQuiz:            d.config.App.SongQuiz,
		Mood:                mood,
	}
}

// Settings returns the settings as they stand now.
func (d *Dispatcher) Settings() RoomSettings {
	d.settings.mu.Lock()
	defer d.settings.mu.Unlock()

	d.seedSettingsLocked()

	return d.settings.current.clone()
}

// SetSettingsObserver registers a callback told about every change, and
// called once at once with the current settings so the frontend starts in
// step. Like the queue observer it is not part of chat.Frontend: only a
// frontend with settings to show needs it.
func (d *Dispatcher) SetSettingsObserver(observer func(RoomSettings)) {
	d.settings.mu.Lock()
	d.seedSettingsLocked()
	d.settings.observer = observer
	current := d.settings.current.clone()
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
func (d *Dispatcher) UpdateSettings(ctx context.Context, next RoomSettings) error {
	if err := next.Validate(); err != nil {
		return err
	}

	// Stored in menu order, each once, and in a slice of our own.
	next.ScreenLanguages, _ = ScreenLanguagesFrom(next.ScreenLanguages)

	d.settings.mu.Lock()
	d.seedSettingsLocked()
	previousMood := d.settings.current.Mood
	previousSocial := d.settings.current.SocialPlaylist
	previousQuiz := d.settings.current.SongQuiz
	if next.Mood == "" {
		next.Mood = previousMood
	}
	d.settings.current = next
	observer := d.settings.observer
	saved := d.savedSettingsLocked()
	d.settings.mu.Unlock()

	d.saveSettings(ctx, saved)

	if d.floodgate != nil {
		d.floodgate.SetLimit(next.FloodLimitPerMinute)
	}

	d.logger.Info("Room settings changed",
		zap.Bool("adminApproval", next.AdminApproval),
		zap.Int("communityApproval", next.CommunityApproval),
		zap.Int("floodLimitPerMinute", next.FloodLimitPerMinute),
		zap.Bool("lyrics", next.Lyrics),
		zap.Bool("privateMessages", next.PrivateMessages),
		zap.Bool("socialPlaylist", next.SocialPlaylist),
		zap.Bool("screenOff", next.ScreenOff),
		zap.Bool("visualsOff", next.VisualsOff),
		zap.Bool("songQuiz", next.SongQuiz),
		zap.Strings("screenLanguages", next.ScreenLanguages),
		zap.String("mood", string(next.Mood)))

	if observer != nil {
		observer(next.clone())
	}

	if next.Mood != previousMood {
		d.announceMood(ctx, next.Mood)
	}

	if next.SocialPlaylist != previousSocial {
		d.announceSocial(ctx, next.SocialPlaylist)
	}

	if next.SongQuiz != previousQuiz {
		d.switchQuiz(ctx, next.SongQuiz)
	}

	return nil
}

// announceMood tells the room the mood changed, the mood's name in each
// reader's own language.
func (d *Dispatcher) announceMood(ctx context.Context, mood Mood) {
	if d.frontend == nil {
		return
	}

	groupID := d.roomID()
	if groupID == "" {
		return
	}

	message := i18n.T("bot.mood_changed", mood.Emoji(), i18n.T(mood.NameKey()))
	if _, err := d.frontend.SendText(ctx, groupID, "", message); err != nil {
		d.logger.Warn("Failed to announce the mood", zap.Error(err))
	}
}

// announceSocial tells the room the social playlist was switched: off, so
// guests who can only read along know why their message box went away; on,
// so they know it is back.
func (d *Dispatcher) announceSocial(ctx context.Context, on bool) {
	if d.frontend == nil {
		return
	}

	groupID := d.roomID()
	if groupID == "" {
		return
	}

	key := "bot.social_off"
	if on {
		key = "bot.social_on"
	}

	if _, err := d.frontend.SendText(ctx, groupID, "", i18n.T(key)); err != nil {
		d.logger.Warn("Failed to announce the social playlist", zap.Error(err))
	}
}
