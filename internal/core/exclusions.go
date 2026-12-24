package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/i18n"
)

// What a room can keep out, and how much of it.
const (
	// MaxAvoidStyles is the most styles the avoid list holds.
	MaxAvoidStyles = 20
	// MaxStyleRunes is the longest a style may be, in characters.
	MaxStyleRunes = 60
	// MaxBlockedArtists is the most artists the blocklist holds.
	MaxBlockedArtists = 200
)

// ErrInvalidExclusion reports a style that is empty or too long, or a list
// that is full.
var ErrInvalidExclusion = errors.New("invalid style or artist")

// ErrSongChanged reports that "not this kind of music" was meant for a song
// that is no longer the one playing.
var ErrSongChanged = errors.New("the song changed")

// ArtistRef is one artist of a track: its Spotify ID and name. The ID is
// empty for a track restored from the queue database.
type ArtistRef struct {
	ID   string
	Name string
}

// Exclusions are what the room keeps out, set by an administrator: styles in
// words, which steer the AI DJ and send guests' requests in them to approval,
// and artists, which are never queued unless the room lets a guest's request
// in. Unlike the settings they are kept across restarts (ExclusionStore).
type Exclusions struct {
	// Styles are the avoided styles, each once regardless of case.
	Styles []string
	// Artists are the blocked artists, each once.
	Artists []ArtistRef
}

// Empty reports whether nothing is kept out.
func (e Exclusions) Empty() bool {
	return len(e.Styles) == 0 && len(e.Artists) == 0
}

func (e Exclusions) clone() Exclusions {
	return Exclusions{Styles: slices.Clone(e.Styles), Artists: slices.Clone(e.Artists)}
}

// Blocks reports the first of the track's artists that is blocked. Artists
// match by Spotify ID; a track or a blocked artist without IDs matches by
// name, regardless of case.
func (e Exclusions) Blocks(track *Track) (ArtistRef, bool) {
	if track == nil || len(e.Artists) == 0 {
		return ArtistRef{}, false
	}

	for _, artist := range artistsOf(track) {
		for _, blocked := range e.Artists {
			if sameArtist(artist, blocked) {
				return blocked, true
			}
		}
	}

	return ArtistRef{}, false
}

// artistsOf is the track's artists, or, for a track that only has their
// joined names, those names split again.
func artistsOf(track *Track) []ArtistRef {
	if len(track.Artists) > 0 {
		return track.Artists
	}

	var artists []ArtistRef
	for name := range strings.SplitSeq(track.Artist, ", ") {
		if name = strings.TrimSpace(name); name != "" {
			artists = append(artists, ArtistRef{Name: name})
		}
	}

	return artists
}

// variousArtistsID is Spotify's "Various Artists", the placeholder on
// compilations: blocking it would block every compilation's songs, so it is
// never blocked, and one blocked before this never matches.
const variousArtistsID = "0LyfQWJT6nXafLPZqxe9Of"

// placeholderArtist reports an artist that is no artist: Spotify's "Various
// Artists", by ID or by name.
func placeholderArtist(a ArtistRef) bool {
	return a.ID == variousArtistsID || strings.EqualFold(strings.TrimSpace(a.Name), "Various Artists")
}

func sameArtist(a, b ArtistRef) bool {
	if placeholderArtist(a) || placeholderArtist(b) {
		return false
	}

	if a.ID != "" && b.ID != "" {
		return a.ID == b.ID
	}

	return a.Name != "" && strings.EqualFold(a.Name, b.Name)
}

// hasStyle reports whether the style is on the list, regardless of case.
func (e Exclusions) hasStyle(style string) bool {
	return slices.ContainsFunc(e.Styles, func(s string) bool { return strings.EqualFold(s, style) })
}

// CleanStyle trims a style and closes up its spaces; ErrInvalidExclusion when
// nothing is left or it is too long.
func CleanStyle(style string) (string, error) {
	style = strings.Join(strings.Fields(style), " ")
	if style == "" || utf8.RuneCountInString(style) > MaxStyleRunes {
		return "", ErrInvalidExclusion
	}

	return style, nil
}

