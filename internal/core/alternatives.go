package core

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/i18n"
)

// maxAlternatives is how many runners-up a requester who turned the best match
// down is offered, each as a numbered button.
const maxAlternatives = 3

// spotifySearchPrefix is Spotify's search page; a query appended to it opens
// the results in the app or the browser.
const spotifySearchPrefix = "https://open.spotify.com/search/"

// offerAlternatives runs when the requester turned the best match down: they
// get the next few candidates of the same ranking to pick from, or "None of
// those". Picking one goes on exactly as agreeing to the first would have.
//
// It replaces asking "which song do you mean?", which made the requester
// describe the song again from scratch, lost the original request (the answer
// replaced it rather than refining it) and could offer the rejected track a
// second time.
func (d *Dispatcher) offerAlternatives(ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message) {
	msgCtx.State = StateChooseAlternative

	alternatives := alternativesTo(msgCtx.Candidates)
	if len(alternatives) == 0 {
		d.suggestRefining(ctx, msgCtx, originalMsg)
		return
	}

	var lines []i18n.Text
	options := make([]i18n.Text, 0, len(alternatives)+1)

	for i := range alternatives {
		candidate := &alternatives[i]
		artist, title := d.trackNames(candidate)

		if i > 0 {
			lines = append(lines, i18n.Raw("\n"))
		}

		lines = append(lines, i18n.T("prompt.alternative", i+1, artist, title,
			trackLinkTarget(candidate), d.trackAlbum(candidate), d.trackYear(candidate)))
		options = append(options, i18n.Raw(strconv.Itoa(i+1)))
	}

	options = append(options, i18n.T("prompt.none_of_those"))

	prompt := d.withMention(originalMsg, i18n.T("prompt.alternatives", i18n.Concat(lines...)))

	choice, err := d.frontend.AwaitChoice(ctx, originalMsg, prompt, options, d.config.App.ConfirmTimeoutSecs)
	if err != nil {
		d.logger.Error("Failed to offer alternatives", zap.Error(err))
		d.replyError(ctx, msgCtx, originalMsg, i18n.T("error.generic"))

		return
	}

	switch {
	case choice == chat.NoChoice:
		d.logger.Debug("Alternatives timed out",
			zap.String("messageID", originalMsg.ID), zap.String("userID", originalMsg.SenderID))
	case choice >= 0 && choice < len(alternatives):
		picked := alternatives[choice]
		d.logger.Info("Requester picked an alternative",
			zap.Int("choice", choice+1), zap.String("artist", picked.Artist), zap.String("title", picked.Title))

		msgCtx.Candidates = []Track{picked}
		d.handleEnhancedApproval(ctx, msgCtx, originalMsg)
	default:
		d.suggestRefining(ctx, msgCtx, originalMsg)
	}
}

// alternativesTo returns the runners-up of a ranking: the candidates after the
// rejected first one that Spotify knows, at most maxAlternatives of them, and
// each song once. A search often returns one song several times (the single,
// the album, a compilation), each with its own ID; offering the same artist and
// title twice, or the one just rejected, would waste a button.
func alternativesTo(candidates []Track) []Track {
	if len(candidates) <= 1 {
		return nil
	}

	seen := map[string]bool{songKey(&candidates[0]): true}

	var alternatives []Track

	for i := range candidates[1:] {
		candidate := &candidates[i+1]
		key := songKey(candidate)

		if candidate.ID == "" || seen[key] {
			continue
		}

		seen[key] = true
		alternatives = append(alternatives, *candidate)

		if len(alternatives) == maxAlternatives {
			break
		}
	}

	return alternatives
}

// songKey identifies a song the way the requester sees it: artist and title,
// ignoring case and spacing. Differently named versions ("... - Live") stay
// apart, as they may be exactly what was asked for.
func songKey(track *Track) string {
	normalize := func(value string) string {
		return strings.Join(strings.Fields(strings.ToLower(value)), " ")
	}

	return normalize(track.Artist) + "\x00" + normalize(track.Title)
}

// suggestRefining ends a request none of whose matches was right. The
// requester learns how to ask better, and gets a Spotify search for what was
// looked for: finding the song there and pasting its link always works.
func (d *Dispatcher) suggestRefining(ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message) {
	query := msgCtx.SearchQuery
	if query == "" {
		query = msgCtx.Input.Text
	}

	d.replyPrivately(ctx, originalMsg, i18n.T("prompt.refine_request", spotifySearchPrefix+url.PathEscape(query)))
}
