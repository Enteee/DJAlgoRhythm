package webchat

import (
	"testing"

	"djalgorhythm/internal/core"
)

// sampleTaste is a small taste map: one song two people stood behind, and an
// empty everything else.
func sampleTaste() *core.TasteView {
	return &core.TasteView{
		Songs: []core.TasteSong{{
			TrackID: "t1", Title: "Le Freak", Artist: "Chic", RequesterID: "u_ana", Supporters: []string{"u_ana", "u_ben"},
			Downvoters: []string{"u_cleo"},
		}},
		Edges: []core.TasteEdge{{A: "u_ana", B: "u_ben", Weight: 1, TrackIDs: []string{"t1"}}},
	}
}

func TestTasteReachesTheRoom(t *testing.T) {
	room := newTestRoom(t, nil)
	listener := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	room.frontend.UpdateTaste(sampleTaste())

	event := listener.await(t, func(e *serverEvent) bool { return e.Type == eventTaste })

	if len(event.Taste.Edges) != 1 || event.Taste.Edges[0].A != "u_ana" {
		t.Fatalf("taste edges = %+v, want ana linked to ben", event.Taste.Edges)
	}

	if song := event.Taste.Songs[0]; song.TrackID != "t1" || song.Requester != "u_ana" || song.Downvoters[0] != "u_cleo" {
		t.Fatalf("taste song = %+v, want t1 requested by ana and voted down by cleo", song)
	}

	// Empty lists arrive as lists, so the screen never checks for null.
	if event.Taste.Crews == nil || event.Taste.Awards == nil {
		t.Fatalf("crews %v and awards %v must be empty lists, not missing", event.Taste.Crews, event.Taste.Awards)
	}
}

func TestTasteIsInHelloForJoiners(t *testing.T) {
	room := newTestRoom(t, nil)

	room.frontend.UpdateTaste(sampleTaste())

	joiner := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	if joiner.hello.Taste == nil || len(joiner.hello.Taste.Songs) != 1 {
		t.Fatalf("hello taste = %+v, want the snapshot", joiner.hello.Taste)
	}
}

func TestATasteSongsCoverReachesTheScreenThroughTheProxy(t *testing.T) {
	room := newTestRoom(t, nil)
	listener := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	taste := sampleTaste()
	taste.Songs[0].ArtworkURL = "https://i.scdn.co/image/le-freak"
	room.frontend.UpdateTaste(taste)

	event := listener.await(t, func(e *serverEvent) bool { return e.Type == eventTaste })

	if got := event.Taste.Songs[0].ArtPath; got != artPathFor("t1") {
		t.Fatalf("taste song cover = %q, want the same-origin %q", got, artPathFor("t1"))
	}

	if !room.frontend.art.known("t1") {
		t.Fatal("the cover was not announced, so the proxy would refuse it")
	}
}

func TestATasteSongWithoutACoverHasNone(t *testing.T) {
	room := newTestRoom(t, nil)
	listener := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	room.frontend.UpdateTaste(sampleTaste())

	event := listener.await(t, func(e *serverEvent) bool { return e.Type == eventTaste })
	if got := event.Taste.Songs[0].ArtPath; got != "" {
		t.Fatalf("a song without a cover got %q", got)
	}
}
