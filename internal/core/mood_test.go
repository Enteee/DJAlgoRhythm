package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"djalgorhythm/internal/chat/chattest"
)

func TestEveryMoodIsComplete(t *testing.T) {
	for _, mood := range Moods {
		if !ValidMood(mood) || mood.Emoji() == "" || mood.Guidance() == "" || mood.FallbackSearch() == "" {
			t.Errorf("mood %q is missing its emoji, guidance or fallback search", mood)
		}
	}

	if ValidMood("rave") {
		t.Error("an unknown mood counts as valid")
	}
}

func TestTheMoodStartsFromTheFlag(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)
	dispatcher.config.App.Mood = MoodDinner

	if got := dispatcher.Settings().Mood; got != MoodDinner {
		t.Fatalf("mood = %q, want the flag's", got)
	}
}

func TestAnUnknownMoodIsRefused(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)
	next := dispatcher.Settings()
	next.Mood = "rave"

	if err := dispatcher.UpdateSettings(context.Background(), next); !errors.Is(err, ErrInvalidSettings) {
		t.Fatalf("UpdateSettings = %v, want ErrInvalidSettings", err)
	}
}

func TestSettingsWithoutAMoodKeepTheMood(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)
	next := dispatcher.Settings()
	next.Mood = MoodLounge

	if err := dispatcher.UpdateSettings(context.Background(), next); err != nil {
		t.Fatal(err)
	}

	next.Mood = ""
	next.Lyrics = false

	if err := dispatcher.UpdateSettings(context.Background(), next); err != nil {
		t.Fatal(err)
	}

	if got := dispatcher.Settings().Mood; got != MoodLounge {
		t.Fatalf("mood = %q after a change without one, want it kept", got)
	}
}

func TestTheRoomIsToldOfANewMoodOnce(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)
	frontend := chattest.NewFake()
	frontend.Room = "room"
	dispatcher.frontend = frontend

	next := dispatcher.Settings()
	next.Mood = MoodCooldown

	if err := dispatcher.UpdateSettings(context.Background(), next); err != nil {
		t.Fatal(err)
	}

	// Another setting changing says nothing about the mood.
	next.Lyrics = !next.Lyrics
	if err := dispatcher.UpdateSettings(context.Background(), next); err != nil {
		t.Fatal(err)
	}

	sent := frontend.Sent()
	if len(sent) != 1 || !slices.Contains(sent[0].Message.Keys(), "bot.mood_changed") {
		t.Fatalf("sent %+v, want one mood announcement", sent)
	}

	if !strings.Contains(sent[0].Text, "🌙") || !strings.Contains(sent[0].Text, "Cooldown") {
		t.Errorf("announcement %q does not show the mood", sent[0].Text)
	}
}

func TestTheAIDJIsAskedForTheRoomsMood(t *testing.T) {
	dispatcher, spotify, _ := newClearTestDispatcher(t)
	dispatcher.config = &Config{App: AppConfig{Mood: MoodLounge, FloodLimitPerMinute: 6}}

	if err := dispatcher.ClearPlaylist(context.Background()); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(spotify.recommendMoods, []Mood{MoodLounge}) {
		t.Fatalf("asked for moods %v, want the room's", spotify.recommendMoods)
	}
}
