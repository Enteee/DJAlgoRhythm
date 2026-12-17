package core

import "testing"

// TestNamesAreEscapedForTheChatMarkup: the chat renders **…** as bold, so a
// title written with asterisks must reach it escaped, or it opens bold.
func TestNamesAreEscapedForTheChatMarkup(t *testing.T) {
	for name, want := range map[string]string{
		"September": "September",
		"F**k You":  `F\*\*k You`,
		`AC\DC`:     `AC\\DC`,
	} {
		if got := escapeMarkup(name); got != want {
			t.Errorf("escapeMarkup(%q) = %q, want %q", name, got, want)
		}
	}
}
