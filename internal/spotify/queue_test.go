package spotify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zmb3/spotify/v2"
	"go.uber.org/zap"
)

// playerServer answers the queue and the player state like Spotify does:
// the queue endpoint names the last track and lists nothing while stopped.
func playerServer(t *testing.T, playing bool) *Client {
	t.Helper()

	queue := `{"currently_playing":{"id":"last","name":"Last"},"queue":[]}`
	if playing {
		queue = `{"currently_playing":{"id":"last","name":"Last"},"queue":[{"id":"next","name":"Next"}]}`
	}
	state := `{"is_playing":false,"context":{"uri":"spotify:playlist:pl"},"item":{"id":"last"}}`
	if playing {
		state = `{"is_playing":true,"context":{"uri":"spotify:playlist:pl"},"item":{"id":"last"}}`
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/me/player/queue":
			_, _ = w.Write([]byte(queue))
		case "/me/player":
			_, _ = w.Write([]byte(state))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	return &Client{
		logger: zap.NewNop(),
		client: spotify.New(server.Client(), spotify.WithBaseURL(server.URL+"/")),
	}
}

// TestAStoppedPlayersQueueCannotBeRead: stopped, Spotify lists an empty queue
// though its app keeps one, and taking that for empty pushed a dozen songs.
func TestAStoppedPlayersQueueCannotBeRead(t *testing.T) {
	current, upcoming, _, err := playerServer(t, false).GetQueue(context.Background())
	if err != nil {
		t.Fatalf("GetQueue: %v", err)
	}
	if current != "" || len(upcoming) != 0 {
		t.Fatalf("current %q, upcoming %v: want no current track, so the queue counts as unread", current, upcoming)
	}
}

func TestAPlayingPlayersQueueIsRead(t *testing.T) {
	current, upcoming, contextURI, err := playerServer(t, true).GetQueue(context.Background())
	if err != nil {
		t.Fatalf("GetQueue: %v", err)
	}
	if current != "last" || len(upcoming) != 1 || upcoming[0].ID != "next" || contextURI != "spotify:playlist:pl" {
		t.Fatalf("current %q, upcoming %v, context %q", current, upcoming, contextURI)
	}
}
