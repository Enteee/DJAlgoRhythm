package core

import (
	"context"
	"slices"
	"strings"
	"testing"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/chat/chattest"
	"djalgorhythm/internal/i18n"
	"djalgorhythm/internal/store"
)

func song(id, artist, title string) Track {
	return Track{ID: id, Artist: artist, Title: title, URL: spotifyTrackPrefix + id}
}

// newAlternativesTestDispatcher wires a dispatcher that can run a request from
// the rejected confirmation to the playlist.
func newAlternativesTestDispatcher(t *testing.T) (*Dispatcher, *spotifyStub, *chattest.FakeFrontend) {
	t.Helper()

	spotify := &spotifyStub{}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.dedup = store.NewDedupStore(100, 0.001)
	frontend := chattest.NewFake()
	dispatcher.frontend = frontend
	dispatcher.config.App.ConfirmTimeoutSecs = DefaultConfirmTimeoutSecs

	return dispatcher, spotify, frontend
}

// rejectedRequest is a request whose best match ("U Can't Touch This") the
// requester has just turned down.
func rejectedRequest() (*MessageContext, *chat.Message) {
	msg := &chat.Message{ID: "m1", ChatID: "room", SenderID: "guest", Text: "play cant touch this"}
	msgCtx := &MessageContext{
		Input:       InputMessage{Text: msg.Text},
		SearchQuery: "MC Hammer U Can't Touch This",
		Candidates: []Track{
			song("best", "MC Hammer", "U Can't Touch This"),
			song("live", "MC Hammer", "U Can't Touch This - Live"),
			song("remix", "MC Hammer", "U Can't Touch This - Remix"),
			song("cover", "Some Band", "U Can't Touch This"),
			song("fourth", "MC Hammer", "2 Legit 2 Quit"),
		},
	}

	return msgCtx, msg
}

func TestAlternativesSkipTheRejectedSongAndRepeats(t *testing.T) {
	candidates := []Track{
		song("best", "MC Hammer", "U Can't Touch This"),
		// The same song from another release, under another ID.
		song("best-album", "mc hammer", "U Can't  Touch This"),
		song("live", "MC Hammer", "U Can't Touch This - Live"),
		song("live-again", "MC Hammer", "U Can't Touch This - Live"),
		{Artist: "Nobody", Title: "Not on Spotify"},
		song("cover", "Some Band", "U Can't Touch This"),
		song("fourth", "MC Hammer", "2 Legit 2 Quit"),
		song("fifth", "MC Hammer", "Pray"),
	}

	got := make([]string, 0, maxAlternatives)
	for _, alternative := range alternativesTo(candidates) {
		got = append(got, alternative.ID)
	}

	want := []string{"live", "cover", "fourth"}
	if !slices.Equal(got, want) {
		t.Fatalf("alternatives = %v, want %v", got, want)
	}
}

func TestPickingAnAlternativeAddsExactlyThatTrack(t *testing.T) {
	dispatcher, spotify, frontend := newAlternativesTestDispatcher(t)
	frontend.ChoiceReply = 1 // the second button: "Remix"

	msgCtx, msg := rejectedRequest()
	dispatcher.offerAlternatives(context.Background(), msgCtx, msg)

	choices := frontend.Choices()
	if len(choices) != 1 {
		t.Fatalf("offered %d choices, want 1", len(choices))
	}

	options := choices[0].Options
	if len(options) != maxAlternatives+1 {
		t.Fatalf("options = %d, want %d numbered plus None of those", len(options), maxAlternatives+1)
	}

	if !slices.Contains(options[len(options)-1].Keys(), "prompt.none_of_those") {
		t.Fatalf("the last option is %v, want None of those", options[len(options)-1])
	}

	if prompt := choices[0].Prompt.String(); strings.Contains(prompt, spotifyTrackPrefix+"best") {
		t.Fatalf("the rejected track was offered again: %s", prompt)
	}

	if !slices.Equal(spotify.playlistAdds, []string{"remix"}) {
		t.Fatalf("playlist additions = %v, want exactly the picked track", spotify.playlistAdds)
	}
}

func TestNoneOfThoseEndsWithASpotifySearch(t *testing.T) {
	dispatcher, spotify, frontend := newAlternativesTestDispatcher(t)
	frontend.ChoiceReply = maxAlternatives // the button after the numbered ones

	msgCtx, msg := rejectedRequest()
	dispatcher.offerAlternatives(context.Background(), msgCtx, msg)

	if len(spotify.playlistAdds) != 0 {
		t.Fatalf("None of those still added %v", spotify.playlistAdds)
	}

	reply := lastDirectMessage(t, frontend)
	if !slices.Contains(reply.Keys(), "prompt.refine_request") {
		t.Fatalf("reply = %v, want the advice to refine", reply)
	}

	if want := spotifySearchPrefix + "MC%20Hammer%20U%20Can%27t%20Touch%20This"; !strings.Contains(reply.String(), want) {
		t.Fatalf("reply %q does not link the search %q", reply.String(), want)
	}
}

func TestNoAlternativesGoesStraightToTheAdvice(t *testing.T) {
	dispatcher, _, frontend := newAlternativesTestDispatcher(t)

	msgCtx, msg := rejectedRequest()
	msgCtx.Candidates = msgCtx.Candidates[:1]
	dispatcher.offerAlternatives(context.Background(), msgCtx, msg)

	if len(frontend.Choices()) != 0 {
		t.Fatal("an empty choice was offered")
	}

	if !slices.Contains(lastDirectMessage(t, frontend).Keys(), "prompt.refine_request") {
		t.Fatal("the requester was not told how to ask again")
	}
}

func TestUnansweredAlternativesEndQuietly(t *testing.T) {
	dispatcher, spotify, frontend := newAlternativesTestDispatcher(t)

	msgCtx, msg := rejectedRequest()
	dispatcher.offerAlternatives(context.Background(), msgCtx, msg) // ChoiceReply is NoChoice

	if len(spotify.playlistAdds) != 0 || len(frontend.Sent()) != 0 {
		t.Fatalf("a timeout added %v and sent %d messages", spotify.playlistAdds, len(frontend.Sent()))
	}
}

func lastDirectMessage(t *testing.T, frontend *chattest.FakeFrontend) i18n.Text {
	t.Helper()

	sent := frontend.Sent()
	if len(sent) == 0 {
		t.Fatal("nothing was sent")
	}

	return sent[len(sent)-1].Message
}
