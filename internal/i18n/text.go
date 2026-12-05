package i18n

import "strings"

// maxTextDepth bounds how deep nested Texts are rendered. A Text cannot cycle,
// since every one is built from literals, but the cap makes Render obviously
// terminating rather than only provably so.
const maxTextDepth = 8

// Text is a user-facing message that has not been rendered yet.
//
// It exists because language is a property of a viewer, not of the process. The
// room is read in several languages at once, so whoever produces a message
// cannot know what language to write it in; it says *what* to say, and the
// frontend renders it once per person who will see it.
//
// A nil Text renders to the empty string.
type Text []Segment

// Segment is one piece of a Text: either a catalog key with its arguments, or a
// value that is already final, such as a track title or a display name.
type Segment struct {
	// Key is a catalog message key. An empty Key means Value is used verbatim.
	Key string
	// Args are Key's format arguments. An argument that is itself a Text is
	// rendered first, in the same language, which is how a message composed
	// from other messages stays localized all the way down.
	Args []any
	// Value is already-final text, used when Key is empty.
	Value string
}

// T builds a Text from a catalog key and its arguments.
func T(key string, args ...any) Text {
	return Text{{Key: key, Args: args}}
}

// Raw builds a Text from text that is already final.
//
// This is for data — a track title, a user's name, a URL — not for prose. A
// whole message built with Raw is a message that cannot be translated, which is
// why the frontends assert against it.
func Raw(value string) Text {
	if value == "" {
		return nil
	}

	return Text{{Value: value}}
}

// Concat joins Texts into one, flattening as it goes so that nesting depth
// tracks real composition rather than how a caller happened to build a list.
func Concat(parts ...Text) Text {
	var out Text

	for _, part := range parts {
		out = append(out, part...)
	}

	return out
}

// Localized reports whether any segment comes from the catalog. A Text that is
// entirely raw would read the same in every language, which for a bot message
// means it was built by hand and never translated.
func (t Text) Localized() bool {
	for _, segment := range t {
		if segment.Key != "" {
			return true
		}
	}

	return false
}

// Empty reports whether the Text would render to nothing.
func (t Text) Empty() bool {
	for _, segment := range t {
		if segment.Key != "" || segment.Value != "" {
			return false
		}
	}

	return true
}

// Keys returns the catalog keys the Text draws on, outermost first. Tests and
// the web chat's recording fake assert on these rather than on rendered prose,
// which keeps them from breaking every time a translation is reworded.
func (t Text) Keys() []string {
	out := []string{}

	for _, segment := range t {
		if segment.Key != "" {
			out = append(out, segment.Key)
		}
	}

	return out
}

// Render renders a Text in this localizer's language.
func (l *Localizer) Render(t Text) string {
	return l.render(t, 0)
}

func (l *Localizer) render(t Text, depth int) string {
	if depth > maxTextDepth {
		// Unreachable for any Text this project builds; a visible marker beats
		// silent truncation if that ever stops being true.
		return "…"
	}

	var out strings.Builder

	for _, segment := range t {
		if segment.Key == "" {
			out.WriteString(segment.Value)

			continue
		}

		out.WriteString(l.T(segment.Key, l.renderArgs(segment.Args, depth)...))
	}

	return out.String()
}

// renderArgs resolves any argument that is itself a Text, leaving everything
// else for fmt to handle.
func (l *Localizer) renderArgs(args []any, depth int) []any {
	if len(args) == 0 {
		return nil
	}

	out := make([]any, len(args))

	for i, arg := range args {
		if nested, ok := arg.(Text); ok {
			out[i] = l.render(nested, depth+1)

			continue
		}

		out[i] = arg
	}

	return out
}

// String renders a Text in the default language. It exists for logs and error
// messages, never for anything a guest reads — those go through a viewer's own
// localizer.
func (t Text) String() string {
	return For(DefaultLanguage).Render(t)
}
