package webchat

import (
	"time"

	"djalgorhythm/internal/core"
)

// The song quiz as the room sees it. The dispatcher masks the playing song
// itself while a round is guessed (a now-playing without title or cover, and
// no upcoming songs in the queue); what is left for here is the playback
// position, which names the track too, and telling everyone how the quiz
// stands. The track a round hides never reaches a client.

// wireQuiz is how the song quiz stands.
type wireQuiz struct {
	On    bool `json:"on"`
	Round int  `json:"round,omitempty"`
	// Phase is "guessing" or "revealed", empty before the first round.
	Phase string `json:"phase,omitempty"`
	// GuessEndsAtMs is when the song is revealed anyway, and SkipAtMs when
	// the next round starts after a reveal; Unix milliseconds, 0 for none.
	GuessEndsAtMs int64 `json:"guessEndsAtMs,omitempty"`
	SkipAtMs      int64 `json:"skipAtMs,omitempty"`
	// Year is the revealed song's release year.
	Year       int    `json:"year,omitempty"`
	WinnerID   string `json:"winnerId,omitempty"`
	WinnerName string `json:"winnerName,omitempty"`
	YearByID   string `json:"yearById,omitempty"`
	YearBy     string `json:"yearBy,omitempty"`
	// Scores are the night's points, highest first.
	Scores []wireQuizScore `json:"scores"`
}

// wireQuizScore is one person's points.
type wireQuizScore struct {
	UserID string `json:"userId"`
	Name   string `json:"name"`
	Points int    `json:"points"`
}

// UpdateQuiz is told every change to the song quiz, and how it stands once
// at startup. A concrete method rather than part of chat.Frontend, like
// UpdateSettings.
func (f *Frontend) UpdateQuiz(state *core.QuizState) {
	f.hub.publishQuiz(toWireQuiz(state), state.HiddenID, state.MaskedID)
}

// toWireQuiz renders the quiz for clients, without the hidden track.
func toWireQuiz(state *core.QuizState) *wireQuiz {
	scores := make([]wireQuizScore, 0, len(state.Scores))
	for _, score := range state.Scores {
		scores = append(scores, wireQuizScore{UserID: score.UserID, Name: score.Name, Points: score.Points})
	}

	return &wireQuiz{
		On: state.On, Round: state.Round, Phase: state.Phase,
		GuessEndsAtMs: unixMs(state.GuessEndsAt), SkipAtMs: unixMs(state.SkipAt),
		Year:     state.Year,
		WinnerID: state.WinnerID, WinnerName: state.WinnerName,
		YearByID: state.YearByID, YearBy: state.YearBy,
		Scores: scores,
	}
}

// unixMs is t in Unix milliseconds, 0 for the zero time.
func unixMs(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}

	return t.UnixMilli()
}

// publishQuiz records how the quiz stands and tells everyone. When the mask
// changes (a round starts or is revealed) the playback position is sent
// again under the name clients now know the song by.
func (h *Hub) publishQuiz(quiz *wireQuiz, hidden, masked string) {
	h.publishMu.Lock()
	defer h.publishMu.Unlock()

	h.mu.Lock()
	h.quiz = quiz
	remask := h.quizHidden != hidden || h.quizMasked != masked
	h.quizHidden, h.quizMasked = hidden, masked
	var playback *wirePlayback
	if remask && h.playbackRaw != nil {
		playback = h.maskPlaybackLocked(h.playbackRaw)
		h.playback = playback
	}
	h.mu.Unlock()

	h.broadcast(&serverEvent{Type: eventQuiz, Quiz: quiz})
	if playback != nil {
		h.broadcast(&serverEvent{Type: eventPlayback, Playback: playback})
	}
}
