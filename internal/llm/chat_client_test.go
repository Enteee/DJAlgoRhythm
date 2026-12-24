package llm

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"djalgorhythm/internal/core"
)

// The six methods below had never been testable and had never been tested. They
// are where every AI failure in this bot has actually surfaced -- not as an
// error, but as a confident wrong answer, because each one degrades quietly and
// separately. These tests pin the degrading down.

// fakeCompleter is a backend that says whatever the test tells it to, and
// records what it was asked.
type fakeCompleter struct {
	name  string
	reply string
	err   error
	asked []completion
}

func (f *fakeCompleter) complete(_ context.Context, req completion) (string, error) {
	f.asked = append(f.asked, req)

	if f.err != nil {
		return "", f.err
	}

	return f.reply, nil
}

func (f *fakeCompleter) model() string { return "fake-model-1" }

func (f *fakeCompleter) provider() string {
	if f.name != "" {
		return f.name
	}

	return "fake"
}

// withReply builds a client over a backend that always answers reply.
func withReply(reply string) (*chatClient, *fakeCompleter) {
	backend := &fakeCompleter{reply: reply}

	return newChatClient(backend, zap.NewNop()), backend
}

// withFailure builds a client over a backend that cannot be reached.
func withFailure() (*chatClient, *fakeCompleter) {
	backend := &fakeCompleter{err: errors.New("the model is on fire")}

	return newChatClient(backend, zap.NewNop()), backend
}

// classifier names one of the three yes/no questions, so each test can run
// against all three rather than against whichever one came to mind.
type classifier struct {
	name  string
	field string
	kind  callKind
	ask   func(*chatClient, context.Context, string) (bool, error)
}

func classifiers() []classifier {
	return []classifier{
		{"chatter", "is_not_music_request", callChatter,
			func(c *chatClient, ctx context.Context, t string) (bool, error) {
				return c.IsNotMusicRequest(ctx, t)
			}},
		{"priority", "is_priority_request", callPriority,
			func(c *chatClient, ctx context.Context, t string) (bool, error) {
				return c.IsPriorityRequest(ctx, t)
			}},
		{"help", "is_help_request", callHelp,
			func(c *chatClient, ctx context.Context, t string) (bool, error) {
				return c.IsHelpRequest(ctx, t)
			}},
	}
}

// TestClassifiersReadRepliesModelsActuallySend is the regression that cost an
// evening: a fenced or prefaced JSON object used to fail to parse, and all three
// callers read a parse failure as "no". An administrator's "play this next"
// became an ordinary request with nothing on screen to explain it.
func TestClassifiersReadRepliesModelsActuallySend(t *testing.T) {
	for _, which := range classifiers() {
		for shape, wrap := range map[string]string{
			"bare object":   "%s",
			"fenced":        "```json\n%s\n```",
			"with preamble": "Sure! Here you go: %s",
		} {
			t.Run(which.name+"/"+shape, func(t *testing.T) {
				reply := strings.Replace(wrap, "%s",
					`{"`+which.field+`": true, "confidence": 0.95}`, 1)

				client, _ := withReply(reply)

				got, err := which.ask(client, context.Background(), "play this next")
				if err != nil {
					t.Fatalf("%s: %v", which.name, err)
				}

				if !got {
					t.Fatalf("a %s reply sent as %s was read as a no", which.name, shape)
				}
			})
		}
	}
}

// TestClassifiersAskTheRightQuestion checks what actually crosses the seam. The
// kind is how each backend picks its token budget, so a method sending the wrong
// one would be tuned for somebody else's question.
func TestClassifiersAskTheRightQuestion(t *testing.T) {
	for _, which := range classifiers() {
		t.Run(which.name, func(t *testing.T) {
			client, backend := withReply(`{"confidence": 0.1}`)

			if _, err := which.ask(client, context.Background(), "hello there"); err != nil {
				t.Fatalf("%s: %v", which.name, err)
			}

			if len(backend.asked) != 1 {
				t.Fatalf("%s put %d questions, want 1", which.name, len(backend.asked))
			}

			req := backend.asked[0]
			if req.kind != which.kind {
				t.Errorf("%s asked as %q, want %q", which.name, req.kind, which.kind)
			}

			if req.system == "" {
				t.Errorf("%s sent no instruction", which.name)
			}

			if req.user != "hello there" {
				t.Errorf("%s sent %q as the message", which.name, req.user)
			}
		})
	}
}

