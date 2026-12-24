package core

import (
	"context"
	"math"
	"math/rand"
	"strings"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/i18n"
)

// Message Formatting and User Interactions
// This module handles all user-facing messages, reactions, and formatting logic

// reactAdded reacts to successfully added tracks.
func (d *Dispatcher) reactAdded(ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message,
	trackID string) {
	d.reactAddedWithMessage(ctx, msgCtx, originalMsg, trackID, "success.track_added")
}

// reactAddedAfterApproval reacts to successfully added tracks after admin approval.
func (d *Dispatcher) reactAddedAfterApproval(ctx context.Context, msgCtx *MessageContext,
	originalMsg *chat.Message, trackID string) {
	d.reactAddedWithMessage(ctx, msgCtx, originalMsg, trackID, "success.admin_approved_and_added")
}

// reactAddedAfterCommunityApproval reacts to successfully added tracks after community approval.
func (d *Dispatcher) reactAddedAfterCommunityApproval(
	ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message, trackID string) {
	d.reactAddedWithMessage(ctx, msgCtx, originalMsg, trackID, "success.community_approved_and_added")
}

// reactPriorityQueued confirms a priority track, saying where it actually
// landed.
//
// playsNext is false when something of ours was already waiting, because
// Spotify's queue is append-only and this one therefore goes behind it. Claiming
// otherwise is a promise the API cannot keep.
func (d *Dispatcher) reactPriorityQueued(ctx context.Context, msgCtx *MessageContext,
	originalMsg *chat.Message, trackID string, playsNext bool) {
	key := "success.track_priority_queued"
	if playsNext {
		key = "success.track_priority_playing"
	}

	d.reactAddedWithMessage(ctx, msgCtx, originalMsg, trackID, key)
}

// reactAddedWithMessage reacts to successfully added tracks with a specific message.
func (d *Dispatcher) reactAddedWithMessage(
	ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message, trackID, messageKey string) {
	msgCtx.State = StateReactAdded

	track, err := d.spotify.GetTrack(ctx, trackID)
	if err != nil {
		d.logger.Error("Failed to get track info", zap.Error(err))

		track = &Track{ID: trackID}
	}

	// A track whose details could not be read still gets announced, with the
	// unknown parts named in the reader's own language rather than in English.
	artist, title := d.trackNames(track)

	// React with thumbs up
	if reactErr := d.frontend.React(ctx, originalMsg.ChatID, originalMsg.ID, thumbsUpReaction); reactErr != nil {
		d.logger.Error("Failed to react with thumbs up", zap.Error(reactErr))
	}

	successMessage := d.withMention(originalMsg,
		i18n.T(messageKey, artist, title, trackLinkTarget(track)))

	d.announceArtwork(track)

	replyID, sendErr := d.frontend.SendText(ctx, originalMsg.ChatID, originalMsg.ID, successMessage)
	if sendErr != nil {
		d.logger.Error("Failed to send success message", zap.Error(sendErr))
	}

	d.rememberTrackMessage(replyID, trackID)
}

// announceArtwork tells the frontend a track's cover just before a message
// about it, so the message can show it. Nothing to say without one.
func (d *Dispatcher) announceArtwork(track *Track) {
	if d.frontend == nil || track == nil || track.ID == "" || track.ArtworkURL == "" {
		return
	}

	d.frontend.AnnounceArtwork(track.ID, track.ArtworkURL)
}

// reactDuplicate reacts to duplicate track attempts.
func (d *Dispatcher) reactDuplicate(ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message) {
	msgCtx.State = StateReactDuplicate

	// React with thumbs down
	if err := d.frontend.React(ctx, originalMsg.ChatID, originalMsg.ID, thumbsDownReaction); err != nil {
		d.logger.Error("Failed to react with thumbs down", zap.Error(err))
	}

	// Reply with duplicate message
	d.replyPrivately(ctx, originalMsg, i18n.T("success.duplicate"))
}

// reactPlayedRecently tells a guest the song they asked for played not long
// ago, and in how many minutes they may ask again.
func (d *Dispatcher) reactPlayedRecently(ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message,
	wait time.Duration) {
	msgCtx.State = StateReactDuplicate

	if err := d.frontend.React(ctx, originalMsg.ChatID, originalMsg.ID, thumbsDownReaction); err != nil {
		d.logger.Error("Failed to react with thumbs down", zap.Error(err))
	}

	minutes := int(math.Ceil(wait.Minutes()))
	d.replyPrivately(ctx, originalMsg, i18n.T("success.played_recently", minutes))
}

// reactError sends error messages.
func (d *Dispatcher) reactError(ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message,
	message i18n.Text) {
	msgCtx.State = StateReactError

	d.replyPrivately(ctx, originalMsg, message)
}

