package i18n

import (
	"regexp"
	"testing"
)

// singleStar matches *text* that is not part of **text**: Telegram's bold,
// which the web chat (ui/src/lib/markup.js) shows as the asterisks themselves.
var singleStar = regexp.MustCompile(`(^|[^*\\])\*[^*\s][^*\n]*[^*\s\\]\*($|[^*])`)

// TestCatalogsUseTheWebChatsBold keeps Telegram's *bold* out of the catalogs:
// the web chat makes only **text** bold.
func TestCatalogsUseTheWebChatsBold(t *testing.T) {
	t.Parallel()

	for _, language := range registry {
		for key, message := range language.messages {
			if singleStar.MatchString(message) {
				t.Errorf("%s %s uses *bold*, which the web chat shows as asterisks; write **bold**: %q",
					language.code, key, message)
			}
		}
	}
}
