// Package playback reports where in the playing track the music is, for
// lyrics that follow the singing.
//
// The precise source is the Spotify app on the box itself: its MPRIS
// interface reports the position to the millisecond, without a round trip to
// Spotify. The app runs in the kiosk user's session, out of this process's
// reach, so a helper there writes what it reads to a file (FileSource). The
// Web API's player state is the fallback (SpotifySource): coarser, and late
// to notice a seek, but available wherever DJAlgoRhythm runs.
package playback

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrUnavailable means the source cannot say right now: no helper, a stale
// sample, nothing playing on Spotify, or the API failing.
var ErrUnavailable = errors.New("playback: position unavailable")

// State is a moment of playback.
type State struct {
	// TrackID is Spotify's ID of the playing track.
	TrackID string
	// Position is how far into the track playback is.
	Position time.Duration
	// Playing is false while paused.
	Playing bool
}

// Source reports the current playback state.
type Source interface {
	Position(ctx context.Context) (State, error)
}

// SourceFunc adapts a function to Source.
type SourceFunc func(ctx context.Context) (State, error)

// Position calls f.
func (f SourceFunc) Position(ctx context.Context) (State, error) {
	return f(ctx)
}

// Fallback asks primary first and secondary only when primary cannot say.
type Fallback struct {
	Primary   Source
	Secondary Source
}

// Position returns the first answer of the two.
func (f Fallback) Position(ctx context.Context) (State, error) {
	if f.Primary != nil {
		if state, err := f.Primary.Position(ctx); err == nil {
			return state, nil
		}
	}

	if f.Secondary == nil {
		return State{}, ErrUnavailable
	}

	return f.Secondary.Position(ctx)
}

// Throttled asks Source at most once per Every and answers in between by
// counting on from the last answer. It keeps the Web API fallback from being
// asked twice a second.
type Throttled struct {
	Source Source
	Every  time.Duration
	// Now is the clock; nil means time.Now.
	Now func() time.Time

	mu       sync.Mutex
	last     State
	lastErr  error
	lastAsk  time.Time
	answered bool
}

// Position returns a fresh answer when the last one is older than Every, and
// the last one moved forward otherwise.
func (t *Throttled) Position(ctx context.Context) (State, error) {
	now := time.Now
	if t.Now != nil {
		now = t.Now
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	at := now()
	if !t.answered || at.Sub(t.lastAsk) >= t.Every {
		t.last, t.lastErr = t.Source.Position(ctx)
		t.lastAsk = at
		t.answered = true

		return t.last, t.lastErr
	}

	if t.lastErr != nil {
		return State{}, t.lastErr
	}

	state := t.last
	if state.Playing {
		state.Position += at.Sub(t.lastAsk)
	}

	return state, nil
}
