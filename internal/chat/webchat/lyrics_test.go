package webchat

import (
	"context"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/core"
	"djalgorhythm/internal/lyrics"
	"djalgorhythm/internal/playback"
)

// fakeFinder has lyrics for "sung" and none for anything else.
type fakeFinder struct{}

func (fakeFinder) Find(_ context.Context, query lyrics.Query) (*lyrics.Lyrics, error) {
	if query.Title != "Sung" {
		return nil, lyrics.ErrNotFound
	}

	return &lyrics.Lyrics{Lines: []lyrics.Line{
		{At: 12 * time.Second, Text: "first"},
		{At: 15 * time.Second, Text: "second"},
	}}, nil
}

// movableSource is a position a test can set, as if Spotify were seeking.
type movableSource struct {
	mu    sync.Mutex
	state playback.State
}

func (s *movableSource) Position(context.Context) (playback.State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.state, nil
}

func (s *movableSource) set(state playback.State) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.state = state
}

func TestLyricsAndPositionReachTheScreen(t *testing.T) {
	source := &movableSource{state: playback.State{TrackID: "sung", Position: 20 * time.Second, Playing: false}}
	room := newTestRoom(t, &Config{Lyrics: fakeFinder{}, Playback: source})
	screen := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	room.frontend.UpdateNowPlaying(&core.NowPlaying{TrackID: "sung", Title: "Sung", Duration: 3 * time.Minute})

	found, position := awaitLyricsAndPosition(t, screen)

	if found.TrackID != "sung" || found.Lines[0].AtMs != 12000 || found.Lines[1].Text != "second" {
		t.Fatalf("lyrics = %+v", found)
	}

	if position.TrackID != "sung" || position.PositionMs != 20000 {
		t.Fatalf("playback = %+v, want sung at 20000 ms", position)
	}

	// A seek is news at once.
	source.set(playback.State{TrackID: "sung", Position: 90 * time.Second, Playing: false})
	expectPosition(t, screen, 90000)

	// Someone joining now gets both without waiting.
	late := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	if late.hello.Lyrics == nil || len(late.hello.Lyrics.Lines) != 2 || late.hello.Playback == nil {
		t.Fatalf("hello lyrics %+v, playback %+v; want both", late.hello.Lyrics, late.hello.Playback)
	}
}

func TestAPositionCarriesWhenItWasRead(t *testing.T) {
	source := &movableSource{state: playback.State{TrackID: "sung", Position: 20 * time.Second, Playing: false}}
	room := newTestRoom(t, &Config{Lyrics: fakeFinder{}, Playback: source})
	screen := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	before := time.Now().UnixMilli()
	room.frontend.UpdateNowPlaying(&core.NowPlaying{TrackID: "sung", Title: "Sung", Duration: 3 * time.Minute})
	first := expectPosition(t, screen, 20000)

	// Stamped with when it was read, so a client that handles it late still
	// counts on from the right moment.
	if after := time.Now().UnixMilli(); first.SampledAtMs < before || first.SampledAtMs > after {
		t.Errorf("sampled at %d, want between %d and %d", first.SampledAtMs, before, after)
	}

	// Someone joining later gets the last position with the time it was read,
	// not a fresh stamp: it may be seconds old by then.
	late := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	if late.hello.Playback == nil || late.hello.Playback.SampledAtMs != first.SampledAtMs {
		t.Errorf("hello playback %+v, want the one sampled at %d", late.hello.Playback, first.SampledAtMs)
	}
}

// awaitLyricsAndPosition reads until both have arrived. The position goes
// out as soon as the track changes, the lyrics once found: either may be first.
func awaitLyricsAndPosition(t *testing.T, c *client) (found *wireLyrics, position *wirePlayback) {
	t.Helper()

	c.await(t, func(e *serverEvent) bool {
		switch {
		case e.Type == eventLyrics && e.Lyrics != nil && len(e.Lyrics.Lines) > 0:
			found = e.Lyrics
		case e.Type == eventPlayback:
			position = e.Playback
		}

		return found != nil && position != nil
	})

	return found, position
}

