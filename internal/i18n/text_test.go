package i18n

import (
	"strings"
	"testing"
)

func TestRenderKeyedText(t *testing.T) {
	got := For(German).Render(T("success.duplicate"))

	want := For(German).T("success.duplicate")
	if got != want {
		t.Errorf("Render = %q, want %q", got, want)
	}
}

func TestRenderNilTextIsEmpty(t *testing.T) {
	// The catalogs compose optional parts — an album, a year — by passing a
	// Text that may be absent. Rendering nothing is what makes that work
	// without a sentinel.
	if got := For(English).Render(nil); got != "" {
		t.Errorf("Render(nil) = %q, want empty", got)
	}

	if !Text(nil).Empty() {
		t.Error("nil Text should report Empty")
	}

	if Raw("").Empty() != true {
		t.Error("Raw(\"\") should report Empty")
	}
}

func TestRenderNestsTextArguments(t *testing.T) {
	// This is the shape the real prompts use: format.album is its own catalog
	// entry whose output lands inside prompt.enhanced_approval.
	prompt := T("prompt.enhanced_approval",
		"Queen", "Bohemian Rhapsody",
		T("format.album", "A Night at the Opera"),
		T("format.year", 1975),
		T("format.url", "https://open.spotify.com/track/x"),
		"operatic rock",
	)

	for _, lang := range GetSupportedLanguages() {
		got := For(lang).Render(prompt)

		if strings.Contains(got, "%!") {
			t.Errorf("%s rendered a formatting error: %s", lang, got)
		}

		// The nested Text has to have been resolved, not printed as a struct.
		if strings.Contains(got, "format.album") || strings.Contains(got, "[{") {
			t.Errorf("%s did not render the nested Text: %s", lang, got)
		}

		if !strings.Contains(got, "A Night at the Opera") || !strings.Contains(got, "1975") {
			t.Errorf("%s lost a nested argument: %s", lang, got)
		}
	}
}

func TestRenderNestedTextFollowsTheViewersLanguage(t *testing.T) {
	// A nested Text must not keep the language of whoever built it: the whole
	// point is that the viewer decides.
	prompt := T("prompt.enhanced_approval",
		"Queen", "Bohemian Rhapsody",
		T("format.album", "Opera"), nil, nil, "rock",
	)

	german := For(German).Render(prompt)
	french := For(French).Render(prompt)

	if german == french {
		t.Fatal("German and French rendered identically, so the language was not applied")
	}

	// French writes "Album : x" with a space before the colon, German does not.
	if !strings.Contains(french, "Album : Opera") {
		t.Errorf("French nested album = %q, want French spacing", french)
	}

	if !strings.Contains(german, "Album: Opera") {
		t.Errorf("German nested album = %q, want German spacing", german)
	}
}

func TestConcatFlattens(t *testing.T) {
	joined := Concat(T("success.duplicate"), Raw(" "), T("error.generic"))

	if len(joined) != 3 {
		t.Fatalf("Concat produced %d segments, want 3 flattened", len(joined))
	}

	rendered := For(English).Render(joined)
	if !strings.Contains(rendered, "Already waiting or playing.") || !strings.Contains(rendered, "Something went wrong") {
		t.Errorf("Concat lost a part: %q", rendered)
	}
}

func TestLocalizedDistinguishesProseFromData(t *testing.T) {
	if Raw("Bohemian Rhapsody").Localized() {
		t.Error("a raw Text should not report Localized")
	}

	if !T("error.generic").Localized() {
		t.Error("a keyed Text should report Localized")
	}

	// Mixed is localized: a mention prefix around a catalog message still
	// translates the part that matters.
	if !Concat(Raw("@ana "), T("error.generic")).Localized() {
		t.Error("a mixed Text should report Localized")
	}
}

func TestKeysReportsWhatWasAsked(t *testing.T) {
	keys := Concat(T("error.generic"), Raw("x"), T("success.duplicate")).Keys()

	if strings.Join(keys, ",") != "error.generic,success.duplicate" {
		t.Errorf("Keys = %v, want the two catalog keys in order", keys)
	}
}

func TestRenderCapsNestingDepth(t *testing.T) {
	// Nest past the cap. Unbounded recursion would overflow the stack and fail
	// this test by crashing, so simply returning is the assertion.
	nested := T("format.album", "end")
	for range maxTextDepth + 4 {
		nested = T("format.album", nested)
	}

	got := For(English).Render(nested)
	if got == "" {
		t.Error("deeply nested Text rendered to nothing")
	}

	// The marker proves the cap engaged rather than the nesting being shallower
	// than intended.
	if !strings.Contains(got, "…") {
		t.Errorf("Render = %q, want the depth marker", got)
	}
}
