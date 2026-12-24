package webchat

import (
	"reflect"
	"testing"
	"time"

	"djalgorhythm/internal/core"
	"djalgorhythm/internal/playback"
)

// wireParty is the settings a test sends: admin approval on, three 👍,
// four messages a minute, lyrics off, a lounge, the big screen black and its
// visuals on.
func wireParty() *wireSettings {
	return &wireSettings{
		AdminApproval: true, CommunityApproval: 3, FloodLimit: 4, Lyrics: false,
		ScreenLanguages: []string{"de-ch", "fr"}, Mood: "lounge", SocialPlaylist: boolPtr(true),
		BigScreen: boolPtr(false), Visuals: boolPtr(true), SongQuiz: boolPtr(false),
	}
}

func boolPtr(v bool) *bool { return &v }

func TestOnlyAdminsChangeTheSettings(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	guest.send(t, &clientAction{Type: actionSetSettings, Settings: wireParty()})

	refusal := guest.await(t, func(e *serverEvent) bool { return e.Type == eventError })
	if refusal.Code != codeAdminOnly {
		t.Fatalf("a guest changing the settings got %q, want %q", refusal.Code, codeAdminOnly)
	}

	control.mu.Lock()
	defer control.mu.Unlock()

	if len(control.settings) != 0 {
		t.Fatal("a guest's settings reached the dispatcher")
	}
}

func TestAnAdminsChangeReachesEveryone(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	control.onSettings = room.frontend.UpdateSettings
	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	admin.send(t, &clientAction{Type: actionSetSettings, Settings: wireParty()})

	told := guest.await(t, func(e *serverEvent) bool { return e.Type == eventSettings })
	if !reflect.DeepEqual(told.Settings, wireParty()) {
		t.Fatalf("guest was told %+v, want %+v", *told.Settings, *wireParty())
	}

	want := core.RoomSettings{
		AdminApproval: true, CommunityApproval: 3, FloodLimitPerMinute: 4, Lyrics: false,
		ScreenLanguages: []string{"de-ch", "fr"}, Mood: core.MoodLounge, SocialPlaylist: true,
		ScreenOff: true, VisualsOff: false,
	}
	control.mu.Lock()
	reached := control.settings
	control.mu.Unlock()

	if len(reached) != 1 || !reached[0].Equal(want) {
		t.Fatalf("the dispatcher got %+v, want %+v", reached, want)
	}

	// Someone joining later sees them at once.
	late := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	if late.hello.Settings == nil || !reflect.DeepEqual(late.hello.Settings, wireParty()) {
		t.Fatalf("hello settings = %+v, want %+v", late.hello.Settings, *wireParty())
	}
}

func TestSettingsOutOfRangeAreRefused(t *testing.T) {
	room := newTestRoom(t, nil)
	withControl(room)
	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))

	admin.send(t, &clientAction{Type: actionSetSettings, Settings: &wireSettings{FloodLimit: 0}})

	refusal := admin.await(t, func(e *serverEvent) bool { return e.Type == eventError })
	if refusal.Code != codeInvalidSettings {
		t.Fatalf("out-of-range settings got %q, want %q", refusal.Code, codeInvalidSettings)
	}
}

// TestLyricsSwitchOffAndBackOn: off clears them from the screen at once, on
// brings the playing song's lyrics back.
func TestLyricsSwitchOffAndBackOn(t *testing.T) {
	source := &movableSource{state: playback.State{TrackID: "sung", Position: 20 * time.Second}}
	room := newTestRoom(t, &Config{Lyrics: fakeFinder{}, Playback: source})
	screen := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	room.frontend.UpdateNowPlaying(&core.NowPlaying{TrackID: "sung", Title: "Sung", Duration: 3 * time.Minute})
	awaitLyricsAndPosition(t, screen)

	room.frontend.UpdateSettings(core.RoomSettings{FloodLimitPerMinute: 6, Lyrics: false})
	screen.await(t, func(e *serverEvent) bool {
		return e.Type == eventLyrics && e.Lyrics.TrackID == "sung" && len(e.Lyrics.Lines) == 0
	})

	room.frontend.UpdateSettings(core.RoomSettings{FloodLimitPerMinute: 6, Lyrics: true})
	screen.await(t, func(e *serverEvent) bool {
		return e.Type == eventLyrics && e.Lyrics.TrackID == "sung" && len(e.Lyrics.Lines) == 2
	})
}

// TestASettingsChangeWithoutTheScreenSwitchesKeepsThem: a page from before
// the big screen's switches must not turn a black screen back on.
func TestASettingsChangeWithoutTheScreenSwitchesKeepsThem(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	control.onSettings = room.frontend.UpdateSettings
	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
	room.frontend.UpdateSettings(core.RoomSettings{
		FloodLimitPerMinute: 60, PrivateMessages: true, SocialPlaylist: true, ScreenOff: true, VisualsOff: true,
	})

	party := wireParty()
	party.BigScreen, party.Visuals = nil, nil
	admin.send(t, &clientAction{Type: actionSetSettings, Settings: party})

	told := admin.await(t, func(e *serverEvent) bool { return e.Type == eventSettings && e.Settings.Mood == "lounge" })
	if told.Settings.BigScreen == nil || *told.Settings.BigScreen || told.Settings.Visuals == nil || *told.Settings.Visuals {
		t.Fatalf("big screen %v, visuals %v after a change that named neither; want both left off",
			told.Settings.BigScreen, told.Settings.Visuals)
	}
}

// TestSettingsThatDoNotMentionTheScreenShowIt: the screenshots' staged room
// built its settings without the big screen's switches, and its wall came up
// black.
func TestSettingsThatDoNotMentionTheScreenShowIt(t *testing.T) {
	room := newTestRoom(t, nil)
	room.frontend.UpdateSettings(core.RoomSettings{FloodLimitPerMinute: 60})

	late := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	settings := late.hello.Settings
	if settings == nil || settings.BigScreen == nil || !*settings.BigScreen || settings.Visuals == nil || !*settings.Visuals {
		t.Fatalf("hello settings = %+v, want the big screen and its visuals on", settings)
	}
}

// TestHelloNamesTheUIBuild: a page compares it with the build it loaded
// with and reloads after an update; the kiosk's big screen otherwise kept
// the old UI, and new settings did nothing on it.
func TestHelloNamesTheUIBuild(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	if guest.hello.Build == "" || guest.hello.Build != uiBuild {
		t.Fatalf("hello build = %q, want the served UI's %q", guest.hello.Build, uiBuild)
	}
}
