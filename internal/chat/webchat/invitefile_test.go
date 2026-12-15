package webchat

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteInviteFileHoldsBothLinks(t *testing.T) {
	frontend := newTestFrontend(t, &Config{PublicURL: "http://10.42.0.1", OpenJoin: true})
	path := filepath.Join(t.TempDir(), "invites.json")

	if err := frontend.WriteInviteFile(path); err != nil {
		t.Fatalf("WriteInviteFile returned error: %v", err)
	}

	raw, err := os.ReadFile(path) // #nosec G304 -- a file in the test's own temp dir.
	if err != nil {
		t.Fatalf("Failed to read the invite file: %v", err)
	}

	var links inviteLinks
	if decodeErr := json.Unmarshal(raw, &links); decodeErr != nil {
		t.Fatalf("Invite file is not JSON: %v", decodeErr)
	}

	guest, admin := frontend.InviteLinks()
	if links.Guest != guest || links.Admin != admin {
		t.Errorf("Invite file = %+v, want guest %q and admin %q", links, guest, admin)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Failed to stat the invite file: %v", err)
	}

	if mode := info.Mode().Perm(); mode != inviteFileMode {
		t.Errorf("Invite file mode = %o, want %o", mode, inviteFileMode)
	}
}

func TestWriteInviteFileReplacesAnOldOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invites.json")

	if err := os.WriteFile(path, []byte("stale"), 0o600); err != nil {
		t.Fatalf("Failed to seed the invite file: %v", err)
	}

	if err := newTestFrontend(t, nil).WriteInviteFile(path); err != nil {
		t.Fatalf("WriteInviteFile returned error: %v", err)
	}

	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("Failed to list the directory: %v", err)
	}

	if len(entries) != 1 {
		t.Errorf("Directory holds %d entries, want only the invite file (no leftover temp files)", len(entries))
	}
}
