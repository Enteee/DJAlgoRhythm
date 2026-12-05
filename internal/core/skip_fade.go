package core

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// Skip Fading
//
// A skip cuts a track dead mid-bar, which is the one moment the bot sounds
// like software rather than a DJ. Riding the volume down before the cut and
// back up after it turns that into a transition.
//
// It is not a crossfade and cannot be. The Web API drives one player, so there
// is no second stream to bring up underneath; what this does is fade out, skip,
// fade in. Spotify also applies each volume change over the network, so the
// ramp is approximate rather than sample-accurate — good enough to sound
// deliberate, not good enough to beat-match.

const (
	// fadeStepInterval is how long each step of a ramp lasts.
	//
	// Every step is an API call, so this trades smoothness against how much of
	// the rate limit one skip costs. At 100ms a default fade is eight calls
	// each way, which is inaudibly steppy on music and cheap enough that an
	// administrator leaning on the skip button will not get throttled.
	fadeStepInterval = 100 * time.Millisecond
	// minFadeSteps keeps a very short fade from collapsing into one jump,
	// which would sound the same as not fading at all.
	minFadeSteps = 2
	// maxFadeSteps caps what a long fade can cost in API calls.
	maxFadeSteps = 20
)

// skipFadeDuration returns how long each half of a skip fade lasts. Zero
// disables fading.
func (d *Dispatcher) skipFadeDuration() time.Duration {
	if d.config.App.SkipFadeMs <= 0 {
		return 0
	}

	return time.Duration(d.config.App.SkipFadeMs) * time.Millisecond
}

// skipWithFade rides the volume down, skips, and rides it back up.
//
// Every failure falls back to a plain skip rather than refusing to skip: the
// fade is a nicety, and an administrator pressing the button wants the song
// gone either way. Plenty of devices refuse volume control outright — some
// speakers, car stereos and television apps — so that path is ordinary.
func (d *Dispatcher) skipWithFade(ctx context.Context) error {
	fade := d.skipFadeDuration()
	if fade <= 0 {
		return d.spotify.SkipCurrentTrack(ctx)
	}

	original, err := d.spotify.CurrentVolume(ctx)
	if err != nil {
		d.logger.Debug("Skipping without a fade: the device does not report a volume",
			zap.Error(err))

		return d.spotify.SkipCurrentTrack(ctx)
	}

	// Whatever happens below — a failed ramp, a failed skip, a canceled
	// request — the room must not be left quiet. Detached from ctx on purpose:
	// a shutdown part-way through a fade is exactly when this matters most.
	defer func() {
		restore := context.WithoutCancel(ctx)

		if err := d.spotify.SetVolume(restore, original); err != nil {
			d.logger.Error("Failed to restore the volume after a skip",
				zap.Int("volume", original),
				zap.Error(err))
		}
	}()

	if !d.rampVolume(ctx, original, 0, fade) {
		// Volume control is refused by this device, so there is nothing to
		// fade. The deferred restore puts back whatever we managed to change.
		return d.spotify.SkipCurrentTrack(ctx)
	}

	if err := d.spotify.SkipCurrentTrack(ctx); err != nil {
		return err
	}

	d.rampVolume(ctx, 0, original, fade)

	return nil
}

// rampVolume moves the volume from one level to another over a duration, and
// reports whether it got there.
//
// A false return means the device refused, which is the signal to stop trying
// rather than to spend the rest of the ramp collecting the same error.
func (d *Dispatcher) rampVolume(ctx context.Context, from, to int, over time.Duration) bool {
	steps := int(over / fadeStepInterval)
	steps = min(max(steps, minFadeSteps), maxFadeSteps)

	for step := 1; step <= steps; step++ {
		// Linear in percent. Loudness is not linear in percent, but Spotify's
		// scale is already perceptual enough that a curve on top of it sounds
		// no better.
		level := from + (to-from)*step/steps

		if err := d.spotify.SetVolume(ctx, level); err != nil {
			d.logger.Debug("Stopping a volume fade: the device refused",
				zap.Int("level", level),
				zap.Error(err))

			return false
		}

		// Not after the last step: the caller wants to skip, not to wait out
		// one more interval of silence.
		if step == steps {
			break
		}

		select {
		case <-time.After(fadeStepInterval):
		case <-ctx.Done():
			return false
		}
	}

	return true
}
