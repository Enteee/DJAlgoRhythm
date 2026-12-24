package llm

import (
	"context"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"go.uber.org/zap"

	"djalgorhythm/internal/core"
)

// textBlock and thinkingBlock build the two kinds of block a reply contains.
func textBlock(text string) anthropic.ContentBlockUnion {
	return anthropic.ContentBlockUnion{Type: textBlockType, Text: text}
}

func thinkingBlock(thought string) anthropic.ContentBlockUnion {
	return anthropic.ContentBlockUnion{Type: "thinking", Thinking: thought}
}

// TestAnswerFromReadsOnlyWhatTheModelSaid is the hazard specific to this
// backend. Thinking is on by default on the Messages API and arrives as its own
// content block, so a reply is reasoning *and* answer. Joining the lot would
// hand decodeJSONReply a brace from the reasoning and let the model's
// deliberation outvote its conclusion.
func TestAnswerFromReadsOnlyWhatTheModelSaid(t *testing.T) {
	got, err := answerFrom(&anthropic.Message{
		StopReason: anthropic.StopReasonEndTurn,
		Content: []anthropic.ContentBlockUnion{
			thinkingBlock(`At first glance {"is_priority_request": false} looks right, but ` +
				`the message does say "play this next", so it is a priority request.`),
			textBlock(`{"is_priority_request": true, "confidence": 0.9}`),
		},
	})
	if err != nil {
		t.Fatalf("answerFrom: %v", err)
	}

	if strings.Contains(got, "At first glance") {
		t.Fatalf("the model's thinking reached the answer: %q", got)
	}

	// And the answer that survives is the one the room acts on.
	client, _ := withReply(got)

	priority, err := client.IsPriorityRequest(context.Background(), "play this next")
	if err != nil {
		t.Fatalf("IsPriorityRequest: %v", err)
	}

	if !priority {
		t.Fatal("a priority request reached by thinking out loud was read as an ordinary one")
	}
}

// TestAnswerFromJoinsEveryTextBlock: a long answer can be split across blocks,
// and taking only the first would truncate it mid-JSON.
func TestAnswerFromJoinsEveryTextBlock(t *testing.T) {
	got, err := answerFrom(&anthropic.Message{
		StopReason: anthropic.StopReasonEndTurn,
		Content: []anthropic.ContentBlockUnion{
			textBlock(`{"is_help_request": `),
			textBlock(`true}`),
		},
	})
	if err != nil {
		t.Fatalf("answerFrom: %v", err)
	}

	if got != `{"is_help_request": true}` {
		t.Fatalf("answerFrom joined the blocks as %q", got)
	}
}

// TestAnswerFromRefusesAReplyWithNoAnswer is the loud-failure requirement.
//
// A budget spent entirely on thinking comes back as thinking and nothing else.
// Returning "" there would be read by the classifiers as "no", by the mood as
// "play something generic" and by extraction as "search for it as typed" --
// four separate graceful degradations summing to a bot that answers nothing and
// looks fine, which is exactly how the last outage stayed invisible. So it is an
// error, and the error names the stop reason.
func TestAnswerFromRefusesAReplyWithNoAnswer(t *testing.T) {
	for name, resp := range map[string]*anthropic.Message{
		"thinking only": {
			StopReason: anthropic.StopReasonMaxTokens,
			Content:    []anthropic.ContentBlockUnion{thinkingBlock("Let me consider this...")},
		},
		"no blocks at all": {
			StopReason: anthropic.StopReasonMaxTokens,
			Content:    []anthropic.ContentBlockUnion{},
		},
		"refused": {
			StopReason: anthropic.StopReasonRefusal,
			Content:    []anthropic.ContentBlockUnion{},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := answerFrom(resp)
			if err == nil {
				t.Fatalf("a reply with no answer came back as %q", got)
			}

			if !strings.Contains(err.Error(), string(resp.StopReason)) {
				t.Errorf("the error does not name why it stopped: %v", err)
			}
		})
	}
}

// TestAnthropicResolvesItsModel: the resolved model is what gets logged and what
// the startup probe names, and an unset config field is the normal case.
func TestAnthropicResolvesItsModel(t *testing.T) {
	unset := &anthropicCompleter{config: &core.LLMConfig{}, logger: zap.NewNop()}
	if got := unset.model(); got != defaultAnthropicModel {
		t.Errorf("unconfigured model resolved to %q, want %q", got, defaultAnthropicModel)
	}

	set := &anthropicCompleter{
		config: &core.LLMConfig{Model: "claude-sonnet-5-5"},
		logger: zap.NewNop(),
	}
	if got := set.model(); got != "claude-sonnet-5-5" {
		t.Errorf("configured model resolved to %q", got)
	}
}

// TestTheAnthropicDefaultModelIsOneTheSDKKnows. The previous OpenAI default was
// a hand-written string that outlived its model, and every AI call 404ed for an
// unknown length of time while the bot looked healthy. Taking the constant from
// the SDK turns the next retirement into a compile error instead.
func TestTheAnthropicDefaultModelIsOneTheSDKKnows(t *testing.T) {
	if defaultAnthropicModel != anthropic.ModelClaudeHaiku5_5 {
		t.Errorf("the default model %q is not the SDK constant it should be",
			defaultAnthropicModel)
	}

	if defaultAnthropicModel == "" {
		t.Error("the default model is empty, which reads as a 404 on every call")
	}
}

// TestEveryQuestionHasRoomToAnswerInOnAnthropic. The budgets here are much
// larger than the answers need because thinking tokens are spent out of the same
// allowance, and a question answered in zero tokens is a question answered "no".
func TestEveryQuestionHasRoomToAnswerInOnAnthropic(t *testing.T) {
	backend := &anthropicCompleter{config: &core.LLMConfig{}, logger: zap.NewNop()}

	// Comfortably more than the longest of these answers -- a 5-track ranking
	// or a one-line JSON verdict -- so that thinking cannot crowd it out.
	const roomForThinking = 512

	for _, kind := range []callKind{
		callChatter, callPriority, callHelp, callMood, callRanking, callExtraction, callCrewName,
		callStyleCheck, callStyleName, callGuess,
	} {
		if got := backend.maxTokens(kind); got < roomForThinking {
			t.Errorf("%q gets %d tokens, too few to think and still answer", kind, got)
		}
	}
}

// TestAnthropicNeedsAKey: without one every call fails, rather than the
// constructor.
func TestAnthropicNeedsAKey(t *testing.T) {
	if _, err := newAnthropicCompleter(&core.LLMConfig{}, zap.NewNop()); err == nil {
		t.Error("the Anthropic backend came up with no API key")
	}

	backend, err := newAnthropicCompleter(
		&core.LLMConfig{APIKey: "test-key"}, zap.NewNop())
	if err != nil {
		t.Fatalf("newAnthropicCompleter: %v", err)
	}

	if backend.provider() != providerAnthropic {
		t.Errorf("the backend calls itself %q", backend.provider())
	}
}
