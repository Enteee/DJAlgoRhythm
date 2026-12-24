package llm

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"djalgorhythm/internal/core"
)

// The provider names, from core so that the switch below, the validation in
// main and LLMConfig.KeyFor cannot spell them differently.
const (
	providerOpenAI    = core.ProviderOpenAI
	providerAnthropic = core.ProviderAnthropic
	providerOllama    = core.ProviderOllama
	providerNone      = core.ProviderNone
)

const fallbackSearchQuery = "popular music"

// Provider wraps an LLM client and provides a unified interface for AI operations.
type Provider struct {
	config *core.LLMConfig
	logger *zap.Logger
	client Client

	// backend is kept alongside the client for one reason: it is the only thing
	// that knows the resolved model, which is what the probe below has to name.
	backend completer
}

// Client defines the interface for LLM client implementations.
type Client interface {
	RankTracks(ctx context.Context, searchQuery string, tracks []core.Track) []core.Track
	IsNotMusicRequest(ctx context.Context, text string) (bool, error)
	IsPriorityRequest(ctx context.Context, text string) (bool, error)
	IsHelpRequest(ctx context.Context, text string) (bool, error)
	GenerateTrackMood(ctx context.Context, tracks []core.Track) (string, error)
	GenerateTrackMoodToward(ctx context.Context, tracks []core.Track, guidance string, avoid []string) (string, error)
	ExtractSongQuery(ctx context.Context, userText string) (string, error)
	NameCrew(ctx context.Context, tracks []core.Track, avoid []string) (string, error)
	MatchesAvoidedStyle(ctx context.Context, track *core.Track, styles []string) (string, error)
	NameTrackStyle(ctx context.Context, track *core.Track, genres, known []string) (string, error)
	JudgeGuess(ctx context.Context, track *core.Track, guess string) (core.GuessVerdict, error)
}

// NewProvider creates a new LLM provider based on the configuration.
//
// Choosing a provider chooses a transport and nothing else. The prompts, the
// parsing and the fallbacks are the same whichever one answers, so they live
// once in chatClient rather than once per backend.
func NewProvider(config *core.LLMConfig, logger *zap.Logger) (*Provider, error) {
	var (
		backend completer
		err     error
	)

	switch config.Provider {
	case providerOpenAI:
		backend, err = newOpenAICompleter(config, logger)
	case providerAnthropic:
		backend, err = newAnthropicCompleter(config, logger)
	case providerOllama:
		return nil, errors.New("ollama provider not yet implemented - please use openai for now")
	case providerNone, "":
		return nil, errors.New("AI provider is required - please configure one of: openai, anthropic, ollama")
	default:
		return nil, fmt.Errorf("unsupported AI provider '%s' - supported providers: openai, anthropic, ollama",
			config.Provider)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to create %s client: %w", config.Provider, err)
	}

	return &Provider{
		config:  config,
		logger:  logger,
		client:  newChatClient(backend, logger),
		backend: backend,
	}, nil
}

// RankTracks ranks the given tracks based on their relevance to the search query using the LLM.
func (p *Provider) RankTracks(ctx context.Context, searchQuery string, tracks []core.Track) []core.Track {
	return p.client.RankTracks(ctx, searchQuery, tracks)
}

// IsNotMusicRequest determines if the given text is not a music-related request.
func (p *Provider) IsNotMusicRequest(ctx context.Context, text string) (bool, error) {
	return p.client.IsNotMusicRequest(ctx, text)
}

// IsPriorityRequest determines if the given text represents a priority request that should skip the queue.
func (p *Provider) IsPriorityRequest(ctx context.Context, text string) (bool, error) {
	return p.client.IsPriorityRequest(ctx, text)
}

// IsHelpRequest determines if the given text is asking for help or instructions.
func (p *Provider) IsHelpRequest(ctx context.Context, text string) (bool, error) {
	return p.client.IsHelpRequest(ctx, text)
}

// GenerateTrackMood generates a mood description for the given tracks using the LLM.
func (p *Provider) GenerateTrackMood(ctx context.Context, tracks []core.Track) (string, error) {
	return p.client.GenerateTrackMood(ctx, tracks)
}

// GenerateTrackMoodToward generates a mood description steered toward the
// room's mood and away from the recent phrases in avoid.
func (p *Provider) GenerateTrackMoodToward(
	ctx context.Context, tracks []core.Track, guidance string, avoid []string,
) (string, error) {
	return p.client.GenerateTrackMoodToward(ctx, tracks, guidance, avoid)
}