// TestClassifiersSayNoWhenTheyCannotKnow pins the failure direction. False is
// the safe answer for all three: an unrecognized priority request is merely
// slow, where a wrongly-granted one jumps the whole room's queue.
func TestClassifiersSayNoWhenTheyCannotKnow(t *testing.T) {
	for _, which := range classifiers() {
		t.Run(which.name+"/unreachable", func(t *testing.T) {
			client, _ := withFailure()

			got, err := which.ask(client, context.Background(), "play this next")
			if err == nil {
				t.Fatalf("%s hid an unreachable model", which.name)
			}

			if got {
				t.Fatalf("%s said yes without an answer", which.name)
			}
		})

		t.Run(which.name+"/unparsable", func(t *testing.T) {
			client, _ := withReply("I am not able to help with that.")

			got, err := which.ask(client, context.Background(), "play this next")
			if err == nil {
				t.Fatalf("%s invented a verdict from prose", which.name)
			}

			if got {
				t.Fatalf("%s said yes without an answer", which.name)
			}
		})
	}
}

// TestClassifiersDoNotCallOutAboutNothing: an empty message is answered without
// spending a request, and chatter calls it chatter -- there is nothing in a
// blank message to act on.
func TestClassifiersDoNotCallOutAboutNothing(t *testing.T) {
	for _, which := range classifiers() {
		t.Run(which.name, func(t *testing.T) {
			client, backend := withReply(`{"` + which.field + `": true}`)

			got, err := which.ask(client, context.Background(), "   \t\n ")
			if err == nil {
				t.Fatalf("%s accepted a blank message", which.name)
			}

			if len(backend.asked) != 0 {
				t.Fatalf("%s spent a request on a blank message", which.name)
			}

			if want := which.kind == callChatter; got != want {
				t.Errorf("%s read a blank message as %v, want %v", which.name, got, want)
			}
		})
	}
}

// TestGenerateTrackMoodNeverErrors is a contract, not an observation. The caller
// uses the mood to keep music playing, so every failure has to come back as
// something searchable -- a missing mood is a reason to pick something generic,
// never a reason to let the room go quiet.
func TestGenerateTrackMoodNeverErrors(t *testing.T) {
	tracks := sampleMoodTracks()

	for name, build := range map[string]func() (*chatClient, *fakeCompleter){
		"unreachable":  withFailure,
		"empty reply":  func() (*chatClient, *fakeCompleter) { return withReply("") },
		"blank reply":  func() (*chatClient, *fakeCompleter) { return withReply("   ") },
		"prose reply":  func() (*chatClient, *fakeCompleter) { return withReply("melancholy soul") },
		"fenced reply": func() (*chatClient, *fakeCompleter) { return withReply("upbeat afrobeat") },
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := build()

			mood, err := client.GenerateTrackMood(context.Background(), tracks)
			if err != nil {
				t.Fatalf("GenerateTrackMood returned an error on %s: %v", name, err)
			}

			if mood == "" {
				t.Fatal("GenerateTrackMood returned nothing to search for")
			}
		})
	}
}

// TestGenerateTrackMoodWithNoTracksAsksNobody: there is no mood to describe, and
// a request to find that out is a request wasted.
func TestGenerateTrackMoodWithNoTracksAsksNobody(t *testing.T) {
	client, backend := withReply("something")

	mood, err := client.GenerateTrackMood(context.Background(), nil)
	if err != nil {
		t.Fatalf("GenerateTrackMood: %v", err)
	}

	if mood != fallbackSearchQuery {
		t.Errorf("mood for no tracks is %q, want %q", mood, fallbackSearchQuery)
	}

	if len(backend.asked) != 0 {
		t.Error("GenerateTrackMood asked about an empty playlist")
	}
}