// ExclusionStore keeps the room's exclusions across restarts.
type ExclusionStore interface {
	// LoadExclusions returns what was last saved; nothing when nothing was.
	LoadExclusions(ctx context.Context) (Exclusions, error)
	// SaveExclusions replaces what is saved.
	SaveExclusions(ctx context.Context, exclusions Exclusions) error
}

// exclusionsState is the room's exclusions, where they are kept and who wants
// to hear about changes.
type exclusionsState struct {
	mu       sync.Mutex
	current  Exclusions
	store    ExclusionStore
	observer func(Exclusions)
	// skipOnStart are tracks an administrator called "not this kind of
	// music" after they were handed to Spotify, which cannot take them back:
	// each is skipped the moment it starts.
	skipOnStart map[string]bool
}

// SetExclusionStore keeps the exclusions in store and takes back what it
// kept. Call it before Start; without it they live until the next restart.
func (d *Dispatcher) SetExclusionStore(ctx context.Context, store ExclusionStore) {
	loaded, err := store.LoadExclusions(ctx)
	if err != nil {
		d.logger.Warn("Could not load the avoid list and blocked artists", zap.Error(err))
	}

	d.exclusions.mu.Lock()
	d.exclusions.store = store
	if err == nil {
		d.exclusions.current = loaded.clone()
	}
	d.exclusions.mu.Unlock()

	if err == nil && !loaded.Empty() {
		d.logger.Info("Restored the avoid list and blocked artists",
			zap.Strings("styles", loaded.Styles), zap.Int("artists", len(loaded.Artists)))
	}
}

// Exclusions returns what the room keeps out now.
func (d *Dispatcher) Exclusions() Exclusions {
	d.exclusions.mu.Lock()
	defer d.exclusions.mu.Unlock()

	return d.exclusions.current.clone()
}

// SetExclusionsObserver registers a callback told about every change, and
// called once at once so the frontend starts in step.
func (d *Dispatcher) SetExclusionsObserver(observer func(Exclusions)) {
	d.exclusions.mu.Lock()
	d.exclusions.observer = observer
	current := d.exclusions.current.clone()
	d.exclusions.mu.Unlock()

	if observer != nil {
		observer(current)
	}
}

// steering is what the AI DJ is asked to follow: the room's mood, the next
// flavor of it, and what it keeps out. Every call is one pick, so every call
// moves the flavors on.
func (d *Dispatcher) steering() *Steering {
	mood := d.Settings().Mood

	return &Steering{Mood: mood, Facet: d.facets.next(mood), Exclusions: d.Exclusions()}
}

// changeExclusions applies change to the exclusions and, when it changed
// anything, saves them and tells the observer. change reports an error to
// refuse, or false when there was nothing to do.
func (d *Dispatcher) changeExclusions(ctx context.Context, change func(*Exclusions) (bool, error)) error {
	d.exclusions.mu.Lock()
	next := d.exclusions.current.clone()
	changed, err := change(&next)
	if err != nil || !changed {
		d.exclusions.mu.Unlock()
		return err
	}

	d.exclusions.current = next
	store := d.exclusions.store
	observer := d.exclusions.observer
	d.exclusions.mu.Unlock()

	if store != nil {
		if err := store.SaveExclusions(ctx, next); err != nil {
			d.logger.Warn("Could not save the avoid list and blocked artists", zap.Error(err))
		}
	}

	d.logger.Info("What the room keeps out changed",
		zap.Strings("styles", next.Styles), zap.Int("artists", len(next.Artists)))

	if observer != nil {
		observer(next.clone())
	}

	return nil
}

// AvoidStyle adds a style to the avoid list. Callers check the actor is an
// administrator.
func (d *Dispatcher) AvoidStyle(ctx context.Context, style string) error {
	style, err := CleanStyle(style)
	if err != nil {
		return err
	}

	return d.changeExclusions(ctx, func(e *Exclusions) (bool, error) {
		return addStyle(e, style)
	})
}

