package queuedb

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"djalgorhythm/internal/chat"
)

func loadIdentities(t *testing.T, db *DB) *chat.Identities {
	t.Helper()

	identities, err := db.LoadIdentities(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	return identities
}

func TestIdentitiesSurviveAReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	db := openDB(t, path)
	ctx := context.Background()

	if err := db.SaveUser(ctx, &chat.KnownUser{ID: "u1", Name: "Ana"}); err != nil {
		t.Fatal(err)
	}

	if err := db.SaveDevice(ctx, "aa:bb:cc:dd:ee:ff", "u1"); err != nil {
		t.Fatal(err)
	}

	// A queue save rewrites its own tables and must leave these alone.
	save(t, db, sampleQueue())

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	got := loadIdentities(t, openDB(t, path))
	if user := got.Users["u1"]; user.Name != "Ana" || user.WasAdmin {
		t.Errorf("user = %+v, want Ana, never admin", user)
	}

	if got.Devices["aa:bb:cc:dd:ee:ff"] != "u1" {
		t.Errorf("devices = %v, want the MAC on u1", got.Devices)
	}
}

func TestAdminIsStickyAndNamesUpdate(t *testing.T) {
	db := openDB(t, filepath.Join(t.TempDir(), "state.db"))
	ctx := context.Background()

	for _, user := range []chat.KnownUser{
		{ID: "u1", Name: "Ana", WasAdmin: true},
		// Demoted and renamed: the name changes, the flag stays.
		{ID: "u1", Name: "Ana B", WasAdmin: false},
	} {
		if err := db.SaveUser(ctx, &user); err != nil {
			t.Fatal(err)
		}
	}

	if user := loadIdentities(t, db).Users["u1"]; user.Name != "Ana B" || !user.WasAdmin {
		t.Errorf("user = %+v, want the new name and still WasAdmin", user)
	}
}

func TestADeviceKeepsItsFirstUser(t *testing.T) {
	db := openDB(t, filepath.Join(t.TempDir(), "state.db"))
	ctx := context.Background()

	for _, userID := range []string{"u1", "u2"} {
		if err := db.SaveDevice(ctx, "aa:bb:cc:dd:ee:ff", userID); err != nil {
			t.Fatal(err)
		}
	}

	if got := loadIdentities(t, db).Devices["aa:bb:cc:dd:ee:ff"]; got != "u1" {
		t.Errorf("device belongs to %q, want the first user u1", got)
	}
}

func TestOldIdentitiesAreForgotten(t *testing.T) {
	db := openDB(t, filepath.Join(t.TempDir(), "state.db"))
	ctx := context.Background()
	old := time.Now().Add(-identityRetention - time.Hour).UnixMilli()

	for _, statement := range []string{
		"INSERT INTO chat_users (user_id, name, was_admin, updated_ms) VALUES ('u-old', 'Old', 0, ?)",
		"INSERT INTO chat_devices VALUES ('aa:aa:aa:aa:aa:aa', 'u-old', ?)",
	} {
		if _, err := db.db.ExecContext(ctx, statement, old); err != nil {
			t.Fatal(err)
		}
	}

	if err := db.SaveUser(ctx, &chat.KnownUser{ID: "u-new", Name: "New"}); err != nil {
		t.Fatal(err)
	}

	got := loadIdentities(t, db)
	if _, ok := got.Users["u-old"]; ok || len(got.Devices) != 0 {
		t.Errorf("old identities survived: %+v", got)
	}

	if got.Users["u-new"].Name != "New" {
		t.Errorf("the recent user was forgotten: %+v", got.Users)
	}
}

