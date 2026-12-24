package queuedb

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"djalgorhythm/internal/core"
)

func TestRoomSettingsSurviveAReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	db := openDB(t, path)
	ctx := context.Background()

	if saved, err := db.LoadSettings(ctx); err != nil || saved != nil {
		t.Fatalf("a new file holds settings %+v, %v", saved, err)
	}

	want := &core.SavedSettings{
		Settings: core.RoomSettings{
			CommunityApproval: 3, FloodLimitPerMinute: 4, ScreenLanguages: []string{"de", "fr"},
			Mood: core.MoodChristmas, AdminApproval: true, SongQuiz: true,
		},
		Flags: core.RoomSettings{
			FloodLimitPerMinute: 6, ScreenLanguages: []string{"en"}, Mood: core.MoodParty, Lyrics: true,
		},
	}

	if err := db.SaveSettings(ctx, want); err != nil {
		t.Fatal(err)
	}

	// Saved again: a second save replaces the first.
	want.Settings.Mood = core.MoodLounge
	if err := db.SaveSettings(ctx, want); err != nil {
		t.Fatal(err)
	}

	// A queue save rewrites its own tables and must leave this alone.
	save(t, db, sampleQueue())

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	got, err := openDB(t, path).LoadSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded %+v, want %+v", got, want)
	}
}
