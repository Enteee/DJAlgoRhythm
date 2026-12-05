// Package i18n provides internationalization support for user-facing messages.
//
// Language is a property of a person, not of the process: the same room is read
// in several languages at once, so nothing here holds global state beyond the
// immutable catalogs. Callers get a Localizer per viewer from For.
package i18n

import (
	"fmt"
)

// Localizer renders messages in one language.
//
// It carries only the language code; the catalogs are package-level and
// immutable, so a Localizer is cheap to hold and safe to share.
type Localizer struct {
	language string
}

// NewLocalizer returns a localizer for the given language, accepting any
// spelling Normalize understands.
//
// Prefer For, which memoizes. This exists because a localizer is conceptually
// free and callers should not have to care.
func NewLocalizer(language string) *Localizer {
	return For(language)
}

// Lang returns the canonical language code.
func (l *Localizer) Lang() string {
	if l == nil || l.language == "" {
		return DefaultLanguage
	}

	return l.language
}

// T translates a message key, with optional arguments for formatting.
//
// A key missing from this language is looked up along its fallback chain, so
// Swiss German falls through to German before English and a dialect only has to
// carry what it actually says differently. A key missing everywhere is returned
// as itself, which is ugly on screen but unmistakable in a bug report.
func (l *Localizer) T(key string, args ...any) string {
	for _, code := range chain(l.Lang()) {
		message, ok := catalog(code)[key]
		if !ok {
			continue
		}

		if len(args) == 0 {
			return message
		}

		return fmt.Sprintf(message, args...)
	}

	return key
}