// TestGenerateTrackMoodLeavesTheCallersOrderAlone guards the copy in
// describeTracksForMood. The prompt is shuffled on purpose -- the model weights
// what it reads first, and the caller hands these over in playlist order -- but
// shuffling in place would scramble the playlist the caller still holds.
func TestGenerateTrackMoodLeavesTheCallersOrderAlone(t *testing.T) {
	tracks := sampleMoodTracks()
	before := make([]string, len(tracks))

	for i := range tracks {
		before[i] = tracks[i].Title
	}

	client, backend := withReply("a mood")
	if _, err := client.GenerateTrackMood(context.Background(), tracks); err != nil {
		t.Fatalf("GenerateTrackMood: %v", err)
	}

	for i := range tracks {
		if tracks[i].Title != before[i] {
			t.Fatalf("the caller's tracks came back reordered: %v", tracks)
		}
	}

	// And every track reached the prompt, shuffled or not.
	if len(backend.asked) != 1 {
		t.Fatalf("put %d questions, want 1", len(backend.asked))
	}

	for i := range tracks {
		if !strings.Contains(backend.asked[0].user, tracks[i].Title) {
			t.Errorf("%q never reached the mood prompt", tracks[i].Title)
		}
	}
}

// TestRankTracksKeepsTheResultsItCannotRank: a ranking we could not get is a
// reason to keep Spotify's own order, not a reason to drop the search results.
func TestRankTracksKeepsTheResultsItCannotRank(t *testing.T) {
	tracks := createSampleTracks()

	for name, build := range map[string]func() (*chatClient, *fakeCompleter){
		"unreachable": withFailure,
		"empty reply": func() (*chatClient, *fakeCompleter) { return withReply("") },
		"prose reply": func() (*chatClient, *fakeCompleter) { return withReply("I cannot rank these") },
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := build()

			ranked := client.RankTracks(context.Background(), "a query", tracks)
			if len(ranked) != len(tracks) {
				t.Fatalf("%s dropped results: %d of %d", name, len(ranked), len(tracks))
			}

			for i := range tracks {
				if ranked[i].ID != tracks[i].ID {
					t.Fatalf("%s should have kept the original order, got %v", name, ranked)
				}
			}
		})
	}
}

// TestRankTracksReordersWhenItCan is the other half: the fallback is only
// acceptable because the real thing works.
func TestRankTracksReordersWhenItCan(t *testing.T) {
	tracks := createSampleTracks()[:3]
	client, backend := withReply("3,1,2")

	ranked := client.RankTracks(context.Background(), "a query", tracks)

	want := []string{tracks[2].ID, tracks[0].ID, tracks[1].ID}
	for i, id := range want {
		if ranked[i].ID != id {
			t.Fatalf("ranked order is %v, want %v", ranked, want)
		}
	}

	if backend.asked[0].kind != callRanking {
		t.Errorf("ranking asked as %q", backend.asked[0].kind)
	}
}

// TestRankTracksWithNothingToOrderAsksNobody: one result is already in order.
func TestRankTracksWithNothingToOrderAsksNobody(t *testing.T) {
	one := createSampleTracks()[:1]
	client, backend := withReply("1")

	if ranked := client.RankTracks(context.Background(), "a query", one); len(ranked) != 1 {
		t.Fatalf("a single result came back as %d", len(ranked))
	}

	if len(backend.asked) != 0 {
		t.Error("RankTracks asked how to order one track")
	}
}

// TestExtractSongQueryFallsBackToTheTextAsTyped: Spotify's own search copes with
// raw text perfectly well, so a failed tidy-up is not worth failing the request
// over.
func TestExtractSongQueryFallsBackToTheTextAsTyped(t *testing.T) {
	const asked = "play that Queen song about the bike"

	for name, build := range map[string]func() (*chatClient, *fakeCompleter){
		"unreachable": withFailure,
		"empty reply": func() (*chatClient, *fakeCompleter) { return withReply("") },
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := build()

			got, err := client.ExtractSongQuery(context.Background(), asked)
			if err != nil {
				t.Fatalf("%s turned into an error: %v", name, err)
			}

			if got != asked {
				t.Errorf("%s gave %q, want the text as typed", name, got)
			}
		})
	}
}

