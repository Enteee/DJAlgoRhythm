// Package queuedb keeps the room's queue in a SQLite file across restarts.
package queuedb

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	// The pure-Go SQLite driver: no C toolchain, so the Nix build and cross
	// compiles stay as they are.
	_ "modernc.org/sqlite"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/core"
)

// queueSchemaVersion is stored as PRAGMA user_version; bump it with a migration
// when the tables change.
const queueSchemaVersion = 10

// queueSchema holds the room's waiting requests. Each save replaces it whole:
// it is a few dozen rows at most, and a whole-queue write cannot leave half
// of one order and half of another behind.
const queueSchema = `
CREATE TABLE IF NOT EXISTS queue_entries (
	position     INTEGER PRIMARY KEY,
	entry_id     TEXT    NOT NULL,
	track_id     TEXT    NOT NULL,
	title        TEXT    NOT NULL,
	artist       TEXT    NOT NULL,
	album        TEXT    NOT NULL,
	year         INTEGER NOT NULL,
	duration_ms  INTEGER NOT NULL,
	url          TEXT    NOT NULL,
	artwork_url  TEXT    NOT NULL,
	requested_by TEXT    NOT NULL,
	requester_id TEXT    NOT NULL DEFAULT '',
	score        INTEGER NOT NULL,
	sequence     INTEGER NOT NULL,
	queued_at_ms INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS queue_votes (
	entry_id  TEXT    NOT NULL,
	user_id   TEXT    NOT NULL,
	direction INTEGER NOT NULL,
	PRIMARY KEY (entry_id, user_id)
);
CREATE TABLE IF NOT EXISTS queue_counters (
	name  TEXT PRIMARY KEY,
	value INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS requesters (
	position INTEGER PRIMARY KEY,
	track_id TEXT NOT NULL,
	name     TEXT NOT NULL,
	user_id  TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS taste_songs (
	position     INTEGER PRIMARY KEY,
	track_id     TEXT    NOT NULL,
	title        TEXT    NOT NULL,
	artist       TEXT    NOT NULL,
	requester_id TEXT    NOT NULL,
	supporters   TEXT    NOT NULL,
	downvoters   TEXT    NOT NULL DEFAULT '[]',
	at_ms        INTEGER NOT NULL,
	artwork_url  TEXT    NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS committed_tracks (
	track_id TEXT    PRIMARY KEY,
	at_ms    INTEGER NOT NULL,
	reason   TEXT    NOT NULL,
	walked   INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS chat_users (
	user_id    TEXT    PRIMARY KEY,
	name       TEXT    NOT NULL,
	was_admin  INTEGER NOT NULL,
	updated_ms INTEGER NOT NULL,
	tags       TEXT    NOT NULL DEFAULT '[]',
	drawing    TEXT    NOT NULL DEFAULT '',
	room_admin INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS room_settings (
	name  TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS chat_devices (
	mac        TEXT    PRIMARY KEY,
	user_id    TEXT    NOT NULL,
	updated_ms INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS avoid_styles (
	position INTEGER PRIMARY KEY,
	style    TEXT    NOT NULL
);
CREATE TABLE IF NOT EXISTS blocked_artists (
	position  INTEGER PRIMARY KEY,
	artist_id TEXT    NOT NULL,
	name      TEXT    NOT NULL
);
CREATE TABLE IF NOT EXISTS chat_pins (
	message_id  TEXT    PRIMARY KEY,
	kind        TEXT    NOT NULL,
	sender_id   TEXT    NOT NULL,
	sender_name TEXT    NOT NULL,
	texts       TEXT    NOT NULL,
	art_track   TEXT    NOT NULL,
	sent_ms     INTEGER NOT NULL,
	pinned_ms   INTEGER NOT NULL
);
`

// addedColumn is a column a later version added to an existing table.
type addedColumn struct {
	table, column string
	// statement adds it; whole rather than assembled, so no SQL is ever
	// built from strings.
	statement string
}

