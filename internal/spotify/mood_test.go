package spotify

import (
	"strings"
	"testing"

	"djalgorhythm/internal/core"
)

func TestTheRankingKnowsTheRoomsMood(t *testing.T) {
	query := rankingQuery("mellow indie folk", core.MoodDinner)

	if !strings.HasPrefix(query, "mellow indie folk") || !strings.Contains(query, core.MoodDinner.Guidance()) {
		t.Errorf("ranking query %q does not carry the search phrase and the mood", query)
	}

	if got := rankingQuery("mellow indie folk", ""); got != "mellow indie folk" {
		t.Errorf("ranking query without a mood = %q, want the phrase alone", got)
	}
}

func TestWithoutAITheMoodPicksTheSearch(t *testing.T) {
	if got := fallbackSearch(core.MoodFullEnergy); got != core.MoodFullEnergy.FallbackSearch() {
		t.Errorf("fallback = %q, want the mood's own search", got)
	}

	if got := fallbackSearch(""); got != DefaultPlaylistSearchQuery {
		t.Errorf("fallback without a mood = %q, want the generic one", got)
	}
}
