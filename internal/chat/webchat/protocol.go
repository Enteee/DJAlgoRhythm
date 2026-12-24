// Package webchat implements a self-hosted group chat that
// serves as a chat.Frontend. Guests join by scanning a QR code; a second
// invite link grants administrator privileges.
package webchat

import (
	"encoding/json"

	"djalgorhythm/internal/netd"
)

// Message kinds carried on the wire.
const (
	// kindUser is a message typed by a human participant.
	kindUser = "user"
	// kindBot is a message produced by DJAlgoRhythm.
	kindBot = "bot"
)

// Question kinds. They determine who may answer and how the client renders
// the controls.
const (
	// questionConfirm asks the original requester to confirm a track match.
	questionConfirm = "confirm"
	// questionAdmin asks any administrator to approve a track.
	questionAdmin = "admin"
	// questionQueue asks any administrator to approve an auto-queued track.
	questionQueue = "queue"
	// questionText asks one specific user a free-text question.
	questionText = "text"
	// questionChoice asks the original requester to pick one of a few options.
	questionChoice = "choice"
)

// Server-to-client envelope types.
const (
	// eventHello carries the initial room state for a joining client.
	eventHello = "hello"
	// eventMessage carries a single new message.
	eventMessage = "message"
	// eventReaction carries the current reactors for one emoji on one message.
	eventReaction = "reaction"
	// eventPresence carries the full list of connected users.
	eventPresence = "presence"
	// eventTyping signals that a user is composing a message.
	eventTyping = "typing"
	// eventResolved tells clients a question no longer accepts answers.
	eventResolved = "resolved"
	// eventDeleted tells clients to drop a message.
	eventDeleted = "deleted"
	// eventError reports a rejected client action.
	eventError = "error"
	// eventNowPlaying carries the currently playing track, or nothing playing.
	eventNowPlaying = "nowPlaying"
	// eventQueue carries the whole upcoming queue.
	eventQueue = "queue"
	// eventSpotify says whether the bot's Spotify account is connected.
	eventSpotify = "spotify"
	// eventDevices answers an admin's listDevices with the WiFi's devices.
	eventDevices = "devices"
	// eventLyrics carries the playing track's synced lyrics, or none.
	eventLyrics = "lyrics"
	// eventPlayback carries where in the playing track playback is.
	eventPlayback = "playback"
	// eventTaste carries the room's taste map for the big screen.
	eventTaste = "taste"
	// eventLook carries the admins' choice of look for the playing song, or
	// none.
	eventLook = "look"
	// eventSettings carries the settings admins can change mid-party.
	eventSettings = "settings"
	// eventDrawing carries someone's new drawing, or that it is gone.
	eventDrawing = "drawing"
	// eventExclusions carries the styles and artists the room keeps out.
	eventExclusions = "exclusions"
	// eventQuiz carries how the song quiz stands.
	eventQuiz = "quiz"
)

