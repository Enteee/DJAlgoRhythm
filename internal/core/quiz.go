package core

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/i18n"
)

// The song quiz. While it is on (RoomSettings.SongQuiz), the AI DJ picks
// every song and nobody can see which one plays: frontends get a masked
// now-playing (quizDisplay) until the round is revealed. The room guesses in
// the chat (quiz_judge.go); whoever names title and artist first wins the
// round, a year within one earns a bonus point, and after the reveal the song
// plays a little longer before the next round.
//
// A round is the playing track: a new track while the quiz is on starts one
// (quizTrackChanged, from the now-playing poll), so a skip, the song ending
// or Spotify moving on all lead into the next round the same way.

const (
	// QuizGuessing is a round whose song is hidden and guessed.
	QuizGuessing = "guessing"
	// QuizRevealed is a round whose song is shown, playing out its tail.
	QuizRevealed = "revealed"

	// quizPointsWin is what naming title and artist first is worth, and
	// quizPointsYear the year bonus.
	quizPointsWin  = 2
	quizPointsYear = 1
	// quizYearSlack is how far off a year may be and still count.
	quizYearSlack = 1
	// defaultQuizGuessWindow is how long the room has before the song is
	// revealed anyway, and defaultQuizRevealTail how long it plays after.
	defaultQuizGuessWindow = 90 * time.Second
	defaultQuizRevealTail  = 20 * time.Second
	// quizMaskPrefix starts the stand-in track ID frontends see while a
	// round is guessed.
	quizMaskPrefix = "quiz-"
	// quizLeaderboardLines is how many places the closing message lists.
	quizLeaderboardLines = 5
)

// QuizScore is one person's points for the night.
type QuizScore struct {
	UserID string
	Name   string
	Points int
}

// QuizState is what frontends show of the quiz.
type QuizState struct {
	On    bool
	Round int
	// Phase is QuizGuessing or QuizRevealed, "" before the first round.
	Phase string
	// MaskedID stands in for the playing track while it is guessed, and
	// HiddenID is the track it hides. HiddenID is for the frontend's own
	// masking (the playback position names the track too) and never for
	// clients.
	MaskedID string
	HiddenID string
	// GuessEndsAt is when the song is revealed anyway; SkipAt when the next
	// round starts after a reveal (zero when it will not be skipped).
	GuessEndsAt time.Time
	SkipAt      time.Time
	// Year is the round's release year, once revealed (0 when unknown).
	Year int
	// WinnerID and WinnerName name who got the round; YearByID and YearBy
	// who earned the year bonus.
	WinnerID   string
	WinnerName string
	YearByID   string
	YearBy     string
	// Scores are the night's points, highest first.
	Scores []QuizScore
}

// quizParts is what one person has named so far in a round.
type quizParts struct {
	title, artist bool
}

// quizState is the quiz's running state.
type quizState struct {
	mu       sync.Mutex
	observer func(*QuizState)

	on    bool
	round int
	phase string
	// track is the round's song.
	track       *Track
	found       map[string]quizParts
	guessEndsAt time.Time
	skipAt      time.Time
	winnerID    string
	winnerName  string
	yearByID    string
	yearBy      string
	scores      map[string]*QuizScore
	// timer reveals at the deadline or skips after the tail; replaced at
	// every phase change.
	timer *time.Timer

	// guessWindow and revealTail override the defaults in tests.
	guessWindow time.Duration
	revealTail  time.Duration
}

// SetQuizObserver registers a callback told every change to the quiz, and
// called once at once so the frontend starts in step.
func (d *Dispatcher) SetQuizObserver(observer func(*QuizState)) {
	d.quiz.mu.Lock()
	d.quiz.observer = observer
	state := d.quizSnapshotLocked()
	d.quiz.mu.Unlock()

	if observer != nil {
		observer(&state)
	}
}

// QuizOn reports whether the song quiz is running.
func (d *Dispatcher) QuizOn() bool {
	d.quiz.mu.Lock()
	defer d.quiz.mu.Unlock()

	return d.quiz.on
}