// addedColumns bring an older file's tables up to queueSchemaVersion.
// queueSchema creates missing tables, already with every column, so each
// column is added only where it is missing: a version 1 file gets
// taste_songs from the schema, downvoters and all.
// tasteSongsTable is named once: several columns were added to it.
const tasteSongsTable = "taste_songs"

var addedColumns = []addedColumn{
	// Version 2 ties a request to its requester's user ID, for the taste map.
	{"queue_entries", "requester_id", "ALTER TABLE queue_entries ADD COLUMN requester_id TEXT NOT NULL DEFAULT ''"},
	// Version 3 keeps who voted a song down, for the big screen's badge.
	{tasteSongsTable, "downvoters", "ALTER TABLE taste_songs ADD COLUMN downvoters TEXT NOT NULL DEFAULT '[]'"},
	// Version 5 keeps a taste song's cover, for the big screen's new links.
	{tasteSongsTable, "artwork_url", "ALTER TABLE taste_songs ADD COLUMN artwork_url TEXT NOT NULL DEFAULT ''"},
	// Version 6 keeps who drew themselves how and wears which labels.
	{chatUsersTable, "tags", "ALTER TABLE chat_users ADD COLUMN tags TEXT NOT NULL DEFAULT '[]'"},
	{chatUsersTable, "drawing", "ALTER TABLE chat_users ADD COLUMN drawing TEXT NOT NULL DEFAULT ''"},
	// Version 6 also keeps who asked for a track by user ID, for their profile
	// on the big screen's cover.
	{"requesters", "user_id", "ALTER TABLE requesters ADD COLUMN user_id TEXT NOT NULL DEFAULT ''"},
	// Version 10 keeps who is an admin by promotion, until demoted.
	{chatUsersTable, "room_admin", "ALTER TABLE chat_users ADD COLUMN room_admin INTEGER NOT NULL DEFAULT 0"},
}

// chatUsersTable is named once: two columns were added to it.
const chatUsersTable = "chat_users"

const (
	counterNextID   = "next_id"
	counterSequence = "sequence"
)

// DB keeps the room's queue, who is who and what the room keeps out in a
// SQLite file. It implements core.QueueStore, chat.IdentityStore,
// core.ExclusionStore and chat.PinStore. Version 7 added the avoid list and
// the blocked artists, as tables of their own; version 8 the pinned messages;
// version 9 what has left the playlist's running order; version 10 the room
// settings and who is an admin by promotion.
type DB struct {
	db *sql.DB
}

var (
	_ core.QueueStore     = (*DB)(nil)
	_ chat.IdentityStore  = (*DB)(nil)
	_ core.ExclusionStore = (*DB)(nil)
	_ chat.PinStore       = (*DB)(nil)
	_ core.SettingsStore  = (*DB)(nil)
)

// Open opens, or creates, the queue database at path.
func Open(ctx context.Context, path string) (*DB, error) {
	// WAL keeps a save from ever leaving a torn file on a power cut, and a busy
	// timeout rather than an error should anything else hold the file.
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(FULL)"

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open queue database: %w", err)
	}

	// One connection: SQLite writes one at a time anyway, and the saves are
	// serialized by the dispatcher.
	db.SetMaxOpenConns(1)

	if err := migrate(ctx, db); err != nil {
		_ = db.Close()

		return nil, err
	}

	return &DB{db: db}, nil
}

// migrate creates the tables, refusing a file written by a newer version.
func migrate(ctx context.Context, db *sql.DB) error {
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("read queue database version: %w", err)
	}

	if version > queueSchemaVersion {
		return fmt.Errorf("queue database is version %d, this build knows %d", version, queueSchemaVersion)
	}

	if _, err := db.ExecContext(ctx, queueSchema); err != nil {
		return fmt.Errorf("create queue tables: %w", err)
	}

	// A fresh file (version 0) got the current tables from the schema.
	if version > 0 {
		for _, added := range addedColumns {
			if err := addColumn(ctx, db, added); err != nil {
				return fmt.Errorf("migrate queue database from version %d: %w", version, err)
			}
		}
	}

	if _, err := db.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", queueSchemaVersion)); err != nil {
		return fmt.Errorf("set queue database version: %w", err)
	}

	return nil
}

