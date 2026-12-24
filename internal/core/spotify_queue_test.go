package core

import (
	"context"
	"slices"
	"testing"
	"time"
)

// tracksOf builds tracks with the given IDs.
func tracksOf(ids ...string) []Track {
	out := make([]Track, 0, len(ids))
	for _, id := range ids {
		out = append(out, Track{ID: id, Title: "Title " + id, Duration: 3 * time.Minute})
	}

	return out
}

func idsOfShadow(items []ShadowQueueItem) []string {
	out := make([]string, 0, len(items))
	for i := range items {
		out = append(out, items[i].TrackID)
	}

	return out
}

func equalIDs(a, b []string) bool {
	return slices.Equal(a, b)
}

func TestSpotifysQueueIsTheListingWithoutThePlaylistPlayingOn(t *testing.T) {
	playlist := tracksOf("p1", "p2", "p3", "p4", "p5")
	const ours = "spotify:playlist:pl"

	for name, tc := range map[string]struct {
		upcoming []string
		context  string
		known    map[string]bool
		want     []string
	}{
		"a fresh start's list of tracks: autoplay's picks after it are not queue": {
			upcoming: []string{"p5", "p2", "autoplay1", "p3"}, context: "", want: []string{"p5", "p2"},
		},
		"our playlist playing on: nothing we did not queue is adopted": {
			upcoming: []string{"a", "p3", "p4", "p5", "p1", "p2"}, context: ours, want: []string{},
		},
		"our playlist: our own songs stay, in Spotify's order, once each": {
			upcoming: []string{"p4", "p2", "p3", "p4"}, context: ours, known: map[string]bool{"p4": true, "p2": true},
			want: []string{"p4", "p2"},
		},
		"another context: only the songs our playlist holds": {
			upcoming: []string{"p4", "album1", "album2"}, context: "spotify:album:al", want: []string{"p4"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := spotifysQueue(tracksOf(tc.upcoming...), tc.context, "pl", playlist, tc.known)
			if !equalIDs(idsOfTracks(got), tc.want) {
				t.Fatalf("queue = %v, want %v", idsOfTracks(got), tc.want)
			}
		})
	}
}

func TestTheShadowQueueKeepsOurEntriesAndAdoptsTheRest(t *testing.T) {
	now := time.Now()
	before := []ShadowQueueItem{
		{TrackID: "ours", Source: sourceRequest, AddedAt: now.Add(-time.Minute)},
		{TrackID: "gone", Source: sourceWalk, AddedAt: now.Add(-time.Minute)},
		{TrackID: "just-pushed", Source: sourceAutodj, AddedAt: now.Add(-time.Second)},
	}

	after, adopted := rebuildShadowQueue(before, tracksOf("leftover", "ours"), "playing", now)

	if want := []string{"leftover", "ours", "just-pushed"}; !equalIDs(idsOfShadow(after), want) {
		t.Fatalf("shadow queue = %v, want %v", idsOfShadow(after), want)
	}
	if !equalIDs(adopted, []string{"leftover"}) || after[0].Source != sourceSpotify {
		t.Errorf("adopted %v with source %q, want the leftover from Spotify", adopted, after[0].Source)
	}
	if after[1].Source != sourceRequest {
		t.Error("our own entry lost its source")
	}
	if after[0].QueuedWhilePlaying != "playing" || after[1].QueuedWhilePlaying != "leftover" {
		t.Errorf("anchors %q, %q: want a chain from the playing track", after[0].QueuedWhilePlaying, after[1].QueuedWhilePlaying)
	}
}

