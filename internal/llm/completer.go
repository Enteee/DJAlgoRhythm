package llm

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"

	"go.uber.org/zap"

	"djalgorhythm/internal/core"
)

// callKind names the nine questions the bot ever asks.
//
// The kind crosses the seam instead of a temperature and a token budget,
// because those do not mean the same thing to every backend and one of them
// is not accepted at all: from API version 2026-10-21 Anthropic returns 400
// for any request carrying temperature, at any value, on every model. A
// shared struct with a temperature in it compiles, passes every test against
// a fake, and fails only in production.
//
// A switch rather than a map, so the exhaustive linter makes a tenth
// question impossible to add without tuning it in every backend.
type callKind uint8

const (
	callChatter callKind = iota
	callPriority
	callHelp
	callMood
	callRanking
	callExtraction
	callCrewName
	callStyleCheck
	callStyleName
	callGuess
)

// callNames are the calls' names for logs, in callKind order. A table rather
// than a switch: naming needs no exhaustiveness, and a test checks every
// kind has a name of its own.
var callNames = [...]string{
	callChatter:    "chatter detection",
	callPriority:   "priority detection",
	callHelp:       "help detection",
	callMood:       "track mood",
	callRanking:    "track ranking",
	callExtraction: "song extraction",
	callCrewName:   "crew name",
	callStyleCheck: "style check",
	callStyleName:  "style name",
	callGuess:      "quiz guess",
}

// String names the call for logs.
func (k callKind) String() string {
	if int(k) < len(callNames) {
		return callNames[k]
	}

	return "unknown"
}

// completion is one question put to a model.
type completion struct {
	kind callKind
	// system is the instruction; user is what the room actually said.
	system string
	user   string
}

// completer is the whole of what a backend has to do: answer a question with
// text.
//
// Everything above this line — the prompts, the parsing, the fallbacks — is
// the same whichever model answers, so it lives in one place and each backend
// implements only the part that genuinely differs. Two copies of seven methods
// would be two sets of behavior pretending to be one, and the difference
// would surface as "the bot acts strangely since I switched providers".
type completer interface {
	complete(ctx context.Context, req completion) (string, error)
	// model is the model actually in use, resolved default and all. Logged on
	// every call and named by the startup probe, because a wrong model is the
	// failure that looks like no failure.
	model() string
	// provider names the backend, for the same reason.
	provider() string
}

// chatClient answers the dispatcher's seven questions through any completer.
type chatClient struct {
	llm    completer
	logger *zap.Logger
}

// newChatClient wires a backend up to the shared behavior.
func newChatClient(llm completer, logger *zap.Logger) *chatClient {
	return &chatClient{llm: llm, logger: logger}
}

// ask puts one question to the model and returns the trimmed reply.
func (c *chatClient) ask(ctx context.Context, req completion) (string, error) {
	c.logger.Debug("Asking the model",
		zap.Stringer("what", req.kind),
		zap.String("provider", c.llm.provider()),
		zap.String("model", c.llm.model()))

	reply, err := c.llm.complete(ctx, req)
	if err != nil {
		// Logged with the resolved model rather than the configured one. The
		// configured one is usually empty, and a log line reading `"model": ""`
		// is how a retired default went unnoticed through every single call.
		c.logger.Error("The model could not be reached",
			zap.Stringer("what", req.kind),
			zap.String("provider", c.llm.provider()),
			zap.String("model", c.llm.model()),
			zap.Error(err))

		return "", err
	}

	return strings.TrimSpace(reply), nil
}

