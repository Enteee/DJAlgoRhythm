package core

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/i18n"
)

// TestCoreCannotRenderMessages is the invariant the whole per-viewer design
// rests on.
//
// If anything in this package builds a Localizer it can render text, and a
// rendered string carries one language to everyone who sees it — which is the
// bug this work exists to remove. The type system cannot express "do not
// render", so the package is read instead.
func TestCoreCannotRenderMessages(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package directory: %v", err)
	}

	set := token.NewFileSet()
	checked := 0

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		file, parseErr := parser.ParseFile(set, name, nil, 0)
		if parseErr != nil {
			t.Fatalf("parse %s: %v", name, parseErr)
		}

		checked++

		reportRenderCalls(t, name, file)
	}

	// A guard that silently inspects nothing is worse than no guard.
	if checked == 0 {
		t.Fatal("inspected no source files")
	}
}

// reportRenderCalls fails the test for each call that would render text.
func reportRenderCalls(t *testing.T, name string, file *ast.File) {
	t.Helper()

	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}

		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}

		switch selector.Sel.Name {
		case "NewLocalizer", "For", "Render":
			t.Errorf("%s calls i18n.%s; internal/core must hand out "+
				"unrendered i18n.Text so each viewer reads their own language",
				name, selector.Sel.Name)
		}

		return true
	})
}

// moodFixture is a plausible LLM mood phrase, which stays in the model's own
// language by design.
const moodFixture = "operatic rock"

// fixtureTrack is a fully populated track, so the optional parts of every
// message are exercised rather than skipped.
func fixtureTrack() *Track {
	return &Track{
		ID:     "track-1",
		Title:  "Bohemian Rhapsody",
		Artist: "Queen",
		Album:  "A Night at the Opera",
		Year:   1975,
		URL:    "https://open.spotify.com/track/track-1",
	}
}

// newMessageTestDispatcher builds a dispatcher able to format messages.
func newMessageTestDispatcher(t *testing.T) *Dispatcher {
	t.Helper()

	return &Dispatcher{
		config:   &Config{Chat: ChatConfig{CommunityApproval: 3}},
		logger:   zap.NewNop(),
		frontend: nil,
	}
}

// assertRendersEverywhere checks a Text in all five languages.
//
// This is the net under the move of rendering to the edge: core now assembles
// arguments far from where they are formatted, so an arity or verb mismatch is
// invisible until a guest reads it. One assertion per producer catches it.
func assertRendersEverywhere(t *testing.T, what string, text i18n.Text) {
	t.Helper()

	if !text.Localized() {
		t.Errorf("%s produced no catalog text, so it cannot be translated: %q", what, text.String())
	}

	for _, lang := range i18n.GetSupportedLanguages() {
		rendered := i18n.For(lang).Render(text)

		if strings.Contains(rendered, "%!") {
			t.Errorf("%s in %s rendered a formatting error: %s", what, lang, rendered)
		}

		if strings.Contains(rendered, "(MISSING)") || strings.Contains(rendered, "(EXTRA") {
			t.Errorf("%s in %s has an argument mismatch: %s", what, lang, rendered)
		}
	}
}

func TestTrackDescriptionPartsRenderEverywhere(t *testing.T) {
	dispatcher := newMessageTestDispatcher(t)
	track := fixtureTrack()

	assertRendersEverywhere(t, "trackAlbum", dispatcher.trackAlbum(track))
	assertRendersEverywhere(t, "trackYear", dispatcher.trackYear(track))
	assertRendersEverywhere(t, "trackURL", dispatcher.trackURL(track))
}

func TestTrackDescriptionPartsVanishWhenAbsent(t *testing.T) {
	dispatcher := newMessageTestDispatcher(t)
	bare := &Track{ID: "track-1", Title: "Untitled", Artist: "Nobody"}

	// A nil Text renders to nothing, which is how the prompts express "this
	// track has no album" without a sentinel string.
	for name, part := range map[string]i18n.Text{
		"trackAlbum": dispatcher.trackAlbum(bare),
		"trackYear":  dispatcher.trackYear(bare),
		"trackURL":   dispatcher.trackURL(bare),
	} {
		if !part.Empty() {
			t.Errorf("%s on a bare track = %q, want nothing", name, part.String())
		}
	}
}

func TestUnknownTrackNamesAreTranslated(t *testing.T) {
	dispatcher := newMessageTestDispatcher(t)

	artist, title := dispatcher.trackNames(&Track{ID: "track-1"})

	// A track Spotify would not describe still gets announced, and the
	// stand-ins have to follow the reader rather than being English constants.
	for name, value := range map[string]any{"artist": artist, "title": title} {
		text, ok := value.(i18n.Text)
		if !ok {
			t.Errorf("unknown %s = %v, want a translatable Text", name, value)

			continue
		}

		if german := i18n.For(i18n.German).Render(text); german == i18n.For(i18n.English).Render(text) {
			t.Errorf("unknown %s reads the same in German and English: %q", name, german)
		}
	}
}