// Client-to-server envelope types.
const (
	// actionSend posts a new message to the room.
	actionSend = "send"
	// actionReact toggles one emoji reaction on a message.
	actionReact = "react"
	// actionTyping signals that the sender is composing.
	actionTyping = "typing"
	// actionSetName changes the sender's display name.
	actionSetName = "setName"
	// actionAnswer answers a pending question.
	actionAnswer = "answer"
	// actionVoteQueue votes a pending queue entry up or down.
	actionVoteQueue = "voteQueue"
	// actionRemoveQueue drops a pending queue entry. Administrators only.
	actionRemoveQueue = "removeQueue"
	// actionPlayNext hands a waiting entry to Spotify now, so it plays as soon
	// as the current track ends. Administrators only.
	actionPlayNext = "playNext"
	// actionSkipTrack skips the playing track. Administrators only.
	actionSkipTrack = "skipTrack"
	// actionClearPlaylist empties the playlist and the room's queue and
	// starts again from one AI DJ song. Administrators only.
	actionClearPlaylist = "clearPlaylist"
	// actionSetLang changes the language the sender reads the room in.
	actionSetLang = "setLang"
	// actionSetRole makes another participant an administrator or takes it
	// back. Administrators only.
	actionSetRole = "setRole"
	// actionListDevices asks for the party WiFi's devices. Administrators only.
	actionListDevices = "listDevices"
	// actionSetDeviceInternet grants or revokes a device's internet access.
	// Administrators only.
	actionSetDeviceInternet = "setDeviceInternet"
	// actionSetLook picks the big screen's look for the playing song, or with
	// an empty look goes back to the song's own. Administrators only.
	actionSetLook = "setLook"
	// actionSetSettings replaces the settings admins can change mid-party,
	// all of them at once. Administrators only.
	actionSetSettings = "setSettings"
	// actionSetBlock refuses, or again accepts, private messages from one
	// person (userId, block).
	actionSetBlock = "setBlock"
	// actionSetTags replaces the participant's emoji labels.
	actionSetTags = "setTags"
	// actionSetDrawing replaces the participant's drawing; empty removes it.
	actionSetDrawing = "setDrawing"
	// actionRemoveDrawing takes someone's drawing away. Administrators only.
	actionRemoveDrawing = "removeDrawing"
	// actionAvoidStyle puts a style (style) on the avoid list.
	// Administrators only.
	actionAvoidStyle = "avoidStyle"
	// actionForgetStyle takes a style (style) off the avoid list.
	// Administrators only.
	actionForgetStyle = "forgetStyle"
	// actionUnblockArtist takes an artist (artistId: its Spotify ID, or its
	// name for one without) off the blocklist. Administrators only.
	actionUnblockArtist = "unblockArtist"
	// actionClearExclusions empties the avoid list and the blocklist.
	// Administrators only.
	actionClearExclusions = "clearExclusions"
	// actionNotThisMusic is "not this kind of music" for a song (trackId),
	// the playing one or one in the queue: its artists are blocked, its style
	// avoided, and it goes: skipped, taken out of the queue, or skipped when
	// it starts if Spotify already has it. Administrators only.
	actionNotThisMusic = "notThisMusic"
	// actionPinMessage pins one of the room's messages (messageId), so it
	// stays on top of everyone's chat and on the big screen; beyond three the
	// oldest pin goes. Administrators only.
	actionPinMessage = "pinMessage"
	// actionUnpinMessage takes a message's pin away (messageId).
	// Administrators only.
	actionUnpinMessage = "unpinMessage"
)

// wireUser is a participant as seen by clients.
type wireUser struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
	// Named reports whether the participant chose this name, as opposed to
	// being given a generated placeholder. Clients prompt for a name when it is
	// false rather than guessing from the name itself.
	Named bool `json:"named,omitempty"`
	// Lang is the language this participant reads the room in, so a picker can
	// show what is currently in force.
	Lang string `json:"lang,omitempty"`
	// ViaLink marks an administrator who joined with the admin link. They
	// cannot be demoted from the people list; room admins can.
	ViaLink bool `json:"viaLink,omitempty"`
	// Away marks someone whose last connection closed a moment ago. They stay
	// in presence for presenceGrace, so a phone that locks its screen or hops
	// WiFi does not blink out of the people list and the big screen.
	Away bool `json:"away,omitempty"`
	// Blocks are the people this participant refuses private messages from.
	// Only in their own hello: nobody else learns whom they blocked.
	Blocks []string `json:"blocks,omitempty"`
	// Tags are the emoji labels they wear now, for everyone to see.
	Tags []string `json:"tags,omitempty"`
}

// wireDrawing is someone's drawing; a nil Drawing means they have none now.
type wireDrawing struct {
	UserID  string          `json:"userId"`
	Drawing json.RawMessage `json:"drawing,omitempty"`
}

// wireReaction lists everyone who reacted to a message with one emoji. The
// client derives both the count and whether the viewer is among them, which
// keeps the payload identical for every recipient.
type wireReaction struct {
	MessageID string   `json:"messageId"`
	Emoji     string   `json:"emoji"`
	Users     []string `json:"users"`
}

