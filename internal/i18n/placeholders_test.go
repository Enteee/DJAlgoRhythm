package i18n

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// indexedVerb matches an explicitly indexed format verb, e.g. %[2]s.
var indexedVerb = regexp.MustCompile(`%\[(\d+)\]([a-zA-Z])`)

// bareVerb matches a format verb with no argument index, which the catalogs are
// not allowed to use: see englishMessages for why.
var bareVerb = regexp.MustCompile(`%[^%\[]`)

// argument is one formatting slot: which argument it names and how it renders it.
type argument struct {
	index int
	verb  string
}

// signature returns a message's formatting slots, ordered by argument index.
//
// Comparing signatures rather than counting verbs is what catches a translation
// that reuses an argument, drops one, or renders a number where the English
// renders a string — each of which prints %!d(string=...) or %!s(MISSING) into
// a guest's face at the party rather than failing a build.
func signature(message string) []argument {
	seen := map[int]string{}

	for _, match := range indexedVerb.FindAllStringSubmatch(message, -1) {
		index, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}

		seen[index] = match[2]
	}

	out := make([]argument, 0, len(seen))
	for index, verb := range seen {
		out = append(out, argument{index: index, verb: verb})
	}

	sort.Slice(out, func(i, j int) bool { return out[i].index < out[j].index })

	return out
}

// renderSignature renders a signature for an error message.
func renderSignature(args []argument) string {
	parts := make([]string, 0, len(args))
	for _, arg := range args {
		parts = append(parts, fmt.Sprintf("%%[%d]%s", arg.index, arg.verb))
	}

	if len(parts) == 0 {
		return "(none)"
	}

	return strings.Join(parts, " ")
}

// argsFor builds a plausible argument vector for a signature, so a message can
// be rendered without knowing what it is about.
func argsFor(args []argument) []any {
	if len(args) == 0 {
		return nil
	}

	highest := args[len(args)-1].index
	out := make([]any, highest)

	for i := range out {
		// Anything unnamed by the signature still needs a value, because
		// Sprintf walks the whole vector.
		out[i] = "x"
	}

	for _, arg := range args {
		if arg.verb == "d" {
			out[arg.index-1] = 1

			continue
		}

		out[arg.index-1] = "x"
	}

	return out
}

func TestCatalogsUseIndexedPlaceholders(t *testing.T) {
	for _, lang := range GetSupportedLanguages() {
		t.Run(lang, func(t *testing.T) {
			for key, message := range catalog(lang) {
				// %% is a literal percent and is fine; anything else without an
				// index would silently depend on English word order.
				stripped := indexedVerb.ReplaceAllString(message, "")
				stripped = strings.ReplaceAll(stripped, "%%", "")

				if found := bareVerb.FindString(stripped); found != "" {
					t.Errorf("%s[%q] uses the unindexed verb %q; write %%[1]s so translations can reorder",
						lang, key, strings.TrimSpace(found))
				}
			}
		})
	}
}

func TestPlaceholdersMatchEnglish(t *testing.T) {
	reference := catalog(DefaultLanguage)

	for _, lang := range GetSupportedLanguages() {
		if lang == DefaultLanguage {
			continue
		}

		t.Run(lang, func(t *testing.T) {
			for key, message := range catalog(lang) {
				englishMessage, ok := reference[key]
				if !ok {
					// Reported by the completeness test; nothing to compare to.
					continue
				}

				want, got := renderSignature(signature(englishMessage)), renderSignature(signature(message))
				if want != got {
					t.Errorf("%s[%q] formats %s but English formats %s", lang, key, got, want)
				}
			}
		})
	}
}

// TestEveryMessageRenders is the net under every translation: it formats every
// key in every language with a synthesized argument vector and fails on any of
// fmt's error markers. One assertion covers MISSING, EXTRA and BADVERB across
// the whole catalog set, including what the fallback chain resolves.
func TestEveryMessageRenders(t *testing.T) {
	reference := catalog(DefaultLanguage)

	for _, lang := range GetSupportedLanguages() {
		t.Run(lang, func(t *testing.T) {
			localizer := For(lang)

			for key, englishMessage := range reference {
				rendered := localizer.T(key, argsFor(signature(englishMessage))...)

				if strings.Contains(rendered, "%!") {
					t.Errorf("%s[%q] rendered a formatting error: %s", lang, key, rendered)
				}

				if rendered == key {
					t.Errorf("%s[%q] resolved to the key itself, so no catalog in its chain has it", lang, key)
				}
			}
		})
	}
}

func TestSignatureIgnoresLiteralPercent(t *testing.T) {
	// A translation may well want to write "100%%", and that must not read as
	// an argument.
	if got := signature("100%% sure about %[1]s"); renderSignature(got) != "%[1]s" {
		t.Errorf("signature = %s, want %%[1]s", renderSignature(got))
	}
}