func TestKnownTrackNamesPassThrough(t *testing.T) {
	dispatcher := newMessageTestDispatcher(t)

	artist, title := dispatcher.trackNames(fixtureTrack())

	// Artist and title are data, never translated.
	if artist != "Queen" || title != "Bohemian Rhapsody" {
		t.Errorf("trackNames = (%v, %v), want the track's own names", artist, title)
	}
}

func TestTrackMoodTextKeepsTheModelsWordsButTranslatesIgnorance(t *testing.T) {
	dispatcher := newMessageTestDispatcher(t)

	// The mood phrase comes from the LLM and stays in whatever language it
	// produced: generating it per viewer would mean a model call per language.
	if got := dispatcher.trackMoodText(moodFixture); got != moodFixture {
		t.Errorf("trackMoodText(%q) = %v, want it passed through", moodFixture, got)
	}

	// Not knowing the mood is the app's own statement, so it translates.
	for _, absent := range []string{"", unknownTrackMood} {
		text, ok := dispatcher.trackMoodText(absent).(i18n.Text)
		if !ok {
			t.Errorf("trackMoodText(%q) did not produce a translatable Text", absent)

			continue
		}

		assertRendersEverywhere(t, "trackMoodText", text)
	}
}

func TestCommunityApprovalMessageRendersEverywhere(t *testing.T) {
	dispatcher := newMessageTestDispatcher(t)

	// The widest message in the catalog: seven arguments, three of them nested
	// Texts that may be absent.
	assertRendersEverywhere(t, "formatCommunityApprovalMessage",
		dispatcher.formatCommunityApprovalMessage(fixtureTrack(), moodFixture))

	assertRendersEverywhere(t, "formatCommunityApprovalMessage with a bare track",
		dispatcher.formatCommunityApprovalMessage(&Track{ID: "x", Title: "T", Artist: "A"}, ""))
}

func TestMentionWrapsWithoutRendering(t *testing.T) {
	dispatcher := newMessageTestDispatcher(t)
	origin := &chat.Message{SenderName: "ana", ChatID: "room", ID: "1"}

	wrapped := dispatcher.withMention(origin, i18n.T("success.duplicate"))

	assertRendersEverywhere(t, "withMention", wrapped)

	// The inner message must still follow the viewer; only the mention is data.
	english := i18n.For(i18n.English).Render(wrapped)
	italian := i18n.For(i18n.Italian).Render(wrapped)

	if english == italian {
		t.Fatal("withMention froze the message into one language")
	}

	for _, rendered := range []string{english, italian} {
		if !strings.HasPrefix(rendered, "@ana ") {
			t.Errorf("mention lost: %q", rendered)
		}
	}
}

func TestPlaybackWarningsRenderEverywhere(t *testing.T) {
	dispatcher := newMessageTestDispatcher(t)

	cases := map[string]*PlaybackCompliance{
		"shuffle only": {IsCorrectShuffle: false, IsCorrectRepeat: true},
		"repeat only":  {IsCorrectShuffle: true, IsCorrectRepeat: false},
		// This is the case that used to send admins the literal string
		// "bot.playback_settings_warning", because the key existed in no
		// catalog at all.
		"both wrong": {IsCorrectShuffle: false, IsCorrectRepeat: false},
		"neither":    {IsCorrectShuffle: true, IsCorrectRepeat: true},
	}

	for name, compliance := range cases {
		t.Run(name, func(t *testing.T) {
			text := dispatcher.generatePlaybackSettingsWarningMessage(compliance)

			assertRendersEverywhere(t, "generatePlaybackSettingsWarningMessage", text)

			// The key itself must never reach a reader.
			if rendered := text.String(); strings.HasPrefix(rendered, "bot.") {
				t.Errorf("warning resolved to a bare key: %q", rendered)
			}
		})
	}
}

func TestQueueSyncWarningRendersEverywhere(t *testing.T) {
	spotify := &spotifyStub{}
	dispatcher := newQueueTestDispatcher(t, spotify)

	// Empty, so the "nothing queued" branch is exercised.
	assertRendersEverywhere(t, "generateQueueSyncWarningMessage (empty)",
		dispatcher.generateQueueSyncWarningMessage(context.Background()))

	// More than the cap, so both the per-track lines and the "and N more"
	// line are exercised. The stub refuses GetTrack, so every line takes the
	// unknown-track branch, which is itself the one most likely to be wrong.
	for i := range MaxTracksInWarningMessage + 2 {
		dispatcher.addToShadowQueue(track(string(rune('a'+i)), 3), sourcePlaylist, "")
	}

	assertRendersEverywhere(t, "generateQueueSyncWarningMessage (full)",
		dispatcher.generateQueueSyncWarningMessage(context.Background()))
}
