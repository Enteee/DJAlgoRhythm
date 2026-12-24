package llm

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"go.uber.org/zap"

	"djalgorhythm/internal/core"
	"djalgorhythm/internal/netx"
)

// How much room each question gets on the Messages API.
//
// These are deliberately far larger than the answers need, and they are not the
// OpenAI numbers. Thinking is on by default here and thinking tokens count
// toward max_tokens, so a classifier given the 200 tokens its JSON object
// actually occupies can spend the whole budget reasoning and come back with no
// text at all. Every caller reads a missing answer as a graceful "no", which is
// the precise shape of failure this backend was added under -- a bot that looks
// healthy and is quietly answering nothing.
const (
	anthropicMaxTokensClassify   = 2048
	anthropicMaxTokensMood       = 1024
	anthropicMaxTokensRanking    = 1024
	anthropicMaxTokensExtraction = 2048

	// defaultAnthropicModel is used when no model is configured.
	//
	// Haiku because this workload is six small classification and extraction
	// calls per request, which is what Anthropic recommends it for, at a tenth
	// of the cost of the larger models.
	//
	// Taken from the SDK's own constant rather than written out, so a model that
	// reaches retirement becomes a compile error on the next SDK bump instead of
	// a 404 on every call. The previous OpenAI default was a hand-written string
	// and it outlived its model silently.
	//
	// anthropic.Model is an alias for string, so this needs no conversion.
	defaultAnthropicModel = anthropic.ModelClaudeHaiku5_5
)

// textBlockType is the content block carrying the answer. A reply also contains
// the model's thinking, which is not part of it.
const textBlockType = "text"

// anthropicCompleter answers questions using Anthropic's Messages API.
type anthropicCompleter struct {
	config *core.LLMConfig
	logger *zap.Logger
	client *anthropic.Client
}

// newAnthropicCompleter builds the Anthropic backend.
//
// The two constructors follow the same steps on two SDKs whose option types
// cannot be shared.
//
//nolint:dupl // Same steps, distinct SDK types.
func newAnthropicCompleter(config *core.LLMConfig, logger *zap.Logger) (*anthropicCompleter, error) {
	key := config.KeyFor(providerAnthropic)
	if key == "" {
		return nil, errors.New("an Anthropic API key is required")
	}

	// netx's client fails fast on a connection whose uplink went away, and
	// the SDK's retry then dials over the one that works.
	opts := []option.RequestOption{option.WithAPIKey(key), option.WithHTTPClient(netx.NewHTTPClient(0))}

	if config.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(config.BaseURL))
	}

	client := anthropic.NewClient(opts...)

	return &anthropicCompleter{
		config: config,
		logger: logger,
		client: &client,
	}, nil
}

func (a *anthropicCompleter) provider() string { return providerAnthropic }

// model returns the model actually in use, resolved default and all.
func (a *anthropicCompleter) model() string {
	if a.config.Model != "" {
		return a.config.Model
	}

	return defaultAnthropicModel
}

// maxTokens is the room each question gets to answer in.
//
// A switch rather than a map so that exhaustive refuses a tenth question
// nobody has budgeted for. No temperature appears here, and none can: the
// Messages API rejects temperature, top_p and top_k outright from API version
// 2026-10-21, and this SDK does not offer the fields at all.
func (a *anthropicCompleter) maxTokens(kind callKind) int64 {
	switch kind {
	case callChatter, callPriority, callHelp, callStyleCheck, callGuess:
		return anthropicMaxTokensClassify
	case callMood, callCrewName, callStyleName:
		return anthropicMaxTokensMood
	case callRanking:
		return anthropicMaxTokensRanking
	case callExtraction:
		return anthropicMaxTokensExtraction
	default:
		return anthropicMaxTokensClassify
	}
}

// complete puts one question to Anthropic and returns the reply text.
func (a *anthropicCompleter) complete(ctx context.Context, req completion) (string, error) {
	resp, err := a.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     a.model(),
		MaxTokens: a.maxTokens(req.kind),
		// The instruction is a top-level field here, not a message with a role.
		System: []anthropic.TextBlockParam{{Text: req.system}},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(req.user)),
		},
		// None of these seven questions is hard, and effort is what this API
		// offers in place of a temperature.
		OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffortLow},
	})
	if err != nil {
		return "", fmt.Errorf("the Anthropic API call failed: %w", err)
	}

	return answerFrom(resp)
}

// answerFrom joins the text blocks of a reply, and refuses one that has none.
//
// Only the text blocks: a reply also carries the model's thinking, and
// concatenating that into the answer would hand decodeJSONReply a brace from
// the reasoning rather than from the JSON object it was promised.
//
// An empty answer is an error rather than an empty string on purpose. It is
// what a budget spent entirely on thinking looks like, and every one of the seven
// callers reads an empty reply as a graceful failure -- the classifiers as "no",
// the mood as "play something generic". Naming the stop reason here is the
// difference between one diagnosable line and a bot that has quietly stopped
// recognizing priority requests.
func answerFrom(resp *anthropic.Message) (string, error) {
	var answer strings.Builder

	for i := range resp.Content {
		if resp.Content[i].Type == textBlockType {
			answer.WriteString(resp.Content[i].Text)
		}
	}

	if answer.Len() == 0 {
		return "", fmt.Errorf(
			"the Anthropic reply carried no text (stop reason %q, %d content blocks): the token budget was "+
				"likely spent on thinking", resp.StopReason, len(resp.Content))
	}

	return answer.String(), nil
}
