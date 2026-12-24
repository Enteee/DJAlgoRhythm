// Package fuzzy provides text normalization and similarity matching for music metadata.
package fuzzy

import (
	"regexp"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const (
	// DurationToleranceSeconds is the base tolerance for duration matching in seconds.
	DurationToleranceSeconds = 30
	// MaxDurationDifferenceMinutes is the maximum difference before returning 0 similarity.
	MaxDurationDifferenceMinutes = 2
)

var (
	// The word boundary matters: without it the "ft" ending "Daft" or "Swift"
	// read as "featuring", and "Daft Punk Da Funk" was searched for as "da".
	featRegex    = regexp.MustCompile(`(?i)\s*[\(\[]?\s*\b(?:feat\.?|ft\.?|featuring)\s+[^\)\]]*[\)\]]?\s*`)
	remixRegex   = regexp.MustCompile(`(?i)\s*[\(\[][^)\]]*remix[^)\]]*[\)\]]\s*`)
	versionRegex = regexp.MustCompile(
		`(?i)\s*[\(\[][^)\]]*(remaster|remastered|deluxe|extended|radio edit|clean|explicit)[^)\]]*[\)\]]\s*`,
	)
	hyphenVersionRegex = regexp.MustCompile(
		`(?i)\s*[-–]\s*(remaster|remastered|deluxe|extended|radio edit|clean|explicit).*$`)
	// songSuffixRegex is everything SongKey drops after the title proper: any
	// bracketed group and anything after a spaced dash, from the first one on.
	songSuffixRegex = regexp.MustCompile(`\s*([\(\[]|\s[-–—]\s).*$`)
	punctRegex      = regexp.MustCompile(`[^\p{L}\p{N}\s]+`)
	whitespaceRegex = regexp.MustCompile(`\s+`)
)

// Normalizer provides text normalization and similarity matching for music metadata.
type Normalizer struct{}

// NewNormalizer creates a new Normalizer instance for text processing.
func NewNormalizer() *Normalizer {
	return &Normalizer{}
}

// NormalizeArtist normalizes artist names for consistent comparison and matching.
func (n *Normalizer) NormalizeArtist(artist string) string {
	artist = n.basicNormalize(artist)

	artist = strings.ReplaceAll(artist, " and ", " & ")
	artist = strings.ReplaceAll(artist, " vs ", " vs. ")
	artist = strings.ReplaceAll(artist, " feat ", " feat. ")
	artist = strings.ReplaceAll(artist, " ft ", " ft. ")

	return artist
}

// NormalizeTitle normalizes track titles by removing common variations like features and remixes.
func (n *Normalizer) NormalizeTitle(title string) string {
	// Apply regex filters before basic normalization to preserve punctuation
	title = featRegex.ReplaceAllString(title, "")
	title = remixRegex.ReplaceAllString(title, "")
	title = versionRegex.ReplaceAllString(title, "")
	title = hyphenVersionRegex.ReplaceAllString(title, "")

	// Now apply basic normalization
	title = n.basicNormalize(title)

	return title
}

// SongKey is what a title shares with every version and cover of the same
// song: the title without anything in brackets or after a spaced dash, so
// "Last Christmas (Mine)", "Last Christmas - Remastered" and "Last Christmas"
// all give "last christmas". It does not tell apart different songs that share
// a title, so it suits avoiding repeats, where a false match only costs one
// candidate, not matching a request. A title that is nothing but a bracket
// keeps its normalized whole.
func (n *Normalizer) SongKey(title string) string {
	if key := n.basicNormalize(songSuffixRegex.ReplaceAllString(title, "")); key != "" {
		return key
	}

	return n.NormalizeTitle(title)
}

func (n *Normalizer) basicNormalize(text string) string {
	text = norm.NFKD.String(text)

	var result strings.Builder
	for _, r := range text {
		if !unicode.IsMark(r) {
			result.WriteRune(r)
		}
	}
	text = result.String()

	text = punctRegex.ReplaceAllString(text, " ")
	text = whitespaceRegex.ReplaceAllString(text, " ")

	text = strings.ToLower(text)
	text = strings.TrimSpace(text)

	return text
}

// CalculateSimilarity calculates the similarity between two strings using longest common subsequence.
func (n *Normalizer) CalculateSimilarity(s1, s2 string) float64 {
	if s1 == s2 {
		return 1.0
	}

	if s1 == "" || s2 == "" {
		return 0.0
	}

	maxLen := len(s1)
	if len(s2) > maxLen {
		maxLen = len(s2)
	}
	return float64(n.longestCommonSubsequence(s1, s2)) / float64(maxLen)
}

func (n *Normalizer) longestCommonSubsequence(s1, s2 string) int {
	m, length := len(s1), len(s2)
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, length+1)
	}

	for i := 1; i <= m; i++ {
		for j := 1; j <= length; j++ {
			if s1[i-1] == s2[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else {
				if dp[i-1][j] > dp[i][j-1] {
					dp[i][j] = dp[i-1][j]
				} else {
					dp[i][j] = dp[i][j-1]
				}
			}
		}
	}

	return dp[m][length]
}

// DurationTolerance calculates the similarity between two durations with tolerance for minor differences.
func (n *Normalizer) DurationTolerance(d1, d2 time.Duration) float64 {
	diff := time.Duration(abs(int64(d1 - d2)))
	tolerance := DurationToleranceSeconds * time.Second

	if diff <= tolerance {
		return 1.0
	}

	maxDiff := MaxDurationDifferenceMinutes * time.Minute
	if diff >= maxDiff {
		return 0.0
	}

	return 1.0 - float64(diff-tolerance)/float64(maxDiff-tolerance)
}

func abs(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}
