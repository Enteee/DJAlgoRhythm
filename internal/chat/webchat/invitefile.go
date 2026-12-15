package webchat

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// inviteFileMode lets the owner and its group read the links: the group is how
// a local kiosk browser gets the admin link without it ever being logged.
const inviteFileMode = 0o640

// WriteInviteFile writes the guest and admin join links to path as JSON, for
// local programs such as a kiosk browser that should open the room as admin.
//
// The file is replaced atomically, so a reader polling for it never sees half
// a link. It holds the admin token, so keep it out of world-readable places.
func (f *Frontend) WriteInviteFile(path string) error {
	data, err := json.Marshal(f.invites.links)
	if err != nil {
		return fmt.Errorf("failed to encode the invite links: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("failed to create the invite file: %w", err)
	}

	// Removing after a successful rename fails harmlessly.
	defer func() { _ = os.Remove(tmp.Name()) }()

	if err := writeAndClose(tmp, data); err != nil {
		return err
	}

	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("failed to move the invite file into place: %w", err)
	}

	return nil
}

// writeAndClose writes data to a fresh temp file with the invite mode set.
func writeAndClose(tmp *os.File, data []byte) error {
	if err := tmp.Chmod(inviteFileMode); err != nil {
		_ = tmp.Close()

		return fmt.Errorf("failed to set the invite file mode: %w", err)
	}

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()

		return fmt.Errorf("failed to write the invite file: %w", err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to close the invite file: %w", err)
	}

	return nil
}