func expectPosition(t *testing.T, c *client, wantMs int64) *wirePlayback {
	t.Helper()

	got := c.await(t, func(e *serverEvent) bool { return e.Type == eventPlayback }).Playback
	if got.TrackID != "sung" || got.PositionMs != wantMs {
		t.Fatalf("playback = %+v, want sung at %d ms", got, wantMs)
	}

	return got
}

func TestATrackWithoutLyricsClearsTheOldOnes(t *testing.T) {
	room := newTestRoom(t, &Config{Lyrics: fakeFinder{}, Playback: &movableSource{}})
	screen := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	room.frontend.UpdateNowPlaying(&core.NowPlaying{TrackID: "sung", Title: "Sung", Duration: time.Minute})
	screen.await(t, func(e *serverEvent) bool {
		return e.Type == eventLyrics && e.Lyrics != nil && len(e.Lyrics.Lines) > 0
	})

	room.frontend.UpdateNowPlaying(&core.NowPlaying{TrackID: "other", Title: "Instrumental", Duration: time.Minute})

	cleared := screen.await(t, func(e *serverEvent) bool {
		return e.Type == eventLyrics && e.Lyrics != nil && e.Lyrics.TrackID == "other"
	}).Lyrics
	if len(cleared.Lines) != 0 {
		t.Fatalf("the next track showed %d lines of the last one's lyrics", len(cleared.Lines))
	}
}

func TestAPositionIsSentWithoutLyricsToo(t *testing.T) {
	source := &movableSource{state: playback.State{TrackID: "plain", Position: 30 * time.Second, Playing: false}}
	room := newTestRoom(t, &Config{Playback: source})
	screen := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	room.frontend.UpdateNowPlaying(&core.NowPlaying{TrackID: "plain", Title: "Plain", Duration: 3 * time.Minute})

	var (
		got     *wirePlayback
		playing *wireNowPlaying
	)

	screen.await(t, func(e *serverEvent) bool {
		switch {
		case e.Type == eventPlayback:
			got = e.Playback
		case e.Type == eventNowPlaying && e.NowPlaying != nil:
			playing = e.NowPlaying
		}

		return got != nil && playing != nil
	})

	if got.TrackID != "plain" || got.PositionMs != 30000 {
		t.Fatalf("playback = %+v, want plain at 30000 ms", got)
	}

	if playing.TrackID != "plain" || playing.DurationMs != 180000 {
		t.Fatalf("now playing = %+v, want its ID and length for the progress bar", playing)
	}
}

func TestPositionNews(t *testing.T) {
	sentAt := time.Unix(1000, 0)
	playing := playback.State{TrackID: "t", Position: 10 * time.Second, Playing: true}

	tests := []struct {
		name  string
		state playback.State
		after time.Duration
		want  bool
	}{
		{"on schedule", playback.State{TrackID: "t", Position: 11 * time.Second, Playing: true}, time.Second, false},
		{"small drift", playback.State{TrackID: "t", Position: 11100 * time.Millisecond, Playing: true}, time.Second, false},
		{"seek", playback.State{TrackID: "t", Position: 40 * time.Second, Playing: true}, time.Second, true},
		{"paused", playback.State{TrackID: "t", Position: 11 * time.Second, Playing: false}, time.Second, true},
		{"new track", playback.State{TrackID: "u", Position: time.Second, Playing: true}, time.Second, true},
		{"heartbeat", playback.State{TrackID: "t", Position: 16 * time.Second, Playing: true}, 6 * time.Second, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tracker := &lyricsTracker{logger: zap.NewNop(), sent: &playing, sentAt: sentAt}

			if got := tracker.isNewsLocked(tt.state, sentAt.Add(tt.after)); got != tt.want {
				t.Fatalf("news = %v, want %v", got, tt.want)
			}
		})
	}
}