// classifierAnswer is how all four classifier prompts reply.
//
// One shape rather than four near-identical ones, because they differ only
// in what they call the verdict and each prompt fills in exactly the field it
// was asked about. Separate structs meant methods that read identically,
// which the duplication linter noticed and which the old code answered with
// suppressions.
type classifierAnswer struct {
	IsNotMusicRequest bool `json:"is_not_music_request"`
	IsPriorityRequest bool `json:"is_priority_request"`
	IsHelpRequest     bool `json:"is_help_request"`
	// MatchesAvoidedStyle and Style answer the style check: whether the song
	// falls under one of the avoided styles, and which.
	MatchesAvoidedStyle bool    `json:"matches_avoided_style"`
	Style               string  `json:"style,omitempty"`
	Confidence          float64 `json:"confidence"`
	Reasoning           string  `json:"reasoning,omitempty"`
	// TitleCorrect, ArtistCorrect and Year answer the song quiz judge.
	TitleCorrect  bool `json:"title_correct"`
	ArtistCorrect bool `json:"artist_correct"`
	Year          int  `json:"year"`
}

// classify asks a yes/no question whose answer comes back as a JSON object.
func (c *chatClient) classify(ctx context.Context, kind callKind, system, text string) (classifierAnswer, error) {
	var answer classifierAnswer

	if strings.TrimSpace(text) == "" {
		return answer, errors.New("empty text provided")
	}

	reply, err := c.ask(ctx, completion{kind: kind, system: system, user: text})
	if err != nil {
		return answer, err
	}

	if err := decodeJSONReply(reply, &answer); err != nil {
		c.logger.Error("Could not read the model's answer",
			zap.Stringer("what", kind),
			zap.String("reply", reply),
			zap.Error(err))

		return answer, fmt.Errorf("failed to parse the model's reply: %w", err)
	}

	c.logger.Debug("Classified",
		zap.Stringer("what", kind),
		zap.Float64("confidence", answer.Confidence),
		zap.String("reasoning", answer.Reasoning))

	return answer, nil
}

// IsNotMusicRequest reports whether a message is conversation rather than a
// request.
func (c *chatClient) IsNotMusicRequest(ctx context.Context, text string) (bool, error) {
	answer, err := c.classify(ctx, callChatter, buildChatterDetectionPrompt(), text)
	if err != nil {
		// An empty message is chatter and nothing else. Any other unanswerable
		// question lets the message through, because discarding a real request is
		// worse than processing a greeting.
		return strings.TrimSpace(text) == "", err
	}

	return answer.IsNotMusicRequest, nil
}

// IsPriorityRequest reports whether an administrator asked for a song now.
func (c *chatClient) IsPriorityRequest(ctx context.Context, text string) (bool, error) {
	answer, err := c.classify(ctx, callPriority, buildPriorityDetectionPrompt(), text)
	if err != nil {
		return false, err
	}

	return answer.IsPriorityRequest, nil
}

// IsHelpRequest reports whether somebody asked how the bot works.
func (c *chatClient) IsHelpRequest(ctx context.Context, text string) (bool, error) {
	answer, err := c.classify(ctx, callHelp, buildHelpRequestPrompt(), text)
	if err != nil {
		return false, err
	}

	return answer.IsHelpRequest, nil
}

// MatchesAvoidedStyle reports which of the avoided styles a song falls
// under, or "" for none. With no styles it asks nothing. Like the other
// classifiers it answers no when it cannot tell: a failing AI lets songs
// through rather than keeping the room quiet. A style the model names that
// is not on the list counts as the first one, since it said yes.
func (c *chatClient) MatchesAvoidedStyle(ctx context.Context, track *core.Track, styles []string) (string, error) {
	if track == nil || len(styles) == 0 {
		return "", nil
	}

	question := fmt.Sprintf("Song: %s by %s\nAvoided styles:\n- %s",
		track.Title, track.Artist, strings.Join(styles, "\n- "))

	answer, err := c.classify(ctx, callStyleCheck, buildStyleCheckPrompt(), question)
	if err != nil || !answer.MatchesAvoidedStyle {
		return "", err
	}

	for _, style := range styles {
		if strings.EqualFold(strings.TrimSpace(answer.Style), style) {
			return style, nil
		}
	}

	return styles[0], nil
}

