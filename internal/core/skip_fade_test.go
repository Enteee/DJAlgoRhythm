package core

import (
	"context"
	"errors"
	"testing"
)

// newFadeTestDispatcher builds a dispatcher able to skip, with a fade short
// enough that the test does not sit through it.
func newFadeTestDispatcher(t *testing.T, spotify *spotifyStub) *Dispatcher {
	t.Helper()

	dispatcher := newQueueTestDispatcher(t, spotify)
	// Two steps each way: the floor, which keeps the test to a few hundred
	// milliseconds while still exercising a real ramp.
	dispatcher.config.App.SkipFadeMs = int(fadeStepInterval.Milliseconds())

	return dispatcher
}

func TestSkipRidesTheVolumeDownAndBackUp(t *testing.T) {
	spotify := &spotifyStub{volume: 80}
	dispatcher := newFadeTestDispatcher(t, spotify)

	if err := dispatcher.skipWithFade(context.Background()); err != nil {
		t.Fatalf("skipWithFade: %v", err)
	}

	if spotify.skips != 1 {
		t.Fatalf("skips = %d, want 1", spotify.skips)
	}

	steps := spotify.volumeSteps
	if len(steps) < 3 {
		t.Fatalf("volume steps = %v, want a ramp down, a ramp up and the restore", steps)
	}

	// Silent at the cut, which is the whole point.
	quietest := steps[0]
	for _, level := range steps {
		quietest = min(quietest, level)
	}

	if quietest != 0 {
		t.Errorf("quietest level during the skip = %d, want 0", quietest)
	}

	// And back where it started, so the next song is not quietly playing at
	// whatever level the fade happened to stop at.
	if last := steps[len(steps)-1]; last != 80 {
		t.Errorf("final volume = %d, want the original 80", last)
	}
}

// TestTheVolumeComesBackEvenWhenTheSkipFails is the property worth guarding
// above all others: a half-finished fade must never leave the room silent.
func TestTheVolumeComesBackEvenWhenTheSkipFails(t *testing.T) {
	spotify := &spotifyStub{volume: 65, skipErr: errors.New("spotify said no")}
	dispatcher := newFadeTestDispatcher(t, spotify)

	if err := dispatcher.skipWithFade(context.Background()); err == nil {
		t.Fatal("a failed skip was reported as success")
	}

	steps := spotify.volumeSteps
	if len(steps) == 0 {
		t.Fatal("no volume changes at all")
	}

	if last := steps[len(steps)-1]; last != 65 {
		t.Fatalf("final volume after a failed skip = %d, want the original 65", last)
	}
}

// TestTheVolumeComesBackAfterCancellation covers a shutdown landing in the
// middle of a fade, which is exactly when being left silent would be worst and
// hardest to notice.
func TestTheVolumeComesBackAfterCancellation(t *testing.T) {
	spotify := &spotifyStub{volume: 70}
	dispatcher := newFadeTestDispatcher(t, spotify)
	dispatcher.config.App.SkipFadeMs = 5000

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_ = dispatcher.skipWithFade(ctx)

	steps := spotify.volumeSteps
	if len(steps) == 0 {
		t.Fatal("no volume changes at all")
	}

	if last := steps[len(steps)-1]; last != 70 {
		t.Fatalf("final volume after cancellation = %d, want the original 70", last)
	}
}

// TestADeviceThatRefusesVolumeStillSkips. Plenty do — some speakers, car
// stereos and television apps — and an administrator pressing skip wants the
// song gone whether or not it can be faded.
func TestADeviceThatRefusesVolumeStillSkips(t *testing.T) {
	for name, spotify := range map[string]*spotifyStub{
		"reports no volume": {volumeErr: errors.New("no volume on this device")},
		"refuses to be set": {volume: 50, setVolumeErr: errors.New("VOLUME_CONTROL_DISALLOWED")},
	} {
		t.Run(name, func(t *testing.T) {
			dispatcher := newFadeTestDispatcher(t, spotify)

			if err := dispatcher.skipWithFade(context.Background()); err != nil {
				t.Fatalf("skipWithFade: %v", err)
			}

			if spotify.skips != 1 {
				t.Fatalf("skips = %d, want the track skipped anyway", spotify.skips)
			}
		})
	}
}

