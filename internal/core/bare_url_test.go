package core

import (
	"strings"
	"testing"

	"djalgorhythm/internal/i18n"
)

// linkedTrack carries a URL distinctive enough to find in rendered output.
func linkedTrack() *Track {
	return &Track{
		ID:     "track-1",
		Title:  "Be Honest",
		Artist: "Jorja Smith, Burna Boy",
		Album:  "Lost & Found",
		Year:   2018,
		URL:    "https://open.spotify.com/track/5pAbCxt9e3f81lOmjIXwzd",
	}
}

// assertNoBareURL fails unless every URL in the rendered text is the target of
// a link rather than something a reader has to look at.
//
// The web chat renders "[label](url)" as a hyperlink on the label, so a URL
// that is not preceded by "](" is one the room sees in full.
func assertNoBareURL(t *testing.T, what string, text i18n.Text) {
	t.Helper()

	const url = "https://open.spotify.com/track/5pAbCxt9e3f81lOmjIXwzd"

	for _, lang := range i18n.GetSupportedLanguages() {
		rendered := i18n.For(lang).Render(text)

		for at := 0; ; {
			found := strings.Index(rendered[at:], "https://")
			if found < 0 {
				break
			}

			found += at
			if found < 2 || rendered[found-2:found] != "](" {
				t.Errorf("%s in %s shows a bare URL: %s", what, lang, rendered)

				break
			}

			at = found + len(url)
			if at > len(rendered) {
				break
			}
		}
	}
}

// TestNoBotMessageShowsABareURL covers every message a URL can reach.
//
// The list mirrors the call sites that pass a URL into a catalog message: a
// grep for i18n.T with a url, link or playlist argument finds exactly these.
// A new one will not be caught here automatically, which is the weakness of
// the test — but it does hold the existing ones down, and the catalogs are
// checked in all five languages, where a translator is most likely to drop the
// brackets while rewording around them.
func TestNoBotMessageShowsABareURL(t *testing.T) {
	dispatcher := newMessageTestDispatcher(t)
	track := linkedTrack()
	artist, title := dispatcher.trackNames(track)

	const playlist = "https://open.spotify.com/playlist/5pAbCxt9e3f81lOmjIXwzd"

	for what, text := range map[string]i18n.Text{
		// The track's own link, nested into the prompts.
		"format.url": dispatcher.trackURL(track),

		// Everything that confirms an addition.
		"success.track_added": i18n.T("success.track_added", artist, title, track.URL),
		"success.track_added_with_queue": i18n.T(
			"success.track_added_with_queue", artist, title, track.URL, 3),
		"success.admin_approved_and_added": i18n.T(
			"success.admin_approved_and_added", artist, title, track.URL),
		"success.admin_approved_and_added_queue": i18n.T(
			"success.admin_approved_and_added_queue", artist, title, track.URL, 3),
		"success.community_approved_and_added": i18n.T(
			"success.community_approved_and_added", artist, title, track.URL),
		"success.track_priority_playing": i18n.T(
			"success.track_priority_playing", artist, title, track.URL),
		"success.track_priority_queued": i18n.T(
			"success.track_priority_queued", artist, title, track.URL),

		// The autodj's suggestions.
		"bot.queue_management": i18n.T("bot.queue_management",
			artist, title, track.URL, moodFixture, moodFixture),
		"bot.queue_management_auto": i18n.T("bot.queue_management_auto",
			artist, title, track.URL, moodFixture, moodFixture),
		"bot.queue_replacement": i18n.T("bot.queue_replacement",
			artist, title, track.URL, moodFixture, moodFixture),
		"bot.queue_replacement_auto": i18n.T("bot.queue_replacement_auto",
			artist, title, track.URL, moodFixture, moodFixture),

		// The admin prompt, and the sync warning's list of stuck tracks.
		"admin.approval_prompt": i18n.T("admin.approval_prompt",
			"ana", "Jorja Smith - Be Honest", track.URL, moodFixture),
		"format.track_line": i18n.T("format.track_line", artist, title, track.URL),

		// The room-wide messages, which link the playlist rather than a track.
		"bot.startup":  i18n.T("bot.startup", playlist),
		"bot.shutdown": i18n.T("bot.shutdown", playlist),

		// The widest message of all, which nests the track URL inside itself.
		"formatCommunityApprovalMessage": dispatcher.formatCommunityApprovalMessage(track, moodFixture),
	} {
		t.Run(what, func(t *testing.T) {
			assertNoBareURL(t, what, text)
		})
	}
}

// TestALinkedMessageStillNamesTheTrack guards against the obvious overcorrection:
// hiding the URL is only an improvement if the label says what it points at.
func TestALinkedMessageStillNamesTheTrack(t *testing.T) {
	dispatcher := newMessageTestDispatcher(t)
	track := linkedTrack()
	artist, title := dispatcher.trackNames(track)

	added := i18n.For(i18n.English).Render(
		i18n.T("success.track_added", artist, title, track.URL))

	if !strings.Contains(added, "Be Honest") || !strings.Contains(added, "Jorja Smith") {
		t.Fatalf("the confirmation no longer names the track: %s", added)
	}

	// And the name is what carries the link, rather than sitting beside it.
	if !strings.Contains(added, "[Jorja Smith, Burna Boy - Be Honest](") {
		t.Fatalf("the track name is not the link text: %s", added)
	}
}
