package core

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
)

// memorySettingsStore is a SettingsStore in memory.
type memorySettingsStore struct {
	mu    sync.Mutex
	saved *SavedSettings
	err   error
}

func (s *memorySettingsStore) LoadSettings(context.Context) (*SavedSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.saved, s.err
}

func (s *memorySettingsStore) SaveSettings(_ context.Context, saved *SavedSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.saved = saved

	return nil
}

// TestSettingsSurviveARestart: what an admin set in the chat comes back after
// a restart instead of the flags.
func TestSettingsSurviveARestart(t *testing.T) {
	ctx := context.Background()
	store := &memorySettingsStore{}

	before := newSettingsTestDispatcher(t)
	before.SetSettingsStore(ctx, store)

	next := before.Settings()
	next.AdminApproval = true
	next.Mood = MoodChristmas
	next.FloodLimitPerMinute = 3
	next.ScreenLanguages = []string{"fr", "de"}

	if err := before.UpdateSettings(ctx, next); err != nil {
		t.Fatal(err)
	}

	after := newSettingsTestDispatcher(t)
	after.SetSettingsStore(ctx, store)

	got := after.Settings()
	if !got.AdminApproval || got.Mood != MoodChristmas || got.FloodLimitPerMinute != 3 ||
		!slices.Equal(got.ScreenLanguages, []string{"de", "fr"}) {
		t.Fatalf("restored %+v", got)
	}

	// Three messages a minute get through, the fourth does not.
	for i := range 3 {
		if !after.floodgate.CheckMessage("room", "ana") {
			t.Fatalf("message %d was held back under the restored limit", i+1)
		}
	}

	if after.floodgate.CheckMessage("room", "ana") {
		t.Error("the restored flood limit was not applied")
	}
}

// TestAnEditedFlagWinsForItsSettingOnly: an env file edited since the save
// still means something, for the setting it changed and no other.
func TestAnEditedFlagWinsForItsSettingOnly(t *testing.T) {
	ctx := context.Background()
	store := &memorySettingsStore{}

	before := newSettingsTestDispatcher(t)
	before.SetSettingsStore(ctx, store)

	next := before.Settings()
	next.Mood = MoodChristmas
	next.Lyrics = false

	if err := before.UpdateSettings(ctx, next); err != nil {
		t.Fatal(err)
	}

	after := newSettingsTestDispatcher(t)
	after.config.App.Mood = MoodLounge
	after.SetSettingsStore(ctx, store)

	got := after.Settings()
	if got.Mood != MoodLounge {
		t.Errorf("mood = %q, want the edited flag's", got.Mood)
	}

	if got.Lyrics {
		t.Error("the lyrics went back to the flag although it was not edited")
	}
}

// TestSettingsThatNoLongerHoldFallBackToTheFlags: saved settings the build
// would refuse (a language it dropped) leave the flags.
func TestSettingsThatNoLongerHoldFallBackToTheFlags(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)
	flags := dispatcher.Settings()

	bad := flags.clone()
	bad.ScreenLanguages = []string{"klingon"}
	bad.Lyrics = !flags.Lyrics

	dispatcher.SetSettingsStore(context.Background(), &memorySettingsStore{saved: &SavedSettings{Settings: bad, Flags: flags}})

	if got := dispatcher.Settings(); !got.Equal(flags) {
		t.Fatalf("settings = %+v, want the flags %+v", got, flags)
	}
}

func TestAFailedLoadKeepsTheFlags(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)
	flags := dispatcher.Settings()

	dispatcher.SetSettingsStore(context.Background(), &memorySettingsStore{err: errors.New("disk on fire")})

	if got := dispatcher.Settings(); !got.Equal(flags) {
		t.Fatalf("settings = %+v, want the flags", got)
	}
}

// TestASavedQuizComesBack: a quiz that was on is on after the restart, which
// Start then begins the way --song-quiz does.
func TestASavedQuizComesBack(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)
	flags := dispatcher.Settings()

	quiz := flags.clone()
	quiz.SongQuiz = true
	dispatcher.SetSettingsStore(context.Background(), &memorySettingsStore{saved: &SavedSettings{Settings: quiz, Flags: flags}})

	if !dispatcher.Settings().SongQuiz {
		t.Fatal("the saved quiz did not come back")
	}
}

// mergeFixture is flags and a save that differs from them in every kind of
// field RoomSettings has.
func mergeFixture() (flags RoomSettings, saved *SavedSettings) {
	flags = RoomSettings{
		CommunityApproval: 2, FloodLimitPerMinute: 6, ScreenLanguages: []string{"en"},
		Mood: MoodParty, Lyrics: true,
	}
	saved = &SavedSettings{
		Settings: RoomSettings{
			CommunityApproval: 5, FloodLimitPerMinute: 9, ScreenLanguages: []string{"fr"},
			Mood: MoodChristmas, Lyrics: false, SongQuiz: true,
		},
		Flags: flags,
	}

	return flags, saved
}

// TestMergingGoesFieldByField: with no flag edited, the save comes back whole.
func TestMergingGoesFieldByField(t *testing.T) {
	flags, saved := mergeFixture()

	merged, overridden := mergeSavedSettings(flags, saved)
	if !merged.Equal(saved.Settings) || len(overridden) != 0 {
		t.Fatalf("unchanged flags: merged %+v, overridden %v", merged, overridden)
	}
}

// TestAnEditedFlagDecidesItsFieldOnly: two flags edited since the save decide
// their fields, and every other kind of field keeps the saved value.
func TestAnEditedFlagDecidesItsFieldOnly(t *testing.T) {
	flags, saved := mergeFixture()

	edited := flags.clone()
	edited.FloodLimitPerMinute = 12
	edited.ScreenLanguages = []string{"de"}

	merged, overridden := mergeSavedSettings(edited, saved)
	if merged.FloodLimitPerMinute != 12 || !slices.Equal(merged.ScreenLanguages, []string{"de"}) ||
		merged.CommunityApproval != 5 || merged.Mood != MoodChristmas || merged.Lyrics || !merged.SongQuiz {
		t.Fatalf("edited flags: merged %+v", merged)
	}

	if !slices.Equal(overridden, []string{"FloodLimitPerMinute", "ScreenLanguages"}) {
		t.Errorf("overridden = %v", overridden)
	}

	merged.ScreenLanguages[0] = "it"
	if edited.ScreenLanguages[0] != "de" {
		t.Error("the merge shares a slice with the flags")
	}
}
