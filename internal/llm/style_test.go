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

	got, err := client.NameTrackStyle(context.Background(), crooner())
	if err != nil || got != "big band swing" {
		t.Fatalf("got %q (%v), want the first line, cleaned and lowercase", got, err)
	}

	if req := backend.asked[0]; req.kind != callStyleName || req.user != "Let It Snow! by Frank Sinatra" {
		t.Errorf("asked %q as %q", req.user, req.kind)
	}

	empty, _ := withReply("  ")
	if _, err := empty.NameTrackStyle(context.Background(), crooner()); err == nil {
		t.Error("an empty reply gave a style")
	}
}