// JudgeGuess reports which parts of the playing song a song quiz guess
// names: the title, an artist, and the year it says. Leniently, since people
// type fast and from memory. The zero verdict when it cannot tell: the quiz
// then goes by its own matching alone.
func (c *chatClient) JudgeGuess(ctx context.Context, track *core.Track, guess string) (core.GuessVerdict, error) {
	if track == nil {
		return core.GuessVerdict{}, errors.New("no song to judge the guess against")
	}

	question := fmt.Sprintf("Song: %s\nArtist: %s\nGuess: %s", track.Title, track.Artist, guess)

	answer, err := c.classify(ctx, callGuess, buildGuessJudgePrompt(), question)
	if err != nil {
		return core.GuessVerdict{}, err
	}

	return core.GuessVerdict{Title: answer.TitleCorrect, Artist: answer.ArtistCorrect, Year: answer.Year}, nil
}

// NameTrackStyle names a song's style in a few lowercase words, for the
// room's avoid list. No fallback: without a name only the artist is blocked.
func (c *chatClient) NameTrackStyle(ctx context.Context, track *core.Track, genres, known []string) (string, error) {
	if track == nil {
		return "", errors.New("no song to name the style of")
	}

	song := fmt.Sprintf("%s by %s", track.Title, track.Artist)
	if track.Album != "" {
		song += ", from the album " + track.Album
	}

	if track.Year > 0 {
		song += fmt.Sprintf(" (%d)", track.Year)
	}

	// Spotify's genres are the ground truth the model is told to trust: from
	// a title and a name alone it guessed "afrobeats party pop" for a German
	// apres-ski song.
	if len(genres) > 0 {
		song += "\nSpotify files the artist under: " + strings.Join(genres, ", ")
	} else {
		song += "\nSpotify has no genres for the artist."
	}

	if len(known) > 0 {
		song += "\nStyles already on the list:\n- " + strings.Join(known, "\n- ")
	}

	reply, err := c.ask(ctx, completion{kind: callStyleName, system: buildStyleNamePrompt(), user: song})
	if err != nil {
		return "", err
	}

	return styleFrom(reply)
}

// maxStyleWords is the most words a style may have: a model that says more
// is explaining, not naming.
const maxStyleWords = 4

// unknownStyle is what the prompt asks for when the model does not know.
const unknownStyle = "unknown"

// styleFrom reads a style out of a reply: its first line, without quotes or
// a final full stop, lowercase, one to maxStyleWords words. Anything else
// (an apology, an explanation, "unknown") is no style at all, rather than a
// sentence on the room's avoid list.
func styleFrom(reply string) (string, error) {
	line, _, _ := strings.Cut(strings.TrimSpace(reply), "\n")
	style := strings.ToLower(strings.Trim(strings.TrimSpace(line), "\"'“”‘’«»`*."))
	words := strings.Fields(style)

	switch {
	case len(words) == 0 || style == unknownStyle:
		return "", errors.New("the model gave no style")
	case len(words) > maxStyleWords:
		return "", fmt.Errorf("the model gave no style, but %q", line)
	default:
		return strings.Join(words, " "), nil
	}
}

// GenerateTrackMood describes what the room has been playing, as a search
// phrase for finding more of it.
//
// It never returns an error. Every failure yields the fallback phrase, because
// the caller uses this to keep music coming and a missing mood is a reason to
// pick something generic, not a reason to stop.
func (c *chatClient) GenerateTrackMood(ctx context.Context, tracks []core.Track) (string, error) {
	return c.GenerateTrackMoodToward(ctx, tracks, "", nil)
}