// switchQuiz starts or ends the quiz, from a settings change.
func (d *Dispatcher) switchQuiz(ctx context.Context, on bool) {
	if on {
		d.startQuiz(ctx)

		return
	}

	d.endQuiz(ctx)
}

// startQuiz begins the quiz. What plays now was visible, so it is skipped:
// the first round is the next song, which the AI DJ picks (quizPush).
func (d *Dispatcher) startQuiz(ctx context.Context) {
	d.quiz.mu.Lock()
	if d.quiz.on {
		d.quiz.mu.Unlock()

		return
	}
	d.quiz.on = true
	d.quiz.round = 0
	d.quiz.phase = ""
	d.quiz.track = nil
	d.quiz.scores = map[string]*QuizScore{}
	d.quiz.mu.Unlock()

	d.logger.Info("Song quiz started")
	d.announceRoom(ctx, i18n.T("bot.quiz_on"))
	d.publishQuiz()

	if _, err := d.spotify.GetCurrentTrackID(ctx); err == nil {
		go func() {
			if err := d.SkipCurrentTrack(context.WithoutCancel(ctx)); err != nil {
				d.logger.Warn("Could not skip into the quiz's first round", zap.Error(err))
			}
		}()
	}
}

// endQuiz ends the quiz: a round being guessed is revealed (and plays on),
// the night's scores are announced and forgotten, and requests play again.
func (d *Dispatcher) endQuiz(ctx context.Context) {
	d.quiz.mu.Lock()
	if !d.quiz.on {
		d.quiz.mu.Unlock()

		return
	}
	guessing := d.quiz.phase == QuizGuessing
	d.stopQuizTimerLocked()
	d.quiz.on = false
	d.quiz.phase = ""
	d.quiz.track = nil
	scores := d.sortedScoresLocked()
	d.quiz.scores = nil
	d.quiz.mu.Unlock()

	d.logger.Info("Song quiz ended")
	if guessing {
		d.republishNowPlaying()
	}
	d.announceRoom(ctx, quizClosing(scores))
	d.publishQuiz()
	d.wakeQueueManager("song quiz ended")
}

// quizClosing is the message that ends the quiz, with its leaderboard.
func quizClosing(scores []QuizScore) i18n.Text {
	if len(scores) == 0 {
		return i18n.T("bot.quiz_off_empty")
	}

	lines := make([]i18n.Text, 0, quizLeaderboardLines)
	for i := range min(len(scores), quizLeaderboardLines) {
		lines = append(lines, i18n.T("format.quiz_place", i+1, escapeMarkup(scores[i].Name), scores[i].Points))
	}

	return i18n.T("bot.quiz_off", i18n.Concat(lines...))
}

// quizTrackChanged starts a round when a new song plays during the quiz,
// revealing the round before it first if nobody got that one. It runs on
// every now-playing reading, before the reading is shown.
func (d *Dispatcher) quizTrackChanged(ctx context.Context, playing *NowPlaying) {
	d.quiz.mu.Lock()
	if !d.quiz.on || playing == nil || (d.quiz.track != nil && d.quiz.track.ID == playing.TrackID) {
		d.quiz.mu.Unlock()

		return
	}

	previous, unguessed := d.quiz.track, d.quiz.phase == QuizGuessing
	d.stopQuizTimerLocked()

	d.quiz.round++
	d.quiz.phase = QuizGuessing
	d.quiz.track = &Track{
		ID: playing.TrackID, Title: playing.Title, Artist: playing.Artist,
		Album: playing.Album, Year: playing.Year, URL: spotifyTrackPrefix + playing.TrackID,
	}
	d.quiz.found = map[string]quizParts{}
	d.quiz.winnerID, d.quiz.winnerName, d.quiz.yearByID, d.quiz.yearBy = "", "", "", ""
	d.quiz.guessEndsAt = time.Now().Add(d.quizGuessWindow())
	d.quiz.skipAt = time.Time{}
	round := d.quiz.round
	d.quiz.timer = time.AfterFunc(d.quizGuessWindow(), func() {
		d.revealQuiz(context.WithoutCancel(ctx), round, "", "")
	})
	d.quiz.mu.Unlock()

	if previous != nil && unguessed {
		// The song ended (or someone skipped it) before anybody got it.
		d.announceRoom(ctx, d.quizRevealText(previous, "", "", ""))
	}

	d.logger.Info("Song quiz round", zap.Int("round", round), zap.String("trackID", playing.TrackID))
	d.announceRoom(ctx, i18n.T("bot.quiz_round", round))
	d.publishQuiz()
}

