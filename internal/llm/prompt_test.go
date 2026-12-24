package llm

import (
	"strings"
	"testing"

	"djalgorhythm/internal/core"
)

// TestPromptsCarryNoGoSyntax guards against a string-concatenation refactor
// being pasted into a raw string literal.
//
// The priority detection prompt carried a literal `" +` followed by a newline,
// two tabs and `"` in the middle of the sentence describing the task — leftover
// Go syntax sent verbatim to the model, in the one prompt an administrator's
// "play this next" depends on.
//
// The ranking prompts are in here too now. They were the two the bot sends
// that no builder produced, and so the two this guard could not see — which is
// exactly the shape of prompt the original bug hid in.
func TestPromptsCarryNoGoSyntax(t *testing.T) {
	prompts := map[string]string{
		"priority detection": buildPriorityDetectionPrompt(),
		"chatter detection":  buildChatterDetectionPrompt(),
		"song extraction":    buildSongExtractionPrompt(),
		"track mood":         buildTrackMoodPrompt(),
		"help request":       buildHelpRequestPrompt(),
		"ranking system":     rankingSystemPrompt,
		"ranking request":    buildRankingRequest("a query", []core.Track{{Title: "T", Artist: "A"}}),
		"style check":        buildStyleCheckPrompt(),
		"style name":         buildStyleNamePrompt(),
		"quiz guess":         buildGuessJudgePrompt(),
	}

	// Fragments that only appear if Go source leaked into the text.
	leaks := []string{`" +`, "\t\t\"", "`+"}

	checked := 0

	for name, prompt := range prompts {
		if prompt == "" {
			continue
		}

		checked++

		for _, leak := range leaks {
			if strings.Contains(prompt, leak) {
				t.Errorf("the %s prompt contains %q, which is Go syntax the model reads as text",
					name, leak)
			}
		}
	}

	if checked == 0 {
		t.Fatal("inspected no prompts")
	}
}

// TestDecodeJSONReplyToleratesWhatModelsActuallySend covers the silent failure
// behind an administrator's priority request being ignored.
//
// Three prompts ask for a bare JSON object and nothing enforces it, because not
// every provider this package supports accepts a JSON response format. All three
// callers read a parse error as a negative answer, so a fenced or prefaced reply
// meant "not a priority request" with nothing on screen to explain it.
func TestDecodeJSONReplyToleratesWhatModelsActuallySend(t *testing.T) {
	type reply struct {
		IsPriorityRequest bool    `json:"is_priority_request"`
		Confidence        float64 `json:"confidence"`
	}

	for name, content := range map[string]string{
		"bare object":      `{"is_priority_request": true, "confidence": 0.95}`,
		"markdown fence":   "```json\n{\"is_priority_request\": true, \"confidence\": 0.95}\n```",
		"plain fence":      "```\n{\"is_priority_request\": true, \"confidence\": 0.95}\n```",
		"with a preamble":  `Sure! Here is the result: {"is_priority_request": true, "confidence": 0.95}`,
		"with a sign-off":  `{"is_priority_request": true, "confidence": 0.95} Let me know if you need more.`,
		"leading newlines": "\n\n{\"is_priority_request\": true, \"confidence\": 0.95}\n",
	} {
		t.Run(name, func(t *testing.T) {
			var got reply

			if err := decodeJSONReply(content, &got); err != nil {
				t.Fatalf("decodeJSONReply: %v", err)
			}

			if !got.IsPriorityRequest {
				t.Fatalf("a priority reply sent as %s was read as non-priority", name)
			}
		})
	}
}

// TestDecodeJSONReplyStillRejectsNonsense keeps the tolerance from swallowing a
// reply that carries no answer at all: that has to stay an error, so the caller
// logs it rather than inventing a verdict.
func TestDecodeJSONReplyStillRejectsNonsense(t *testing.T) {
	var got struct{}

	for name, content := range map[string]string{
		"empty":          "",
		"prose only":     "I am not able to help with that.",
		"no close brace": `{"is_priority_request": true`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := decodeJSONReply(content, &got); err == nil {
				t.Fatalf("decodeJSONReply accepted %s as a valid answer", name)
			}
		})
	}
}