// replyError sends error messages.
func (d *Dispatcher) replyError(ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message,
	message i18n.Text) {
	d.reactError(ctx, msgCtx, originalMsg, message)
}

// replyHelp sends a help message to the user explaining how to use the bot.
func (d *Dispatcher) replyHelp(ctx context.Context, originalMsg *chat.Message) {
	d.replyPrivately(ctx, originalMsg, i18n.T("bot.help_message"))
}

// reactProcessing adds a processing reaction to show the message is being handled.
func (d *Dispatcher) reactProcessing(ctx context.Context, msg *chat.Message) {
	if err := d.frontend.React(ctx, msg.ChatID, msg.ID, "👀"); err != nil {
		d.logger.Debug("Failed to add processing reaction", zap.Error(err))
	}
}

// reactIgnored adds a random "see/hear/speak no evil" emoji to ignored messages
// and flags them as ignored, which the chat shows as a chip.
func (d *Dispatcher) reactIgnored(ctx context.Context, msg *chat.Message) {
	// Randomly choose one of the three "no evil" emojis
	ignoredEmojis := []string{"🙈", "🙉", "🙊"}
	emoji := ignoredEmojis[rand.Intn(len(ignoredEmojis))] // #nosec G404 - Non-cryptographic use for emoji selection

	if err := d.frontend.React(ctx, msg.ChatID, msg.ID, chat.Reaction(emoji)); err != nil {
		d.logger.Debug("Failed to add ignored reaction", zap.Error(err))
	}

	// The monkey alone is easy to miss next to the "looking at it" eyes.
	if err := d.frontend.MarkIgnored(ctx, msg.ChatID, msg.ID); err != nil {
		d.logger.Debug("Failed to mark a message as ignored", zap.Error(err))
	}
}

// formatUserMention creates a user mention string based on the frontend type.
func (d *Dispatcher) formatUserMention(msg *chat.Message) string {
	// Always add @ prefix if not already present
	mention := "@" + msg.SenderName
	if strings.HasPrefix(msg.SenderName, "@") {
		mention = msg.SenderName
	}
	return mention
}

// withMention prefixes a message with the requester's mention.
//
// The join goes through a catalog key rather than a Sprintf, so a language that
// wants a different separator can have one, and so the message inside stays
// unrendered until a viewer's language is known.
func (d *Dispatcher) withMention(msg *chat.Message, message i18n.Text) i18n.Text {
	return i18n.T("format.mention", d.formatUserMention(msg), message)
}

// trackNames returns a track's artist and title for display, substituting a
// translatable placeholder when Spotify gave us nothing.
//
// The substitutes are Texts rather than English constants: a German viewer
// should read "Unbekannter Künstler", not "Unknown".
//
// The names are escaped for the chat's markup, where **…** is bold: a title
// like "F**k You" must not open bold, nor close the bold around itself.
func (d *Dispatcher) trackNames(track *Track) (artist, title any) {
	artist, title = escapeMarkup(track.Artist), escapeMarkup(track.Title)

	if track.Artist == "" {
		artist = i18n.T("format.unknown_artist")
	}

	if track.Title == "" {
		title = i18n.T("format.unknown_title")
	}

	return artist, title
}