// revealQuiz ends round's guessing: winnerID and winnerName name who got it,
// both empty when the time ran out. The song plays on for the tail, then the
// next round starts.
func (d *Dispatcher) revealQuiz(ctx context.Context, round int, winnerID, winnerName string) {
	d.quiz.mu.Lock()
	if !d.quiz.on || d.quiz.round != round || d.quiz.phase != QuizGuessing {
		d.quiz.mu.Unlock()

		return
	}

	d.stopQuizTimerLocked()
	d.quiz.phase = QuizRevealed
	if winnerID != "" {
		d.quiz.winnerID, d.quiz.winnerName = winnerID, winnerName
	}
	tail := d.quizRevealTail()
	d.quiz.skipAt = time.Now().Add(tail)
	d.quiz.timer = time.AfterFunc(tail, func() { d.skipAfterReveal(context.WithoutCancel(ctx), round) })
	track := d.quiz.track
	name, yearBy := d.quiz.winnerName, d.quiz.yearBy
	d.quiz.mu.Unlock()

	d.logger.Info("Song quiz round revealed", zap.Int("round", round), zap.String("winner", name))
	d.republishNowPlaying()
	d.publishQuiz()
	d.announceRoom(ctx, d.quizRevealText(track, winnerID, name, yearBy))
}

// quizRevealText names the song, and who got it and who knew the year.
func (d *Dispatcher) quizRevealText(track *Track, winnerID, winnerName, yearBy string) i18n.Text {
	d.announceArtwork(track)
	artist, title := d.trackNames(track)
	year := any("?")
	if track.Year > 0 {
		year = track.Year
	}

	text := i18n.T("bot.quiz_nobody", artist, title, trackLinkTarget(track), year)
	if winnerID != "" {
		text = i18n.T("bot.quiz_winner", escapeMarkup(winnerName), artist, title, trackLinkTarget(track), year, quizPointsWin)
	}

	if yearBy != "" {
		text = i18n.Concat(text, i18n.T("bot.quiz_year_bonus", escapeMarkup(yearBy), quizPointsYear))
	}

	return text
}

// skipAfterReveal starts the next round once the tail has played, unless the
// song already moved on or the quiz ended.
func (d *Dispatcher) skipAfterReveal(ctx context.Context, round int) {
	d.quiz.mu.Lock()
	due := d.quiz.on && d.quiz.round == round && d.quiz.phase == QuizRevealed
	d.quiz.mu.Unlock()

	if !due {
		return
	}

	if err := d.SkipCurrentTrack(ctx); err != nil {
		d.logger.Warn("Could not skip to the quiz's next round", zap.Error(err))
	}
}

// handleQuizMessage takes a chat message while the quiz is on, and reports
// whether it did: then nothing is requested. A guess is judged while a round
// is guessed; a link is refused, since requests wait for the quiz to end;
// anything else is just chat.
func (d *Dispatcher) handleQuizMessage(ctx context.Context, msgType MessageType, msg *chat.Message) bool {
	d.quiz.mu.Lock()
	on, guessing, round, track := d.quiz.on, d.quiz.phase == QuizGuessing, d.quiz.round, d.quiz.track
	d.quiz.mu.Unlock()

	if !on {
		return false
	}

	if msgType != MessageTypeFreeText {
		d.replyQuizRequestsPaused(ctx, msg)

		return true
	}

	if guessing && track != nil {
		d.judgeQuizGuess(ctx, round, track, msg)
	}

	return true
}

