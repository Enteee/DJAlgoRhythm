package webchat

import (
	"bytes"
	"io/fs"
	"net/http"
	"strings"
	"testing"
)

func TestChatPageRequiresASession(t *testing.T) {
	room := newTestRoom(t, nil)

	if res := room.get(t, chatPath, ""); res.status != http.StatusUnauthorized {
		t.Errorf("GET %s without a session returned %d, want %d",
			chatPath, res.status, http.StatusUnauthorized)
	}
}

func TestChatPageIsServedToMembers(t *testing.T) {
	room := newTestRoom(t, nil)
	cookie := room.join(t, room.frontend.invites.guestToken)

	res := room.getBody(t, chatPath, cookie)

	if res.status != http.StatusOK {
		t.Fatalf("GET %s returned %d, want %d", chatPath, res.status, http.StatusOK)
	}

	// Either the built bundle or the built-in fallback, but always a usable
	// document that boots the client.
	for _, want := range []string{"<!doctype html", "DJAlgoRhythm"} {
		if !strings.Contains(strings.ToLower(res.body), strings.ToLower(want)) {
			t.Errorf("Chat page does not contain %q", want)
		}
	}
}

func TestBuiltBundleIsServedWhenPresent(t *testing.T) {
	entries, err := fs.ReadDir(uiFiles, "public/assets")
	if err != nil {
		t.Skip("SPA bundle not built; run make build-frontend to cover this path")
	}

	room := newTestRoom(t, nil)
	cookie := room.join(t, room.frontend.invites.guestToken)

	// The shell must reference the bundle under the route that serves it.
	shell := room.getBody(t, chatPath, cookie)
	if !strings.Contains(shell.body, assetPrefix) {
		t.Errorf("Built shell does not reference %q", assetPrefix)
	}

	for _, entry := range entries {
		res := room.getBody(t, assetPrefix+entry.Name(), cookie)
		if res.status != http.StatusOK {
			t.Errorf("GET %s%s returned %d, want %d",
				assetPrefix, entry.Name(), res.status, http.StatusOK)
		}

		if res.body == "" {
			t.Errorf("GET %s%s served an empty body", assetPrefix, entry.Name())
		}
	}
}

// TestFaviconIsServedAsAnImage guards the one way this could silently break.
//
// Vite copies anything in ui/public to the bundle root rather than under
// assets/, so without its own route the request falls through to the "/chat/"
// subtree pattern and is answered with the page — a 200 carrying HTML, which a
// browser quietly renders as a missing icon rather than an error.
func TestFaviconIsServedAsAnImage(t *testing.T) {
	room := newTestRoom(t, nil)

	res := room.getBody(t, faviconPath, "")

	if res.status != http.StatusOK {
		t.Fatalf("favicon status = %d, want 200", res.status)
	}

	if got := res.header.Get("Content-Type"); got != "image/png" {
		t.Fatalf("favicon Content-Type = %q, want image/png", got)
	}

	body := []byte(res.body)

	// The PNG magic number, so a page served in its place fails here rather
	// than passing on a believable content type.
	if !bytes.HasPrefix(body, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("favicon body is not a PNG; first bytes: %q", body[:min(16, len(body))])
	}
}

// TestFaviconNeedsNoSession lets the browser fetch the icon on the error page
// an unauthenticated visitor gets, and keeps it cacheable.
func TestFaviconNeedsNoSession(t *testing.T) {
	room := newTestRoom(t, nil)

	res := room.get(t, faviconPath, "")

	if res.status != http.StatusOK {
		t.Fatalf("favicon without a session = %d, want 200", res.status)
	}

	if res.header.Get("Cache-Control") == "no-store" {
		t.Error("the icon is marked no-store, so every phone refetches it on every page load")
	}
}
