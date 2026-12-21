package queuedb

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"

	"djalgorhythm/internal/core"
)

func TestTheAvoidListAndBlockedArtistsRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := openDB(t, filepath.Join(t.TempDir(), "state.db"))

	empty, err := db.LoadExclusions(ctx)
	if err != nil || !empty.Empty() {
		t.Fatalf("a new database holds %+v (%v), want nothing", empty, err)
	}

	want := core.Exclusions{
		Styles:  []string{"big band", "crooners"},
		Artists: []core.ArtistRef{{ID: "sinatra", Name: "Frank Sinatra"}, {Name: "Dean Martin"}},
	}
	if err = db.SaveExclusions(ctx, want); err != nil {
		t.Fatal(err)
	}

	got, err := db.LoadExclusions(ctx)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded %+v (%v), want %+v", got, err, want)
	}

	// A save replaces the last one, Clear all included.
	if err := db.SaveExclusions(ctx, core.Exclusions{Styles: []string{"eurodance"}}); err != nil {
		t.Fatal(err)
	}

	got, _ = db.LoadExclusions(ctx)
	if !reflect.DeepEqual(got.Styles, []string{"eurodance"}) || len(got.Artists) != 0 {
		t.Fatalf("after a second save loaded %+v", got)
	}
}

func TestAVersionSixFileGetsAnEmptyAvoidList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")

	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = old.ExecContext(context.Background(), "PRAGMA user_version = 6"); err != nil {
		t.Fatal(err)
	}

	if err = old.Close(); err != nil {
		t.Fatal(err)
	}

	db := openDB(t, path)
	got, err := db.LoadExclusions(context.Background())
	if err != nil || !got.Empty() {
		t.Fatalf("loaded %+v (%v), want nothing", got, err)
	}

	assertVersion(t, path)
}