// replyQuizRequestsPaused tells someone who sent a link that requests wait.
func (d *Dispatcher) replyQuizRequestsPaused(ctx context.Context, msg *chat.Message) {
	if _, err := d.frontend.SendText(ctx, msg.ChatID, msg.ID, i18n.T("bot.quiz_requests_paused")); err != nil {
		d.logger.Debug("Could not say requests wait for the quiz", zap.Error(err))
	}
}

// judgeQuizGuess judges one message against round's song and scores it.
func (d *Dispatcher) judgeQuizGuess(ctx context.Context, round int, track *Track, msg *chat.Message) {
	verdict := d.judgeGuess(ctx, track, msg.Text)
	if !verdict.Title && !verdict.Artist && verdict.Year == 0 {
		return
	}

	hit, won, year := d.scoreQuizGuess(round, track, msg, verdict)

	if hit || year {
		if err := d.frontend.React(ctx, msg.ChatID, msg.ID, "🎯"); err != nil {
			d.logger.Debug("Could not mark a quiz hit", zap.Error(err))
		}
	}

	if won {
		d.revealQuiz(ctx, round, msg.SenderID, msg.SenderName)
	} else if year {
		d.publishQuiz()
	}
}

// scoreQuizGuess records what a guess got right in round: hit when it named
// a part this person had not yet, won when they now have both, year when it
// took the year bonus.
func (d *Dispatcher) scoreQuizGuess(round int, track *Track, msg *chat.Message, verdict GuessVerdict) (
	hit, won, year bool,
) {
	d.quiz.mu.Lock()
	defer d.quiz.mu.Unlock()

	if !d.quiz.on || d.quiz.round != round || d.quiz.phase != QuizGuessing {
		return false, false, false
	}

	hit, won = d.takePartsLocked(msg, verdict)
	year = d.takeYearLocked(msg, verdict.Year, track.Year)

	return hit, won, year
}

// takePartsLocked records the parts a guess named for its sender: hit when
// one is new, won (and the points) when they now have both. Callers hold
// quiz.mu.
func (d *Dispatcher) takePartsLocked(msg *chat.Message, verdict GuessVerdict) (hit, won bool) {
	parts := d.quiz.found[msg.SenderID]
	hit = (verdict.Title && !parts.title) || (verdict.Artist && !parts.artist)
	parts.title = parts.title || verdict.Title
	parts.artist = parts.artist || verdict.Artist
	d.quiz.found[msg.SenderID] = parts

	if parts.title && parts.artist {
		d.addQuizPointsLocked(msg.SenderID, msg.SenderName, quizPointsWin)

		return hit, true
	}

	return hit, false
}

// takeYearLocked gives the year bonus to the first close guess. Callers
// hold quiz.mu.
func (d *Dispatcher) takeYearLocked(msg *chat.Message, guessed, actual int) bool {
	if d.quiz.yearByID != "" || !yearClose(guessed, actual) {
		return false
	}

	d.quiz.yearByID, d.quiz.yearBy = msg.SenderID, msg.SenderName
	d.addQuizPointsLocked(msg.SenderID, msg.SenderName, quizPointsYear)

	return true
}

// yearClose reports whether a guessed year is within the slack of the real
// one; never for an unknown year.
func yearClose(guess, actual int) bool {
	if guess == 0 || actual == 0 {
		return false
	}

	diff := guess - actual
	if diff < 0 {
		diff = -diff
	}

	return diff <= quizYearSlack
}

// addQuizPointsLocked adds points to someone's score. Callers hold quiz.mu.
func (d *Dispatcher) addQuizPointsLocked(userID, name string, points int) {
	score := d.quiz.scores[userID]
	if score == nil {
		score = &QuizScore{UserID: userID}
		d.quiz.scores[userID] = score
	}

	score.Name = name
	score.Points += points
}