// GenerateTrackMoodToward is GenerateTrackMood steered toward the room's
// mood: the phrase continues from the songs but leans the way guidance says,
// so a new mood drifts in over a song or two instead of jumping. Empty
// guidance steers nowhere. avoid is the recent phrases, which the model is
// told not to reuse: each phrase follows from songs the last one found, and
// left alone it settled on one ("cozy festive pop sing-alongs") for a night.
func (c *chatClient) GenerateTrackMoodToward(
	ctx context.Context, tracks []core.Track, guidance string, avoid []string,
) (string, error) {
	if len(tracks) == 0 {
		return fallbackSearchQuery, nil
	}

	reply, err := c.ask(ctx, completion{
		kind:   callMood,
		system: buildTrackMoodPrompt(),
		user:   describeTracksForMood(tracks) + steerTowards(guidance) + awayFrom(avoid),
	})
	if err != nil || reply == "" {
		c.logger.Warn("No mood to go on, searching for something generic instead",
			zap.String("fallback", fallbackSearchQuery),
			zap.Error(err))

		return fallbackSearchQuery, nil
	}

	c.logger.Debug("Track mood generation completed",
		zap.String("mood", reply),
		zap.Int("tracks", len(tracks)))

	return reply, nil
}

// steerTowards is the mood prompt's last paragraph when the room has a mood.
func steerTowards(guidance string) string {
	if guidance == "" {
		return ""
	}

	return "\nThe host has set the room's mood: " + guidance + ".\n" +
		"Describe a direction that continues from these songs but moves toward that mood.\n"
}

// awayFrom is the mood prompt's paragraph naming the recent phrases.
func awayFrom(avoid []string) string {
	if len(avoid) == 0 {
		return ""
	}

	return "\nDo not reuse or closely rephrase any of these recent searches: " +
		strings.Join(avoid, "; ") + ". Find a different angle.\n"
}

// describeTracksForMood lists tracks for the mood prompt, in a shuffled order.
//
// Shuffled because the model weights what it reads first, and the caller hands
// these over in playlist order — without this, the mood would describe the top
// of the playlist rather than the room.
func describeTracksForMood(tracks []core.Track) string {
	shuffled := make([]core.Track, len(tracks))
	copy(shuffled, tracks)

	// Shuffling only de-biases the order tracks appear in the prompt; it carries
	// no security weight, so math/rand is the right tool here.
	// #nosec G404 -- de-biases prompt order only, no security weight.
	rand.Shuffle(len(shuffled), func(i, j int) {
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	})

	var out strings.Builder

	out.WriteString("Based on all these songs:\n")

	for i := range shuffled {
		fmt.Fprintf(&out, "- %s by %s", shuffled[i].Title, shuffled[i].Artist)

		if shuffled[i].Album != "" {
			fmt.Fprintf(&out, " (from %s)", shuffled[i].Album)
		}

		out.WriteString("\n")
	}

	return out.String()
}

// RankTracks orders search results by how well they match what was asked for.
//
// It returns no error: a ranking we could not get is not a reason to drop the
// results, only a reason to keep Spotify's own order.
func (c *chatClient) RankTracks(ctx context.Context, searchQuery string, tracks []core.Track) []core.Track {
	if len(tracks) <= 1 {
		// Nothing to order.
		return tracks
	}

	reply, err := c.ask(ctx, completion{
		kind:   callRanking,
		system: rankingSystemPrompt,
		user:   buildRankingRequest(searchQuery, tracks),
	})
	if err != nil || reply == "" {
		c.logger.Warn("Could not rank the results, using the order they came in",
			zap.String("searchQuery", searchQuery))

		return tracks
	}

	ranked := parseTrackRanking(reply, tracks, c.logger)

	c.logger.Info("Ranked tracks",
		zap.String("searchQuery", searchQuery),
		zap.Int("originalCount", len(tracks)),
		zap.Int("rankedCount", len(ranked)),
		zap.String("ranking", reply))

	return ranked
}

// rankingSystemPrompt is inline rather than in prompts.go because, unlike the
// five there, it is one line and inseparable from the request built below it.
const rankingSystemPrompt = "You are a music expert helping to rank tracks by relevance to a search query."