// addColumn adds a column to a table unless it already has it.
func addColumn(ctx context.Context, db *sql.DB, added addedColumn) error {
	var count int

	// pragma_table_info takes the table name as an argument, not as SQL.
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?",
		added.table, added.column).Scan(&count); err != nil {
		return fmt.Errorf("inspect %s: %w", added.table, err)
	}

	if count > 0 {
		return nil
	}

	if _, err := db.ExecContext(ctx, added.statement); err != nil {
		return fmt.Errorf("add %s.%s: %w", added.table, added.column, err)
	}

	return nil
}

// Close closes the database.
func (s *DB) Close() error {
	return s.db.Close()
}

// clearQueue empties every table a save rewrites. The chat_ tables are not
// among them: a queue save must never forget who is who.
var clearQueue = []string{
	"DELETE FROM queue_entries",
	"DELETE FROM queue_votes",
	"DELETE FROM queue_counters",
	"DELETE FROM requesters",
	"DELETE FROM taste_songs",
	"DELETE FROM committed_tracks",
}

// SaveQueue replaces the saved queue with this one, in one transaction.
func (s *DB) SaveQueue(ctx context.Context, queue *core.SavedQueue) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin saving the queue: %w", err)
	}

	if err := writeQueue(ctx, tx, queue); err != nil {
		return errors.Join(err, tx.Rollback())
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit the queue: %w", err)
	}

	return nil
}

func writeQueue(ctx context.Context, tx *sql.Tx, queue *core.SavedQueue) error {
	for _, statement := range clearQueue {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("clear the saved queue: %w", err)
		}
	}

	if err := saveEntries(ctx, tx, queue.Entries); err != nil {
		return err
	}

	if err := saveCounters(ctx, tx, queue); err != nil {
		return err
	}

	if err := saveRequesters(ctx, tx, queue.Requesters); err != nil {
		return err
	}

	if err := saveTaste(ctx, tx, queue.Taste); err != nil {
		return err
	}

	return saveCommitted(ctx, tx, queue.Committed)
}