// wireLyrics are one track's synced lyrics.
type wireLyrics struct {
	TrackID string          `json:"trackId"`
	Lines   []wireLyricLine `json:"lines"`
}

// wireLyricLine is a line and when it starts; empty text marks a pause.
type wireLyricLine struct {
	AtMs int64  `json:"atMs"`
	Text string `json:"text"`
}

// wirePlayback is a moment of playback. Clients count on from when it was
// read (SampledAtMs), not from when they got round to handling it: a busy
// screen handles a message late, and a hello hands over the last one, which
// can be seconds old already.
type wirePlayback struct {
	TrackID    string `json:"trackId"`
	PositionMs int64  `json:"positionMs"`
	Playing    bool   `json:"playing"`
	// SampledAtMs is when PositionMs was read, in Unix milliseconds.
	SampledAtMs int64 `json:"sampledAtMs"`
}

// wireQuestion is a prompt awaiting an answer.
type wireQuestion struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Prompt string `json:"prompt"`
	// TargetID, when set, is the only user whose answer counts. Clients use it
	// to decide whether to show the controls at all.
	TargetID string `json:"targetId,omitempty"`
	// AdminOnly marks questions answerable by any administrator.
	AdminOnly bool `json:"adminOnly,omitempty"`
	// Options are a choice question's button labels, in the viewer's language.
	// The answer is an option's index.
	Options []string `json:"options,omitempty"`
}

// wireMessage is a message as seen by clients.
type wireMessage struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	SenderID   string `json:"senderId,omitempty"`
	SenderName string `json:"senderName,omitempty"`
	Text       string `json:"text"`
	ReplyTo    string `json:"replyTo,omitempty"`
	Timestamp  int64  `json:"ts"`
	// Private marks a message only its recipient can see, or, with a
	// RecipientID, only its sender and that recipient.
	Private bool `json:"private,omitempty"`
	// RecipientID and RecipientName name whom a guest's private message is
	// for; the name is the current one, so a rename shows.
	RecipientID   string         `json:"recipientId,omitempty"`
	RecipientName string         `json:"recipientName,omitempty"`
	Reactions     []wireReaction `json:"reactions,omitempty"`
	Question      *wireQuestion  `json:"question,omitempty"`
	// Ignored marks a message the bot read and set aside as not meant for it.
	Ignored bool `json:"ignored,omitempty"`
	// ArtPath is the cover of the one song a bot message is about.
	ArtPath string `json:"artPath,omitempty"`
	// PinnedAt is when an administrator pinned it, in Unix milliseconds; zero
	// while it is not. The pinned ones are shown oldest pin first.
	PinnedAt int64 `json:"pinnedAt,omitempty"`
}

// wireNowPlaying is the currently playing track as seen by clients. A nil
// *wireNowPlaying means nothing is playing.
type wireNowPlaying struct {
	// TrackID matches the playback events' trackId, so a position is only
	// ever drawn against the track it belongs to.
	TrackID string `json:"trackId,omitempty"`
	Title   string `json:"title"`
	Artist  string `json:"artist"`
	Album   string `json:"album,omitempty"`
	// DurationMs is the track's length, zero when unknown: the screen's
	// progress bar measures against it.
	DurationMs int64 `json:"durationMs,omitempty"`
	// RequestedBy is empty when nobody in this run asked for the track.
	RequestedBy string `json:"requestedBy,omitempty"`
	// RequesterID is their user ID, for their profile on the big screen's
	// cover; empty when unknown, even with a RequestedBy.
	RequesterID string `json:"requesterId,omitempty"`
	// ArtPath is a same-origin path this server proxies the album cover from,
	// empty when the release has no artwork. It is deliberately not the Spotify
	// CDN URL: guests at a LAN party often have no route to the internet.
	ArtPath string `json:"artPath,omitempty"`
}

