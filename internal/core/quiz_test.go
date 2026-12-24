package core

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/chat/chattest"
)

// quizRoom is a dispatcher with the song quiz on, a song playing, and what
// it published recorded.
type quizRoom struct {
	d        *Dispatcher
	spotify  *spotifyStub
	frontend *chattest.FakeFrontend

	mu      sync.Mutex
	playing []*NowPlaying
	states  []QuizState
}

func rhapsody() *Track {
	return &Track{
		ID: "t-rhapsody", Title: "Bohemian Rhapsody", Artist: "Queen", Year: 1975,
		Album: "A Night at the Opera", ArtworkURL: "https://i.scdn.co/cover", Duration: 6 * time.Minute,
	}
}

// newQuizRoom starts the quiz with nothing to skip (the stub cannot say what
// plays), then puts a song on: the quiz's first round.
func newQuizRoom(t *testing.T) *quizRoom {
	t.Helper()

	spotify := &spotifyStub{currentTrackErr: errors.New("not reading"), queueRead: false}
	room := &quizRoom{spotify: spotify, frontend: chattest.NewFake()}
	room.frontend.Room = "room"
	room.d = newQueueTestDispatcher(t, spotify)
	room.d.frontend = room.frontend
	room.d.quiz.guessWindow = time.Hour
	room.d.quiz.revealTail = time.Hour
	room.d.SetNowPlayingObserver(func(np *NowPlaying) {
		room.mu.Lock()
		defer room.mu.Unlock()
		room.playing = append(room.playing, np)
	})
	room.d.SetQuizObserver(func(state *QuizState) {
		room.mu.Lock()
		defer room.mu.Unlock()
		room.states = append(room.states, *state)
	})

	room.d.startQuiz(context.Background())
	spotify.currentTrack = rhapsody()
	room.d.publishNowPlaying(context.Background())

	return room
}

func (r *quizRoom) lastPlaying() *NowPlaying {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.playing[len(r.playing)-1]
}

func (r *quizRoom) lastState() QuizState {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.states[len(r.states)-1]
}

func (r *quizRoom) guess(userID, name, text string) {
	msg := &chat.Message{ID: "m-" + text, ChatID: "room", SenderID: userID, SenderName: name, Text: text}
	r.d.handleQuizMessage(context.Background(), MessageTypeFreeText, msg)
}

// said reports whether the bot sent a message built from key.
func (r *quizRoom) said(key string) bool {
	for _, sent := range r.frontend.Sent() {
		if slices.Contains(sent.Message.Keys(), key) {
			return true
		}
	}

	return false
}

func TestAQuizRoundHidesTheSong(t *testing.T) {
	room := newQuizRoom(t)

	assertHidden(t, room.lastPlaying())

	state := room.lastState()
	if !state.On || state.Round != 1 || state.Phase != QuizGuessing || state.MaskedID != "quiz-1" || state.HiddenID != rhapsody().ID {
		t.Errorf("quiz state %+v, want round 1 guessing behind quiz-1", state)
	}
	if state.Year != 0 {
		t.Error("the year was out before the reveal")
	}
	if !room.said("bot.quiz_on") || !room.said("bot.quiz_round") {
		t.Error("the room was not told the quiz and its round started")
	}
}

// assertHidden fails unless shown is only a round's stand-in.
func assertHidden(t *testing.T, shown *NowPlaying) {
	t.Helper()

	if shown.TrackID != "quiz-1" || shown.Title != "" || shown.Artist != "" || shown.Album != "" || shown.ArtworkURL != "" {
		t.Fatalf("shown %+v while the round is guessed, want only the stand-in", shown)
	}
	if shown.Duration != rhapsody().Duration {
		t.Error("the stand-in lost the song's length, which the progress bar needs")
	}
}

func TestTitleThenArtistFromOnePersonWins(t *testing.T) {
	room := newQuizRoom(t)

	room.guess("u-noah", "Noah", "bohemian rapsody?")
	if room.lastState().Phase != QuizGuessing {
		t.Fatal("the title alone won the round")
	}

	// Someone else's artist does not complete Noah's guess...
	room.guess("u-lena", "Lena", "queen")
	if room.lastState().Phase != QuizGuessing {
		t.Fatal("two people's halves won the round")
	}

	// ...his own does.
	room.guess("u-noah", "Noah", "it's Queen")

	assertNoahWon(t, room)
}