// TestFadingCanBeTurnedOff keeps the abrupt cut available, and costs no volume
// calls at all when it is chosen.
func TestFadingCanBeTurnedOff(t *testing.T) {
	spotify := &spotifyStub{volume: 80}
	dispatcher := newFadeTestDispatcher(t, spotify)
	dispatcher.config.App.SkipFadeMs = 0

	if err := dispatcher.skipWithFade(context.Background()); err != nil {
		t.Fatalf("skipWithFade: %v", err)
	}

	if spotify.skips != 1 {
		t.Fatalf("skips = %d, want 1", spotify.skips)
	}

	if len(spotify.volumeSteps) != 0 {
		t.Fatalf("volume was touched %d times with fading off", len(spotify.volumeSteps))
	}
}

// TestARampIsBoundedInApiCalls. Every step is a request, so a long fade must
// not turn one button press into a rate-limit problem.
func TestARampIsBoundedInApiCalls(t *testing.T) {
	spotify := &spotifyStub{volume: 100}
	dispatcher := newFadeTestDispatcher(t, spotify)

	if got := dispatcher.rampVolume(context.Background(), 100, 0, 0); !got {
		t.Fatal("a zero-length ramp failed")
	}

	if len(spotify.volumeSteps) != minFadeSteps {
		t.Fatalf("a zero-length ramp took %d steps, want the %d floor",
			len(spotify.volumeSteps), minFadeSteps)
	}

	// A ramp always finishes on its target, whatever the step count works out
	// to, or the restore would be papering over an off-by-one every time.
	if last := spotify.volumeSteps[len(spotify.volumeSteps)-1]; last != 0 {
		t.Fatalf("ramp ended at %d, want 0", last)
	}
}

// TestSkippingWithAnEmptyRoomQueueStillPlaysThePlaylist is the bug this fixes.
//
// "Put our next track in place first" used to read only the pending queue, so
// an empty room queue counted as nothing to play even with a playlist full of
// unplayed songs. The skip then handed the floor to Spotify — and at the end of
// the playing context that is not autoplay, it is silence.
func TestSkippingWithAnEmptyRoomQueueStillPlaysThePlaylist(t *testing.T) {
	spotify := &spotifyStub{
		volume:   70,
		playlist: playlistOf("p1", "p2"),
	}
	dispatcher := newFadeTestDispatcher(t, spotify)

	if err := dispatcher.SkipCurrentTrack(context.Background()); err != nil {
		t.Fatalf("SkipCurrentTrack: %v", err)
	}

	if len(spotify.queued) != 1 || spotify.queued[0] != "p1" {
		t.Fatalf("queued %v before skipping, want the next playlist track", spotify.queued)
	}

	if spotify.skips != 1 {
		t.Fatalf("skips = %d, want 1", spotify.skips)
	}

	// And it is used up, or the walk would offer it again a moment later.
	if !dispatcher.committed.has("p1") {
		t.Error("the track queued by the skip was not recorded as used")
	}
}

// TestSkippingIntoSilenceIsRefused. With nothing left anywhere, a skip does not
// move the music on — it ends the playing context. Saying so beats killing the
// party quietly, and it is recoverable: add a song and skip again.
func TestSkippingIntoSilenceIsRefused(t *testing.T) {
	spotify := &spotifyStub{volume: 70}
	dispatcher := newFadeTestDispatcher(t, spotify)

	err := dispatcher.SkipCurrentTrack(context.Background())
	if !errors.Is(err, ErrNothingToPlayNext) {
		t.Fatalf("skip with nothing to follow = %v, want %v", err, ErrNothingToPlayNext)
	}

	if spotify.skips != 0 {
		t.Fatalf("skips = %d, want the current track left playing", spotify.skips)
	}

	// And nothing was faded, so the room is not left quieter than it was.
	if len(spotify.volumeSteps) != 0 {
		t.Fatalf("volume was changed %d times for a refused skip", len(spotify.volumeSteps))
	}
}

// TestSkippingPrefersARequestOverThePlaylist keeps the room's choice ahead of
// the autodj's, which is the whole reason the queue exists.
func TestSkippingPrefersARequestOverThePlaylist(t *testing.T) {
	spotify := &spotifyStub{volume: 70, playlist: playlistOf("p1")}
	dispatcher := newFadeTestDispatcher(t, spotify)
	dispatcher.pending.add(track("requested", 3), "ana")

	if err := dispatcher.SkipCurrentTrack(context.Background()); err != nil {
		t.Fatalf("SkipCurrentTrack: %v", err)
	}

	if len(spotify.queued) != 1 || spotify.queued[0] != "requested" {
		t.Fatalf("queued %v, want the request ahead of the playlist", spotify.queued)
	}
}