// wireQueueEntry is one upcoming track as seen by clients.
type wireQueueEntry struct {
	// ID identifies the entry for voting and removal. It is empty for committed
	// entries, which cannot be acted on.
	ID string `json:"id,omitempty"`
	// TrackID is the song, for an admin's "not this kind of music", which
	// works on committed entries too.
	TrackID string `json:"trackId"`
	Title   string `json:"title"`
	Artist  string `json:"artist"`
	// ArtPath is the same-origin cover path, as for now-playing.
	ArtPath string `json:"artPath,omitempty"`
	// RequestedBy is empty when the bot queued the track to keep music going.
	RequestedBy string `json:"requestedBy,omitempty"`
	// Committed marks a track already handed to Spotify. Spotify's queue is
	// append-only, so these can only be skipped, never reordered or removed.
	Committed bool `json:"committed,omitempty"`
	Score     int  `json:"score,omitempty"`
	// Votes maps a voter to their direction, so every recipient gets the same
	// payload and each client works out its own vote. This mirrors how
	// reactions are sent.
	Votes map[string]int `json:"votes,omitempty"`
	// PlaysInMs is the estimated wait until the track starts.
	PlaysInMs int64 `json:"playsInMs"`
	// DurationMs is the track length.
	DurationMs int64 `json:"durationMs,omitempty"`
}

// wireQueue is the whole upcoming queue as seen by clients.
type wireQueue struct {
	Entries []wireQueueEntry `json:"entries"`
}

// wireTaste is the room's taste map: who stood behind which songs, who that
// links, the crews it forms and the awards they earn. Every list is always
// present, so the client never has to tell missing from empty.
type wireTaste struct {
	Songs  []wireTasteSong  `json:"songs"`
	Edges  []wireTasteEdge  `json:"edges"`
	Crews  []wireTasteCrew  `json:"crews"`
	Awards []wireTasteAward `json:"awards"`
}

// wireTasteSong is one song: its supporters, requester first, and who voted
// it down.
type wireTasteSong struct {
	// TrackID matches nowPlaying's trackId, which is how the screen knows
	// whose song is playing.
	TrackID   string `json:"trackId"`
	Title     string `json:"title"`
	Artist    string `json:"artist"`
	Requester string `json:"requester,omitempty"`
	// ArtPath is the same-origin cover path, for the big screen's new links.
	ArtPath    string   `json:"artPath,omitempty"`
	Supporters []string `json:"supporters"`
	// Downvoters earn a badge on the big screen, never a link.
	Downvoters []string `json:"downvoters"`
}

// wireTasteEdge links two user IDs who supported the same songs.
type wireTasteEdge struct {
	A string `json:"a"`
	B string `json:"b"`
	// Weight is how strongly they are linked now, fading after each shared
	// song plays; Songs is how many they share tonight.
	Weight   float64  `json:"weight"`
	Songs    int      `json:"songs"`
	TrackIDs []string `json:"trackIds"`
}

// wireTasteCrew is a group with overlapping taste. Name is empty until the
// AI has named it.
type wireTasteCrew struct {
	ID      string   `json:"id"`
	Name    string   `json:"name,omitempty"`
	Members []string `json:"members"`
}

// wireTasteAward is one title for the awards ticker.
type wireTasteAward struct {
	Kind    string   `json:"kind"`
	UserIDs []string `json:"userIds"`
	TrackID string   `json:"trackId,omitempty"`
	Count   int      `json:"count"`
}

// inviteLinks holds the join URLs shown in the UI. Guests only ever receive
// Guest; Admin is populated for administrators.
type inviteLinks struct {
	Guest string `json:"guest"`
	Admin string `json:"admin,omitempty"`
}

// wireSpotify is whether the bot is logged into its Spotify account. Only
// administrators receive LoginURL: it carries this run's OAuth state, and
// whoever completes it decides which account the room plays on.
type wireSpotify struct {
	Connected bool   `json:"connected"`
	LoginURL  string `json:"loginUrl,omitempty"`
}

// wireWifi is the party network, for the big screen's join-the-WiFi QR code.
type wireWifi struct {
	SSID string `json:"ssid"`
	PSK  string `json:"psk,omitempty"`
}

