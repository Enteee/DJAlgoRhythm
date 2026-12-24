// Package llm provides LLM (Large Language Model) integration for music request processing.
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"go.uber.org/zap"

	"djalgorhythm/internal/core"
	"djalgorhythm/internal/netx"
)

// How much room each question gets, and how much latitude the model has in
// answering it.
//
// Shared with no other backend on purpose: these are OpenAI's parameters in
// OpenAI's units, and the other backend's differ enough that expressing both
// in one place is how you end up sending a request that cannot be served.
const (
	defaultTemperature    = 0.1
	rankingTemperature    = 0.3
	extractionTemperature = 0.1 // Deterministic for extraction
	moodTemperature       = 0.2 // Slightly creative for mood descriptions
	crewNameTemperature   = 0.9 // A party nickname should be playful
	maxTokensChatter      = 200
	maxTokensPriority     = 200
	maxTokensHelpRequest  = 200
	maxTokensTrackRanking = 100
	maxTokensExtraction   = 500 // For song extraction response
	maxTokensMood         = 50  // For track mood generation
	maxTokensCrewName     = 20  // For a one-to-three-word crew name

	// defaultOpenAIModel is used when no model is configured.
	//
	// Kept current deliberately: the previous default outlived its retirement
	// and every call 404ed for an unknown length of time while the bot looked
	// healthy, because all six callers degrade quietly and separately. Taken
	// from the SDK's own constant, so a retirement shows up as a compile error
	// on the next SDK bump rather than as a silent 404. (It was a string
	// literal, "gpt-4o-mini", which OpenAI shuts down on 2027-01-14.)
	//
	// gpt-6-luna is a reasoning model: it rejects max_tokens (complete sends
	// max_completion_tokens) and spends reasoning tokens out of that budget
	// unless reasoning effort is "none" -- which every call here sets, because
	// these are one-line classifications under budgets as small as 50 tokens.
	defaultOpenAIModel = openai.ChatModelGPT6Luna
)

// openaiCompleter answers questions using OpenAI's chat models.
type openaiCompleter struct {
	config *core.LLMConfig
	logger *zap.Logger
	client *openai.Client
}

// newOpenAICompleter builds the OpenAI backend.
//
// The two constructors follow the same steps on two SDKs whose option types
// cannot be shared.
//
//nolint:dupl // Same steps, distinct SDK types.
func newOpenAICompleter(config *core.LLMConfig, logger *zap.Logger) (*openaiCompleter, error) {
	key := config.KeyFor(providerOpenAI)
	if key == "" {
		return nil, errors.New("an OpenAI API key is required")
	}

	// netx's client fails fast on a connection whose uplink went away, and
	// the SDK's retry then dials over the one that works.
	opts := []option.RequestOption{option.WithAPIKey(key), option.WithHTTPClient(netx.NewHTTPClient(0))}

	if config.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(config.BaseURL))
	}

	client := openai.NewClient(opts...)

	return &openaiCompleter{
		config: config,
		logger: logger,
		client: &client,
	}, nil
}

func (o *openaiCompleter) provider() string { return providerOpenAI }

// model returns the model actually in use, resolved default and all.
func (o *openaiCompleter) model() string {
	if o.config.Model != "" {
		return o.config.Model
	}

	return defaultOpenAIModel
}

// tuning is what each question is worth to OpenAI.
//
// A switch rather than a map so that exhaustive refuses a tenth question
// nobody has tuned.
func (o *openaiCompleter) tuning(kind callKind) (temperature float64, maxTokens int) {
	switch kind {
	case callChatter, callStyleCheck, callGuess:
		// The style check and the quiz judge are verdicts in the same JSON
		// shape.
		return defaultTemperature, maxTokensChatter
	case callPriority:
		return defaultTemperature, maxTokensPriority
	case callHelp:
		return defaultTemperature, maxTokensHelpRequest
	case callMood, callStyleName:
		// A style is a few words, like a mood.
		return moodTemperature, maxTokensMood
	case callRanking:
		return rankingTemperature, maxTokensTrackRanking
	case callExtraction:
		return extractionTemperature, maxTokensExtraction
	case callCrewName:
		return crewNameTemperature, maxTokensCrewName
	default:
		return defaultTemperature, maxTokensChatter
	}
}

// complete puts one question to OpenAI and returns the reply text.
func (o *openaiCompleter) complete(ctx context.Context, req completion) (string, error) {
	temperature, maxTokens := o.tuning(req.kind)

	resp, err := o.client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(req.system),
			openai.UserMessage(req.user),
		},
		Model:       o.model(),
		Temperature: openai.Float(temperature),
		// max_tokens is refused by current models; max_completion_tokens is
		// accepted by every chat model, old and new.
		MaxCompletionTokens: openai.Int(int64(maxTokens)),
		// No thinking: it would be paid for out of the budgets above and leave
		// short answers empty. Not accepted by pre-reasoning models such as
		// gpt-4o-mini, which are being retired anyway; a configured model that
		// refuses it shows up in the startup probe.
		ReasoningEffort: openai.ReasoningEffortNone,
	})
	if err != nil {
		return "", fmt.Errorf("OpenAI API call failed: %w", err)
	}

	if len(resp.Choices) == 0 {
		return "", errors.New("no response from OpenAI")
	}

	return resp.Choices[0].Message.Content, nil
}

// decodeJSONReply unmarshals a model reply that is supposed to be a bare JSON
// object but very often is not.
//
// Three prompts ask for "a JSON object in this exact format" and nothing
// enforces it: no provider here sets a JSON response format, because not every
// provider this package is meant to support accepts one. Weaker models wrap the
// object in a markdown fence, or introduce it with a sentence, and strict
// unmarshalling then fails.
//
// That failure was invisible where it mattered. All three callers treat an error
// as a negative answer, so a mangled reply reads as "this is not a priority
// request" -- an administrator's "play this next" quietly became an ordinary
// request with nothing to show why.
//
// Taking the outermost brace-delimited span handles both the fence and the
// preamble, and changes nothing for a reply that was already clean.
func decodeJSONReply(content string, into any) error {
	trimmed := strings.TrimSpace(content)

	start := strings.Index(trimmed, "{")
	end := strings.LastIndex(trimmed, "}")

	if start < 0 || end < start {
		return fmt.Errorf("reply contains no JSON object: %q", trimmed)
	}

	return json.Unmarshal([]byte(trimmed[start:end+1]), into)
}
