package queuedb

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"djalgorhythm/internal/core"
)

// The room_settings rows. Each holds a core.RoomSettings as JSON, under the
// names its json tags give.
const (
	settingsRow = "settings"
	flagsRow    = "flags"
)

// LoadSettings returns the saved room settings, nil when none were saved.
func (s *DB) LoadSettings(ctx context.Context) (*core.SavedSettings, error) {
	saved := &core.SavedSettings{}

	for name, into := range map[string]*core.RoomSettings{settingsRow: &saved.Settings, flagsRow: &saved.Flags} {
		var value string

		err := s.db.QueryRowContext(ctx, "SELECT value FROM room_settings WHERE name = ?", name).Scan(&value)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil //nolint:nilnil // nothing saved is not an error
		}

		if err != nil {
			return nil, fmt.Errorf("read the room %s: %w", name, err)
		}

		if err := json.Unmarshal([]byte(value), into); err != nil {
			return nil, fmt.Errorf("decode the room %s: %w", name, err)
		}
	}

	return saved, nil
}

// SaveSettings replaces the saved room settings, in one transaction.
func (s *DB) SaveSettings(ctx context.Context, saved *core.SavedSettings) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin saving the room settings: %w", err)
	}

	for name, from := range map[string]*core.RoomSettings{settingsRow: &saved.Settings, flagsRow: &saved.Flags} {
		value, err := json.Marshal(from)
		if err != nil {
			return errors.Join(fmt.Errorf("encode the room %s: %w", name, err), tx.Rollback())
		}

		if _, err := tx.ExecContext(ctx,
			"INSERT INTO room_settings (name, value) VALUES (?, ?) ON CONFLICT (name) DO UPDATE SET value = excluded.value",
			name, string(value)); err != nil {
			return errors.Join(fmt.Errorf("save the room %s: %w", name, err), tx.Rollback())
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit the room settings: %w", err)
	}

	return nil
}
