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
		// No track yet: the bot may still be working out which song was meant.
		// Held against the message, and cast if one turns up.
		d.bufferVote(ev.MessageID, ev.UserID, reactionVote(ev.Emojis))

		return
	}

	direction := reactionVote(ev.Emojis)

	entryID, waiting := d.pending.entryIDForTrack(trackID)
	if !waiting {
		if d.committed.has(trackID) && !d.dedup.Has(trackID) {
			// Already handed to Spotify, or removed by an administrator. Its
			// order is settled, so there is nothing left to vote on. A song
			// the night already had can be asked for again: while that
			// request awaits its answer it holds a claim, and its votes wait.
			d.logger.Debug("Reaction on a song whose order is already settled",
				zap.String("trackID", trackID),
				zap.String("emoji", ev.Emoji))

			return
		}

		// Not queueable yet: still waiting on the requester confirming which
		// track they meant, or on an administrator approving it.
		d.bufferVote(ev.MessageID, ev.UserID, direction)

		return
	}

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

// newBufferedVoteCache returns the store for votes cast before the song they
// are about reached the room's queue.
func newBufferedVoteCache() *lru.Cache[string, map[string]int] {
	cache, err := lru.New[string, map[string]int](trackMessageHistorySize)
	if err != nil {
		return nil
	}

	return cache
}

// bufferVote remembers an opinion about a song that is not in the queue yet.
//
// A request is reacted to long before it is queueable: it waits on the
// requester confirming which track they meant, and then often on an
// administrator approving it. Both are exactly when the room looks at the
// message and says what it thinks. Dropping those reactions threw away the
// liveliest votes of the night and left the person who cast one watching
// nothing happen.
//
// Kept against the message rather than the track, because during the first of
// those waits there is no track yet — only a wish somebody is reacting to.
func (d *Dispatcher) bufferVote(messageID, userID string, direction int) {
	if d.votesBeforeQueued == nil || messageID == "" || userID == "" {
		return
	}

	buffered, found := d.votesBeforeQueued.Get(messageID)
	if !found {
		buffered = make(map[string]int)
	}

	if direction == VoteNone {
		// Taking the reaction back before the song is queued has to take the
		// buffered vote back too, or it would arrive anyway.
		delete(buffered, userID)
	} else {
		buffered[userID] = direction
	}

	d.votesBeforeQueued.Add(messageID, buffered)

	d.logger.Debug("Held a vote until the song reaches the queue",
		zap.String("messageID", messageID),
		zap.String("userID", userID),
		zap.Int("direction", direction))
}

// applyBufferedVotes casts the votes people gave a song before it was queued.
//
// Called as the entry is created, so the queue is already in the right order by
// the time anyone sees it rather than visibly rearranging itself a moment later.
func (d *Dispatcher) applyBufferedVotes(entry *PendingEntry) {
	if entry == nil || d.votesBeforeQueued == nil || d.trackMessages == nil {
		return
	}

	applied := 0

	// Both the request and the bot's reply can carry votes for one song, so
	// every message pointing at this track is drained.
	for _, messageID := range d.messagesAbout(entry.Track.ID) {
		buffered, found := d.votesBeforeQueued.Get(messageID)
		if !found {
			continue
		}

		d.votesBeforeQueued.Remove(messageID)

		for userID, direction := range buffered {
			if err := d.pending.setVote(entry.ID, userID, direction); err != nil {
				d.logger.Debug("Could not apply a held vote",
					zap.String("entryID", entry.ID), zap.Error(err))

				continue
			}

			applied++
		}
	}

	if applied > 0 {
		d.logger.Info("Applied votes cast before the song was queued",
			zap.String("trackID", entry.Track.ID),
			zap.String("entryID", entry.ID),
			zap.Int("votes", applied))
	}
}

// messagesAbout returns every message known to be about a track.
//
// A song is usually pointed at twice — the request and the bot's reply — and
// either may carry reactions. Scanning rather than keeping a reverse index
// because the map is small, bounded, and read once per accepted request.
func (d *Dispatcher) messagesAbout(trackID string) []string {
	var messageIDs []string

	for _, messageID := range d.trackMessages.Keys() {
		if known, ok := d.trackMessages.Get(messageID); ok && known == trackID {
			messageIDs = append(messageIDs, messageID)
		}
	}

	return messageIDs
}