// assertNoahWon fails unless Noah's win is revealed, scored and announced.
func assertNoahWon(t *testing.T, room *quizRoom) {
	t.Helper()

	state := room.lastState()
	if state.Phase != QuizRevealed || state.WinnerID != "u-noah" || state.WinnerName != "Noah" || state.Year != 1975 {
		t.Fatalf("quiz state %+v, want Noah's win revealed with the year", state)
	}
	if !slices.Equal(state.Scores, []QuizScore{{UserID: "u-noah", Name: "Noah", Points: quizPointsWin}}) {
		t.Errorf("scores %+v, want Noah's %d points", state.Scores, quizPointsWin)
	}
	if shown := room.lastPlaying(); shown.TrackID != rhapsody().ID || shown.Title != "Bohemian Rhapsody" {
		t.Errorf("after the reveal the screen shows %+v, want the song", shown)
	}
	if !room.said("bot.quiz_winner") {
		t.Error("the winner was not announced")
	}
}

func TestTheYearEarnsABonusOnce(t *testing.T) {
	room := newQuizRoom(t)

	room.guess("u-lena", "Lena", "something from 1976")
	room.guess("u-noah", "Noah", "1975!")
	room.guess("u-noah", "Noah", "Bohemian Rhapsody by Queen")

	scores := room.lastState().Scores
	want := []QuizScore{
		{UserID: "u-noah", Name: "Noah", Points: quizPointsWin},
		{UserID: "u-lena", Name: "Lena", Points: quizPointsYear},
	}
	if !slices.Equal(scores, want) {
		t.Fatalf("scores %+v, want %+v", scores, want)
	}
	if state := room.lastState(); state.YearBy != "Lena" {
		t.Errorf("year bonus went to %q, want the first close guess", state.YearBy)
	}
}

