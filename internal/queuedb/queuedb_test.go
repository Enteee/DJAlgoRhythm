package queuedb

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"djalgorhythm/internal/core"
)

func openDB(t *testing.T, path string) *DB {
	t.Helper()

	db, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	return db
}

func load(t *testing.T, db *DB) *core.SavedQueue {
	t.Helper()

	queue, err := db.LoadQueue(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	return queue
}

func save(t *testing.T, db *DB, queue *core.SavedQueue) {
	t.Helper()

	if err := db.SaveQueue(context.Background(), queue); err != nil {
		t.Fatal(err)
	}
}

func sampleQueue() *core.SavedQueue {
	queuedAt := time.UnixMilli(1797517000123)

	return &core.SavedQueue{
		Entries: []core.PendingEntry{
			{
				ID: "q7", RequestedBy: "ana", RequesterID: "u0", Score: 2, Sequence: 7, QueuedAt: queuedAt,
				Votes: map[string]int{"u1": 1, "u2": 1},
				Track: core.Track{
					ID: "t1", Title: "September", Artist: "Earth, Wind & Fire", Album: "Best Of", Year: 1978,
					Duration: 215 * time.Second, URL: "https://open.spotify.com/track/t1", ArtworkURL: "https://i/1",
				},
			},
			{ID: "q8", Track: core.Track{ID: "t2", Title: "Da Funk"}, Sequence: 8, QueuedAt: queuedAt, Votes: map[string]int{}},
		},
		NextID:     8,
		Sequence:   8,
		Requesters: []core.Requester{{TrackID: "t0", Name: "ben"}, {TrackID: "t1", Name: "ana"}},
		Taste: []core.TasteSong{{
			TrackID: "t0", Title: "Le Freak", Artist: "Chic", RequesterID: "u3",
			Supporters: []string{"u3", "u1"}, Downvoters: []string{"u2"}, At: queuedAt, ArtworkURL: "https://i/0",
		}},
		Committed: []core.CommittedTrack{
			{TrackID: "t0", At: queuedAt, Reason: "queued to Spotify", Walked: true},
			{TrackID: "t9", At: queuedAt.Add(time.Minute), Reason: "reached by Spotify through the playlist"},
		},
	}
}

func TestANewDatabaseHoldsAnEmptyQueue(t *testing.T) {
	db := openDB(t, filepath.Join(t.TempDir(), "state.db"))

	if queue := load(t, db); len(queue.Entries) != 0 || queue.NextID != 0 {
		t.Fatalf("loaded %+v, want an empty queue", queue)
	}
}

func TestARoundTripKeepsEverything(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	want := sampleQueue()

	first := openDB(t, path)
	save(t, first, want)

	// As after a restart: a fresh handle on the same file.
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	got := load(t, openDB(t, path))

	for i := range got.Entries {
		// Times compare by instant, not by their location.
		if !got.Entries[i].QueuedAt.Equal(want.Entries[i].QueuedAt) {
			t.Fatalf("entry %d queued at %v, want %v", i, got.Entries[i].QueuedAt, want.Entries[i].QueuedAt)
		}

		got.Entries[i].QueuedAt = want.Entries[i].QueuedAt
	}

	for i := range got.Taste {
		if !got.Taste[i].At.Equal(want.Taste[i].At) {
			t.Fatalf("taste %d at %v, want %v", i, got.Taste[i].At, want.Taste[i].At)
		}

		got.Taste[i].At = want.Taste[i].At
	}

	for i := range got.Committed {
		if !got.Committed[i].At.Equal(want.Committed[i].At) {
			t.Fatalf("committed %d at %v, want %v", i, got.Committed[i].At, want.Committed[i].At)
		}

		got.Committed[i].At = want.Committed[i].At
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded\n%+v\nwant\n%+v", got, want)
	}
}

func TestASaveReplacesTheLastOne(t *testing.T) {
	db := openDB(t, filepath.Join(t.TempDir(), "state.db"))

	save(t, db, sampleQueue())
	save(t, db, &core.SavedQueue{NextID: 9, Sequence: 9})

	if got := load(t, db); len(got.Entries) != 0 || len(got.Requesters) != 0 || len(got.Taste) != 0 ||
		len(got.Committed) != 0 || got.NextID != 9 {
		t.Fatalf("after saving an empty queue, loaded %+v", got)
	}
}

// TestAVersionOneFileKeepsItsQueue: the box updates with requests waiting,
// and they must come through with the requester ID column added.
func TestAVersionOneFileKeepsItsQueue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")

	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}

	for _, statement := range []string{
		`CREATE TABLE queue_entries (position INTEGER PRIMARY KEY, entry_id TEXT NOT NULL, track_id TEXT NOT NULL,
			title TEXT NOT NULL, artist TEXT NOT NULL, album TEXT NOT NULL, year INTEGER NOT NULL,
			duration_ms INTEGER NOT NULL, url TEXT NOT NULL, artwork_url TEXT NOT NULL, requested_by TEXT NOT NULL,
			score INTEGER NOT NULL, sequence INTEGER NOT NULL, queued_at_ms INTEGER NOT NULL)`,
		`INSERT INTO queue_entries VALUES (0, 'q1', 't1', 'September', 'EWF', '', 0, 0, '', '', 'ana', 0, 1, 0)`,
		"PRAGMA user_version = 1",
	} {
		if _, err := old.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}

	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	got := load(t, openDB(t, path))
	if len(got.Entries) != 1 || got.Entries[0].RequestedBy != "ana" || got.Entries[0].RequesterID != "" {
		t.Fatalf("loaded %+v, want ana's request without a requester ID", got.Entries)
	}

	assertVersion(t, path)
}

