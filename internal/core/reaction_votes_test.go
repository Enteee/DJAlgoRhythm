package core

import (
	"context"
	"testing"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/chat/chattest"
)

func TestReactionVoteReadsAWholeSetAsOneVote(t *testing.T) {
	for name, tc := range map[string]struct {
		emojis []string
		want   int
	}{
		"a single thumbs up":        {[]string{"👍"}, VoteUp},
		"a dancer":                  {[]string{"💃"}, VoteUp},
		"clapping":                  {[]string{"👏"}, VoteUp},
		"several positives at once": {[]string{"🔥", "🎉", "❤️"}, VoteUp},
		"a thumbs down":             {[]string{"👎"}, VoteDown},
		"sleeping":                  {[]string{"😴"}, VoteDown},
		"poop":                      {[]string{"💩"}, VoteDown},
		"nothing at all":            {nil, VoteNone},
		"only conversation":         {[]string{"😂", "🤔"}, VoteNone},
		// Someone reacting both ways is not two votes in opposite directions;
		// the only honest reading is that they have not said anything.
		"both ways":                 {[]string{"👍", "👎"}, VoteNone},
		"a positive and small talk": {[]string{"🔥", "😂"}, VoteUp},
	} {
		t.Run(name, func(t *testing.T) {
			if got := reactionVote(tc.emojis); got != tc.want {
				t.Fatalf("reactionVote(%v) = %d, want %d", tc.emojis, got, tc.want)
			}
		})
	}
}

// TestReactionVoteSurvivesHowKeyboardsSendEmoji covers the detail that would
// make this work on one phone and not another.
//
// ❤️ carries a variation selector that ❤ does not, and a thumbs up may arrive
// with any of five skin tones. Comparing raw strings would count the pale thumb
// and quietly ignore everyone else's.
func TestReactionVoteSurvivesHowKeyboardsSendEmoji(t *testing.T) {
	for name, emoji := range map[string]string{
		"heart with a variation selector": "❤️",
		"bare heart":                      "❤",
		"thumbs up, medium skin":          "👍🏽",
		"thumbs up, dark skin":            "👍🏿",
		"clapping with a skin tone":       "👏🏻",
	} {
		t.Run(name, func(t *testing.T) {
			if got := reactionVote([]string{emoji}); got != VoteUp {
				t.Fatalf("reactionVote(%q) = %d, want %d", emoji, got, VoteUp)
			}

			if !isVotingEmoji(emoji) {
				t.Fatalf("%q was not recognized as a voting emoji", emoji)
			}
		})
	}
}

// newReactionTestDispatcher wires a dispatcher able to receive reactions.
func newReactionTestDispatcher(t *testing.T) (*Dispatcher, *chattest.FakeFrontend) {
	t.Helper()

	dispatcher := newWalkTestDispatcher(t, &spotifyStub{})
	frontend := chattest.NewFake()
	dispatcher.frontend = frontend
	dispatcher.trackMessages = newTrackMessageCache()
	frontend.SetReactionHandler(dispatcher.handleReaction)

	return dispatcher, frontend
}

func TestReactingToARequestVotesTheSongUp(t *testing.T) {
	dispatcher, frontend := newReactionTestDispatcher(t)

	entry := dispatcher.pending.add(track("wanted", 3), "ana")
	dispatcher.rememberTrackMessage("msg-request", "wanted")

	if !frontend.Reacted(context.Background(), chat.ReactionEvent{
		MessageID: "msg-request",
		UserID:    "ben",
		Emoji:     "🔥",
		Emojis:    []string{"🔥"},
	}) {
		t.Fatal("no reaction handler was registered")
	}

	if got := dispatcher.pending.snapshot()[0].VoteOf("ben"); got != VoteUp {
		t.Fatalf("vote after 🔥 = %d, want %d", got, VoteUp)
	}

	if got := dispatcher.pending.snapshot()[0].Score; got != 1 {
		t.Fatalf("score = %d, want 1", got)
	}

	_ = entry
}

// TestReactingToTheBotsReplyVotesTheSameSong covers the other message people
// react to: the reply is the one that names the song, so it often reads more
// like "the song" than the request does.
func TestReactingToTheBotsReplyVotesTheSameSong(t *testing.T) {
	dispatcher, frontend := newReactionTestDispatcher(t)

	dispatcher.pending.add(track("wanted", 3), "ana")
	dispatcher.rememberTrackMessage("msg-request", "wanted")
	dispatcher.rememberTrackMessage("msg-reply", "wanted")

	frontend.Reacted(context.Background(), chat.ReactionEvent{
		MessageID: "msg-reply",
		UserID:    "ben",
		Emoji:     "😴",
		Emojis:    []string{"😴"},
	})

	if got := dispatcher.pending.snapshot()[0].VoteOf("ben"); got != VoteDown {
		t.Fatalf("vote after 😴 on the reply = %d, want %d", got, VoteDown)
	}
}

// TestRemovingAReactionClearsTheVote is why removal has to be reported too: a
// reaction says which way it means, so taking it away is the undo.
func TestRemovingAReactionClearsTheVote(t *testing.T) {
	dispatcher, frontend := newReactionTestDispatcher(t)

	dispatcher.pending.add(track("wanted", 3), "ana")
	dispatcher.rememberTrackMessage("msg-request", "wanted")

	frontend.Reacted(context.Background(), chat.ReactionEvent{
		MessageID: "msg-request", UserID: "ben", Emoji: "👍", Emojis: []string{"👍"},
	})

	// The same emoji again, now absent from the set: that is a removal.
	frontend.Reacted(context.Background(), chat.ReactionEvent{
		MessageID: "msg-request", UserID: "ben", Emoji: "👍", Emojis: nil,
	})

	if got := dispatcher.pending.snapshot()[0].Score; got != 0 {
		t.Fatalf("score after taking the reaction back = %d, want 0", got)
	}
}