// TestAVersionThreeFileGainsIdentities: the update that remembers names keeps
// a party's queue and taste, downvoters included.
func TestAVersionThreeFileGainsIdentities(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	db := openDB(t, path)
	save(t, db, sampleQueue())

	for _, statement := range []string{"DROP TABLE chat_users", "DROP TABLE chat_devices", "PRAGMA user_version = 3"} {
		if _, err := db.db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reopened := openDB(t, path)

	got := load(t, reopened)
	if len(got.Entries) != 2 || len(got.Taste) != 1 || len(got.Taste[0].Downvoters) != 1 {
		t.Fatalf("loaded %+v, want the queue and the taste with its downvoter", got)
	}

	if identities := loadIdentities(t, reopened); len(identities.Users) != 0 || len(identities.Devices) != 0 {
		t.Errorf("identities = %+v, want none yet", identities)
	}

	assertVersion(t, path)
}

// assertVersion checks a file was brought up to the current schema version.
func assertVersion(t *testing.T, path string) {
	t.Helper()

	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = raw.Close() }()

	var version int
	if err := raw.QueryRowContext(context.Background(), "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}

	if version != queueSchemaVersion {
		t.Errorf("user_version = %d, want %d", version, queueSchemaVersion)
	}
}

func TestLabelsAndDrawingSurviveAReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	db := openDB(t, path)
	drawing := `{"v":1,"s":[{"c":0,"w":1,"p":[1,2,3,4]}]}`

	if err := db.SaveUser(context.Background(), &chat.KnownUser{
		ID: "u1", Name: "Mia", Tags: []string{"birthday", "single"}, Drawing: drawing,
	}); err != nil {
		t.Fatal(err)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	got := loadIdentities(t, openDB(t, path)).Users["u1"]
	if got.Drawing != drawing || len(got.Tags) != 2 || got.Tags[0] != "birthday" || got.Tags[1] != "single" {
		t.Fatalf("got %+v", got)
	}
}

// TestAVersionFiveFileGainsProfiles: names saved before profiles existed
// keep their name and simply have no labels or drawing.
func TestAVersionFiveFileGainsProfiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	db := openDB(t, path)
	ctx := context.Background()

	for _, statement := range []string{
		"DROP TABLE chat_users",
		`CREATE TABLE chat_users (user_id TEXT PRIMARY KEY, name TEXT NOT NULL,
			was_admin INTEGER NOT NULL, updated_ms INTEGER NOT NULL)`,
		"INSERT INTO chat_users VALUES ('u1', 'Mia', 0, 9999999999999)",
		"PRAGMA user_version = 5",
	} {
		if _, err := db.db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	got := loadIdentities(t, openDB(t, path)).Users["u1"]
	if got.Name != "Mia" || got.Tags != nil || got.Drawing != "" {
		t.Fatalf("got %+v", got)
	}
}

// TestAPromotionLastsUntilDemoted: an admin by promotion comes back as one
// after a restart, and a demotion is kept too, while having been an admin
// stays sticky either way.
func TestAPromotionLastsUntilDemoted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	db := openDB(t, path)
	ctx := context.Background()

	if err := db.SaveUser(ctx, &chat.KnownUser{ID: "u1", Name: "Ana", WasAdmin: true, RoomAdmin: true}); err != nil {
		t.Fatal(err)
	}

	if got := loadIdentities(t, db).Users["u1"]; !got.RoomAdmin || !got.WasAdmin {
		t.Fatalf("after the promotion: %+v", got)
	}

	if err := db.SaveUser(ctx, &chat.KnownUser{ID: "u1", Name: "Ana"}); err != nil {
		t.Fatal(err)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	if got := loadIdentities(t, openDB(t, path)).Users["u1"]; got.RoomAdmin || !got.WasAdmin {
		t.Fatalf("after the demotion and a reopen: %+v", got)
	}
}

// TestAVersionNineFileGainsPromotions: a box updating keeps who is who, and
// nobody is an admin by promotion until someone promotes them.
func TestAVersionNineFileGainsPromotions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	db := openDB(t, path)
	ctx := context.Background()

	for _, statement := range []string{
		"DROP TABLE chat_users",
		"DROP TABLE room_settings",
		`CREATE TABLE chat_users (user_id TEXT PRIMARY KEY, name TEXT NOT NULL, was_admin INTEGER NOT NULL,
			updated_ms INTEGER NOT NULL, tags TEXT NOT NULL DEFAULT '[]', drawing TEXT NOT NULL DEFAULT '')`,
		"INSERT INTO chat_users (user_id, name, was_admin, updated_ms) VALUES ('u1', 'Mia', 1, 9999999999999)",
		"PRAGMA user_version = 9",
	} {
		if _, err := db.db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reopened := openDB(t, path)

	got := loadIdentities(t, reopened).Users["u1"]
	if got.Name != "Mia" || !got.WasAdmin || got.RoomAdmin {
		t.Fatalf("got %+v", got)
	}

	if saved, err := reopened.LoadSettings(ctx); err != nil || saved != nil {
		t.Fatalf("settings of a version 9 file = %+v, %v; want none", saved, err)
	}
}