// TestExtractSongQueryUsesTheTidiedQuery, and refuses a blank one.
func TestExtractSongQueryUsesTheTidiedQuery(t *testing.T) {
	client, backend := withReply("Queen Bicycle Race")

	got, err := client.ExtractSongQuery(context.Background(), "that Queen song about the bike")
	if err != nil {
		t.Fatalf("ExtractSongQuery: %v", err)
	}

	if got != "Queen Bicycle Race" {
		t.Errorf("ExtractSongQuery gave %q", got)
	}

	if backend.asked[0].kind != callExtraction {
		t.Errorf("extraction asked as %q", backend.asked[0].kind)
	}

	client, backend = withReply("anything")
	if _, err := client.ExtractSongQuery(context.Background(), "  "); err == nil {
		t.Error("ExtractSongQuery accepted a blank request")
	}

	if len(backend.asked) != 0 {
		t.Error("ExtractSongQuery spent a request on a blank message")
	}
}

// TestTheAnswerDoesNotDependOnWhoAnswered is the property the shared design
// exists to guarantee. Two backends, one reply, identical answers -- otherwise
// "the bot behaves differently since I switched providers" becomes possible, and
// prompts and parsing would have to be diffed by hand to find out why.
func TestTheAnswerDoesNotDependOnWhoAnswered(t *testing.T) {
	const reply = `{"is_priority_request": true, "is_help_request": true,` +
		` "is_not_music_request": true, "confidence": 0.9}`

	first := newChatClient(&fakeCompleter{name: "first", reply: reply}, zap.NewNop())
	second := newChatClient(&fakeCompleter{name: "second", reply: reply}, zap.NewNop())

	for _, which := range classifiers() {
		t.Run(which.name, func(t *testing.T) {
			a, errA := which.ask(first, context.Background(), "play this next")
			b, errB := which.ask(second, context.Background(), "play this next")

			if a != b || (errA == nil) != (errB == nil) {
				t.Fatalf("%s answered %v/%v then %v/%v", which.name, a, errA, b, errB)
			}
		})
	}
}

// TestEveryQuestionHasAName keeps the logs readable. "unknown" in a log line is
// the difference between a diagnosable failure and five unexplained errors.
func TestEveryQuestionHasAName(t *testing.T) {
	seen := map[string]bool{}

	for _, kind := range []callKind{
		callChatter, callPriority, callHelp, callMood, callRanking, callExtraction, callCrewName,
		callStyleCheck, callStyleName, callGuess,
	} {
		name := kind.String()
		if name == "unknown" || name == "" {
			t.Errorf("call kind %d has no name", kind)
		}

		if seen[name] {
			t.Errorf("two questions are both called %q", name)
		}

		seen[name] = true
	}
}

// TestEveryQuestionIsTunedForOpenAI: a question with no token budget is a
// question answered with an empty reply, which every caller reads as a
// graceful failure rather than a bug.
func TestEveryQuestionIsTunedForOpenAI(t *testing.T) {
	backend := &openaiCompleter{
		config: &core.LLMConfig{APIKey: "test-key"},
		logger: zap.NewNop(),
	}

	for _, kind := range []callKind{
		callChatter, callPriority, callHelp, callMood, callRanking, callExtraction, callCrewName,
		callStyleCheck, callStyleName, callGuess,
	} {
		temperature, maxTokens := backend.tuning(kind)

		if maxTokens <= 0 {
			t.Errorf("%q has no room to answer in", kind)
		}

		// OpenAI accepts 0-2; the other backend accepts no temperature at all,
		// which is why this stays on this side of the seam.
		if temperature < 0 || temperature > 2 {
			t.Errorf("%q asks for temperature %v, which OpenAI will refuse", kind, temperature)
		}
	}
}