// serverEvent is the single envelope used for every server-to-client message.
// A flat union keeps the client's dispatch to one switch on Type.
type serverEvent struct {
	Type string `json:"type"`

	Self     *wireUser     `json:"self,omitempty"`
	Room     string        `json:"room,omitempty"`
	Invites  *inviteLinks  `json:"invites,omitempty"`
	History  []wireMessage `json:"history,omitempty"`
	Presence []wireUser    `json:"presence,omitempty"`
	Message  *wireMessage  `json:"message,omitempty"`
	Reaction *wireReaction `json:"reaction,omitempty"`
	Typing   *wireUser     `json:"typing,omitempty"`
	Question *wireQuestion `json:"question,omitempty"`
	// NowPlaying is sent as a snapshot in hello and re-broadcast whole on every
	// change, the same way Presence is. A nil value means nothing is playing,
	// so NowPlayingKnown distinguishes "stopped" from "this event is not about
	// now-playing".
	NowPlaying      *wireNowPlaying `json:"nowPlaying,omitempty"`
	NowPlayingKnown bool            `json:"nowPlayingKnown,omitempty"`
	// Queue is sent as a snapshot in hello and re-broadcast whole on change,
	// for the same reason: a client that dropped an event must not be left with
	// a stale list.
	Queue *wireQueue `json:"queue,omitempty"`
	// Taste is sent in hello and re-broadcast whole on change, like Queue.
	Taste *wireTaste `json:"taste,omitempty"`
	// Look is the admins' choice of look for the playing song, sent in hello
	// and on change; nil with LookKnown means the song's own look.
	Look      *wireLook `json:"look,omitempty"`
	LookKnown bool      `json:"lookKnown,omitempty"`
	// Settings are sent in hello and whenever an admin changes them. Nothing
	// in them is secret; only admins get the panel to change them.
	Settings *wireSettings `json:"settings,omitempty"`
	// Exclusions are what the room keeps out, sent in hello and on change,
	// like Settings.
	Exclusions *wireExclusions `json:"exclusions,omitempty"`
	// Quiz is how the song quiz stands (quiz events, and hello).
	Quiz *wireQuiz `json:"quiz,omitempty"`
	// Spotify is sent in hello and whenever the login state changes.
	Spotify *wireSpotify `json:"spotify,omitempty"`
	// Wifi is sent in hello when the server knows the party network.
	Wifi *wireWifi `json:"wifi,omitempty"`
	// Lyrics are sent in hello and whenever the playing track's lyrics are
	// known; Lines is empty when it has none.
	Lyrics *wireLyrics `json:"lyrics,omitempty"`
	// Playback is sent in hello and whenever the position is news: a new
	// track, play or pause, a seek, and every few seconds.
	Playback *wirePlayback `json:"playback,omitempty"`
	// Drawings are everyone's drawings, by user ID, in hello.
	Drawings map[string]json.RawMessage `json:"drawings,omitempty"`
	// Drawing is one changed drawing.
	Drawing *wireDrawing `json:"drawing,omitempty"`
	// Welcome is set only on the hello that answers someone's first name
	// ever: the client then shows how the room works.
	Welcome bool `json:"welcome,omitempty"`
	// DeviceControl tells an admin's hello that the Devices panel works here.
	DeviceControl bool `json:"deviceControl,omitempty"`
	// Devices answers listDevices; a pointer so an empty list still arrives.
	Devices *[]netd.Device `json:"devices,omitempty"`

	// MessageID is the subject of edited and deleted events.
	MessageID string `json:"messageId,omitempty"`
	// QuestionID is the subject of resolved events.
	QuestionID string `json:"questionId,omitempty"`
	// Code identifies a refused action so the client can phrase it in the
	// viewer's own language; see errorcodes.go.
	Code string `json:"code,omitempty"`
	// Reason is the English text behind Code, as a diagnostic and as a fallback
	// for a client that does not know the code.
	Reason string `json:"reason,omitempty"`
	// Languages lists the codes this build carries, so a picker is driven by
	// the server rather than by a list the client has to keep in step.
	Languages []string `json:"languages,omitempty"`
	// Build fingerprints the UI the server serves (hello only); a page that
	// loaded another reloads.
	Build string `json:"build,omitempty"`
}