func addStyle(e *Exclusions, style string) (bool, error) {
	if e.hasStyle(style) {
		return false, nil
	}

	if len(e.Styles) >= MaxAvoidStyles {
		return false, ErrInvalidExclusion
	}

	e.Styles = append(e.Styles, style)

	return true, nil
}

// ForgetStyle takes a style off the avoid list.
func (d *Dispatcher) ForgetStyle(ctx context.Context, style string) error {
	return d.changeExclusions(ctx, func(e *Exclusions) (bool, error) {
		before := len(e.Styles)
		e.Styles = slices.DeleteFunc(e.Styles, func(s string) bool { return strings.EqualFold(s, strings.TrimSpace(style)) })

		return len(e.Styles) != before, nil
	})
}

// UnblockArtist takes an artist off the blocklist, by Spotify ID or, for one
// without, by name.
func (d *Dispatcher) UnblockArtist(ctx context.Context, idOrName string) error {
	return d.changeExclusions(ctx, func(e *Exclusions) (bool, error) {
		before := len(e.Artists)
		e.Artists = slices.DeleteFunc(e.Artists, func(a ArtistRef) bool {
			return (a.ID != "" && a.ID == idOrName) || (a.ID == "" && strings.EqualFold(a.Name, idOrName))
		})

		return len(e.Artists) != before, nil
	})
}

// ClearExclusions empties the avoid list and the blocklist, and forgets the
// songs waiting to be skipped when they start. The mood stays.
func (d *Dispatcher) ClearExclusions(ctx context.Context) error {
	d.exclusions.mu.Lock()
	d.exclusions.skipOnStart = nil
	d.exclusions.mu.Unlock()

	return d.changeExclusions(ctx, func(e *Exclusions) (bool, error) {
		if e.Empty() {
			return false, nil
		}

		*e = Exclusions{}

		return true, nil
	})
}

// blockArtists puts the artists on the blocklist, those not on it yet, and
// returns the ones it added.
func blockArtists(e *Exclusions, artists []ArtistRef) []ArtistRef {
	var added []ArtistRef

	for _, artist := range artists {
		if placeholderArtist(artist) || slices.ContainsFunc(e.Artists, func(a ArtistRef) bool { return sameArtist(a, artist) }) {
			continue
		}

		if len(e.Artists) >= MaxBlockedArtists {
			break
		}

		e.Artists = append(e.Artists, artist)
		added = append(added, artist)
	}

	return added
}

// Where a song "not this kind of music" was pressed on is.
type songPlace int

const (
	placePlaying    songPlace = iota // playing now: it is skipped
	placeWaiting                     // waiting in the room's queue: it is taken out
	placeHandedOver                  // already with Spotify: skipped when it starts
)

// NotThisMusic is an administrator's "not this kind of music" for a song,
// the playing one or one in the queue: its artists go on the blocklist, the
// AI names its style for the avoid list, and the room is told. The song
// itself goes: skipped if it is playing, taken out if it is waiting, and
// skipped the moment it starts if it was already handed to Spotify. A song
// that is none of these (it played meanwhile) is ErrSongChanged, and nothing
// is blocked.
func (d *Dispatcher) NotThisMusic(ctx context.Context, trackID string) error {
	track, place, entryID, err := d.findSong(ctx, trackID)
	if err != nil {
		return err
	}

	style := d.nameStyle(ctx, track)

	if err := d.changeExclusions(ctx, func(e *Exclusions) (bool, error) {
		added := blockArtists(e, artistsOf(track))
		styled := false
		if style != "" {
			styled, _ = addStyle(e, style)
		}

		return len(added) > 0 || styled, nil
	}); err != nil {
		return err
	}

	d.announceNotThisMusic(ctx, track, style)

	switch place {
	case placeWaiting:
		return d.RemoveQueueEntry(ctx, entryID)
	case placeHandedOver:
		d.skipWhenItStarts(trackID)
		return nil
	case placePlaying:
		return d.SkipCurrentTrack(ctx)
	default:
		return nil
	}
}

