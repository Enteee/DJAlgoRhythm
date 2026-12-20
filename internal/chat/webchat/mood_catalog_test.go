package webchat

import (
	"os"
	"regexp"
	"testing"

	"djalgorhythm/internal/core"
)

// TestTheMoodCatalogsAgree: the UI offers exactly the moods the server
// accepts, each with the same emoji.
func TestTheMoodCatalogsAgree(t *testing.T) {
	raw, err := os.ReadFile("ui/src/lib/mood.js")
	if err != nil {
		t.Fatal(err)
	}

	entry := regexp.MustCompile(`\{ code: '([a-z-]+)', emoji: '([^']+)', energy: [0-9.]+ \}`)

	matches := entry.FindAllStringSubmatch(string(raw), -1)
	codes := make([]string, 0, len(matches))
	emojis := map[string]string{}

	for _, match := range matches {
		codes = append(codes, match[1])
		emojis[match[1]] = match[2]
	}

	if len(codes) != len(core.Moods) {
		t.Fatalf("the UI has moods %v, the server %v", codes, core.Moods)
	}

	for i, mood := range core.Moods {
		if codes[i] != string(mood) {
			t.Errorf("mood %d: UI %q, server %q", i, codes[i], mood)
		}

		if emojis[string(mood)] != mood.Emoji() {
			t.Errorf("mood %q: UI emoji %q, server %q", mood, emojis[string(mood)], mood.Emoji())
		}
	}
}