// TestASkipWithLeftoversPushesNothingMore is the backlog: after a restart
// Spotify still holds songs we no longer remembered, and every skip pushed one
// more behind them and played one of them.
func TestASkipWithLeftoversPushesNothingMore(t *testing.T) {
	spotify := &spotifyStub{
		activeDevice:   true,
		currentTrackID: "playing",
		currentAfter:   []string{"playing", "leftover"},
		queueRead:      true,
		spotifyQueue:   tracksOf("leftover"),
		// Everything we queue is in the playlist too, the leftover included.
		playlist: playlistOf("p1", "leftover", "p2"),
	}
	dispatcher := newSkipTestDispatcher(t, spotify)
	dispatcher.trackChangePoll = time.Millisecond

	if err := dispatcher.SkipCurrentTrack(context.Background()); err != nil {
		t.Fatalf("SkipCurrentTrack: %v", err)
	}

	if len(spotify.queued) != 0 {
		t.Fatalf("queued %v although Spotify already had a song lined up", spotify.queued)
	}
	if !dispatcher.committed.has("leftover") {
		t.Error("the leftover can still be queued again by the walk")
	}
}

// TestASongSpotifyStillHoldsIsNotWrittenOff: another track starting is no
// proof our song went by.
func TestASongSpotifyStillHoldsIsNotWrittenOff(t *testing.T) {
	spotify := &spotifyStub{currentTrackID: "unexpected", queueRead: true, spotifyQueue: tracksOf("ours")}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.addToShadowQueue(track("ours", 3), sourceRequest, "before")
	dispatcher.shadowQueue[0].AddedAt = time.Now().Add(-time.Minute)

	if _, read := dispatcher.syncShadowQueue(context.Background()); !read {
		t.Fatal("Spotify's queue was not read")
	}

	if got := idsOfShadow(dispatcher.shadowQueueSnapshot()); !equalIDs(got, []string{"ours"}) {
		t.Fatalf("shadow queue = %v, want our song still waiting", got)
	}
}

// TestASkipWaitsForSpotifyToMoveOn: Spotify reports the skipped track for a
// moment, and the new song stayed in the room's queue as up next for half a
// minute.
func TestASkipWaitsForSpotifyToMoveOn(t *testing.T) {
	spotify := &spotifyStub{currentAfter: []string{"old", "old", "old", "new"}}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.trackChangePoll = time.Millisecond
	dispatcher.addToShadowQueue(track("new", 3), sourceRequest, "old")

	dispatcher.reconcileAfterSkip(context.Background(), "old")

	if got := dispatcher.shadowQueueSnapshot(); len(got) != 0 {
		t.Fatalf("shadow queue = %v, want the new song taken off as playing", idsOfShadow(got))
	}
}

// TestSpotifysPaddingIsNotAQueue: with nothing queued, Spotify lists the
// playing track again and again.
func TestSpotifysPaddingIsNotAQueue(t *testing.T) {
	padded := tracksOf("playing", "playing", "playing")
	if got := beforeItself(padded, "playing"); len(got) != 0 {
		t.Fatalf("padding read as a queue of %v", idsOfTracks(got))
	}

	if got := idsOfTracks(beforeItself(tracksOf("a", "b", "playing"), "playing")); !equalIDs(got, []string{"a", "b"}) {
		t.Fatalf("queue = %v, want what comes before the padding", got)
	}

	// Right after a skip it pads with the track that was skipped.
	skipped := tracksOf("skipped", "skipped", "skipped", "skipped")
	if got := beforeItself(skipped, "new"); len(got) != 0 {
		t.Fatalf("padding with the skipped track read as a queue of %v", idsOfTracks(got))
	}
	if got := idsOfTracks(beforeItself(tracksOf("a", "old", "old"), "new")); !equalIDs(got, []string{"a"}) {
		t.Fatalf("queue = %v, want what comes before the padding", got)
	}
}

// TestAPlayedSongIsNeverAdopted: whatever Spotify lists, a song that already
// played (or that we already handed over and forgot) is not queued again.
func TestAPlayedSongIsNeverAdopted(t *testing.T) {
	played := map[string]bool{"skipped": true}
	known := map[string]bool{"ours": true}

	got := untilPlayed(tracksOf("leftover", "ours", "skipped", "later"), known, func(id string) bool { return played[id] })
	if !equalIDs(idsOfTracks(got), []string{"leftover", "ours"}) {
		t.Fatalf("queue = %v, want it to end at the played song", idsOfTracks(got))
	}
}