// TestOpenAIResolvesItsModel: the configured field is usually empty, and the
// resolved default is what a log line has to name. `"model": ""` is how a
// retired default went unnoticed through every single call.
func TestOpenAIResolvesItsModel(t *testing.T) {
	unset := &openaiCompleter{config: &core.LLMConfig{}, logger: zap.NewNop()}
	if got := unset.model(); got != defaultOpenAIModel {
		t.Errorf("unconfigured model resolved to %q, want %q", got, defaultOpenAIModel)
	}

	set := &openaiCompleter{config: &core.LLMConfig{Model: "gpt-4o"}, logger: zap.NewNop()}
	if got := set.model(); got != "gpt-4o" {
		t.Errorf("configured model resolved to %q", got)
	}
}

// TestNewProviderPicksABackend covers the selection switch, which has never had
// a test -- and which is where `anthropic` passes every validation check and
// then refuses to start.
func TestNewProviderPicksABackend(t *testing.T) {
	for name, tc := range map[string]struct {
		provider string
		wantErr  bool
	}{
		"openai":     {providerOpenAI, false},
		"anthropic":  {providerAnthropic, false},
		"ollama":     {providerOllama, true},
		"unset":      {"", true},
		"none":       {"none", true},
		"made up":    {"gpt-9000", true},
		"wrong case": {"OpenAI", true},
	} {
		t.Run(name, func(t *testing.T) {
			provider, err := NewProvider(&core.LLMConfig{
				Provider: tc.provider,
				APIKey:   "test-key",
			}, zap.NewNop())

			if tc.wantErr {
				if err == nil {
					t.Fatalf("%q was accepted as a provider", tc.provider)
				}

				return
			}

			if err != nil {
				t.Fatalf("%q was refused: %v", tc.provider, err)
			}

			if provider.client == nil {
				t.Fatal("the provider came up with no client")
			}
		})
	}
}

// TestNewProviderNeedsAKey: an unauthenticated client fails on every call
// instead of once at startup.
func TestNewProviderNeedsAKey(t *testing.T) {
	if _, err := NewProvider(&core.LLMConfig{Provider: providerOpenAI}, zap.NewNop()); err == nil {
		t.Error("a provider came up with no API key")
	}
}

// sampleMoodTracks are distinctive enough to find in a prompt.
func sampleMoodTracks() []core.Track {
	return []core.Track{
		{ID: "t1", Artist: "Jorja Smith", Title: "Be Honest", Album: "Lost & Found"},
		{ID: "t2", Artist: "Celeste", Title: "Love Is Back"},
		{ID: "t3", Artist: "Little Simz", Title: "Woman", Album: "Sometimes I Might Be Introvert"},
	}
}

// TestABackendRefusesAnotherProvidersKey is the end of the resolution chain:
// KeyFor declines to lend a key across providers, and the constructor has to
// act on that rather than reaching for the shared field itself. Sending
// Anthropic's key to OpenAI would be rejected on every call, and every caller
// reads a rejection as a graceful failure.
func TestABackendRefusesAnotherProvidersKey(t *testing.T) {
	onlyAnthropic := &core.LLMConfig{
		Provider:        providerOpenAI,
		AnthropicAPIKey: "ant-key",
	}
	if _, err := newOpenAICompleter(onlyAnthropic, zap.NewNop()); err == nil {
		t.Error("the OpenAI backend accepted an Anthropic key")
	}

	onlyOpenAI := &core.LLMConfig{
		Provider:     providerAnthropic,
		OpenAIAPIKey: "oai-key",
	}
	if _, err := newAnthropicCompleter(onlyOpenAI, zap.NewNop()); err == nil {
		t.Error("the Anthropic backend accepted an OpenAI key")
	}
}

// TestABackendUsesItsOwnKeyWhenItHasOne, and the shared one when it does not.
func TestABackendUsesItsOwnKeyWhenItHasOne(t *testing.T) {
	for name, config := range map[string]*core.LLMConfig{
		"its own key":  {Provider: providerAnthropic, AnthropicAPIKey: "ant-key"},
		"shared key":   {Provider: providerAnthropic, APIKey: "shared"},
		"its own wins": {Provider: providerAnthropic, APIKey: "shared", AnthropicAPIKey: "ant-key"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := newAnthropicCompleter(config, zap.NewNop()); err != nil {
				t.Errorf("the Anthropic backend refused the %s: %v", name, err)
			}
		})
	}
}