// buildRankingRequest numbers the candidates for the model to reorder.
func buildRankingRequest(searchQuery string, tracks []core.Track) string {
	var out strings.Builder

	fmt.Fprintf(&out, "You are a music expert. Given the search query %q, rank these tracks by "+
		"how well they match the search intent.\n\nTracks to rank:\n", searchQuery)

	for i := range tracks {
		fmt.Fprintf(&out, "%d. %s by %s", i+1, tracks[i].Title, tracks[i].Artist)

		if tracks[i].Album != "" {
			fmt.Fprintf(&out, " (from %s)", tracks[i].Album)
		}

		out.WriteString("\n")
	}

	fmt.Fprintf(&out, "\nRespond with only the track numbers in order of best match first "+
		"(e.g., \"3,1,5,2,4\"). Consider genre, mood, tempo, and lyrical themes that would "+
		"match the search query %q.", searchQuery)

	return out.String()
}

// ExtractSongQuery turns "play that Queen song about the bike" into something
// worth searching for.
//
// A failure falls back to the raw text, which Spotify's own search often copes
// with perfectly well.
func (c *chatClient) ExtractSongQuery(ctx context.Context, userText string) (string, error) {
	if strings.TrimSpace(userText) == "" {
		return "", errors.New("empty text provided")
	}

	reply, err := c.ask(ctx, completion{
		kind:   callExtraction,
		system: buildSongExtractionPrompt(),
		user:   userText,
	})
	if err != nil || reply == "" {
		c.logger.Warn("Could not tidy the request, searching for it as written",
			zap.String("fallback", userText),
			zap.Error(err))

		return userText, nil
	}

	c.logger.Debug("Song extraction completed",
		zap.String("original_text", userText),
		zap.String("extracted_query", reply))

	return reply, nil
}

// maxCrewNameLength caps a crew name so it fits on the big screen.
const maxCrewNameLength = 32

// NameCrew gives a group of guests a short name from the songs they share.
// The names in avoid are taken (on the wall, or the crew's former ones), and
// the model is told so: without it, it kept answering with the prompt's own
// examples and renamed crews got their old names back.
//
// Unlike the other calls this one has no fallback: an unnamed crew is simply
// shown without a label, or keeps the name it had, which is what the error
// tells the caller to do. A reply that is one of the avoided names is such
// an error too.
func (c *chatClient) NameCrew(ctx context.Context, tracks []core.Track, avoid []string) (string, error) {
	if len(tracks) == 0 {
		return "", errors.New("no songs to name a crew after")
	}

	var songs strings.Builder

	songs.WriteString("Songs this group loves:\n")

	for i := range tracks {
		fmt.Fprintf(&songs, "- %s by %s\n", tracks[i].Title, tracks[i].Artist)
	}

	if len(avoid) > 0 {
		fmt.Fprintf(&songs, "\nNames already taken, do not use them or anything close: %s\n", strings.Join(avoid, ", "))
	}

	reply, err := c.ask(ctx, completion{
		kind:   callCrewName,
		system: buildCrewNamePrompt(),
		user:   songs.String(),
	})
	if err != nil {
		return "", err
	}

	name := cleanCrewName(reply)
	if name == "" {
		return "", errors.New("the model gave no crew name")
	}

	for _, taken := range avoid {
		if strings.EqualFold(name, taken) {
			return "", fmt.Errorf("the model gave a taken crew name: %q", name)
		}
	}

	return name, nil
}

// cleanCrewName keeps the first line of a reply, without quotes or a final
// full stop, cut to maxCrewNameLength characters.
func cleanCrewName(reply string) string {
	name, _, _ := strings.Cut(strings.TrimSpace(reply), "\n")
	name = strings.TrimSpace(strings.Trim(strings.TrimSpace(name), "\"'“”‘’«»`*."))

	if runes := []rune(name); len(runes) > maxCrewNameLength {
		name = strings.TrimSpace(string(runes[:maxCrewNameLength]))
	}

	return name
}
