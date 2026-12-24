package queuedb

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"

	"djalgorhythm/internal/chat"
)

func TestThePinnedMessagesRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := openDB(t, filepath.Join(t.TempDir(), "state.db"))

	if empty, err := db.LoadPins(ctx); err != nil || len(empty) != 0 {
		t.Fatalf("a new database holds %+v (%v), want no pins", empty, err)
	}

	want := []chat.PinnedMessage{
		{
			ID: "12", Kind: "bot", SenderID: "bot",
			Texts:    map[string]string{"en": "Already in playlist.", "de": "Schon in der Playlist."},
			ArtTrack: "track1", SentAtMs: 1000, PinnedAtMs: 2000,
		},
		{
			ID: "15", Kind: "user", SenderID: "u_mia", SenderName: "Mia",
			Texts: map[string]string{"en": "taxis at three"}, SentAtMs: 1500, PinnedAtMs: 3000,
		},
	}
	if err := db.SavePins(ctx, want); err != nil {
		t.Fatal(err)
	}

	got, err := db.LoadPins(ctx)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded %+v (%v), want %+v", got, err, want)
	}

	// A save replaces the last one, unpinning everything included.
	if err := db.SavePins(ctx, want[1:]); err != nil {
		t.Fatal(err)
	}

	if got, _ = db.LoadPins(ctx); !reflect.DeepEqual(got, want[1:]) {
		t.Fatalf("after a second save loaded %+v", got)
	}

	if err := db.SavePins(ctx, nil); err != nil {
		t.Fatal(err)
	}

	if got, _ = db.LoadPins(ctx); len(got) != 0 {
		t.Fatalf("after unpinning everything loaded %+v", got)
	}
}

func TestAVersionSevenFileGetsNoPins(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")

	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = old.ExecContext(context.Background(), "PRAGMA user_version = 7"); err != nil {
		t.Fatal(err)
	}

	if err = old.Close(); err != nil {
		t.Fatal(err)
	}

	db := openDB(t, path)
	if got, err := db.LoadPins(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("loaded %+v (%v), want no pins", got, err)
	}

	assertVersion(t, path)
}
