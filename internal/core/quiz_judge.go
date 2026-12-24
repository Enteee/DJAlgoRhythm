package core

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"djalgorhythm/pkg/fuzzy"
)

// Judging a song quiz guess: a cheap match of its own first, the AI only when
// that finds less than title and artist, and the two merged. People type
// fast, from memory, often only half of a name; the AI forgives what the
// match cannot (a nickname, a translated title), and the match keeps judging
// when the AI cannot be reached.

const (
	// quizMatchSimilarity is how close a stretch of the guess must come to
	// a name to count.
	quizMatchSimilarity = 0.85
	// quizMinNameLen is the shortest name matched by containment: "U2" or
	// "Yes" would otherwise turn up inside ordinary words.
	quizMinNameLen = 3
	// quizMinGuessLen is the shortest message worth asking the AI about.
	quizMinGuessLen = 3
)

// quizYearPattern finds a year in a guess.
var quizYearPattern = regexp.MustCompile(`\b(19|20)\d\d\b`)

// quizNormalizer normalizes names and guesses alike.
var quizNormalizer = fuzzy.NewNormalizer()

// judgeGuess reports which parts of track a guess names.
func (d *Dispatcher) judgeGuess(ctx context.Context, track *Track, guess string) GuessVerdict {
	verdict := matchGuess(track, guess)
	if verdict.Title && verdict.Artist {
		return verdict
	}

	if d.llm == nil || len(strings.TrimSpace(guess)) < quizMinGuessLen {
		return verdict
	}

	judged, err := d.llm.JudgeGuess(ctx, track, guess)
	if err != nil {
		d.logger.Debug("The AI could not judge a quiz guess, going by the match alone", zap.Error(err))

		return verdict
	}

	return GuessVerdict{
		Title:  verdict.Title || judged.Title,
		Artist: verdict.Artist || judged.Artist,
		Year:   max(verdict.Year, judged.Year),
	}
}

// matchGuess is the judging that needs no AI: names found in the guess,
// typos within quizMatchSimilarity, and a year it says.
func matchGuess(track *Track, guess string) GuessVerdict {
	words := strings.Fields(quizNormalizer.NormalizeTitle(guess))

	verdict := GuessVerdict{Title: namedIn(words, quizNormalizer.NormalizeTitle(track.Title))}
	for _, artist := range trackArtists(track) {
		if namedIn(words, quizNormalizer.NormalizeTitle(artist)) {
			verdict.Artist = true

			break
		}
	}

	if year := quizYearPattern.FindString(guess); year != "" {
		verdict.Year, _ = strconv.Atoi(year)
	}

	return verdict
}

// trackArtists are a track's artists one by one.
func trackArtists(track *Track) []string {
	if len(track.Artists) > 0 {
		names := make([]string, 0, len(track.Artists))
		for _, artist := range track.Artists {
			names = append(names, artist.Name)
		}

		return names
	}

	return strings.Split(track.Artist, ", ")
}

// namedIn reports whether the normalized guess words name a normalized name:
// the whole name among them, or a stretch of as many words (one more or
// fewer, for a word dropped or split) close enough to it. A leading "the"
// may be left out.
func namedIn(words []string, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}

	candidates := []string{name}
	if trimmed, ok := strings.CutPrefix(name, "the "); ok {
		candidates = append(candidates, trimmed)
	}

	for _, candidate := range candidates {
		if matchesStretch(words, candidate) {
			return true
		}
	}

	return false
}

// matchesStretch reports whether some run of words matches name.
func matchesStretch(words []string, name string) bool {
	joined := " " + strings.Join(words, " ") + " "
	if len(name) >= quizMinNameLen && strings.Contains(joined, " "+name+" ") {
		return true
	}

	size := len(strings.Fields(name))
	for width := max(1, size-1); width <= size+1; width++ {
		for start := 0; start+width <= len(words); start++ {
			stretch := strings.Join(words[start:start+width], " ")
			if len(stretch) >= quizMinNameLen && quizNormalizer.CalculateSimilarity(stretch, name) >= quizMatchSimilarity {
				return true
			}
		}
	}

	return false
}