// findSong finds the song and where it is: playing, waiting in the room's
// queue (with its entry), or handed to Spotify; ErrSongChanged when it is none.
func (d *Dispatcher) findSong(ctx context.Context, trackID string) (*Track, songPlace, string, error) {
	if trackID == "" {
		return nil, 0, "", ErrSongChanged
	}

	if current, err := d.spotify.GetCurrentTrack(ctx); err == nil && current != nil && current.ID == trackID {
		return current, placePlaying, "", nil
	}

	if entryID, ok := d.pending.entryIDForTrack(trackID); ok {
		entry, _ := d.pending.entry(entryID)
		track := &entry.Track
		// The full track has the artists' IDs, which a restored entry lacks.
		if full, err := d.spotify.GetTrack(ctx, trackID); err == nil {
			track = full
		}

		return track, placeWaiting, entryID, nil
	}

	handedOver := d.shadowQueueSnapshot()
	for i := range handedOver {
		if handedOver[i].TrackID == trackID {
			track, err := d.spotify.GetTrack(ctx, trackID)
			if err != nil {
				return nil, 0, "", err
			}

			return track, placeHandedOver, "", nil
		}
	}

	return nil, 0, "", ErrSongChanged
}

// skipWhenItStarts marks a song already handed to Spotify to be skipped the
// moment it starts playing.
func (d *Dispatcher) skipWhenItStarts(trackID string) {
	d.exclusions.mu.Lock()
	defer d.exclusions.mu.Unlock()

	if d.exclusions.skipOnStart == nil {
		d.exclusions.skipOnStart = map[string]bool{}
	}

	d.exclusions.skipOnStart[trackID] = true
}

// skipIfUnwanted skips the playing song if an administrator called it "not
// this kind of music" while it waited with Spotify. The playback poll calls
// it on every reading, so the skip runs on its own: the skip itself reads
// playback again.
func (d *Dispatcher) skipIfUnwanted(ctx context.Context, trackID string) {
	d.exclusions.mu.Lock()
	unwanted := d.exclusions.skipOnStart[trackID]
	delete(d.exclusions.skipOnStart, trackID)
	d.exclusions.mu.Unlock()

	if !unwanted {
		return
	}

	d.logger.Info("Skipping a song an admin called not this kind of music", zap.String("trackID", trackID))

	go func() {
		if err := d.SkipCurrentTrack(ctx); err != nil {
			d.logger.Warn("Could not skip the unwanted song", zap.String("trackID", trackID), zap.Error(err))
		}
	}()
}

// nameStyle asks the AI for the track's style, cleaned for the avoid list;
// "" without an AI or an answer.
func (d *Dispatcher) nameStyle(ctx context.Context, track *Track) string {
	if d.llm == nil {
		return ""
	}

	genres := d.artistGenres(ctx, track)

	named, err := d.llm.NameTrackStyle(ctx, track, genres, d.Exclusions().Styles)
	if err != nil {
		d.logger.Info("No style named for the song, blocking only its artists",
			zap.String("title", track.Title), zap.String("artist", track.Artist),
			zap.Strings("genres", genres), zap.Error(err))
		return ""
	}

	style, err := CleanStyle(strings.ToLower(named))
	if err != nil {
		return ""
	}

	d.logger.Info("Named the song's style",
		zap.String("title", track.Title), zap.String("artist", track.Artist),
		zap.Strings("genres", genres), zap.String("style", style))

	return style
}

// artistGenres is what Spotify files the track's real artists under; none
// when it cannot say.
func (d *Dispatcher) artistGenres(ctx context.Context, track *Track) []string {
	var ids []string
	for _, artist := range track.Artists {
		if artist.ID != "" && !placeholderArtist(artist) {
			ids = append(ids, artist.ID)
		}
	}

	if len(ids) == 0 {
		return nil
	}

	genres, err := d.spotify.GetArtistGenres(ctx, ids)
	if err != nil {
		d.logger.Debug("Could not read the artists' genres", zap.String("trackID", track.ID), zap.Error(err))
		return nil
	}

	return genres
}

