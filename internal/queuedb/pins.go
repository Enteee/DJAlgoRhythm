package queuedb

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"djalgorhythm/internal/chat"
)

// LoadPins returns the pinned messages, oldest pin first; none when nothing
// was ever pinned. A pin whose texts cannot be read is dropped, never the rest.
func (s *DB) LoadPins(ctx context.Context) ([]chat.PinnedMessage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT message_id, kind, sender_id, sender_name, texts, art_track, sent_ms, pinned_ms
		FROM chat_pins ORDER BY pinned_ms, message_id`)
	if err != nil {
		return nil, fmt.Errorf("read the pinned messages: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var pins []chat.PinnedMessage

	for rows.Next() {
		var (
			pin   chat.PinnedMessage
			texts string
		)
		if err := rows.Scan(&pin.ID, &pin.Kind, &pin.SenderID, &pin.SenderName, &texts, &pin.ArtTrack,
			&pin.SentAtMs, &pin.PinnedAtMs); err != nil {
			return nil, fmt.Errorf("read a pinned message: %w", err)
		}

		if err := json.Unmarshal([]byte(texts), &pin.Texts); err != nil || len(pin.Texts) == 0 {
			continue
		}

		pins = append(pins, pin)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the pinned messages: %w", err)
	}

	return pins, nil
}

// SavePins replaces the saved pinned messages, in one go.
func (s *DB) SavePins(ctx context.Context, pins []chat.PinnedMessage) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin saving the pinned messages: %w", err)
	}

	if err := writePins(ctx, tx, pins); err != nil {
		return errors.Join(err, tx.Rollback())
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit the pinned messages: %w", err)
	}

	return nil
}

func writePins(ctx context.Context, tx *sql.Tx, pins []chat.PinnedMessage) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM chat_pins"); err != nil {
		return fmt.Errorf("clear the saved pinned messages: %w", err)
	}

	for i := range pins {
		pin := &pins[i]

		texts, err := json.Marshal(pin.Texts)
		if err != nil {
			return fmt.Errorf("save pinned message %s: %w", pin.ID, err)
		}

		if _, err := tx.ExecContext(ctx, `INSERT INTO chat_pins
			(message_id, kind, sender_id, sender_name, texts, art_track, sent_ms, pinned_ms)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			pin.ID, pin.Kind, pin.SenderID, pin.SenderName, string(texts), pin.ArtTrack,
			pin.SentAtMs, pin.PinnedAtMs); err != nil {
			return fmt.Errorf("save pinned message %s: %w", pin.ID, err)
		}
	}

	return nil
}