// probeWith builds a provider over a backend and records what it logs.
func probeWith(backend completer, at zapcore.Level) (*Provider, *observer.ObservedLogs) {
	recorder, logs := observer.New(at)

	return &Provider{
		config: &core.LLMConfig{},
		// The chatClient's own logging goes nowhere, so only the probe's line
		// is observed.
		logger:  zap.New(recorder),
		client:  newChatClient(backend, zap.NewNop()),
		backend: backend,
	}, logs
}

// TestProbeNamesTheProviderTheModelAndTheError is the whole point of the probe.
//
// The information was in the logs during the last outage and still took an
// evening to find, because it was five separate per-call failures and the one
// field that would have named the cause read `"model": ""`. One line, at
// startup, with all three facts in it.
func TestProbeNamesTheProviderTheModelAndTheError(t *testing.T) {
	provider, logs := probeWith(
		&fakeCompleter{name: "pretend", err: errors.New("404 model not found")},
		zapcore.ErrorLevel)

	provider.Probe(context.Background())

	entries := logs.All()
	if len(entries) != 1 {
		t.Fatalf("the probe logged %d lines, want exactly 1", len(entries))
	}

	// Error, not Fatal or DPanic: a zap.Fatal here would take the bot down over
	// a blip at boot, and a silent room is worse than a degraded one.
	if entries[0].Level != zapcore.ErrorLevel {
		t.Errorf("the probe logged at %v", entries[0].Level)
	}

	fields := entries[0].ContextMap()
	for key, want := range map[string]string{
		"provider": "pretend",
		"model":    "fake-model-1",
		"error":    "404 model not found",
	} {
		if got, ok := fields[key]; !ok || got != want {
			t.Errorf("the probe logged %s=%v, want %q", key, got, want)
		}
	}
}

// TestProbeDoesNotStopTheBotComingUp. A failed probe is information, not a
// gate: the music matters more than the disambiguation, and every AI call has a
// fallback for exactly this.
func TestProbeDoesNotStopTheBotComingUp(t *testing.T) {
	backend := &fakeCompleter{err: errors.New("the model is on fire")}
	provider, _ := probeWith(backend, zapcore.ErrorLevel)

	provider.Probe(context.Background())

	// Still usable afterwards, degrading as designed rather than refusing.
	mood, err := provider.GenerateTrackMood(context.Background(), sampleMoodTracks())
	if err != nil {
		t.Fatalf("the provider stopped working after a failed probe: %v", err)
	}

	if mood != fallbackSearchQuery {
		t.Errorf("mood after a failed probe is %q", mood)
	}
}

// TestProbeConfirmsTheModelItReached, so that a healthy start is also on the
// record -- the absence of an error line is not evidence that anything was
// asked.
func TestProbeConfirmsTheModelItReached(t *testing.T) {
	provider, logs := probeWith(
		&fakeCompleter{name: "pretend", reply: `{"is_not_music_request": true}`},
		zapcore.InfoLevel)

	provider.Probe(context.Background())

	entries := logs.All()
	if len(entries) != 1 {
		t.Fatalf("a successful probe logged %d lines, want exactly 1", len(entries))
	}

	if entries[0].Level != zapcore.InfoLevel {
		t.Errorf("a successful probe logged at %v", entries[0].Level)
	}

	if got := entries[0].ContextMap()["model"]; got != "fake-model-1" {
		t.Errorf("a successful probe logged model=%v", got)
	}
}

