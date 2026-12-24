package llm

import (
	"context"
	"strings"
	"testing"

	"djalgorhythm/internal/core"
)

func rhapsody() *core.Track {
	return &core.Track{ID: "t1", Title: "Bohemian Rhapsody", Artist: "Queen"}
}

func TestTheQuizJudgeReadsTheVerdict(t *testing.T) {
	client, backend := withReply(`{"title_correct": true, "artist_correct": false, "year": 1975, "confidence": 0.9}`)

	got, err := client.JudgeGuess(context.Background(), rhapsody(), "bohemian rapsody 1975")
	if err != nil || got != (core.GuessVerdict{Title: true, Year: 1975}) {
		t.Fatalf("got %+v (%v), want the title and the year", got, err)
	}

	req := backend.asked[0]
	if req.kind != callGuess || req.system == "" {
		t.Errorf("asked as %q with system %q", req.kind, req.system)
	}
	for _, part := range []string{"Bohemian Rhapsody", "Queen", "bohemian rapsody 1975"} {
		if !strings.Contains(req.user, part) {
			t.Errorf("question %q lacks %q", req.user, part)
		}
	}
}

func TestTheQuizJudgeAnswersNothingWhenItCannotTell(t *testing.T) {
	ctx := context.Background()

	failing, _ := withFailure()
	if got, err := failing.JudgeGuess(ctx, rhapsody(), "queen"); got != (core.GuessVerdict{}) || err == nil {
		t.Errorf("an unreachable model gave %+v (%v)", got, err)
	}

	prose, _ := withReply("Sounds like Queen to me.")
	if got, err := prose.JudgeGuess(ctx, rhapsody(), "queen"); got != (core.GuessVerdict{}) || err == nil {
		t.Errorf("prose gave %+v (%v)", got, err)
	}

	client, _ := withReply(`{"title_correct": true}`)
	if _, err := client.JudgeGuess(ctx, nil, "queen"); err == nil {
		t.Error("no song to judge against gave no error")
	}
}