// TestAnUnrelatedReactionLeavesAVoteAlone is the reason the changed emoji is
// reported alongside the resulting set.
//
// Reacting 😂 says nothing about the song. Reading the set alone would see "no
// voting emoji present" and undo a vote the person had already cast with the
// queue panel's arrows.
func TestAnUnrelatedReactionLeavesAVoteAlone(t *testing.T) {
	dispatcher, frontend := newReactionTestDispatcher(t)

	entry := dispatcher.pending.add(track("wanted", 3), "ana")
	dispatcher.rememberTrackMessage("msg-request", "wanted")

	// Voted in the panel, not by reacting.
	if err := dispatcher.pending.vote(entry.ID, "ben", VoteUp); err != nil {
		t.Fatalf("vote: %v", err)
	}

	frontend.Reacted(context.Background(), chat.ReactionEvent{
		MessageID: "msg-request", UserID: "ben", Emoji: "😂", Emojis: []string{"😂"},
	})

	if got := dispatcher.pending.snapshot()[0].VoteOf("ben"); got != VoteUp {
		t.Fatalf("vote after laughing at the message = %d, want it untouched (%d)", got, VoteUp)
	}
}

// TestReactingTwiceIsStillOneVote guards the difference between the panel's
// arrows and a reaction: pressing an arrow twice means undo, but two positive
// reactions are one person being enthusiastic.
func TestReactingTwiceIsStillOneVote(t *testing.T) {
	dispatcher, frontend := newReactionTestDispatcher(t)

	dispatcher.pending.add(track("wanted", 3), "ana")
	dispatcher.rememberTrackMessage("msg-request", "wanted")

	frontend.Reacted(context.Background(), chat.ReactionEvent{
		MessageID: "msg-request", UserID: "ben", Emoji: "👍", Emojis: []string{"👍"},
	})
	frontend.Reacted(context.Background(), chat.ReactionEvent{
		MessageID: "msg-request", UserID: "ben", Emoji: "🔥", Emojis: []string{"👍", "🔥"},
	})

	if got := dispatcher.pending.snapshot()[0].Score; got != 1 {
		t.Fatalf("score after two positive reactions from one person = %d, want 1", got)
	}
}

// TestChangingYourMindFlipsTheVote covers swapping a thumbs up for a thumbs
// down, which must move the score by two rather than canceling to nothing.
func TestChangingYourMindFlipsTheVote(t *testing.T) {
	dispatcher, frontend := newReactionTestDispatcher(t)

	dispatcher.pending.add(track("wanted", 3), "ana")
	dispatcher.rememberTrackMessage("msg-request", "wanted")

	frontend.Reacted(context.Background(), chat.ReactionEvent{
		MessageID: "msg-request", UserID: "ben", Emoji: "👍", Emojis: []string{"👍"},
	})
	frontend.Reacted(context.Background(), chat.ReactionEvent{
		MessageID: "msg-request", UserID: "ben", Emoji: "👎", Emojis: []string{"👎"},
	})

	if got := dispatcher.pending.snapshot()[0].Score; got != -1 {
		t.Fatalf("score after changing their mind = %d, want -1", got)
	}
}

// TestReactingToAnUnrelatedMessageDoesNothing keeps ordinary conversation out
// of the queue.
func TestReactingToAnUnrelatedMessageDoesNothing(t *testing.T) {
	dispatcher, frontend := newReactionTestDispatcher(t)

	dispatcher.pending.add(track("wanted", 3), "ana")

	frontend.Reacted(context.Background(), chat.ReactionEvent{
		MessageID: "someone-said-hello", UserID: "ben", Emoji: "🔥", Emojis: []string{"🔥"},
	})

	if got := dispatcher.pending.snapshot()[0].Score; got != 0 {
		t.Fatalf("score after reacting to small talk = %d, want 0", got)
	}
}

// TestReactingToACommittedTrackIsHarmless covers a song handed to Spotify
// between the message being posted and somebody reacting to it. Its order is
// settled, so there is nothing to vote on.
func TestReactingToACommittedTrackIsHarmless(t *testing.T) {
	dispatcher, frontend := newReactionTestDispatcher(t)

	dispatcher.rememberTrackMessage("msg-request", "already-playing")

	frontend.Reacted(context.Background(), chat.ReactionEvent{
		MessageID: "msg-request", UserID: "ben", Emoji: "🔥", Emojis: []string{"🔥"},
	})
}

// TestReactionVotesReorderTheQueue is the point of the whole thing.
func TestReactionVotesReorderTheQueue(t *testing.T) {
	dispatcher, frontend := newReactionTestDispatcher(t)

	dispatcher.pending.add(track("first", 3), "ana")
	dispatcher.pending.add(track("second", 3), "ben")
	dispatcher.rememberTrackMessage("msg-second", "second")

	frontend.Reacted(context.Background(), chat.ReactionEvent{
		MessageID: "msg-second", UserID: "cal", Emoji: "🎉", Emojis: []string{"🎉"},
	})

	if got := dispatcher.pending.snapshot()[0].Track.ID; got != "second" {
		t.Fatalf("queue head = %q, want the song the room cheered for", got)
	}
}
