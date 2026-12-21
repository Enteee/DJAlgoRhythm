package llm

import (
	"context"
	"strings"
	"testing"

	"djalgorhythm/internal/core"
)

func crooner() *core.Track {
	return &core.Track{ID: "t1", Title: "Let It Snow!", Artist: "Frank Sinatra"}
}

func TestTheStyleCheckNamesTheAvoidedStyle(t *testing.T) {
	client, backend := withReply("```json\n" +
		`{"matches_avoided_style": true, "style": "Crooners", "confidence": 0.9}` + "\n```")

	got, err := client.MatchesAvoidedStyle(context.Background(), crooner(), []string{"big band", "crooners"})
	if err != nil || got != "crooners" {
		t.Fatalf("got %q (%v), want the listed style as written", got, err)
	}

	req := backend.asked[0]
	if req.kind != callStyleCheck || req.system == "" {
		t.Errorf("asked as %q with system %q", req.kind, req.system)
	}

	for _, part := range []string{"Let It Snow!", "Frank Sinatra", "- big band", "- crooners"} {
		if !strings.Contains(req.user, part) {
			t.Errorf("question %q lacks %q", req.user, part)
		}
	}
}

func TestTheStyleCheckLetsSongsThrough(t *testing.T) {
	ctx := context.Background()

	client, backend := withReply(`{"matches_avoided_style": false, "confidence": 0.8}`)
	if got, err := client.MatchesAvoidedStyle(ctx, crooner(), []string{"eurodance"}); got != "" || err != nil {
		t.Errorf("a song in no avoided style got %q (%v)", got, err)
	}

	// Nothing avoided: nothing asked.
	if got, _ := client.MatchesAvoidedStyle(ctx, crooner(), nil); got != "" || len(backend.asked) != 1 {
		t.Errorf("with no styles got %q after %d questions", got, len(backend.asked))
	}

	// No answer: let it through, and say why.
	failing, _ := withFailure()
	if got, err := failing.MatchesAvoidedStyle(ctx, crooner(), []string{"crooners"}); got != "" || err == nil {
		t.Errorf("an unreachable model gave %q (%v)", got, err)
	}

	prose, _ := withReply("Hard to say, really.")
	if got, err := prose.MatchesAvoidedStyle(ctx, crooner(), []string{"crooners"}); got != "" || err == nil {
		t.Errorf("prose gave %q (%v)", got, err)
	}

	// A yes for a style that is not on the list still counts, as the first.
	loose, _ := withReply(`{"matches_avoided_style": true, "style": "vocal jazz"}`)
	if got, _ := loose.MatchesAvoidedStyle(ctx, crooner(), []string{"crooners", "big band"}); got != "crooners" {
		t.Errorf("a yes with another style gave %q, want the first listed", got)
	}
}

func TestTheStyleIsNamedInAFewLowercaseWords(t *testing.T) {
	client, backend := withReply("\"Big Band Swing.\"\nIt is a classic.")

	got, err := client.NameTrackStyle(context.Background(), crooner(), nil, nil)
	if err != nil || got != "big band swing" {
		t.Fatalf("got %q (%v), want the first line, cleaned and lowercase", got, err)
	}

	if req := backend.asked[0]; req.kind != callStyleName || !strings.HasPrefix(req.user, "Let It Snow! by Frank Sinatra\n") {
		t.Errorf("asked %q as %q", req.user, req.kind)
	}

	empty, _ := withReply("  ")
	if _, err := empty.NameTrackStyle(context.Background(), crooner(), nil, nil); err == nil {
		t.Error("an empty reply gave a style")
	}
}

// TestAnApologyIsNoStyle is what put "i don't recognize a specific son" on
// a room's avoid list: the first line of an explanation, cut short.
func TestAnApologyIsNoStyle(t *testing.T) {
	for _, reply := range []string{
		"I don't recognize a specific song by that title and artist.",
		"unknown",
		"Unknown.",
		"",
		"Sorry, I cannot tell what this is.",
	} {
		client, _ := withReply(reply)
		if got, err := client.NameTrackStyle(context.Background(), crooner(), nil, nil); got != "" || err == nil {
			t.Errorf("reply %q gave style %q (%v)", reply, got, err)
		}
	}
}

func TestTheStyleQuestionCarriesTheAlbumAndYear(t *testing.T) {
	client, backend := withReply("eurodance")
	track := &core.Track{Title: "Blue", Artist: "Eiffel 65", Album: "Europop", Year: 1999}

	if got, err := client.NameTrackStyle(context.Background(), track, nil, nil); got != "eurodance" || err != nil {
		t.Fatalf("got %q (%v)", got, err)
	}

	if want := "Blue by Eiffel 65, from the album Europop (1999)\nSpotify has no genres for the artist."; backend.asked[0].user != want {
		t.Errorf("asked %q, want %q", backend.asked[0].user, want)
	}
}

// TestTheStyleIsNamedFromSpotifysGenresAndTheList: from a title and a name
// alone the model once called a German apres-ski song "afrobeats party pop".
func TestTheStyleIsNamedFromSpotifysGenresAndTheList(t *testing.T) {
	client, backend := withReply("apres-ski schlager party")
	track := &core.Track{Title: "Saufi saufi", Artist: "Someone"}

	got, err := client.NameTrackStyle(context.Background(), track,
		[]string{"schlager", "apres-ski"}, []string{"german hard rock", "apres-ski schlager party"})
	if err != nil || got != "apres-ski schlager party" {
		t.Fatalf("got %q (%v)", got, err)
	}

	question := backend.asked[0].user
	for _, part := range []string{"Spotify files the artist under: schlager, apres-ski", "- apres-ski schlager party"} {
		if !strings.Contains(question, part) {
			t.Errorf("question %q lacks %q", question, part)
		}
	}
}
