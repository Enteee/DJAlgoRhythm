package i18n

import (
	"strings"
	"sync"

	"golang.org/x/text/language"
)

// Language codes this package accepts. These are the canonical spellings: all
// lowercase, hyphen-separated, and they are what crosses every boundary — the
// configuration flag, the session cookie, the wire protocol.
//
// Deliberately not derived from language.Tag.String(), which canonicalises
// "de-ch" to "de-CH". Keeping our own spelling means a value read from a cookie
// compares equal to one read from a flag without either side remembering which
// casing the other used.
const (
	// English is the fallback for every other language.
	English = "en"
	// German is standard High German.
	German = "de"
	// SwissGerman is Bärndütsch, which falls back to German rather than
	// English: the dialect only has to differ where it differs.
	SwissGerman = "de-ch"
	// Walliser is Wallissertiitsch (Walliserdeutsch, Upper Valais German).
	// "wae" is the ISO 639-3 and CLDR code for Walser German, the highest
	// Alemannic family it belongs to; like Bärndütsch it falls back to
	// German.
	Walliser = "wae"
	// French is standard French.
	French = "fr"
	// Italian is standard Italian.
	Italian = "it"

	// DefaultLanguage is used when nothing better can be resolved.
	DefaultLanguage = English
)

// entry is one supported language: its canonical code, the BCP-47 tag used for
// matching, its catalog, and the code consulted when a key is missing from it.
type entry struct {
	code     string
	tag      language.Tag
	messages map[string]string
	// fallback is the code to try next on a missing key. Empty means English,
	// which is itself the end of every chain.
	fallback string
}

// registry is the single list of supported languages. Adding a language is one
// entry here plus its catalog file; everything else — the CLI's help text, the
// completeness tests, the web chat's language picker — reads from this.
//
// A language belongs here only once its catalog is complete, which is what
// stops --language or a picker offering one that would silently serve English.
//
// English must stay first: language.NewMatcher treats the first tag as the
// default it returns when nothing matches with any confidence.
var registry = []entry{
	{code: English, tag: language.English, messages: englishMessages},
	{code: German, tag: language.German, messages: germanMessages},
	{code: SwissGerman, tag: language.Make("de-CH"), messages: swissGermanMessages, fallback: German},
	{code: Walliser, tag: language.Make("wae"), messages: walliserMessages, fallback: German},
	{code: French, tag: language.French, messages: frenchMessages},
	{code: Italian, tag: language.Italian, messages: italianMessages},
}

// aliases maps older or alternative spellings onto canonical codes.
//
// ch_be was this project's code for the Bernese catalog before it was
// generalised to Swiss German, so existing DJALGORHYTHM_LANGUAGE=ch_be
// deployments keep working. gsw is the correct ISO code for Alemannic, which a
// Swiss browser can genuinely report, but de-CH is what Intl and the CLDR have
// plural and date data for, so that is what we carry.
// Keys are in the form Normalize has already produced, which is why the
// historical "ch_be" appears here with a hyphen.
var aliases = map[string]string{
	"ch-be": SwissGerman,
	"gsw":   SwissGerman,
}

// byCode indexes the registry, and matcher resolves BCP-47 tags against it.
// Both are built once and never mutated, so reads need no lock.
var (
	byCode  = buildIndex()
	matcher = buildMatcher()

	localizers   = map[string]*Localizer{}
	localizersMu sync.Mutex
)

func buildIndex() map[string]*entry {
	index := make(map[string]*entry, len(registry))
	for i := range registry {
		index[registry[i].code] = &registry[i]
	}

	return index
}

func buildMatcher() language.Matcher {
	tags := make([]language.Tag, 0, len(registry))
	for i := range registry {
		tags = append(tags, registry[i].tag)
	}

	return language.NewMatcher(tags)
}

// GetSupportedLanguages returns the canonical codes in registry order, which is
// also the order a language picker should show them in.
func GetSupportedLanguages() []string {
	out := make([]string, 0, len(registry))
	for i := range registry {
		out = append(out, registry[i].code)
	}

	return out
}

// Normalize resolves any spelling of a language to a canonical code, falling
// back to English. It accepts what a config file, a cookie or a client might
// send: "de-CH", "de_CH", "ch_be", "en-US", "".
func Normalize(code string) string {
	resolved, _ := NormalizeOK(code)

	return resolved
}

// NormalizeOK is Normalize plus whether the input resolved to something. The
// CLI uses the second return to warn about a misspelled --language rather than
// silently serving English.
func NormalizeOK(code string) (string, bool) {
	cleaned := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(code), "_", "-"))
	if cleaned == "" {
		return DefaultLanguage, false
	}

	if canonical, ok := aliases[cleaned]; ok {
		return canonical, true
	}

	if _, ok := byCode[cleaned]; ok {
		return cleaned, true
	}

	// Not one of ours verbatim, so let the matcher try: this is what turns
	// "de-AT" into German and "fr-CA" into French.
	tag, err := language.Parse(cleaned)
	if err != nil {
		return DefaultLanguage, false
	}

	return match(tag)
}

// Match resolves an HTTP Accept-Language header to a canonical code. An
// unparsable or unmatchable header yields English.
func Match(acceptLanguage string) string {
	if strings.TrimSpace(acceptLanguage) == "" {
		return DefaultLanguage
	}

	tags, _, err := language.ParseAcceptLanguage(acceptLanguage)
	if err != nil {
		return DefaultLanguage
	}

	for _, tag := range tags {
		if code, ok := match(tag); ok {
			return code
		}
	}

	return DefaultLanguage
}

// match resolves a parsed tag through the matcher. The second return is false
// when the matcher had no real confidence, in which case its answer is just
// the first registry entry rather than a decision.
func match(tag language.Tag) (string, bool) {
	_, index, confidence := matcher.Match(tag)
	if confidence == language.No || index < 0 || index >= len(registry) {
		return DefaultLanguage, false
	}

	return registry[index].code, true
}

// For returns the localizer for a canonical code, memoized. Unknown codes
// resolve through Normalize rather than erroring, so a stale cookie degrades to
// English instead of breaking a connection.
func For(code string) *Localizer {
	canonical := Normalize(code)

	localizersMu.Lock()
	defer localizersMu.Unlock()

	if cached, ok := localizers[canonical]; ok {
		return cached
	}

	built := &Localizer{language: canonical}
	localizers[canonical] = built

	return built
}

// chain returns the codes to consult for a missing key, starting with the
// language itself and ending at English.
func chain(code string) []string {
	out := []string{}

	for current := code; current != ""; {
		out = append(out, current)

		found, ok := byCode[current]
		if !ok {
			break
		}

		current = found.fallback
	}

	if out[len(out)-1] != DefaultLanguage {
		out = append(out, DefaultLanguage)
	}

	return out
}

// catalog returns a language's messages, or nil for an unknown code.
func catalog(code string) map[string]string {
	if found, ok := byCode[code]; ok {
		return found.messages
	}

	return nil
}