// ExtractSongQuery extracts a search query from user text using the LLM.
func (p *Provider) ExtractSongQuery(ctx context.Context, userText string) (string, error) {
	return p.client.ExtractSongQuery(ctx, userText)
}

// NameCrew gives a group of guests a short name from the songs they share,
// other than any name in avoid.
func (p *Provider) NameCrew(ctx context.Context, tracks []core.Track, avoid []string) (string, error) {
	return p.client.NameCrew(ctx, tracks, avoid)
}

// MatchesAvoidedStyle reports which of the avoided styles the track falls
// under, or "" for none.
func (p *Provider) MatchesAvoidedStyle(ctx context.Context, track *core.Track, styles []string) (string, error) {
	return p.client.MatchesAvoidedStyle(ctx, track, styles)
}

// NameTrackStyle names the track's style in a few words, from the artists'
// genres, reusing a style already on the list when the song fits one.
func (p *Provider) NameTrackStyle(ctx context.Context, track *core.Track, genres, known []string) (string, error) {
	return p.client.NameTrackStyle(ctx, track, genres, known)
}

// JudgeGuess reports which parts of the playing song a quiz guess names.
func (p *Provider) JudgeGuess(ctx context.Context, track *core.Track, guess string) (core.GuessVerdict, error) {
	return p.client.JudgeGuess(ctx, track, guess)
}

// parseTrackRanking parses LLM ranking response and returns tracks in ranked order.
func parseTrackRanking(rankingText string, originalTracks []core.Track, logger *zap.Logger) []core.Track {
	// Expected format: "3,1,5,2,4" (comma-separated track numbers)
	parts := strings.Split(strings.ReplaceAll(rankingText, " ", ""), ",")
	var rankedTracks []core.Track
	usedIndices := make(map[int]bool)

	// Parse each ranking number and add corresponding track
	for _, part := range parts {
		if idx, err := strconv.Atoi(part); err == nil {
			// Convert from 1-based to 0-based indexing
			arrayIdx := idx - 1
			if arrayIdx >= 0 && arrayIdx < len(originalTracks) && !usedIndices[arrayIdx] {
				rankedTracks = append(rankedTracks, originalTracks[arrayIdx])
				usedIndices[arrayIdx] = true
			}
		}
	}

	// Add any tracks that weren't included in the ranking (fallback)
	for i := range originalTracks {
		if !usedIndices[i] {
			rankedTracks = append(rankedTracks, originalTracks[i])
		}
	}

	// If parsing completely failed, return original order
	if len(rankedTracks) == 0 {
		logger.Warn("Failed to parse track ranking response, using original order")
		return originalTracks
	}

	return rankedTracks
}

// probeMessage is the question the startup probe asks. Deliberately something a
// real room would say, so the model is doing the job it will be doing.
const probeMessage = "hey everyone"

// Probe puts one cheap question to the model at startup and says loudly whether
// it worked.
//
// This exists because of a failure that stayed invisible for an unknown length
// of time. The configured default model had been retired, every AI call
// returned 404, and the bot looked perfectly healthy throughout: all six call
// sites degrade gracefully and independently, so the symptom was "priority
// requests stopped existing" rather than any error an operator would connect to
// a model name. The information was in the logs the whole time, as five
// separate per-call failures, and the one field that would have named the cause
// read `"model": ""` because it logged the unset config field rather than the
// resolved default.
//
// It asks through the real client rather than the transport, so a failure
// anywhere on the path -- authentication, the model name, the prompt, the JSON
// reply -- is a failure here.
//
// It does not abort startup, and it returns nothing. A blip at boot is not a
// reason to keep the room silent, and the caller has nothing useful to do with
// the error that this log line does not already do better.
func (p *Provider) Probe(ctx context.Context) {
	fields := []zap.Field{
		zap.String("provider", p.backend.provider()),
		zap.String("model", p.backend.model()),
	}

	if _, err := p.client.IsNotMusicRequest(ctx, probeMessage); err != nil {
		p.logger.Error("The AI provider could not be reached. The bot will still run, but every "+
			"AI feature will quietly degrade: requests will be searched for exactly as typed, "+
			"priority requests will not be recognized, help will not be answered, songs will not "+
			"be checked against the avoid list and the autodj will only find generic "+
			"recommendations. Check the provider, the model name and the "+
			"API key.",
			append(fields, zap.Error(err))...)

		return
	}

	p.logger.Info("AI provider ready", fields...)
}
