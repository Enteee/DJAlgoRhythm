package core

import "testing"

// TestKeyForPrefersTheProvidersOwnKey covers the resolution order, which is the
// whole point of having two kinds of key: both providers stay configured and
// switching between them is a one-word change rather than an exchange of
// secrets.
func TestKeyForPrefersTheProvidersOwnKey(t *testing.T) {
	config := &LLMConfig{
		APIKey:          "shared",
		OpenAIAPIKey:    "oai-key",
		AnthropicAPIKey: "ant-key",
	}

	for provider, want := range map[string]string{
		ProviderOpenAI:    "oai-key",
		ProviderAnthropic: "ant-key",
	} {
		if got := config.KeyFor(provider); got != want {
			t.Errorf("KeyFor(%q) = %q, want %q", provider, got, want)
		}
	}
}

// TestKeyForFallsBackToTheSharedKey is the compatibility requirement. Every
// existing deployment sets only DJALGORHYTHM_LLM_API_KEY, and all of them have
// to keep working untouched -- the per-provider keys are an addition, not a
// migration.
func TestKeyForFallsBackToTheSharedKey(t *testing.T) {
	shared := &LLMConfig{APIKey: "shared"}

	for _, provider := range []string{ProviderOpenAI, ProviderAnthropic, ProviderOllama} {
		if got := shared.KeyFor(provider); got != "shared" {
			t.Errorf("KeyFor(%q) = %q, want the shared key", provider, got)
		}
	}
}

// TestKeyForDoesNotLendOneProvidersKeyToAnother. A key set for Anthropic must
// not authenticate an OpenAI client: it would be sent, rejected, and the
// rejection read by all six callers as a graceful failure. Nothing should be
// resolved at all, so that validation refuses to start instead.
func TestKeyForDoesNotLendOneProvidersKeyToAnother(t *testing.T) {
	onlyAnthropic := &LLMConfig{AnthropicAPIKey: "ant-key"}

	if got := onlyAnthropic.KeyFor(ProviderOpenAI); got != "" {
		t.Errorf("an Anthropic key was offered to OpenAI: %q", got)
	}

	onlyOpenAI := &LLMConfig{OpenAIAPIKey: "oai-key"}

	if got := onlyOpenAI.KeyFor(ProviderAnthropic); got != "" {
		t.Errorf("an OpenAI key was offered to Anthropic: %q", got)
	}
}

// TestKeyForAnUnknownProviderIsTheSharedKey: an unrecognized name is refused
// before any key is needed, so there is nothing cleverer to do here.
func TestKeyForAnUnknownProviderIsTheSharedKey(t *testing.T) {
	config := &LLMConfig{APIKey: "shared", OpenAIAPIKey: "oai-key"}

	if got := config.KeyFor("gpt-9000"); got != "shared" {
		t.Errorf("KeyFor on an unknown provider = %q", got)
	}
}
