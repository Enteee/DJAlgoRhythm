package webchat

import (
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
