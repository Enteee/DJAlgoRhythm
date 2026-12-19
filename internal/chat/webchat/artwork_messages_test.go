package webchat

import (
	"context"
	"testing"

	"djalgorhythm/internal/i18n"
)

func TestABotMessageAboutOneSongShowsItsCover(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	ctx := context.Background()

	room.frontend.AnnounceArtwork("dreams", "https://i.scdn.co/image/dreams")

	cases := []struct {
		name, text, want string
	}{
		{"announced song", "Added: [Dreams](https://open.spotify.com/track/dreams)", "/chat/art/dreams"},
		{"market prefix", "Added: [Dreams](https://open.spotify.com/intl-de/track/dreams)", "/chat/art/dreams"},
		{"unannounced song", "Added: [Other](https://open.spotify.com/track/other)", ""},
		{"several songs", "[A](https://open.spotify.com/track/dreams) or [B](https://open.spotify.com/track/other)", ""},
		{"no song", "Hello everyone", ""},
	}

	for _, tc := range cases {
		id, err := room.frontend.SendText(ctx, RoomID, "", i18n.Raw(tc.text))
		if err != nil {
			t.Fatal(err)
		}

		got := guest.await(t, func(e *serverEvent) bool { return e.Type == eventMessage && e.Message.ID == id })
		if got.Message.ArtPath != tc.want {
			t.Errorf("%s: artPath = %q, want %q", tc.name, got.Message.ArtPath, tc.want)
		}
	}

	// A late joiner's history keeps it.
	late := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	for _, msg := range late.hello.History {
		if msg.Text == cases[0].text && msg.ArtPath != cases[0].want {
			t.Fatalf("history lost the cover: %+v", msg)
		}
	}
}

// TestAGuestsSpotifyLinkShowsNoCover: only the bot's messages carry covers.
func TestAGuestsSpotifyLinkShowsNoCover(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	listener := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	room.frontend.AnnounceArtwork("dreams", "https://i.scdn.co/image/dreams")

	link := "https://open.spotify.com/track/dreams"
	guest.send(t, &clientAction{Type: actionSend, Text: link})

	got := listener.await(t, func(e *serverEvent) bool { return e.Type == eventMessage && e.Message.Text == link })
	if got.Message.ArtPath != "" {
		t.Fatalf("a guest's message got a cover: %q", got.Message.ArtPath)
	}
}
