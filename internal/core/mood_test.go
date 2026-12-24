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

// TestEveryMoodHasFlavorsAndEachComesRound: the AI DJ leans toward a new
// flavor of the mood on every pick, every one before any comes round again,
// so its search does not settle on one phrase for a whole night.
func TestEveryMoodHasFlavorsAndEachComesRound(t *testing.T) {
	const minFacets = 6

	var cycle facetCycle

	for _, mood := range Moods {
		facets := mood.Facets()
		if len(facets) < minFacets {
			t.Errorf("mood %q has %d flavors, want at least %d", mood, len(facets), minFacets)
		}

		seen := make(map[string]bool, len(facets))
		for range facets {
			seen[cycle.next(mood)] = true
		}

		if len(seen) != len(facets) {
			t.Errorf("mood %q: one round gave %d of its %d flavors", mood, len(seen), len(facets))
		}

		if next := cycle.next(mood); !slices.Contains(facets, next) {
			t.Errorf("mood %q: the next round gave %q", mood, next)
		}
	}
}

func TestTheFlavorGoesIntoTheGuidance(t *testing.T) {
	steer := Steering{Mood: MoodChristmas, Facet: "motown and soul christmas",
		Exclusions: Exclusions{Styles: []string{"schlager"}}}

	guidance := steer.Guidance()
	if !strings.Contains(guidance, "this time lean toward motown and soul christmas") ||
		!strings.HasSuffix(guidance, "never play schlager (this overrides the mood)") {
		t.Fatalf("guidance = %q", guidance)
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