// announceNotThisMusic tells the room the playing song's artists are off
// tonight's list, and which style the DJ now steers clear of.
func (d *Dispatcher) announceNotThisMusic(ctx context.Context, track *Track, style string) {
	if d.frontend == nil {
		return
	}

	groupID := d.roomID()
	if groupID == "" {
		return
	}

	artist := escapeMarkup(track.Artist)
	message := i18n.T("bot.not_this_music", artist)
	if style != "" {
		message = i18n.T("bot.not_this_music_style", artist, escapeMarkup(style))
	}

	if _, err := d.frontend.SendText(ctx, groupID, "", message); err != nil {
		d.logger.Warn("Failed to announce the blocked artist", zap.Error(err))
	}
}

// refuseBlocked refuses a guest's request for a song by a blocked artist:
// the claim on it is given back and the guest is told, privately. It reports
// whether it refused.
func (d *Dispatcher) refuseBlocked(ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message,
	trackID string) bool {
	if len(d.Exclusions().Artists) == 0 {
		return false
	}

	track := d.resolveTrack(ctx, msgCtx, trackID)
	if track == nil {
		return false
	}

	artist, blocked := d.Exclusions().Blocks(track)
	if !blocked {
		return false
	}

	d.logger.Info("Refused a request by a blocked artist",
		zap.String("trackID", trackID), zap.String("artist", artist.Name))

	d.releaseRequest(trackID)

	if err := d.frontend.React(ctx, originalMsg.ChatID, originalMsg.ID, thumbsDownReaction); err != nil {
		d.logger.Debug("Could not react to the refused request", zap.Error(err))
	}

	d.reactError(ctx, msgCtx, originalMsg, i18n.T("bot.request_blocked_artist", escapeMarkup(artist.Name)))

	return true
}

// keepOutRequest applies what the room keeps out to a guest's request: one by
// a blocked artist is refused (and it reports true: nothing more to do), one
// in an avoided style is marked so it waits for approval. Administrators'
// own requests are not checked: they decide what the room keeps out.
func (d *Dispatcher) keepOutRequest(ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message,
	trackID string) bool {
	if d.refuseBlocked(ctx, msgCtx, originalMsg, trackID) {
		return true
	}

	msgCtx.AvoidedStyle = d.avoidedStyleOf(ctx, msgCtx, trackID)

	return false
}

// avoidedStyleOf asks the AI which avoided style a requested song falls
// under; "" with nothing avoided, no AI, or no answer.
func (d *Dispatcher) avoidedStyleOf(ctx context.Context, msgCtx *MessageContext, trackID string) string {
	styles := d.Exclusions().Styles
	if d.llm == nil || len(styles) == 0 {
		return ""
	}

	track := d.resolveTrack(ctx, msgCtx, trackID)
	if track == nil {
		return ""
	}

	style, err := d.llm.MatchesAvoidedStyle(ctx, track, styles)
	if err != nil {
		d.logger.Warn("Could not check the request's style, letting it through",
			zap.String("trackID", trackID), zap.Error(err))
		return ""
	}

	if style != "" {
		d.logger.Info("A request sounds like an avoided style, so it needs approval",
			zap.String("trackID", trackID), zap.String("style", style))
	}

	return style
}

// keptOut reports whether a track that no guest asked for (the playlist walk,
// the AI DJ, a song adopted from Spotify's queue) is by a blocked artist, and
// so must not be handed to Spotify. A guest's request already passed the
// room's judgment when it was asked for.
func (d *Dispatcher) keptOut(track *Track, requested bool) bool {
	if requested {
		return false
	}

	artist, blocked := d.Exclusions().Blocks(track)
	if blocked {
		d.logger.Info("Not queuing a song by a blocked artist",
			zap.String("trackID", track.ID), zap.String("artist", artist.Name))
	}

	return blocked
}
