package spotify

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zmb3/spotify/v2"
	"go.uber.org/zap"

	"djalgorhythm/internal/core"
)

func TestTheRankingKnowsTheRoomsMood(t *testing.T) {
	dinner := core.Steering{Mood: core.MoodDinner}
	query := rankingQuery("mellow indie folk", &dinner)

	if !strings.HasPrefix(query, "mellow indie folk") || !strings.Contains(query, core.MoodDinner.Guidance()) {
		t.Errorf("ranking query %q does not carry the search phrase and the mood", query)
	}

	if got := rankingQuery("mellow indie folk", &core.Steering{}); got != "mellow indie folk" {
		t.Errorf("ranking query without a mood = %q, want the phrase alone", got)
	}
}

func TestTheRankingKnowsWhatTheRoomAvoids(t *testing.T) {
	steer := core.Steering{
		Mood:       core.MoodChristmas,
		Exclusions: core.Exclusions{Styles: []string{"big band", "crooners"}},
	}
	query := rankingQuery("snowy pop", &steer)

	if !strings.Contains(query, core.MoodChristmas.Guidance()) || !strings.Contains(query, "never play big band, crooners") {
		t.Errorf("ranking query %q does not carry the mood and the avoided styles", query)
	}
}

func TestWithoutAITheMoodPicksTheSearch(t *testing.T) {
	if got := fallbackSearch(&core.Steering{Mood: core.MoodFullEnergy}); got != core.MoodFullEnergy.FallbackSearch() {
		t.Errorf("fallback = %q, want the mood's own search", got)
	}

	if got := fallbackSearch(&core.Steering{}); got != DefaultPlaylistSearchQuery {
		t.Errorf("fallback without a mood = %q, want the generic one", got)
	}

	flavored := core.Steering{Mood: core.MoodChristmas, Facet: "motown and soul christmas"}
	if got := fallbackSearch(&flavored); got != "motown and soul christmas playlist" {
		t.Errorf("fallback with a flavor = %q, want the flavor's search", got)
	}
}

func TestOnlyTheLastPhrasesAreKept(t *testing.T) {
	var phrases recentPhrases
	for i := range recentPhrasesKept + 2 {
		phrases.add(string(rune('a' + i)))
	}

	got := phrases.snapshot()
	if len(got) != recentPhrasesKept || got[0] != "c" || got[len(got)-1] != string(rune('a'+recentPhrasesKept+1)) {
		t.Fatalf("kept %v", got)
	}
}

func TestTracksKnowTheirArtists(t *testing.T) {
	client := &Client{logger: zap.NewNop()}
	track := client.convertSpotifyTrack(&spotify.FullTrack{
		SimpleTrack: spotify.SimpleTrack{
			ID:   "t1",
			Name: "Baby, It's Cold Outside",
			Artists: []spotify.SimpleArtist{
				{ID: "a1", Name: "Tyler, The Creator"},
				{ID: "a2", Name: "Frank Sinatra"},
			},
		},
	})

	if track.Artist != "Tyler, The Creator, Frank Sinatra" {
		t.Errorf("Artist = %q", track.Artist)
	}

	want := []core.ArtistRef{{ID: "a1", Name: "Tyler, The Creator"}, {ID: "a2", Name: "Frank Sinatra"}}
	if len(track.Artists) != 2 || track.Artists[0] != want[0] || track.Artists[1] != want[1] {
		t.Errorf("Artists = %+v, want %+v", track.Artists, want)
	}
}

func TestBlockedArtistsAreNoCandidates(t *testing.T) {
	candidates := []core.Track{
		{ID: "1", Artist: "Frank Sinatra", Artists: []core.ArtistRef{{ID: "sinatra", Name: "Frank Sinatra"}}},
		{ID: "2", Artist: "Mariah Carey", Artists: []core.ArtistRef{{ID: "mariah", Name: "Mariah Carey"}}},
	}
	keepOut := core.Exclusions{Artists: []core.ArtistRef{{ID: "sinatra", Name: "Frank Sinatra"}}}

	kept := withoutBlocked(candidates, &keepOut)
	if len(kept) != 1 || kept[0].ID != "2" {
		t.Fatalf("kept %+v, want only Mariah", kept)
	}

	if len(candidates) != 2 || candidates[0].ID != "1" {
		t.Error("the candidates themselves were changed")
	}
}

// styleJudge answers the style check from a table, by track ID.
type styleJudge struct {
	core.LLMProvider

	styles map[string]string
	fail   bool
	asked  []string
}

func (j *styleJudge) MatchesAvoidedStyle(_ context.Context, track *core.Track, _ []string) (string, error) {
	j.asked = append(j.asked, track.ID)
	if j.fail {
		return "", errors.New("no answer")
	}

	return j.styles[track.ID], nil
}

func TestTheAIDJTakesTheBestCandidateInNoAvoidedStyle(t *testing.T) {
	ranked := []core.Track{{ID: "sinatra"}, {ID: "bing"}, {ID: "mariah"}, {ID: "wham"}}
	judge := &styleJudge{styles: map[string]string{"sinatra": "crooners", "bing": "crooners"}}
	client := &Client{logger: zap.NewNop(), llm: judge}

	picked, err := client.firstUnavoided(context.Background(), ranked, []string{"crooners"})
	if err != nil || picked.ID != "mariah" {
		t.Fatalf("picked %q (%v), want mariah", picked.ID, err)
	}

	if len(judge.asked) != 3 {
		t.Errorf("asked about %v, want the first three", judge.asked)
	}
}

func TestTheAIDJGivesUpAfterAFewAvoidedCandidates(t *testing.T) {
	ranked := make([]core.Track, MaxStyleChecks+2)
	styles := map[string]string{}
	for i := range ranked {
		ranked[i].ID = string(rune('a' + i))
		styles[ranked[i].ID] = "big band"
	}

	judge := &styleJudge{styles: styles}
	client := &Client{logger: zap.NewNop(), llm: judge}

	if _, err := client.firstUnavoided(context.Background(), ranked, []string{"big band"}); !errors.Is(err, core.ErrAllAvoided) {
		t.Fatalf("err = %v, want ErrAllAvoided", err)
	}

	if len(judge.asked) != MaxStyleChecks {
		t.Errorf("asked %d times, want %d", len(judge.asked), MaxStyleChecks)
	}
}

func TestAFailingStyleCheckLetsTheTopCandidateThrough(t *testing.T) {
	ranked := []core.Track{{ID: "first"}, {ID: "second"}}
	client := &Client{logger: zap.NewNop(), llm: &styleJudge{fail: true}}

	picked, err := client.firstUnavoided(context.Background(), ranked, []string{"big band"})
	if err != nil || picked.ID != "first" {
		t.Fatalf("picked %q (%v), want the top one", picked.ID, err)
	}

	// Without styles or without AI nothing is asked.
	judge := &styleJudge{}
	client.llm = judge
	if picked, _ := client.firstUnavoided(context.Background(), ranked, nil); picked.ID != "first" || len(judge.asked) != 0 {
		t.Errorf("with no styles picked %q after %d questions", picked.ID, len(judge.asked))
	}
}

func TestAnArtistsGenresComeOnceEach(t *testing.T) {
	artists := []*spotify.FullArtist{
		{Genres: []string{"schlager", "apres-ski"}},
		nil,
		{Genres: []string{"apres-ski", "party schlager"}},
	}

	if got := genresOf(artists); !slices.Equal(got, []string{"schlager", "apres-ski", "party schlager"}) {
		t.Errorf("genres = %q", got)
	}
}
