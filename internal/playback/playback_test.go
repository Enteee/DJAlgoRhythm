package playback

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeSample(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

var sampledAt = time.UnixMilli(1_800_000_000_000)

func TestFileSourceMovesAPlayingSampleForward(t *testing.T) {
	path := writeSample(t, `{"trackId":"t1","positionMs":81613,"playing":true,"sampledAtMs":1800000000000}`)
	source := FileSource{Path: path, Now: func() time.Time { return sampledAt.Add(300 * time.Millisecond) }}

	state, err := source.Position(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if want := 81913 * time.Millisecond; state.TrackID != "t1" || state.Position != want || !state.Playing {
		t.Fatalf("state = %+v, want t1 at %v playing", state, want)
	}
}

func TestFileSourceHoldsAPausedSample(t *testing.T) {
	path := writeSample(t, `{"trackId":"t1","positionMs":5000,"playing":false,"sampledAtMs":1800000000000}`)
	source := FileSource{Path: path, Now: func() time.Time { return sampledAt.Add(time.Second) }}

	state, err := source.Position(context.Background())
	if err != nil || state.Position != 5*time.Second {
		t.Fatalf("state = %+v, err %v; a paused position must not move", state, err)
	}
}

func TestFileSourceUnavailable(t *testing.T) {
	stale := writeSample(t, `{"trackId":"t1","positionMs":1,"playing":true,"sampledAtMs":1800000000000}`)
	garbage := writeSample(t, `not json`)

	tests := map[string]FileSource{
		"missing": {Path: filepath.Join(t.TempDir(), "nothing.json")},
		"stale":   {Path: stale, Now: func() time.Time { return sampledAt.Add(5 * time.Second) }},
		"garbage": {Path: garbage},
	}

	for name, source := range tests {
		if _, err := source.Position(context.Background()); !errors.Is(err, ErrUnavailable) {
			t.Errorf("%s: err = %v, want ErrUnavailable", name, err)
		}
	}
}

func TestFallbackAsksTheSecondOnlyWhenTheFirstCannotSay(t *testing.T) {
	asked := 0
	secondary := SourceFunc(func(context.Context) (State, error) {
		asked++
		return State{TrackID: "api"}, nil
	})
	working := SourceFunc(func(context.Context) (State, error) { return State{TrackID: "app"}, nil })
	broken := SourceFunc(func(context.Context) (State, error) { return State{}, ErrUnavailable })

	if state, _ := (Fallback{Primary: working, Secondary: secondary}).Position(context.Background()); state.TrackID != "app" ||
		asked != 0 {
		t.Fatalf("got %q after %d fallback calls, want the primary's answer alone", state.TrackID, asked)
	}

	if state, _ := (Fallback{Primary: broken, Secondary: secondary}).Position(context.Background()); state.TrackID != "api" {
		t.Fatalf("got %q, want the fallback's answer", state.TrackID)
	}
}

func TestThrottledAsksOncePerIntervalAndCountsOn(t *testing.T) {
	asked := 0
	clock := sampledAt
	throttled := &Throttled{
		Source: SourceFunc(func(context.Context) (State, error) {
			asked++
			return State{TrackID: "t1", Position: 10 * time.Second, Playing: true}, nil
		}),
		Every: 3 * time.Second,
		Now:   func() time.Time { return clock },
	}

	if _, err := throttled.Position(context.Background()); err != nil {
		t.Fatal(err)
	}

	clock = clock.Add(time.Second)

	state, _ := throttled.Position(context.Background())
	if asked != 1 || state.Position != 11*time.Second {
		t.Fatalf("after 1 s: asked %d times, position %v; want 1 and 11s", asked, state.Position)
	}

	clock = clock.Add(2 * time.Second)

	if _, err := throttled.Position(context.Background()); err != nil || asked != 2 {
		t.Fatalf("after 3 s: asked %d times, want a fresh answer", asked)
	}
}
