package i18n

import (
	"strings"
	"testing"
)

// The x/text matcher has non-obvious preferences and language.Tag.String()
// canonicalises casing, so these are written as a table and adjusted against
// reality rather than reasoned about.
func TestNormalize(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
		wantK bool
	}{
		{name: "canonical English", input: "en", want: English, wantK: true},
		{name: "canonical German", input: "de", want: German, wantK: true},
		{name: "canonical Swiss German", input: "de-ch", want: SwissGerman, wantK: true},
		{name: "upper case region", input: "de-CH", want: SwissGerman, wantK: true},
		{name: "underscore separator", input: "de_CH", want: SwissGerman, wantK: true},
		{name: "surrounding space", input: "  de-CH  ", want: SwissGerman, wantK: true},
		// The project's own historical code for the Bernese catalog.
		{name: "legacy ch_be alias", input: "ch_be", want: SwissGerman, wantK: true},
		{name: "alemannic alias", input: "gsw", want: SwissGerman, wantK: true},
		// A base language we do carry, reached from a region we do not.
		{name: "Austrian German", input: "de-AT", want: German, wantK: true},
		{name: "US English", input: "en-US", want: English, wantK: true},
		{name: "empty", input: "", want: DefaultLanguage, wantK: false},
		{name: "nonsense", input: "not a language", want: DefaultLanguage, wantK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := NormalizeOK(tt.input)
			if got != tt.want {
				t.Errorf("NormalizeOK(%q) = %q, want %q", tt.input, got, tt.want)
			}

			if ok != tt.wantK {
				t.Errorf("NormalizeOK(%q) resolved = %v, want %v", tt.input, ok, tt.wantK)
			}
		})
	}
}

func TestNormalizeRejectsUnsupportedLanguages(t *testing.T) {
	// Real languages we do not carry have to fall back rather than match
	// something vaguely nearby.
	//
	// fr and it are listed on purpose: a language joins the registry only once
	// its catalog is complete, so until then --language fr must warn rather
	// than quietly serve English. Remove them from this list in the commit that
	// adds their catalogs.
	for _, input := range []string{"fr", "it", "pt", "pt-BR", "ja", "zz"} {
		if got, ok := NormalizeOK(input); got != DefaultLanguage || ok {
			t.Errorf("NormalizeOK(%q) = (%q, %v), want (%q, false)", input, got, ok, DefaultLanguage)
		}
	}
}

func TestMatchAcceptLanguage(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
	}{
		{name: "simple", header: "de", want: German},
		{name: "Swiss browser", header: "de-CH,de;q=0.9,en;q=0.8", want: SwissGerman},
		{name: "quality order respected", header: "pt;q=0.9,de;q=0.8", want: German},
		{name: "region we do not carry", header: "de-AT,de;q=0.9", want: German},
		{name: "unsupported only", header: "ja,pt;q=0.8", want: DefaultLanguage},
		{name: "empty", header: "", want: DefaultLanguage},
		{name: "malformed", header: ";;;", want: DefaultLanguage},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Match(tt.header); got != tt.want {
				t.Errorf("Match(%q) = %q, want %q", tt.header, got, tt.want)
			}
		})
	}
}

func TestFallbackChain(t *testing.T) {
	tests := []struct {
		code string
		want []string
	}{
		// A dialect goes through its parent before English, which is what lets
		// it carry only what it says differently.
		{code: SwissGerman, want: []string{SwissGerman, German, English}},
		{code: German, want: []string{German, English}},
		{code: English, want: []string{English}},
		{code: "nonsense", want: []string{"nonsense", English}},
	}

	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			got := chain(tt.code)
			if strings.Join(got, ">") != strings.Join(tt.want, ">") {
				t.Errorf("chain(%q) = %v, want %v", tt.code, got, tt.want)
			}
		})
	}
}

func TestSwissGermanInheritsFromGerman(t *testing.T) {
	// Pick a key the dialect does not define, so the chain has to do the work.
	// If the dialect ever grows complete this test still holds: it only asserts
	// that an inherited key is not English.
	const key = "error.generic"

	swiss := For(SwissGerman).T(key)
	if swiss == "" || swiss == key {
		t.Fatalf("Swiss German %q did not resolve: %q", key, swiss)
	}

	if _, defined := catalog(SwissGerman)[key]; !defined {
		if swiss != For(German).T(key) {
			t.Errorf("Swiss German %q = %q, want the German text it inherits", key, swiss)
		}
	}
}

func TestForIsMemoizedAndNormalizing(t *testing.T) {
	if For("de_CH") != For(SwissGerman) {
		t.Error("For returned different localizers for two spellings of the same language")
	}

	if got := For("de-CH").Lang(); got != SwissGerman {
		t.Errorf("For(\"de-CH\").Lang() = %q, want %q", got, SwissGerman)
	}

	// A nil localizer is what a zero-valued struct field yields; it must read
	// as English rather than panic.
	var absent *Localizer
	if got := absent.Lang(); got != DefaultLanguage {
		t.Errorf("nil localizer Lang() = %q, want %q", got, DefaultLanguage)
	}
}

func TestRegistryStartsWithEnglish(t *testing.T) {
	// language.NewMatcher returns the first tag when it has no confidence, so
	// the first entry is the de-facto fallback.
	if registry[0].code != DefaultLanguage {
		t.Errorf("registry[0] = %q, want %q so the matcher defaults to it", registry[0].code, DefaultLanguage)
	}
}
