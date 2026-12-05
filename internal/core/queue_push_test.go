package core

import (
	"context"
	"testing"
	"time"
)

// newPushTestDispatcher builds a dispatcher wired for the push decision, with
// the real defaults so the test exercises the shipped lead.
func newPushTestDispatcher(t *testing.T, spotify SpotifyClient) *Dispatcher {
	t.Helper()

	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.config.App.QueuePushLeadSecs = DefaultQueuePushLeadSecs
	dispatcher.config.App.QueueCheckIntervalSecs = DefaultQueueCheckIntervalSecs
	dispatcher.config.App.QueueAheadDurationSecs = DefaultQueueAheadDurationSecs

	return dispatcher
}

func TestNextTrackIsHeldBackUntilTheCurrentOneIsNearlyOver(t *testing.T) {
	spotify := &spotifyStub{remaining: 2 * time.Minute}
	dispatcher := newPushTestDispatcher(t, spotify)

	dispatcher.pushNextTrackLocked(context.Background(), track("next", 3), sourceWalk)

	// Held back on purpose: Spotify's queue is append-only, so a track pushed
	// early is a track the room can no longer reorder.
	if len(spotify.queued) != 0 {
		t.Fatalf("queued %v two minutes out, want nothing yet", spotify.queued)
	}
}

func TestNextTrackGoesInAtTheLead(t *testing.T) {
	spotify := &spotifyStub{remaining: 10 * time.Second}
	dispatcher := newPushTestDispatcher(t, spotify)

	dispatcher.pushNextTrackLocked(context.Background(), track("next", 3), sourceWalk)

	if len(spotify.queued) != 1 || spotify.queued[0] != "next" {
		t.Fatalf("queued %v inside the lead, want [next]", spotify.queued)
	}

	// Recorded as ours, which is what stops a second push and what the room's
	// queue shows as locked.
	if dispatcher.GetShadowQueueSize() != 1 {
		t.Fatalf("shadow queue size = %d, want 1", dispatcher.GetShadowQueueSize())
	}
}

func TestPushLeadHasAFloor(t *testing.T) {
	spotify := &spotifyStub{remaining: 4 * time.Second}
	dispatcher := newPushTestDispatcher(t, spotify)
	// Spotify prefetches the next track, so an aggressive setting must not be
	// taken literally or its own pick wins the race.
	dispatcher.config.App.QueuePushLeadSecs = 0

	dispatcher.pushNextTrackLocked(context.Background(), track("next", 3), sourceWalk)

	if len(spotify.queued) != 1 {
		t.Fatalf("queued %v with a zero lead, want the floor to still apply", spotify.queued)
	}
}

func TestAStoppedPlayerLinesTheNextTrackUp(t *testing.T) {
	// Zero remaining means paused, stopped, or unreadable. Queuing early costs
	// the room some control; queuing late costs it the choice, so this errs
	// towards early.
	spotify := &spotifyStub{remaining: 0}
	dispatcher := newPushTestDispatcher(t, spotify)

	dispatcher.pushNextTrackLocked(context.Background(), track("next", 3), sourceWalk)

	if len(spotify.queued) != 1 {
		t.Fatalf("queued %v with no playback, want the track lined up", spotify.queued)
	}
}

func TestQueueCheckAimsAtTheEndOfTheTrack(t *testing.T) {
	dispatcher := newPushTestDispatcher(t, &spotifyStub{remaining: 30 * time.Second})

	// The configured interval is 45s, which would overshoot the end of a track
	// with 30s left. The loop has to aim at the push moment instead.
	if got, want := dispatcher.nextQueueCheckDelay(context.Background()), 15*time.Second; got != want {
		t.Fatalf("next check delay = %v, want %v", got, want)
	}
}

func TestQueueCheckIsCappedByTheInterval(t *testing.T) {
	dispatcher := newPushTestDispatcher(t, &spotifyStub{remaining: 5 * time.Minute})

	// Far from the end, so the plain interval applies and the loop stays
	// responsive to a skip nobody told us about.
	want := time.Duration(DefaultQueueCheckIntervalSecs) * time.Second
	if got := dispatcher.nextQueueCheckDelay(context.Background()); got != want {
		t.Fatalf("next check delay = %v, want %v", got, want)
	}
}

func TestQueueCheckWaitsOutOurOwnQueuedTrack(t *testing.T) {
	dispatcher := newPushTestDispatcher(t, &spotifyStub{remaining: 10 * time.Second})
	dispatcher.addToShadowQueue(track("ours", 3), sourceWalk, "")

	// Our track is already next, so the next decision is only due once it
	// starts. Aiming at the push moment would spin for the whole lead.
	if got, want := dispatcher.nextQueueCheckDelay(context.Background()), 10*time.Second; got != want {
		t.Fatalf("next check delay = %v, want %v", got, want)
	}
}

func TestQueueCheckFallsBackWhenNothingIsPlaying(t *testing.T) {
	dispatcher := newPushTestDispatcher(t, &spotifyStub{remaining: 0})

	want := time.Duration(DefaultQueueCheckIntervalSecs) * time.Second
	if got := dispatcher.nextQueueCheckDelay(context.Background()); got != want {
		t.Fatalf("next check delay with no playback = %v, want %v", got, want)
	}
}

func TestOwnsWhatPlaysNextReconcilesAStartedTrack(t *testing.T) {
	spotify := &spotifyStub{currentTrackID: "ours"}
	dispatcher := newPushTestDispatcher(t, spotify)
	dispatcher.addToShadowQueue(track("ours", 3), sourceWalk, "")

	// The track we queued is now the one playing, so it is no longer waiting.
	// Without reconciling here, a stale shadow queue would block every further
	// push until the maintenance tick caught up.
	if dispatcher.ownsWhatPlaysNext(context.Background()) {
		t.Fatal("ownsWhatPlaysNext still true for a track that has started playing")
	}
}
