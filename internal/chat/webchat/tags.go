package webchat

import (
	"context"
	"errors"
	"slices"
)

// The emoji labels someone can wear next to their name. A fixed set, so
// every label has words in every language and nobody wears 🍆. The emoji and
// the words live in the UI (ui/src/lib/tags.js and the catalogs); a test
// keeps that list and this one equal.

// Label groups. Someone wears at most one label from each, except the
// languages they speak: as many as they like.
const (
	tagGroupVibe    = "vibe"
	tagGroupLove    = "love"
	tagGroupPronoun = "pronouns"
	tagGroupTonight = "tonight"
	tagGroupSpeak   = "speak"
)

// tagQuiet says "not chatting tonight", and refuses private messages too.
const tagQuiet = "quiet"

// tagCatalog maps every label to its group.
var tagCatalog = map[string]string{
	"hi": tagGroupVibe, "music": tagGroupVibe,
	tagQuiet: tagGroupVibe, "single": tagGroupLove, "taken": tagGroupLove,
	"she": tagGroupPronoun, "he": tagGroupPronoun, "they": tagGroupPronoun, "any": tagGroupPronoun,
	"birthday": tagGroupTonight, "host": tagGroupTonight, "first": tagGroupTonight,
	"far": tagGroupTonight, "driver": tagGroupTonight, "crew": tagGroupTonight,
	"bride": tagGroupTonight, "groom": tagGroupTonight, "bestman": tagGroupTonight,
	"bridesmaid": tagGroupTonight, "stag": tagGroupTonight, "hen": tagGroupTonight,
	"photo": tagGroupTonight, "dj": tagGroupTonight, "bartender": tagGroupTonight,
	"plusone": tagGroupTonight, "graduate": tagGroupTonight,
	"en": tagGroupSpeak, "de": tagGroupSpeak, "fr": tagGroupSpeak, "it": tagGroupSpeak,
}

// errInvalidTags reports labels outside the catalog, twice, or two from a
// group that allows one.
var errInvalidTags = errors.New("webchat: those labels are not allowed")

// checkTags reports whether a set of labels keeps to the rules.
func checkTags(tags []string) error {
	seen := make(map[string]bool, len(tags))
	groups := make(map[string]bool, len(tags))

	for _, tag := range tags {
		group, known := tagCatalog[tag]
		if !known || seen[tag] || (group != tagGroupSpeak && groups[group]) {
			return errInvalidTags
		}

		seen[tag] = true
		groups[group] = true
	}

	return nil
}

// knownLabels keeps the labels a saved profile may still wear: known ones,
// the first of each group that allows one, for labels saved by another build.
func knownLabels(tags []string) []string {
	var out []string

	groups := map[string]bool{}

	for _, tag := range tags {
		group, ok := tagCatalog[tag]
		if !ok || slices.Contains(out, tag) || (group != tagGroupSpeak && groups[group]) {
			continue
		}

		groups[group] = true
		out = append(out, tag)
	}

	return out
}

// setTags replaces someone's labels and tells the room.
func (h *Hub) setTags(ctx context.Context, userID string, tags []string) error {
	if err := checkTags(tags); err != nil {
		return err
	}

	h.mu.Lock()

	user, ok := h.users[userID]
	if !ok {
		h.mu.Unlock()

		return errUnknownUser
	}

	user.tags = slices.Clone(tags)
	h.rememberLocked(user)
	self := h.selfWireLocked(user)
	h.mu.Unlock()

	h.persistIdentities(ctx)

	h.deliver(&serverEvent{Type: eventHello, Self: self}, userID)
	h.broadcast(&serverEvent{Type: eventPresence, Presence: h.presence()})

	return nil
}
