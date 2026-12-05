package core

import (
	"context"
	"strings"

	lru "github.com/hashicorp/golang-lru/v2"
	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
)

// Reaction Voting
//
// Reacting to a track request, or to the bot's reply confirming it, votes that
// track up or down in the room's queue. It is the same vote the queue panel's
// arrows cast — one per person per track — reached from the conversation
// instead of the panel, because that is where people are already looking when
// they have an opinion about a song.
//
// This is not community approval, which counts 👍 on a *pending request* to
// decide whether it may be added at all. That still works exactly as before.
// This decides the running order of songs already accepted.

// trackMessageHistorySize bounds the message-to-track map.
//
// Reactions arrive long after a message, but not unboundedly so: once a track
// has played, a vote on it means nothing. A few hundred messages is more
// conversation than any single party produces between a request and the song.
const trackMessageHistorySize = 512

// Emoji that carry an opinion about a song. Everything else — 😂, 🤔, a custom
// emoji someone typed — is conversation and leaves the vote untouched.
var (
	positiveReactions = map[string]bool{
		"👍": true, // thumbs up
		"💃": true, // dancer
		"❤": true, // heart, after the variation selector is stripped
		"🔥": true, // fire
		"🎉": true, // party popper
		"👏": true, // clapping hands
		"🙌": true, // raised hands, which the picker offers instead of clapping
	}

	negativeReactions = map[string]bool{
		"😴": true, // sleeping
		"💩": true, // pile of poo
		"👎": true, // thumbs down
	}
)

// newTrackMessageCache returns the message-to-track map, or nil if it cannot be
// built. A nil cache simply means reaction voting does nothing.
func newTrackMessageCache() *lru.Cache[string, string] {
	cache, err := lru.New[string, string](trackMessageHistorySize)
	if err != nil {
		return nil
	}

	return cache
}

// rememberTrackMessage records that reacting to a message is an opinion about a
// track.
//
// Called for both the request and the bot's reply to it, because people react
// to whichever is in front of them — the reply carries the song's name, so it
// is often the one that reads like "the song".
func (d *Dispatcher) rememberTrackMessage(messageID, trackID string) {
	if messageID == "" || trackID == "" || d.trackMessages == nil {
		return
	}

	d.trackMessages.Add(messageID, trackID)
}

// normalizeEmoji reduces an emoji to the form the tables above are written in.
//
// A reaction arrives however the sender's keyboard produced it: ❤️ carries a
// variation selector that ❤ does not, and 👍🏽 carries a skin tone. Comparing
// raw strings would count the pale thumb and miss every other one.
func normalizeEmoji(emoji string) string {
	var out strings.Builder

	for _, r := range emoji {
		switch {
		case r == '️' || r == '︎':
			// Variation selectors: emoji versus text presentation.
		case r >= '\U0001F3FB' && r <= '\U0001F3FF':
			// Skin tone modifiers.
		default:
			out.WriteRune(r)
		}
	}

	return strings.TrimSpace(out.String())
}

// isVotingEmoji reports whether an emoji carries an opinion about a song.
func isVotingEmoji(emoji string) bool {
	normalized := normalizeEmoji(emoji)

	return positiveReactions[normalized] || negativeReactions[normalized]
}

// reactionVote reads one person's whole set of reactions on a message as a
// single vote.
//
// One vote per person however many emoji they pile on, because that is what the
// queue holds: 👍 and 🔥 together are enthusiasm, not two votes. Reacting both
// ways at once cancels out, which is the only honest reading of it.
func reactionVote(emojis []string) int {
	positive, negative := false, false

	for _, emoji := range emojis {
		switch normalized := normalizeEmoji(emoji); {
		case positiveReactions[normalized]:
			positive = true
		case negativeReactions[normalized]:
			negative = true
		}
	}

	switch {
	case positive == negative:
		return VoteNone
	case positive:
		return VoteUp
	default:
		return VoteDown
	}
}

// handleReaction turns a reaction into a vote on the track the message is about.
func (d *Dispatcher) handleReaction(ctx context.Context, ev chat.ReactionEvent) {
	// An emoji that carries no opinion is left alone entirely, rather than
	// being read as "no opinion". Otherwise reacting 😂 to a song someone had
	// already voted for in the panel would quietly undo their vote.
	if !isVotingEmoji(ev.Emoji) {
		return
	}

	if d.trackMessages == nil {
		return
	}

	trackID, known := d.trackMessages.Get(ev.MessageID)
	if !known {
		return
	}

	entryID, waiting := d.pending.entryIDForTrack(trackID)
	if !waiting {
		// Already handed to Spotify, or removed. Its order is settled either
		// way, so there is nothing left to vote on.
		d.logger.Debug("Reaction on a track that is no longer in the room's queue",
			zap.String("trackID", trackID),
			zap.String("emoji", ev.Emoji))

		return
	}

	direction := reactionVote(ev.Emojis)

	// Assigned, not toggled. The arrows in the panel toggle because pressing
	// the same one twice means "undo"; a reaction already says which way it
	// means, and removing it is what undoes it.
	if err := d.pending.setVote(entryID, ev.UserID, direction); err != nil {
		d.logger.Debug("Could not apply a reaction vote",
			zap.String("entryID", entryID),
			zap.Error(err))

		return
	}

	d.logger.Debug("Applied a reaction as a queue vote",
		zap.String("messageID", ev.MessageID),
		zap.String("trackID", trackID),
		zap.String("entryID", entryID),
		zap.String("userID", ev.UserID),
		zap.String("emoji", ev.Emoji),
		zap.Int("direction", direction))

	d.publishQueue(ctx)
}
