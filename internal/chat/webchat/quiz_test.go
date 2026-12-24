package webchat

import (
	"testing"
	"time"

	"djalgorhythm/internal/core"
)

// TestAQuizRoundMasksThePlaybackPosition: the position names the track too,
// so while a round is guessed clients get the round's stand-in, and the song
// back once it is revealed.
func TestAQuizRoundMasksThePlaybackPosition(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	room.frontend.UpdateQuiz(&core.QuizState{
		On: true, Round: 1, Phase: core.QuizGuessing, HiddenID: "t-song", MaskedID: "quiz-1",
		GuessEndsAt: time.Now().Add(time.Minute),
	})
	quiz := guest.await(t, func(e *serverEvent) bool { return e.Type == eventQuiz })
	if !quiz.Quiz.On || quiz.Quiz.Phase != core.QuizGuessing || quiz.Quiz.GuessEndsAtMs == 0 {
		t.Fatalf("quiz event %+v, want round 1 guessing with its deadline", quiz.Quiz)
	}

	room.frontend.hub.publishPlayback(&wirePlayback{TrackID: "t-song", PositionMs: 1000, Playing: true})
	masked := guest.await(t, func(e *serverEvent) bool { return e.Type == eventPlayback })
	if masked.Playback.TrackID != "quiz-1" {
		t.Fatalf("playback names %q while the round is guessed, want the stand-in", masked.Playback.TrackID)
	}

	// Revealed: the position comes again, under the song's own ID.
	room.frontend.UpdateQuiz(&core.QuizState{On: true, Round: 1, Phase: core.QuizRevealed, HiddenID: "t-song", Year: 1975})
	shown := guest.await(t, func(e *serverEvent) bool { return e.Type == eventPlayback && e.Playback.TrackID == "t-song" })
	if shown.Playback.PositionMs != 1000 {
		t.Errorf("revealed position %+v, want the last one read", shown.Playback)
	}

	// Someone joining later is told how the quiz stands, and never the
	// hidden track.
	late := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	if late.hello.Quiz == nil || !late.hello.Quiz.On || late.hello.Quiz.Year != 1975 {
		t.Fatalf("hello quiz = %+v, want the revealed round", late.hello.Quiz)
	}
}