// clientAction is the single envelope used for every client-to-server message.
type clientAction struct {
	Type string `json:"type"`

	Text    string `json:"text,omitempty"`
	ReplyTo string `json:"replyTo,omitempty"`
	// To makes a send a private message to that participant.
	To         string `json:"to,omitempty"`
	MessageID  string `json:"messageId,omitempty"`
	Emoji      string `json:"emoji,omitempty"`
	Name       string `json:"name,omitempty"`
	QuestionID string `json:"questionId,omitempty"`
	Approved   bool   `json:"approved,omitempty"`
	Answer     string `json:"answer,omitempty"`
	// Choice is the index picked for a choice question. A pointer, because 0
	// is the first option rather than no answer.
	Choice *int `json:"choice,omitempty"`
	// EntryID is the queue entry a vote or removal applies to.
	EntryID string `json:"entryId,omitempty"`
	// Vote is 1, -1 or 0. Re-sending the same direction clears it.
	Vote int `json:"vote,omitempty"`
	// Lang is the language code for setLang.
	Lang string `json:"lang,omitempty"`

	// UserID and Admin are the target and the new role of setRole; UserID
	// and Block the person and the choice of setBlock.
	UserID string `json:"userId,omitempty"`
	Admin  bool   `json:"admin,omitempty"`
	Block  bool   `json:"block,omitempty"`

	// MAC and Allow are the device and the new access of setDeviceInternet.
	MAC   string `json:"mac,omitempty"`
	Allow bool   `json:"allow,omitempty"`

	// Look is the look setLook picks; empty goes back to the song's own.
	Look string `json:"look,omitempty"`

	// Tags are the labels for setTags.
	Tags []string `json:"tags,omitempty"`
	// Drawing is the drawing for setDrawing.
	Drawing json.RawMessage `json:"drawing,omitempty"`

	// Settings is the whole new set for setSettings.
	Settings *wireSettings `json:"settings,omitempty"`

	// Style is the style avoidStyle and forgetStyle apply to, ArtistID the
	// artist unblockArtist does, and TrackID the song notThisMusic means.
	Style    string `json:"style,omitempty"`
	ArtistID string `json:"artistId,omitempty"`
	TrackID  string `json:"trackId,omitempty"`
}

// wireExclusions are the styles and artists the room keeps out. Both lists
// are always present, so a client can tell "none" from "not told".
type wireExclusions struct {
	Styles  []string     `json:"styles"`
	Artists []wireArtist `json:"artists"`
}

// wireArtist is a blocked artist. ID is empty for one remembered by name only.
type wireArtist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// wireSettings are the settings admins can change mid-party.
type wireSettings struct {
	AdminApproval     bool `json:"adminApproval"`
	CommunityApproval int  `json:"communityApproval"`
	FloodLimit        int  `json:"floodLimit"`
	Lyrics            bool `json:"lyrics"`
	// ScreenLanguages are the languages the big screen rotates through.
	ScreenLanguages []string `json:"screenLanguages"`
	// PrivateMessages lets guests write to each other privately.
	PrivateMessages bool `json:"privateMessages"`
	// Mood is the room's mood: lounge, dinner, party, full-energy, cooldown or christmas.
	Mood string `json:"mood"`
	// SocialPlaylist lets guests chat, request and vote; off, the DJ plays on
	// its own and only admins chat. A pointer so a client that does not know
	// it (an older page) leaves it as it is instead of switching it off.
	SocialPlaylist *bool `json:"socialPlaylist,omitempty"`
	// BigScreen shows the big screen; off, it is black. Visuals draws its
	// music-reactive background. Pointers for the same reason.
	BigScreen *bool `json:"bigScreen,omitempty"`
	Visuals   *bool `json:"visuals,omitempty"`
	// SongQuiz plays the song quiz. A pointer for the same reason.
	SongQuiz *bool `json:"songQuiz,omitempty"`
}

// wireLook is a look an admin picked for one track. The screen applies it
// only while that track plays.
type wireLook struct {
	Name    string `json:"name"`
	TrackID string `json:"trackId"`
}
