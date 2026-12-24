package core

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"djalgorhythm/internal/flood"
	"djalgorhythm/internal/i18n"
)

// newSettingsTestDispatcher is a dispatcher whose starting values come from
// a config, as the startup flags give them.
func newSettingsTestDispatcher(t *testing.T) *Dispatcher {
	t.Helper()

	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dispatcher.config = &Config{
		Chat:    ChatConfig{AdminApproval: false, CommunityApproval: 2},
		App:     AppConfig{FloodLimitPerMinute: 6},
		Webchat: WebchatConfig{Lyrics: true, ScreenOff: true},
	}
	dispatcher.floodgate = flood.New(6)
	t.Cleanup(dispatcher.floodgate.Stop)

	return dispatcher
}

func TestSettingsStartFromTheFlags(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)

	want := RoomSettings{
		AdminApproval: false, CommunityApproval: 2, FloodLimitPerMinute: 6, Lyrics: true,
		ScreenLanguages: i18n.GetSupportedLanguages(), Mood: DefaultMood, ScreenOff: true,
	}
	if got := dispatcher.Settings(); !got.Equal(want) {
		t.Fatalf("settings = %+v, want %+v", got, want)
	}
}

func TestSettingsOutsideTheirBoundsAreRefused(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)
	before := dispatcher.Settings()

	for _, bad := range []RoomSettings{
		{CommunityApproval: -1, FloodLimitPerMinute: 6},
		{CommunityApproval: MaxCommunityApproval + 1, FloodLimitPerMinute: 6},
		{FloodLimitPerMinute: 0},
		{FloodLimitPerMinute: MaxFloodLimit + 1},
	} {
		if err := dispatcher.UpdateSettings(context.Background(), bad); !errors.Is(err, ErrInvalidSettings) {
			t.Errorf("UpdateSettings(%+v) = %v, want ErrInvalidSettings", bad, err)
		}
	}

	if !dispatcher.Settings().Equal(before) {
		t.Fatal("a refused change still changed the settings")
	}
}

func TestAChangeIsLiveAndTold(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)

	var told []RoomSettings
	dispatcher.SetSettingsObserver(func(s RoomSettings) { told = append(told, s) })

	next := RoomSettings{
		AdminApproval: true, CommunityApproval: 0, FloodLimitPerMinute: 1, Lyrics: false,
		ScreenLanguages: []string{"fr"}, Mood: MoodParty,
	}
	if err := dispatcher.UpdateSettings(context.Background(), next); err != nil {
		t.Fatal(err)
	}

	if !dispatcher.isAdminApprovalRequired() {
		t.Error("admin approval switched on is not required")
	}

	// The observer hears the starting values on registration, then the change.
	if len(told) != 2 || !told[1].Equal(next) {
		t.Fatalf("observer told %+v, want the start and then %+v", told, next)
	}

	// A flood limit of one lets one message a minute through.
	if !dispatcher.floodgate.CheckMessage("room", "ana") || dispatcher.floodgate.CheckMessage("room", "ana") {
		t.Error("the lowered flood limit did not apply to the next messages")
	}
}

// TestNoRepeatsLastsAnHourAndAHalf: the default keeps a played track out of
// the walk for 90 minutes, and lets it come round after.
func TestNoRepeatsLastsAnHourAndAHalf(t *testing.T) {
	dispatcher := newWalkTestDispatcher(t, &spotifyStub{})

	dispatcher.committed.commit("recent", commitReasonQueued, true)
	dispatcher.committed.commit("earlier", commitReasonQueued, true)

	dispatcher.committed.mu.Lock()
	recent := dispatcher.committed.seen["recent"]
	recent.at = time.Now().Add(-80 * time.Minute)
	dispatcher.committed.seen["recent"] = recent
	earlier := dispatcher.committed.seen["earlier"]
	earlier.at = time.Now().Add(-100 * time.Minute)
	dispatcher.committed.seen["earlier"] = earlier
	dispatcher.committed.mu.Unlock()

	dispatcher.sweepCommittedTracks("something-else")

	if !dispatcher.committed.has("recent") {
		t.Error("a track played 80 minutes ago may come round again already")
	}

	if dispatcher.committed.has("earlier") {
		t.Error("a track played 100 minutes ago is still kept out")
	}
}

func TestTheScreensLanguagesMustBeSome(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)

	for _, languages := range [][]string{nil, {}, {"klingon"}, {"fr", "klingon"}} {
		bad := RoomSettings{FloodLimitPerMinute: 6, ScreenLanguages: languages}
		if err := dispatcher.UpdateSettings(context.Background(), bad); !errors.Is(err, ErrInvalidSettings) {
			t.Errorf("screen languages %v were accepted, want ErrInvalidSettings", languages)
		}
	}
}

// TestTheScreensLanguagesKeepMenuOrder: however an admin clicks them, the
// rotation runs in the order of the language menu, each once.
func TestTheScreensLanguagesKeepMenuOrder(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)

	next := RoomSettings{FloodLimitPerMinute: 6, ScreenLanguages: []string{"fr", "de_CH", "en", "fr"}}
	if err := dispatcher.UpdateSettings(context.Background(), next); err != nil {
		t.Fatal(err)
	}

	if got, want := dispatcher.Settings().ScreenLanguages, []string{"en", "de-ch", "fr"}; !slices.Equal(got, want) {
		t.Fatalf("screen languages = %v, want %v", got, want)
	}
}

func TestTheScreensLanguagesStartFromTheFlag(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)
	dispatcher.config.Webchat.ScreenLanguages = []string{"it", "de-CH"}

	if got, want := dispatcher.Settings().ScreenLanguages, []string{"de-ch", "it"}; !slices.Equal(got, want) {
		t.Fatalf("starting screen languages = %v, want %v", got, want)
	}
}

func TestPrivateMessagesStartFromTheFlagAndSwitchLive(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)
	dispatcher.config.Webchat.PrivateMessages = true

	if !dispatcher.Settings().PrivateMessages {
		t.Fatal("private messages started off although the flag says on")
	}

	off := dispatcher.Settings()
	off.PrivateMessages = false

	if err := dispatcher.UpdateSettings(context.Background(), off); err != nil {
		t.Fatal(err)
	}

	if dispatcher.Settings().PrivateMessages {
		t.Fatal("switching private messages off did not take")
	}
}