// TestASkipNeverAdoptsTheSkippedSong is what happened live: right after a
// skip Spotify listed the skipped song ten times, and the room's queue
// showed it ten times.
func TestASkipNeverAdoptsTheSkippedSong(t *testing.T) {
	padding := tracksOf("skipped", "skipped", "skipped", "skipped", "skipped", "skipped", "skipped", "skipped", "skipped", "skipped")
	spotify := &spotifyStub{
		activeDevice: true,
		currentAfter: []string{"skipped", "next"},
		queueRead:    true,
		spotifyQueue: padding,
		playlist:     playlistOf("skipped", "next"),
	}
	dispatcher := newSkipTestDispatcher(t, spotify)
	dispatcher.committed.commit("skipped", commitReasonQueued, true)

	dispatcher.reconcileAfterSkip(context.Background(), "skipped")

	if got := dispatcher.shadowQueueSnapshot(); len(got) != 0 {
		t.Fatalf("shadow queue = %v after a skip, want nothing", idsOfShadow(got))
	}
}

// TestAStoppedPlayerListsNoQueue: stopped, Spotify lists no queue though its
// app keeps one. Read as empty, our song looked gone and another was pushed
// every few seconds, a dozen piling up in the app.
func TestAStoppedPlayerListsNoQueue(t *testing.T) {
	spotify := &spotifyStub{currentTrackID: "", queueRead: true}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.addToShadowQueue(track("ours", 3), sourceRequest, "")
	dispatcher.shadowQueue[0].AddedAt = time.Now().Add(-time.Minute)

	if _, read := dispatcher.syncShadowQueue(context.Background()); read {
		t.Fatal("an empty listing from a stopped player was taken for Spotify's queue")
	}
	if got := idsOfShadow(dispatcher.shadowQueueSnapshot()); !equalIDs(got, []string{"ours"}) {
		t.Fatalf("shadow queue = %v, want our song still waiting", got)
	}
}

// TestASongSpotifyLostIsHandedOverAgain: after the uplink dropped, Spotify's
// app put back the queue it had before and our song was gone before it could
// play. It is handed over again, once.
func TestASongSpotifyLostIsHandedOverAgain(t *testing.T) {
	spotify := &spotifyStub{currentTrackID: "playing", queueRead: true}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.addToShadowQueue(track("ours", 3), sourceRequest, "playing")
	dispatcher.shadowQueue[0].AddedAt = time.Now().Add(-time.Minute)

	dispatcher.syncShadowQueue(context.Background())

	if !equalIDs(spotify.queued, []string{"ours"}) {
		t.Fatalf("queued %v, want the lost song handed over again", spotify.queued)
	}
	shadow := dispatcher.shadowQueueSnapshot()
	if !equalIDs(idsOfShadow(shadow), []string{"ours"}) || shadow[0].Source != sourceRequest {
		t.Fatalf("shadow queue = %v, want the song still ours", idsOfShadow(shadow))
	}

	// Lost again: not pushed over and over.
	shadow[0].AddedAt = time.Now().Add(-time.Minute)
	dispatcher.shadowQueue = shadow
	dispatcher.syncShadowQueue(context.Background())

	if len(spotify.queued) != 1 {
		t.Fatalf("queued %v, want one hand-back at most", spotify.queued)
	}
	if got := idsOfShadow(dispatcher.shadowQueueSnapshot()); len(got) != 0 {
		t.Errorf("shadow queue = %v, want the song given up", got)
	}
}

// TestASongThatMayHavePlayedIsNotHandedBack: once playback has moved on, a
// song missing from the listing may simply have played.
func TestASongThatMayHavePlayedIsNotHandedBack(t *testing.T) {
	spotify := &spotifyStub{currentTrackID: "next", queueRead: true}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.addToShadowQueue(track("ours", 3), sourceRequest, "playing")
	dispatcher.shadowQueue[0].AddedAt = time.Now().Add(-time.Minute)

	dispatcher.syncShadowQueue(context.Background())

	if len(spotify.queued) != 0 {
		t.Fatalf("queued %v, want nothing handed back", spotify.queued)
	}
}