// TestAVersionTwoFileKeepsItsTaste: the taste map of a party in progress
// survives the update that starts keeping downvoters.
func TestAVersionTwoFileKeepsItsTaste(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")

	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}

	for _, statement := range []string{
		`CREATE TABLE taste_songs (position INTEGER PRIMARY KEY, track_id TEXT NOT NULL, title TEXT NOT NULL,
			artist TEXT NOT NULL, requester_id TEXT NOT NULL, supporters TEXT NOT NULL, at_ms INTEGER NOT NULL)`,
		`INSERT INTO taste_songs VALUES (0, 't1', 'Le Freak', 'Chic', 'u1', '["u1","u2"]', 0)`,
		`CREATE TABLE queue_entries (position INTEGER PRIMARY KEY, entry_id TEXT NOT NULL, track_id TEXT NOT NULL,
			title TEXT NOT NULL, artist TEXT NOT NULL, album TEXT NOT NULL, year INTEGER NOT NULL,
			duration_ms INTEGER NOT NULL, url TEXT NOT NULL, artwork_url TEXT NOT NULL, requested_by TEXT NOT NULL,
			requester_id TEXT NOT NULL DEFAULT '', score INTEGER NOT NULL, sequence INTEGER NOT NULL,
			queued_at_ms INTEGER NOT NULL)`,
		"PRAGMA user_version = 2",
	} {
		if _, err := old.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}

	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	got := load(t, openDB(t, path))
	if len(got.Taste) != 1 || len(got.Taste[0].Supporters) != 2 || len(got.Taste[0].Downvoters) != 0 {
		t.Fatalf("loaded %+v, want the song with its supporters and no downvoters", got.Taste)
	}
}

// TestAVersionFourFileKeepsItsTasteWithoutCovers: the taste map of a party
// in progress survives the update that starts keeping covers; its songs
// simply have none.
func TestAVersionFourFileKeepsItsTasteWithoutCovers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")

	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}

	for _, statement := range []string{
		`CREATE TABLE taste_songs (position INTEGER PRIMARY KEY, track_id TEXT NOT NULL, title TEXT NOT NULL,
			artist TEXT NOT NULL, requester_id TEXT NOT NULL, supporters TEXT NOT NULL,
			downvoters TEXT NOT NULL DEFAULT '[]', at_ms INTEGER NOT NULL)`,
		`INSERT INTO taste_songs VALUES (0, 't1', 'Le Freak', 'Chic', 'u1', '["u1","u2"]', '[]', 0)`,
		"PRAGMA user_version = 4",
	} {
		if _, err := old.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}

	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	db := openDB(t, path)
	got := load(t, db)
	if len(got.Taste) != 1 || len(got.Taste[0].Supporters) != 2 || got.Taste[0].ArtworkURL != "" {
		t.Fatalf("loaded %+v, want the song with its supporters and no cover", got.Taste)
	}

	assertVersion(t, path)
}