func TestNobodyGettingItRevealsAndMovesOn(t *testing.T) {
	room := newQuizRoom(t)
	room.d.quiz.revealTail = 10 * time.Millisecond
	counter := &skipCounter{spotifyStub: room.spotify}
	room.d.spotify = counter

	room.d.revealQuiz(context.Background(), 1, "", "")

	if state := room.lastState(); state.Phase != QuizRevealed || state.WinnerID != "" {
		t.Fatalf("quiz state %+v, want revealed with no winner", state)
	}
	if !room.said("bot.quiz_nobody") {
		t.Error("the room was not told nobody got it")
	}

	deadline := time.Now().Add(2 * time.Second)
	for counter.count() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the next round never started after the reveal")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestTheGuessWindowRevealsByItself(t *testing.T) {
	room := newQuizRoom(t)
	room.d.quiz.guessWindow = 10 * time.Millisecond

	// A new song starts a round with the short window.
	next := rhapsody()
	next.ID, next.Title = "t-next", "Another One Bites the Dust"
	room.spotify.currentTrack = next
	room.d.publishNowPlaying(context.Background())

	deadline := time.Now().Add(2 * time.Second)
	for room.lastState().Phase != QuizRevealed || room.lastState().Round != 2 {
		if time.Now().After(deadline) {
			t.Fatalf("round 2 was never revealed: %+v", room.lastState())
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Round 1 ended unguessed when its song went, and said so.
	if !room.said("bot.quiz_nobody") {
		t.Error("the unguessed round 1 was not revealed when its song ended")
	}
}

func TestRequestsWaitForTheQuiz(t *testing.T) {
	room := newQuizRoom(t)

	link := &chat.Message{ID: "m-link", ChatID: "room", SenderID: "u-ben", SenderName: "Ben", Text: "https://open.spotify.com/track/x"}
	if !room.d.handleQuizMessage(context.Background(), MessageTypeSpotifyLink, link) {
		t.Fatal("a link during the quiz went on to be requested")
	}
	if !room.said("bot.quiz_requests_paused") {
		t.Error("the sender was not told requests wait")
	}

	if !room.d.handleQuizMessage(context.Background(), MessageTypeFreeText, link) {
		t.Error("free text during the quiz went on to be requested")
	}
}

func TestEndingTheQuizShowsTheSongAndTheScores(t *testing.T) {
	room := newQuizRoom(t)
	room.guess("u-noah", "Noah", "1975")

	room.d.endQuiz(context.Background())

	if room.d.QuizOn() {
		t.Fatal("the quiz is still on")
	}
	if shown := room.lastPlaying(); shown.Title != "Bohemian Rhapsody" {
		t.Errorf("after the quiz the screen shows %+v, want the song", shown)
	}
	if !room.said("bot.quiz_off") {
		t.Error("the closing leaderboard was not posted")
	}
	if room.d.handleQuizMessage(context.Background(), MessageTypeFreeText, &chat.Message{Text: "queen"}) {
		t.Error("after the quiz a message was still taken as a guess")
	}
}

func TestTheQueueHidesTheComingRounds(t *testing.T) {
	room := newQuizRoom(t)
	room.d.addToShadowQueue(track("next-round", 3), sourceAutodj, "")
	room.d.pending.add(track("waiting-request", 3), "Ben", "u-ben")

	var seen *QueueView
	room.d.SetQueueObserver(func(view *QueueView) { seen = view })
	room.d.publishQueue(context.Background())

	if seen == nil || len(seen.Committed) != 0 || len(seen.Pending) != 1 {
		t.Fatalf("queue %+v, want no coming rounds and the waiting request", seen)
	}
}

// skipCounter counts skips under a lock: the skip after a reveal runs on a
// timer's goroutine.
type skipCounter struct {
	*spotifyStub

	mu    sync.Mutex
	skips int
}

func (s *skipCounter) SkipCurrentTrack(_ context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.skips++

	return nil
}

func (s *skipCounter) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.skips
}

// guessAI judges every guess the same way.
type guessAI struct {
	LLMProvider

	verdict GuessVerdict
	err     error
	asked   int
}

func (g *guessAI) JudgeGuess(_ context.Context, _ *Track, _ string) (GuessVerdict, error) {
	g.asked++

	return g.verdict, g.err
}

func TestTheAIForgivesWhatTheMatchCannot(t *testing.T) {
	room := newQuizRoom(t)
	ai := &guessAI{verdict: GuessVerdict{Artist: true}}
	room.d.llm = ai

	got := room.d.judgeGuess(context.Background(), rhapsody(), "bohemian rhapsody, freddie mercury's band")
	if !got.Title || !got.Artist {
		t.Fatalf("verdict %+v, want the matched title and the AI's artist", got)
	}

	// Both found by the match: no AI asked.
	asked := ai.asked
	room.d.judgeGuess(context.Background(), rhapsody(), "bohemian rhapsody queen")
	if ai.asked != asked {
		t.Error("the AI was asked about a guess the match had settled")
	}

	// The AI unreachable: the match still judges.
	room.d.llm = &guessAI{err: errors.New("down")}
	if got := room.d.judgeGuess(context.Background(), rhapsody(), "queen?"); !got.Artist || got.Title {
		t.Errorf("without the AI got %+v, want the matched artist alone", got)
	}
}

func TestMatchingAGuess(t *testing.T) {
	song := &Track{Title: "Don't Stop Me Now - Remastered 2011", Artist: "Queen, David Bowie", Year: 1978}

	for guess, want := range map[string]GuessVerdict{
		"dont stop me now":             {Title: true},
		"Don't stoop me now!!":         {Title: true},
		"QUEEN":                        {Artist: true},
		"david bowi":                   {Artist: true},
		"don't stop me now queen 1979": {Title: true, Artist: true, Year: 1979},
		"stop":                         {},
		"I love this song":             {},
		// Another band: the match must not take it for Queen.
		"queens of the stone age": {},
	} {
		if got := matchGuess(song, guess); got != want {
			t.Errorf("%q: got %+v, want %+v", guess, got, want)
		}
	}

	the := &Track{Title: "The Final Countdown", Artist: "Europe"}
	if got := matchGuess(the, "final countdown"); !got.Title {
		t.Error("a title without its leading \"the\" did not count")
	}
	short := &Track{Title: "Go", Artist: "U2"}
	if got := matchGuess(short, "let's go somewhere"); got.Title {
		t.Error("a two-letter title was found inside ordinary words")
	}
}

func TestYearsCloseEnough(t *testing.T) {
	if !yearClose(1976, 1975) || !yearClose(1974, 1975) || yearClose(1977, 1975) || yearClose(1975, 0) || yearClose(0, 1975) {
		t.Error("the year slack is not one year either way")
	}
}