func saveEntries(ctx context.Context, tx *sql.Tx, entries []core.PendingEntry) error {
	for position := range entries {
		entry := &entries[position]
		track := &entry.Track

		if _, err := tx.ExecContext(ctx, `INSERT INTO queue_entries
			(position, entry_id, track_id, title, artist, album, year, duration_ms, url, artwork_url,
			 requested_by, requester_id, score, sequence, queued_at_ms)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			position, entry.ID, track.ID, track.Title, track.Artist, track.Album, track.Year,
			track.Duration.Milliseconds(), track.URL, track.ArtworkURL,
			entry.RequestedBy, entry.RequesterID, entry.Score, entry.Sequence, entry.QueuedAt.UnixMilli()); err != nil {
			return fmt.Errorf("save queue entry %s: %w", entry.ID, err)
		}

		for userID, direction := range entry.Votes {
			if _, err := tx.ExecContext(ctx,
				"INSERT INTO queue_votes (entry_id, user_id, direction) VALUES (?, ?, ?)",
				entry.ID, userID, direction); err != nil {
				return fmt.Errorf("save a vote on %s: %w", entry.ID, err)
			}
		}
	}

	return nil
}

func saveCounters(ctx context.Context, tx *sql.Tx, queue *core.SavedQueue) error {
	for name, value := range map[string]int64{counterNextID: queue.NextID, counterSequence: queue.Sequence} {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO queue_counters (name, value) VALUES (?, ?)", name, value); err != nil {
			return fmt.Errorf("save counter %s: %w", name, err)
		}
	}

	return nil
}

func saveRequesters(ctx context.Context, tx *sql.Tx, requesters []core.Requester) error {
	for position, requester := range requesters {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO requesters (position, track_id, name, user_id) VALUES (?, ?, ?, ?)",
			position, requester.TrackID, requester.Name, requester.UserID); err != nil {
			return fmt.Errorf("save requester of %s: %w", requester.TrackID, err)
		}
	}

	return nil
}

// LoadQueue returns the saved queue, empty when nothing was saved yet.
func (s *DB) LoadQueue(ctx context.Context) (*core.SavedQueue, error) {
	queue := &core.SavedQueue{}

	entries, err := s.loadEntries(ctx)
	if err != nil {
		return nil, err
	}

	queue.Entries = entries

	if countersErr := s.loadCounters(ctx, queue); countersErr != nil {
		return nil, countersErr
	}

	if queue.Requesters, err = s.loadRequesters(ctx); err != nil {
		return nil, err
	}

	if queue.Taste, err = s.loadTaste(ctx); err != nil {
		return nil, err
	}

	if queue.Committed, err = s.loadCommitted(ctx); err != nil {
		return nil, err
	}

	return queue, nil
}

func (s *DB) loadEntries(ctx context.Context) ([]core.PendingEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT entry_id, track_id, title, artist, album, year, duration_ms,
		url, artwork_url, requested_by, requester_id, score, sequence, queued_at_ms
		FROM queue_entries ORDER BY position`)
	if err != nil {
		return nil, fmt.Errorf("read queue entries: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var entries []core.PendingEntry

	for rows.Next() {
		var (
			entry      core.PendingEntry
			durationMs int64
			queuedAtMs int64
		)

		track := &entry.Track
		if err := rows.Scan(&entry.ID, &track.ID, &track.Title, &track.Artist, &track.Album, &track.Year,
			&durationMs, &track.URL, &track.ArtworkURL, &entry.RequestedBy, &entry.RequesterID, &entry.Score, &entry.Sequence,
			&queuedAtMs); err != nil {
			return nil, fmt.Errorf("read a queue entry: %w", err)
		}

		track.Duration = time.Duration(durationMs) * time.Millisecond
		entry.QueuedAt = time.UnixMilli(queuedAtMs)
		entry.Votes = make(map[string]int)
		entries = append(entries, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read queue entries: %w", err)
	}

	return entries, s.loadVotes(ctx, entries)
}

func (s *DB) loadVotes(ctx context.Context, entries []core.PendingEntry) error {
	byID := make(map[string]*core.PendingEntry, len(entries))
	for i := range entries {
		byID[entries[i].ID] = &entries[i]
	}

	rows, err := s.db.QueryContext(ctx, "SELECT entry_id, user_id, direction FROM queue_votes")
	if err != nil {
		return fmt.Errorf("read votes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var (
			entryID, userID string
			direction       int
		)

		if err := rows.Scan(&entryID, &userID, &direction); err != nil {
			return fmt.Errorf("read a vote: %w", err)
		}

		if entry, ok := byID[entryID]; ok {
			entry.Votes[userID] = direction
		}
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("read votes: %w", err)
	}

	return nil
}

func (s *DB) loadCounters(ctx context.Context, queue *core.SavedQueue) error {
	rows, err := s.db.QueryContext(ctx, "SELECT name, value FROM queue_counters")
	if err != nil {
		return fmt.Errorf("read queue counters: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var (
			name  string
			value int64
		)

		if err := rows.Scan(&name, &value); err != nil {
			return fmt.Errorf("read a queue counter: %w", err)
		}

		switch name {
		case counterNextID:
			queue.NextID = value
		case counterSequence:
			queue.Sequence = value
		}
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("read queue counters: %w", err)
	}

	return nil
}

func (s *DB) loadRequesters(ctx context.Context) ([]core.Requester, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT track_id, name, user_id FROM requesters ORDER BY position")
	if err != nil {
		return nil, fmt.Errorf("read requesters: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var requesters []core.Requester

	for rows.Next() {
		var requester core.Requester
		if err := rows.Scan(&requester.TrackID, &requester.Name, &requester.UserID); err != nil {
			return nil, fmt.Errorf("read a requester: %w", err)
		}

		requesters = append(requesters, requester)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read requesters: %w", err)
	}

	return requesters, nil
}

func saveTaste(ctx context.Context, tx *sql.Tx, songs []core.TasteSong) error {
	for position := range songs {
		song := &songs[position]

		supporters, err := json.Marshal(song.Supporters)
		if err != nil {
			return fmt.Errorf("encode supporters of %s: %w", song.TrackID, err)
		}

		downvoters, err := json.Marshal(song.Downvoters)
		if err != nil {
			return fmt.Errorf("encode downvoters of %s: %w", song.TrackID, err)
		}

		if _, err := tx.ExecContext(ctx, `INSERT INTO taste_songs
			(position, track_id, title, artist, requester_id, supporters, downvoters, at_ms, artwork_url)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			position, song.TrackID, song.Title, song.Artist, song.RequesterID, string(supporters),
			string(downvoters), song.At.UnixMilli(), song.ArtworkURL); err != nil {
			return fmt.Errorf("save taste of %s: %w", song.TrackID, err)
		}
	}

	return nil
}

func (s *DB) loadTaste(ctx context.Context) ([]core.TasteSong, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT track_id, title, artist, requester_id, supporters, downvoters, at_ms,
		artwork_url FROM taste_songs ORDER BY position`)
	if err != nil {
		return nil, fmt.Errorf("read taste: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var songs []core.TasteSong

	for rows.Next() {
		var (
			song                   core.TasteSong
			supporters, downvoters string
			atMs                   int64
		)

		if err := rows.Scan(&song.TrackID, &song.Title, &song.Artist, &song.RequesterID, &supporters, &downvoters,
			&atMs, &song.ArtworkURL); err != nil {
			return nil, fmt.Errorf("read a taste song: %w", err)
		}

		if err := json.Unmarshal([]byte(supporters), &song.Supporters); err != nil {
			return nil, fmt.Errorf("decode supporters of %s: %w", song.TrackID, err)
		}

		if err := json.Unmarshal([]byte(downvoters), &song.Downvoters); err != nil {
			return nil, fmt.Errorf("decode downvoters of %s: %w", song.TrackID, err)
		}

		song.At = time.UnixMilli(atMs)
		songs = append(songs, song)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read taste: %w", err)
	}

	return songs, nil
}

func saveCommitted(ctx context.Context, tx *sql.Tx, tracks []core.CommittedTrack) error {
	for i := range tracks {
		track := &tracks[i]

		walked := 0
		if track.Walked {
			walked = 1
		}

		// OR REPLACE: the dispatcher keeps one record per track, but a save
		// must not fail over a duplicate it was handed.
		if _, err := tx.ExecContext(ctx,
			"INSERT OR REPLACE INTO committed_tracks (track_id, at_ms, reason, walked) VALUES (?, ?, ?, ?)",
			track.TrackID, track.At.UnixMilli(), track.Reason, walked); err != nil {
			return fmt.Errorf("save committed track %s: %w", track.TrackID, err)
		}
	}

	return nil
}

func (s *DB) loadCommitted(ctx context.Context) ([]core.CommittedTrack, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT track_id, at_ms, reason, walked FROM committed_tracks ORDER BY at_ms")
	if err != nil {
		return nil, fmt.Errorf("read committed tracks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var tracks []core.CommittedTrack

	for rows.Next() {
		var (
			track  core.CommittedTrack
			atMs   int64
			walked int
		)

		if err := rows.Scan(&track.TrackID, &atMs, &track.Reason, &walked); err != nil {
			return nil, fmt.Errorf("read a committed track: %w", err)
		}

		track.At = time.UnixMilli(atMs)
		track.Walked = walked != 0
		tracks = append(tracks, track)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read committed tracks: %w", err)
	}

	return tracks, nil
}
