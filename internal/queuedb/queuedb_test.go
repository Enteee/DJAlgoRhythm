package queuedb

import (
	"context"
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
				ID: "q7", RequestedBy: "ana", Score: 2, Sequence: 7, QueuedAt: queuedAt,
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

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded\n%+v\nwant\n%+v", got, want)
	}
}

func TestASaveReplacesTheLastOne(t *testing.T) {
	db := openDB(t, filepath.Join(t.TempDir(), "state.db"))

	save(t, db, sampleQueue())
	save(t, db, &core.SavedQueue{NextID: 9, Sequence: 9})

	if got := load(t, db); len(got.Entries) != 0 || len(got.Requesters) != 0 || got.NextID != 9 {
		t.Fatalf("after saving an empty queue, loaded %+v", got)
	}
}