// sortedScoresLocked is the night's scores, highest first, ties by name.
// Callers hold quiz.mu.
func (d *Dispatcher) sortedScoresLocked() []QuizScore {
	scores := make([]QuizScore, 0, len(d.quiz.scores))
	for _, score := range d.quiz.scores {
		scores = append(scores, *score)
	}

	slices.SortFunc(scores, func(a, b QuizScore) int {
		if a.Points != b.Points {
			return b.Points - a.Points
		}

		return strings.Compare(a.Name, b.Name)
	})

	return scores
}

// quizDisplay is what frontends may see of playing: the song itself, or a
// stand-in while its round is guessed.
func (d *Dispatcher) quizDisplay(playing *NowPlaying) *NowPlaying {
	if playing == nil {
		return nil
	}

	d.quiz.mu.Lock()
	defer d.quiz.mu.Unlock()

	if !d.quiz.on || d.quiz.phase != QuizGuessing || d.quiz.track == nil || d.quiz.track.ID != playing.TrackID {
		return playing
	}

	return &NowPlaying{TrackID: quizMask(d.quiz.round), Duration: playing.Duration}
}

// quizMask is the stand-in track ID for round.
func quizMask(round int) string {
	return fmt.Sprintf("%s%d", quizMaskPrefix, round)
}

// republishNowPlaying shows the playing song as it now may be seen, after a
// reveal or the quiz's end.
func (d *Dispatcher) republishNowPlaying() {
	d.nowPlaying.mu.RLock()
	current := d.nowPlaying.current
	observer := d.nowPlaying.observer
	d.nowPlaying.mu.RUnlock()

	if observer != nil && current != nil {
		observer(d.quizDisplay(current))
	}
}

// publishQuiz tells the observer how the quiz stands.
func (d *Dispatcher) publishQuiz() {
	d.quiz.mu.Lock()
	observer := d.quiz.observer
	state := d.quizSnapshotLocked()
	d.quiz.mu.Unlock()

	if observer != nil {
		observer(&state)
	}
}

// quizSnapshotLocked is the quiz as frontends see it. Callers hold quiz.mu.
func (d *Dispatcher) quizSnapshotLocked() QuizState {
	state := QuizState{
		On: d.quiz.on, Round: d.quiz.round, Phase: d.quiz.phase,
		GuessEndsAt: d.quiz.guessEndsAt, SkipAt: d.quiz.skipAt,
		WinnerID: d.quiz.winnerID, WinnerName: d.quiz.winnerName,
		YearByID: d.quiz.yearByID, YearBy: d.quiz.yearBy,
		Scores: d.sortedScoresLocked(),
	}

	if d.quiz.track != nil {
		state.HiddenID = d.quiz.track.ID
		if d.quiz.phase == QuizGuessing {
			state.MaskedID = quizMask(d.quiz.round)
		} else {
			state.Year = d.quiz.track.Year
		}
	}

	return state
}

// stopQuizTimerLocked stops the pending reveal or skip. Callers hold quiz.mu.
func (d *Dispatcher) stopQuizTimerLocked() {
	if d.quiz.timer != nil {
		d.quiz.timer.Stop()
		d.quiz.timer = nil
	}
}

// quizGuessWindow and quizRevealTail are the round's timings.
func (d *Dispatcher) quizGuessWindow() time.Duration {
	if d.quiz.guessWindow > 0 {
		return d.quiz.guessWindow
	}

	return defaultQuizGuessWindow
}

func (d *Dispatcher) quizRevealTail() time.Duration {
	if d.quiz.revealTail > 0 {
		return d.quiz.revealTail
	}

	return defaultQuizRevealTail
}

// announceRoom posts a bot message to the room.
func (d *Dispatcher) announceRoom(ctx context.Context, text i18n.Text) {
	if d.frontend == nil {
		return
	}

	groupID := d.roomID()
	if groupID == "" {
		return
	}

	if _, err := d.frontend.SendText(ctx, groupID, "", text); err != nil {
		d.logger.Warn("Failed to post to the room", zap.Error(err))
	}
}
