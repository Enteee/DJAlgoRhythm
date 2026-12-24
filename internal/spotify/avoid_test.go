package spotify

import (
	"strings"
	"testing"

	"djalgorhythm/internal/core"
	"djalgorhythm/pkg/fuzzy"
)

// TestTheAIDJAvoidsVersionsAndCoversOfWhatPlayed: Christmas Eve played "Last
// Christmas" four times, by Wham!, Wham! remastered, Ariana Grande and Hilary
// Duff, each a new track ID. A song the night already had is passed over in
// any version, and the candidates hold one version of each song.
func TestTheAIDJAvoidsVersionsAndCoversOfWhatPlayed(t *testing.T) {
	c := &Client{normalizer: fuzzy.NewNormalizer()}

	avoid := c.avoidanceOf([]core.Track{{ID: "wham", Title: "Last Christmas", Artist: "Wham!"}},
		map[string]bool{"gone": true, "kept": false})

	for _, id := range []string{"wham", "gone"} {
		if _, ok := avoid.ids[id]; !ok {
			t.Errorf("%q is not avoided", id)
		}
	}

	if _, ok := avoid.ids["kept"]; ok {
		t.Error("an ID marked false is avoided")
	}

	for _, title := range []string{"Last Christmas - Remastered", "Last Christmas (Mine)", "Last Christmas"} {
		if c.newSong(avoid, &core.Track{Title: title}) {
			t.Errorf("%q passed as a new song", title)
		}
	}

	if !c.newSong(avoid, &core.Track{Title: "Santa Tell Me"}) {
		t.Fatal("a new song was passed over")
	}

	if c.newSong(avoid, &core.Track{Title: "Santa Tell Me - Live"}) {
		t.Fatal("a second version of a candidate passed")
	}
}

// TestTheAIDJDoesNotAlwaysTakeItsFavorite: the top-ranked candidate was the
// most famous song in reach every time. One of the top three goes first, the
// rest keep their order.
func TestTheAIDJDoesNotAlwaysTakeItsFavorite(t *testing.T) {
	ranked := []core.Track{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}}

	for _, tt := range []struct {
		r    float64
		want string
	}{
		{0, "abcd"}, {0.49, "abcd"}, {0.5, "bacd"}, {0.79, "bacd"}, {0.8, "cabd"}, {0.999, "cabd"},
	} {
		var got strings.Builder
		for _, track := range withOneOfTopFirst(ranked, tt.r) {
			got.WriteString(track.ID)
		}

		if got.String() != tt.want {
			t.Errorf("r=%v: order %s, want %s", tt.r, got.String(), tt.want)
		}
	}

	if got := withOneOfTopFirst(ranked[:1], 0.9); len(got) != 1 || got[0].ID != "a" {
		t.Errorf("one candidate became %v", got)
	}

	if got := withOneOfTopFirst(ranked[:2], 0.9); got[0].ID != "b" || got[1].ID != "a" {
		t.Errorf("two candidates: %v", got)
	}
}
