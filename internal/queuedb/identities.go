package queuedb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"djalgorhythm/internal/chat"
)

// identityRetention is how long a name or a device is remembered after it
// was last seen. Far longer than the taste map's 12 hours, so a saved taste
// entry never outlives the name behind it, and short enough that MACs from
// last month's party do not pile up on the stick.
const identityRetention = 30 * 24 * time.Hour

// LoadIdentities returns every remembered user and device, after forgetting
// the ones not seen within identityRetention.
func (s *DB) LoadIdentities(ctx context.Context) (*chat.Identities, error) {
	cutoff := time.Now().Add(-identityRetention).UnixMilli()

	for _, statement := range []string{
		"DELETE FROM chat_users WHERE updated_ms < ?",
		"DELETE FROM chat_devices WHERE updated_ms < ?",
	} {
		if _, err := s.db.ExecContext(ctx, statement, cutoff); err != nil {
			return nil, fmt.Errorf("forget old identities: %w", err)
		}
	}

	users, err := s.loadUsers(ctx)
	if err != nil {
		return nil, err
	}

	devices, err := s.loadDevices(ctx)
	if err != nil {
		return nil, err
	}

	return &chat.Identities{Users: users, Devices: devices}, nil
}

func (s *DB) loadUsers(ctx context.Context) (map[string]chat.KnownUser, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT user_id, name, was_admin FROM chat_users")
	if err != nil {
		return nil, fmt.Errorf("read users: %w", err)
	}

	defer func() { _ = rows.Close() }()

	users := map[string]chat.KnownUser{}

	for rows.Next() {
		var user chat.KnownUser
		if err := rows.Scan(&user.ID, &user.Name, &user.WasAdmin); err != nil {
			return nil, fmt.Errorf("read a user: %w", err)
		}

		users[user.ID] = user
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read users: %w", err)
	}

	return users, nil
}

func (s *DB) loadDevices(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT mac, user_id FROM chat_devices")
	if err != nil {
		return nil, fmt.Errorf("read devices: %w", err)
	}

	defer func() { _ = rows.Close() }()

	devices := map[string]string{}

	for rows.Next() {
		var mac, userID string
		if err := rows.Scan(&mac, &userID); err != nil {
			return nil, fmt.Errorf("read a device: %w", err)
		}

		devices[mac] = userID
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read devices: %w", err)
	}

	return devices, nil
}

// errNoUserID reports a user without an ID, which would be nobody's.
var errNoUserID = errors.New("queuedb: a user needs an ID")

// SaveUser remembers a user's name and whether they have been an admin. The
// admin flag only ever goes from false to true: a demotion does not make a
// device address safe to hand the identity back by.
func (s *DB) SaveUser(ctx context.Context, user chat.KnownUser) error {
	if user.ID == "" {
		return errNoUserID
	}

	if _, err := s.db.ExecContext(ctx, `INSERT INTO chat_users (user_id, name, was_admin, updated_ms)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET
			name = excluded.name,
			was_admin = MAX(was_admin, excluded.was_admin),
			updated_ms = excluded.updated_ms`,
		user.ID, user.Name, user.WasAdmin, time.Now().UnixMilli()); err != nil {
		return fmt.Errorf("save user %s: %w", user.ID, err)
	}

	return nil
}

// SaveDevice remembers which user joined from a device. The first user to
// join from it keeps it; a later save only marks the device as seen again.
func (s *DB) SaveDevice(ctx context.Context, mac, userID string) error {
	if userID == "" {
		return errNoUserID
	}

	if _, err := s.db.ExecContext(ctx, `INSERT INTO chat_devices (mac, user_id, updated_ms) VALUES (?, ?, ?)
		ON CONFLICT (mac) DO UPDATE SET updated_ms = excluded.updated_ms`,
		mac, userID, time.Now().UnixMilli()); err != nil {
		return fmt.Errorf("save device %s: %w", mac, err)
	}

	return nil
}
