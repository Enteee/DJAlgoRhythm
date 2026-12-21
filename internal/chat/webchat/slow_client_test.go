package webchat

import (
	"context"
	"testing"
)

// TestAClientThatCannotKeepUpIsDisconnected: dropping its events left the big
// screen showing an old song after a burst of guests joining and voting, since
// the song change was among the dropped and is not sent again. Disconnected,
// the page reconnects and starts again from a full hello.
func TestAClientThatCannotKeepUpIsDisconnected(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	conn := newConnection("screen", cancel)

	for range outboundBuffer {
		conn.send(&serverEvent{Type: eventQueue})
	}

	if ctx.Err() != nil {
		t.Fatal("a client was disconnected before its buffer was full")
	}

	conn.send(&serverEvent{Type: eventNowPlaying})

	if ctx.Err() == nil {
		t.Fatal("a client that cannot keep up stays connected, silently missing updates")
	}

	// Once gone, further sends neither block nor panic.
	conn.send(&serverEvent{Type: eventNowPlaying})
}
