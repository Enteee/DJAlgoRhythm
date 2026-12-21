package queuedb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"djalgorhythm/internal/core"
)

// LoadExclusions returns the avoided styles and blocked artists, in the order
// they were added; none when nothing was ever saved.
func (s *DB) LoadExclusions(ctx context.Context) (core.Exclusions, error) {
	var exclusions core.Exclusions

	styles, err := s.db.QueryContext(ctx, "SELECT style FROM avoid_styles ORDER BY position")
	if err != nil {
		return exclusions, fmt.Errorf("read the avoid list: %w", err)
	}

	defer func() { _ = styles.Close() }()

	for styles.Next() {
		var style string
		if scanErr := styles.Scan(&style); scanErr != nil {
			return exclusions, fmt.Errorf("read an avoided style: %w", scanErr)
		}

		exclusions.Styles = append(exclusions.Styles, style)
	}

	if err = styles.Err(); err != nil {
		return exclusions, fmt.Errorf("read the avoid list: %w", err)
	}

	artists, err := s.db.QueryContext(ctx, "SELECT artist_id, name FROM blocked_artists ORDER BY position")
	if err != nil {
		return exclusions, fmt.Errorf("read the blocked artists: %w", err)
	}

	defer func() { _ = artists.Close() }()

	for artists.Next() {
		var artist core.ArtistRef
		if scanErr := artists.Scan(&artist.ID, &artist.Name); scanErr != nil {
			return exclusions, fmt.Errorf("read a blocked artist: %w", scanErr)
		}

		exclusions.Artists = append(exclusions.Artists, artist)
	}

	if err = artists.Err(); err != nil {
		return exclusions, fmt.Errorf("read the blocked artists: %w", err)
	}

	return exclusions, nil
}

// SaveExclusions replaces the saved avoid list and blocked artists, in one go.
func (s *DB) SaveExclusions(ctx context.Context, exclusions core.Exclusions) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin saving the avoid list: %w", err)
	}

	if err := writeExclusions(ctx, tx, exclusions); err != nil {
		return errors.Join(err, tx.Rollback())
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit the avoid list: %w", err)
	}

	return nil
}

func writeExclusions(ctx context.Context, tx *sql.Tx, exclusions core.Exclusions) error {
	for _, statement := range []string{"DELETE FROM avoid_styles", "DELETE FROM blocked_artists"} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("clear the saved avoid list: %w", err)
		}
	}

	for position, style := range exclusions.Styles {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO avoid_styles (position, style) VALUES (?, ?)", position, style); err != nil {
			return fmt.Errorf("save avoided style %q: %w", style, err)
		}
	}

	for position, artist := range exclusions.Artists {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO blocked_artists (position, artist_id, name) VALUES (?, ?, ?)",
			position, artist.ID, artist.Name); err != nil {
			return fmt.Errorf("save blocked artist %q: %w", artist.Name, err)
		}
	}

	return nil
}
