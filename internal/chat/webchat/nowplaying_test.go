package webchat

import (
	"net/http"
	"strings"
	"testing"

	"djalgorhythm/internal/core"
)

func TestNowPlayingIsBroadcastToEveryone(t *testing.T) {
	room := newTestRoom(t, nil)

	alice := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	bob := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	room.frontend.UpdateNowPlaying(&core.NowPlaying{
		TrackID:     "track-1",
		Title:       "Do I Wanna Know?",
		Artist:      "Arctic Monkeys",
		RequestedBy: "Alice",
	})

	for name, client := range map[string]*client{"first": alice, "second": bob} {
		event := client.await(t, func(e *serverEvent) bool { return e.Type == eventNowPlaying })

		if event.NowPlaying == nil {
			t.Fatalf("%s client got a nil now-playing for a playing track", name)
		}

		if event.NowPlaying.Title != "Do I Wanna Know?" {
			t.Errorf("%s client got title %q", name, event.NowPlaying.Title)
		}

		if event.NowPlaying.RequestedBy != "Alice" {
			t.Errorf("%s client got requester %q, want Alice", name, event.NowPlaying.RequestedBy)
		}
	}
}

func TestNowPlayingIsInHelloForJoiners(t *testing.T) {
	room := newTestRoom(t, nil)

	// Published before anyone is connected, so only the hello snapshot can
	// carry it. Without that, a joiner would see nothing until the next track.
	room.frontend.UpdateNowPlaying(&core.NowPlaying{
		TrackID: "track-1",
		Title:   "Do I Wanna Know?",
		Artist:  "Arctic Monkeys",
	})

	joiner := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	if joiner.hello.NowPlaying == nil {
		t.Fatal("hello carried no now-playing; a joining client would show nothing")
	}

	if joiner.hello.NowPlaying.Artist != "Arctic Monkeys" {
		t.Errorf("hello now-playing artist = %q", joiner.hello.NowPlaying.Artist)
	}
}

func TestNothingPlayingClearsTheBar(t *testing.T) {
	room := newTestRoom(t, nil)
	listener := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	room.frontend.UpdateNowPlaying(&core.NowPlaying{TrackID: "track-1", Title: "Something"})
	listener.await(t, func(e *serverEvent) bool {
		return e.Type == eventNowPlaying && e.NowPlaying != nil
	})

	room.frontend.UpdateNowPlaying(nil)

	stopped := listener.await(t, func(e *serverEvent) bool { return e.Type == eventNowPlaying })
	if stopped.NowPlaying != nil {
		t.Errorf("Stopping playback left %+v on the bar", stopped.NowPlaying)
	}

	if !stopped.NowPlayingKnown {
		t.Error("A stopped event must be marked known, or clients cannot tell it apart from an unrelated event")
	}
}

func TestArtworkIsProxiedNotLinked(t *testing.T) {
	room := newTestRoom(t, nil)
	cookie := room.join(t, room.frontend.invites.guestToken)
	listener := room.connect(t, cookie)

	room.frontend.UpdateNowPlaying(&core.NowPlaying{
		TrackID:    "track-1",
		Title:      "Something",
		ArtworkURL: "https://i.scdn.co/image/abc123",
	})

	event := listener.await(t, func(e *serverEvent) bool {
		return e.Type == eventNowPlaying && e.NowPlaying != nil
	})

	// Guests at a LAN party cannot reach Spotify's CDN, so the payload must
	// point at this server, never at i.scdn.co.
	if got := event.NowPlaying.ArtPath; got != artPrefix+"track-1" {
		t.Errorf("Artwork path = %q, want %q", got, artPrefix+"track-1")
	}

	if strings.Contains(event.NowPlaying.ArtPath, "scdn.co") {
		t.Error("The upstream CDN URL leaked to clients")
	}
}

func TestArtworkWithoutACoverHasNoPath(t *testing.T) {
	room := newTestRoom(t, nil)
	listener := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	// Podcasts and local files have no images.
	room.frontend.UpdateNowPlaying(&core.NowPlaying{TrackID: "track-1", Title: "A podcast"})

	event := listener.await(t, func(e *serverEvent) bool {
		return e.Type == eventNowPlaying && e.NowPlaying != nil
	})

	if event.NowPlaying.ArtPath != "" {
		t.Errorf("Artwork path = %q, want empty for a release with no cover", event.NowPlaying.ArtPath)
	}
}

func TestArtworkProxyRefusesUnannouncedTracks(t *testing.T) {
	room := newTestRoom(t, nil)
	cookie := room.join(t, room.frontend.invites.guestToken)

	// This is the security property of the route: it serves only track IDs the
	// server itself announced. Otherwise a client could aim it at any host the
	// machine can reach and use the app as an open proxy.
	res := room.get(t, artPrefix+"never-announced", cookie)
	if res.status != http.StatusNotFound {
		t.Errorf("Unannounced track returned %d, want %d", res.status, http.StatusNotFound)
	}
}

func TestArtworkProxyRequiresASession(t *testing.T) {
	room := newTestRoom(t, nil)

	room.frontend.UpdateNowPlaying(&core.NowPlaying{
		TrackID:    "track-1",
		ArtworkURL: "https://i.scdn.co/image/abc123",
	})

	if res := room.get(t, artPrefix+"track-1", ""); res.status != http.StatusUnauthorized {
		t.Errorf("Artwork without a session returned %d, want %d", res.status, http.StatusUnauthorized)
	}
}

func TestArtworkProxyRejectsNonHTTPSUpstream(t *testing.T) {
	room := newTestRoom(t, nil)

	// A plain-HTTP upstream is refused outright rather than announced, so the
	// proxy cannot be pointed at an internal host over http://.
	path := room.frontend.art.announce("track-1", "http://internal.invalid/secret")
	if path != "" {
		t.Errorf("announce accepted a non-HTTPS URL and returned %q", path)
	}
}