// TestProbeAsksSomethingReal: a probe that skipped the prompt or the parsing
// would pass while the thing it is probing is broken. It goes through the same
// client the room does.
func TestProbeAsksSomethingReal(t *testing.T) {
	backend := &fakeCompleter{reply: `{"is_not_music_request": true}`}
	provider, _ := probeWith(backend, zapcore.InfoLevel)

	provider.Probe(context.Background())

	if len(backend.asked) != 1 {
		t.Fatalf("the probe put %d questions, want 1", len(backend.asked))
	}

	if backend.asked[0].system == "" {
		t.Error("the probe sent no instruction, so it never exercised a prompt")
	}

	if strings.TrimSpace(backend.asked[0].user) == "" {
		t.Error("the probe sent nothing to classify, which is answered without a call")
	}
}

func TestNameCrewTellsTheModelWhichNamesAreTaken(t *testing.T) {
	client, backend := withReply("Velvet Hour")
	tracks := []core.Track{{Title: "Le Freak", Artist: "Chic"}}

	name, err := client.NameCrew(context.Background(), tracks, []string{"Disco Revival", "Bass Brigade"})
	if err != nil || name != "Velvet Hour" {
		t.Fatalf("NameCrew = %q, %v; want the model's name", name, err)
	}

	if user := backend.asked[0].user; !strings.Contains(user, "Disco Revival") || !strings.Contains(user, "Bass Brigade") {
		t.Fatalf("the model was not told the taken names:\n%s", user)
	}
}

func TestNameCrewRefusesATakenName(t *testing.T) {
	client, _ := withReply("disco revival")
	tracks := []core.Track{{Title: "Le Freak", Artist: "Chic"}}

	if name, err := client.NameCrew(context.Background(), tracks, []string{"Disco Revival"}); err == nil {
		t.Fatalf("NameCrew = %q, want an error for a name that is taken", name)
	}
}

func TestNameCrewWithNothingTakenSaysNothingAboutIt(t *testing.T) {
	client, backend := withReply("Velvet Hour")

	if _, err := client.NameCrew(context.Background(), []core.Track{{Title: "Le Freak", Artist: "Chic"}}, nil); err != nil {
		t.Fatal(err)
	}

	if strings.Contains(backend.asked[0].user, "taken") {
		t.Fatalf("with nothing taken the message still mentions it:\n%s", backend.asked[0].user)
	}
}

// TestAMoodSteersTheSearchPhrase: with a mood set the model is told where the
// room should go, and without one it is told nothing extra.
func TestAMoodSteersTheSearchPhrase(t *testing.T) {
	client, backend := withReply("mellow lounge grooves")

	if _, err := client.GenerateTrackMoodToward(context.Background(), sampleMoodTracks(), "a relaxed lounge", nil); err != nil {
		t.Fatalf("GenerateTrackMoodToward: %v", err)
	}

	if _, err := client.GenerateTrackMood(context.Background(), sampleMoodTracks()); err != nil {
		t.Fatalf("GenerateTrackMood: %v", err)
	}

	if len(backend.asked) != 2 {
		t.Fatalf("asked %d times, want 2", len(backend.asked))
	}

	if !strings.Contains(backend.asked[0].user, "a relaxed lounge") || backend.asked[0].kind != callMood {
		t.Errorf("the steered prompt does not carry the mood: %q", backend.asked[0].user)
	}

	if strings.Contains(backend.asked[1].user, "mood:") {
		t.Errorf("an unsteered prompt mentions a mood: %q", backend.asked[1].user)
	}
}

// TestTheSearchPhraseIsToldItsRecentOnes: left alone, each phrase followed
// from the songs the last one found and settled on one for a whole night.
func TestTheSearchPhraseIsToldItsRecentOnes(t *testing.T) {
	client, backend := withReply("motown christmas soul")

	recent := []string{"cozy festive pop sing-alongs", "warm modern holiday pop"}
	if _, err := client.GenerateTrackMoodToward(context.Background(), sampleMoodTracks(), "christmas", recent); err != nil {
		t.Fatalf("GenerateTrackMoodToward: %v", err)
	}

	if !strings.Contains(backend.asked[0].user, "Do not reuse or closely rephrase any of these recent searches: "+
		"cozy festive pop sing-alongs; warm modern holiday pop.") {
		t.Fatalf("the prompt does not name the recent phrases:\n%s", backend.asked[0].user)
	}
}