// markupEscaper escapes the characters the chat's bot markup gives meaning to
// beyond links: the asterisks of **bold**, and the backslash that escapes them.
var markupEscaper = strings.NewReplacer(`\`, `\\`, `*`, `\*`)

// escapeMarkup makes a name from Spotify show as written in a bot message.
func escapeMarkup(name string) string {
	return markupEscaper.Replace(name)
}

// EscapeMarkup makes a name (a song's, an artist's, a person's) show as
// written when a frontend puts it into a bot message.
func EscapeMarkup(name string) string {
	return escapeMarkup(name)
}

// formatCommunityApprovalMessage formats the community approval message with track details (for channel).
func (d *Dispatcher) formatCommunityApprovalMessage(track *Track, trackMood string) i18n.Text {
	artist, title := d.trackNames(track)

	// Each optional part is a Text in its own right, nested into the message as
	// an argument. A nil Text renders to nothing, which is how "no album" stays
	// expressible without a sentinel.
	return i18n.T("admin.approval_required_community",
		artist, title,
		d.trackAlbum(track), d.trackYear(track), trackLinkTarget(track),
		trackMood, d.Settings().CommunityApproval)
}

// trackAlbum and trackYear render the optional parts of a track description,
// or nothing when the track has none.
//
// The URL is no longer one of them: it used to be appended as its own "🔗 Open
// in Spotify" line, and now the track's name carries the link instead, which
// means the prompts take the target rather than a rendered fragment.
func (d *Dispatcher) trackAlbum(track *Track) i18n.Text {
	if track.Album == "" {
		return nil
	}

	return i18n.T("format.album", escapeMarkup(track.Album))
}

func (d *Dispatcher) trackYear(track *Track) i18n.Text {
	if track.Year <= 0 {
		return nil
	}

	return i18n.T("format.year", track.Year)
}

// sendStartupMessage sends a startup notification to the group.
func (d *Dispatcher) sendStartupMessage(ctx context.Context) {
	if groupID := d.roomID(); groupID != "" {
		playlistURL := "https://open.spotify.com/playlist/" + d.config.Spotify.PlaylistID
		startupMessage := i18n.T("bot.startup", playlistURL)
		if _, err := d.frontend.SendText(ctx, groupID, "", startupMessage); err != nil {
			d.logger.Warn("Failed to send startup message", zap.Error(err))
		}
	}
}

// sendShutdownMessage sends a shutdown notification to the group.
func (d *Dispatcher) sendShutdownMessage(ctx context.Context) {
	if groupID := d.roomID(); groupID != "" {
		playlistURL := "https://open.spotify.com/playlist/" + d.config.Spotify.PlaylistID
		shutdownMessage := i18n.T("bot.shutdown", playlistURL)
		if _, err := d.frontend.SendText(ctx, groupID, "", shutdownMessage); err != nil {
			d.logger.Warn("Failed to send shutdown message", zap.Error(err))
		}
	}
}

// roomID returns the room the bot broadcasts to, or "" when the frontend has
// no room configured. Callers skip broadcasting on an empty value.
func (d *Dispatcher) roomID() string {
	return d.frontend.RoomID()
}

// convertToInputMessage converts a chat.Message to our internal InputMessage format.
func (d *Dispatcher) convertToInputMessage(msg *chat.Message) InputMessage {
	// Determine message type based on URLs and content
	msgType := MessageTypeFreeText
	var urls []string

	if len(msg.URLs) > 0 {
		urls = msg.URLs
		// Check if any URL is a Spotify link
		for _, url := range msg.URLs {
			if strings.Contains(url, "spotify.com") || strings.Contains(url, "spotify:") ||
				strings.Contains(url, "spotify.link") || strings.Contains(url, "spotify.app.link") {
				msgType = MessageTypeSpotifyLink
				break
			}
		}
		// If not Spotify, check for other music services
		if msgType == MessageTypeFreeText {
			msgType = MessageTypeNonSpotifyLink
		}
	}

	return InputMessage{
		Type:      msgType,
		Text:      msg.Text,
		URLs:      urls,
		GroupJID:  msg.ChatID,
		SenderJID: msg.SenderID,
		MessageID: msg.ID,
		Timestamp: time.Now(), // Original timestamp not available in chat.Message
	}
}

// addApprovalReactions adds thumbs up reaction for admin approval community notification.
func (d *Dispatcher) addApprovalReactions(ctx context.Context, chatID, msgID string) {
	// Add thumbs up reaction from bot as required for admin approval flow
	if err := d.frontend.React(ctx, chatID, msgID, thumbsUpReaction); err != nil {
		d.logger.Debug("Failed to add thumbs up reaction", zap.Error(err))
	}
}

// trackMoodText renders the LLM's mood phrase for display.
//
// The phrase itself is whatever the model produced, which is English and stays
// that way: generating it per language would mean one model call per viewer per
// track. What is translated is the stand-in for not knowing, which is the part
// the app owns.
func (d *Dispatcher) trackMoodText(mood string) any {
	if mood == "" || mood == unknownTrackMood {
		return i18n.T("format.unknown_mood")
	}

	return mood
}

// replyPrivately answers one person where only they can see it.
//
// A prompt or a refusal that only its addressee can act on is noise to everyone
// else, and the room sees a lot of it: a clarification, a duplicate, a failed
// lookup, a denial. The web chat marks these "only you".
//
// The mention is dropped. A message only one person can see does not need to
// open by naming them.
func (d *Dispatcher) replyPrivately(ctx context.Context, originalMsg *chat.Message, message i18n.Text) {
	if _, err := d.frontend.SendDirectMessage(ctx, originalMsg.SenderID, message); err != nil {
		d.logger.Error("Failed to reply privately", zap.Error(err))
	}
}

// spotifyTrackPrefix is the public URL a track ID hangs off.
const spotifyTrackPrefix = "https://open.spotify.com/track/"

// trackLinkTarget returns a URL for a track, deriving one from its ID when
// Spotify did not give us the full details.
//
// Messages wrap the track's name in a link, so an empty target would render as
// the literal brackets the link was meant to become. A track we could not look
// up still has the ID somebody asked for, and that is all a Spotify URL is.
func trackLinkTarget(track *Track) string {
	if track.URL != "" {
		return track.URL
	}

	if track.ID == "" {
		return ""
	}

	return spotifyTrackPrefix + track.ID
}
