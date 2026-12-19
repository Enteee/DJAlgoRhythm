package webchat

import (
	"os"
	"regexp"
	"testing"
)

// TestTheLabelCatalogsAgree: the UI shows exactly the labels the server
// accepts, each in the same group.
func TestTheLabelCatalogsAgree(t *testing.T) {
	raw, err := os.ReadFile("ui/src/lib/tags.js")
	if err != nil {
		t.Fatal(err)
	}

	entry := regexp.MustCompile(`\{ code: '([a-z]+)', emoji: '[^']+', group: '([a-z]+)' \}`)
	ui := map[string]string{}

	for _, match := range entry.FindAllStringSubmatch(string(raw), -1) {
		ui[match[1]] = match[2]
	}

	if len(ui) != len(tagCatalog) {
		t.Fatalf("the UI has %d labels, the server %d", len(ui), len(tagCatalog))
	}

	for code, group := range tagCatalog {
		if ui[code] != group {
			t.Errorf("label %q: UI group %q, server group %q", code, ui[code], group)
		}
	}
}
