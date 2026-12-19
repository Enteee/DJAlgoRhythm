package webchat

import (
	"regexp"

	"djalgorhythm/internal/i18n"
)

// spotifyTrackLink finds the track ID in a Spotify track link, with or
// without a market prefix (open.spotify.com/intl-de/track/…).
var spotifyTrackLink = regexp.MustCompile(`open\.spotify\.com/(?:intl-[a-z-]+/)?track/([A-Za-z0-9]+)`)

// AnnounceArtwork records a track's cover, so the bot message about that
// track that follows can show it (and the cover route may serve it).
func (f *Frontend) AnnounceArtwork(trackID, artworkURL string) {
	f.art.announce(trackID, artworkURL)
}

// artTrackFor returns the one track a bot message is about, when its cover
// was announced: the message links exactly one Spotify track. A message
// listing several (the alternatives, the queue warning) is about none.
func (h *Hub) artTrackFor(text i18n.Text) string {
	if h.artKnown == nil {
		return ""
	}

	found := ""

	for _, match := range spotifyTrackLink.FindAllStringSubmatch(i18n.For(i18n.DefaultLanguage).Render(text), -1) {
		switch {
		case found == "":
			found = match[1]
		case found != match[1]:
			return ""
		}
	}

	if found == "" || !h.artKnown(found) {
		return ""
	}

	return found
}
