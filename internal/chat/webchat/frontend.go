package webchat

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/core"
	"djalgorhythm/internal/i18n"
	"djalgorhythm/internal/playback"
)

const (
	// RoomID identifies the single room this frontend serves. It is a fixed,
	// non-empty value because an empty room ID makes the dispatcher skip every
	// broadcast, including startup messages and admin warnings.
	RoomID = "webchat"
	// DefaultHistoryLimit is how many recent messages a joining client replays.
	DefaultHistoryLimit = 200
	// botUserID identifies the bot within the room.
	botUserID = "bot"
	// queueDecisionTTL bounds how long the frontend waits for an answer to an
	// auto-queue prompt before giving up on its goroutine. The dispatcher runs
	// its own, much shorter timeout and auto-accepts; this only stops the
	// waiter leaking if nobody ever answers.
	queueDecisionTTL = time.Hour
)

// Config configures the web chat frontend.
type Config struct {
	// PublicURL is the externally reachable base URL used to build invite
	// links. It must be reachable from a phone for the QR code to work.
	PublicURL string
	// HistoryLimit is how many recent messages a joining client receives.
	HistoryLimit int
	// SessionSecret signs identity cookies. A random per-run secret is used
	// when empty, which invalidates existing sessions on restart.
	SessionSecret string
	// Language selects the localized strings shown to users.
	Language string
	// OpenJoin admits anyone who opens the join path without a token as a
	// guest. The admin link still needs its token.
	OpenJoin bool
	// WifiSSID and WifiPSK are the party network, offered to every client so
	// the big screen can show a QR code that joins it. Empty SSID offers none.
	WifiSSID string
	WifiPSK  string
	// DevicesSocket is the appliance network helper's Unix socket. When set,
	// admins get a Devices panel to grant WiFi devices internet; empty means
	// there is no such panel.
	DevicesSocket string
	// Devices overrides DevicesSocket with a controller of its own; for tests.
	Devices DeviceController
	// Lyrics finds synced lyrics for the playing track, for the big screen;
	// nil turns lyrics off.
	Lyrics LyricsFinder
	// Playback reports where in the playing track playback is; the screen's
	// progress bar and the lyrics follow it.
	Playback playback.Source
}

// Frontend is a self-hosted web chat that implements chat.Frontend.
type Frontend struct {
	config    *Config
	logger    *zap.Logger
	localizer *i18n.Localizer
	hub       *Hub
	sessions  *sessionCodec
	invites   *invites
	art       *artStore
	lyrics    *lyricsTracker

	mu      sync.RWMutex
	baseCtx context.Context //nolint:containedctx // bounds async queue-decision waiters
	// adminQuestions maps an origin message ID to its in-flight admin prompt so
	// that CancelAdminApproval can retire it when the community approves first.
	adminQuestions map[string]*pendingQuestion
	queueDecision  func(ctx context.Context, trackID string, approved bool)
}

// NewFrontend creates a web chat frontend. It mints the per-run invite tokens,
// so it fails only if the system cannot provide randomness.
func NewFrontend(config *Config, logger *zap.Logger) (*Frontend, error) {
	historyLimit := config.HistoryLimit
	if historyLimit <= 0 {
		historyLimit = DefaultHistoryLimit
	}

	secret, err := resolveSessionSecret(config.SessionSecret)
	if err != nil {
		return nil, err
	}

	invites, err := newInvites(config.PublicURL, config.OpenJoin)
	if err != nil {
		return nil, err
	}

	language := config.Language
	if language == "" {
		language = i18n.DefaultLanguage
	}

	localizer := i18n.NewLocalizer(language)
	bot := &chat.User{ID: botUserID, DisplayName: localizer.T("bot.name"), IsBot: true}

	hub := NewHub(logger, RoomID, historyLimit, bot, language)
	hub.setInvites(invites.links)
	hub.setWifi(config.WifiSSID, config.WifiPSK)

	switch {
	case config.Devices != nil:
		hub.devices = config.Devices
	case config.DevicesSocket != "":
		hub.devices = newSocketDevices(config.DevicesSocket)
	}

	art := newArtStore(logger)
	// Bot messages about one track show its cover, once it was announced.
	hub.artKnown = art.known

	return &Frontend{
		config:    config,
		logger:    logger,
		localizer: localizer,
		hub:       hub,
		sessions:  newSessionCodec(secret, isHTTPS(config.PublicURL)),
		invites:   invites,
		art:       art,
		lyrics:    newLyricsTracker(config.Lyrics, config.Playback, hub, logger),
		baseCtx:   context.Background(),
	}, nil
}

// resolveSessionSecret returns the configured secret, or a fresh random one.
func resolveSessionSecret(configured string) ([]byte, error) {
	if configured != "" {
		return []byte(configured), nil
	}

	return randomBytes(sessionSecretSize)
}

// UseIdentities loads who is who from store and keeps saving to it: names,
// who has been an admin, and which device is whose, across restarts. Call it
// before serving; without it they live in memory for this run only.
func (f *Frontend) UseIdentities(ctx context.Context, store chat.IdentityStore) {
	f.hub.loadIdentities(ctx, store)
}

// UsePins brings back the messages pinned before a restart and keeps saving
// the pins to store. Call it before serving; without it the pins last for
// this run only.
func (f *Frontend) UsePins(ctx context.Context, store chat.PinStore) {
	f.hub.loadPins(ctx, store)
}

// InviteLinks returns the guest and admin join URLs, for logging at startup.
func (f *Frontend) InviteLinks() (guest, admin string) {
	return f.invites.links.Guest, f.invites.links.Admin
}

// SetSpotifyLogin tells the room whether the bot still has to be logged into
// Spotify. A non-empty URL is the consent page, shown to administrators as a
// button; empty means connected.
func (f *Frontend) SetSpotifyLogin(loginURL string) {
	f.hub.publishSpotifyLogin(loginURL)
}

// Start records the lifecycle context and logs how to join.
func (f *Frontend) Start(ctx context.Context) error {
	f.mu.Lock()
	f.baseCtx = ctx
	f.mu.Unlock()

	f.logger.Info("Web chat ready",
		zap.String("room", RoomID),
		zap.String("guest_invite", f.invites.links.Guest),
		zap.String("admin_invite", f.invites.links.Admin))

	return nil
}

// Listen registers the dispatcher's message handler and blocks until ctx is
// canceled, which is the contract the dispatcher depends on.
func (f *Frontend) Listen(ctx context.Context, handler func(*chat.Message)) error {
	f.hub.setMessageHandler(handler)

	if f.lyrics != nil {
		go f.lyrics.run(ctx)
	}

	<-ctx.Done()

	f.hub.closeAll()

	return nil
}

// RoomID returns the fixed room identifier.
func (f *Frontend) RoomID() string {
	return RoomID
}

// SendText posts a bot message to the room. The chat ID is accepted for
// interface compatibility; this frontend serves exactly one room.
func (f *Frontend) SendText(_ context.Context, _, replyToID string, text i18n.Text) (string, error) {
	return f.hub.postBot(replyToID, text), nil
}

// SendDirectMessage posts a message only the given user can see.
func (f *Frontend) SendDirectMessage(_ context.Context, userID string, text i18n.Text) (string, error) {
	return f.hub.postPrivate(userID, text), nil
}

// RemoveMessageControls retires a prompt's controls, leaving its text alone.
func (f *Frontend) RemoveMessageControls(_ context.Context, _, messageID string) error {
	f.hub.removeControls(messageID)

	return nil
}

// DeleteMessage removes a message from the room, and its pin with it.
func (f *Frontend) DeleteMessage(ctx context.Context, _, msgID string) error {
	if f.hub.deleteMessage(msgID) {
		f.hub.savePins(ctx)
	}

	return nil
}

// React adds the bot's reaction to a message.
func (f *Frontend) React(_ context.Context, _, msgID string, r chat.Reaction) error {
	f.hub.botReact(msgID, string(r))

	return nil
}

// MarkIgnored flags a message as set aside by the bot, which the chat shows as
// a chip next to its time.
func (f *Frontend) MarkIgnored(_ context.Context, _, msgID string) error {
	f.hub.markIgnored(msgID)

	return nil
}

// IsUserAdmin reports whether the user joined through the admin invite.
func (f *Frontend) IsUserAdmin(_ context.Context, _, userID string) (bool, error) {
	role, known := f.hub.role(userID)
	if !known {
		return false, nil
	}

	return role.IsAdmin(), nil
}

// GetAdminUserIDs returns the administrators currently known to the room.
func (f *Frontend) GetAdminUserIDs(_ context.Context, _ string) ([]string, error) {
	return f.hub.adminIDs(), nil
}

// GetMe returns the bot user.
func (f *Frontend) GetMe(_ context.Context) (*chat.User, error) {
	return f.hub.bot, nil
}

// GetMember returns a participant and their role.
func (f *Frontend) GetMember(_ context.Context, _, userID string) (*chat.Member, error) {
	role, known := f.hub.role(userID)
	if !known {
		return nil, fmt.Errorf("webchat: unknown member %q", userID)
	}

	name := userID
	if presence := f.hub.presence(); len(presence) > 0 {
		for i := range presence {
			if presence[i].ID == userID {
				name = presence[i].Name

				break
			}
		}
	}

	return &chat.Member{
		User: &chat.User{ID: userID, DisplayName: name},
		Role: role,
	}, nil
}

// SetQueueTrackDecisionHandler registers the callback invoked when an
// administrator answers an auto-queue prompt.
func (f *Frontend) SetQueueTrackDecisionHandler(handler func(ctx context.Context, trackID string, approved bool)) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.queueDecision = handler
}

// lifecycleContext returns the context bounding background waiters.
func (f *Frontend) lifecycleContext() context.Context {
	f.mu.RLock()
	defer f.mu.RUnlock()

	return f.baseCtx
}

// decisionHandler returns the registered queue decision callback.
func (f *Frontend) decisionHandler() func(ctx context.Context, trackID string, approved bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	return f.queueDecision
}

// Close disconnects every client. It is registered as the HTTP server's
// shutdown hook because http.Server.Shutdown leaves hijacked connections
// (WebSockets) open, which would otherwise stall shutdown until its timeout.
func (f *Frontend) Close() {
	f.hub.closeAll()
}

// UpdateNowPlaying publishes what is playing to everyone in the room. A nil
// track means nothing is playing.
//
// This is a concrete method rather than part of chat.Frontend, because what it
// needs is a persistent panel to render into rather than a chat transcript.
// main.go wires it to the dispatcher's now-playing observer.
func (f *Frontend) UpdateNowPlaying(track *core.NowPlaying) {
	if f.lyrics != nil {
		f.mu.RLock()
		ctx := f.baseCtx
		f.mu.RUnlock()

		f.lyrics.trackChanged(ctx, track)
	}

	if track == nil {
		f.hub.publishNowPlaying(nil)

		return
	}

	wire := &wireNowPlaying{
		TrackID:     track.TrackID,
		DurationMs:  track.Duration.Milliseconds(),
		Title:       track.Title,
		Artist:      track.Artist,
		Album:       track.Album,
		RequestedBy: track.RequestedBy,
		RequesterID: track.RequesterID,
		// Announcing the URL is what later authorizes the proxy to fetch it.
		ArtPath: f.art.announce(track.TrackID, track.ArtworkURL),
	}

	f.hub.publishNowPlaying(wire)
}

// SetQueueController hands the frontend the playback control behind the queue
// panel's buttons. main.go calls it once the dispatcher exists.
func (f *Frontend) SetQueueController(control QueueController) {
	f.hub.setQueueControl(control)
}

// UpdateQueue publishes the upcoming queue to everyone in the room.
//
// Like UpdateNowPlaying this is a concrete method rather than part of
// chat.Frontend, for the same reason: a queue needs a panel, not a transcript.
func (f *Frontend) UpdateQueue(view *core.QueueView) {
	if view == nil {
		return
	}

	entries := make([]wireQueueEntry, 0, len(view.Committed)+len(view.Pending))

	for i := range view.Committed {
		committed := &view.Committed[i]
		entries = append(entries, wireQueueEntry{
			TrackID:     committed.Track.ID,
			Title:       committed.Track.Title,
			Artist:      committed.Track.Artist,
			ArtPath:     f.art.announce(committed.Track.ID, committed.Track.ArtworkURL),
			RequestedBy: committed.RequestedBy,
			Committed:   true,
			PlaysInMs:   committed.PlaysIn.Milliseconds(),
			DurationMs:  committed.Track.Duration.Milliseconds(),
		})
	}

	// Estimates for the pending tail accumulate from where the committed head
	// ends, which is what makes the two zones read as one queue.
	playsIn := view.PendingStartsIn

	for i := range view.Pending {
		pending := &view.Pending[i]
		entries = append(entries, wireQueueEntry{
			ID:          pending.ID,
			TrackID:     pending.Track.ID,
			Title:       pending.Track.Title,
			Artist:      pending.Track.Artist,
			ArtPath:     f.art.announce(pending.Track.ID, pending.Track.ArtworkURL),
			RequestedBy: pending.RequestedBy,
			Score:       pending.Score,
			Votes:       pending.Votes,
			PlaysInMs:   playsIn.Milliseconds(),
			DurationMs:  pending.Track.Duration.Milliseconds(),
		})

		playsIn += pending.Track.Duration
	}

	f.hub.publishQueue(&wireQueue{Entries: entries})
}

// SetReactionHandler registers the dispatcher callback for reaction changes.
func (f *Frontend) SetReactionHandler(handler func(ctx context.Context, ev chat.ReactionEvent)) {
	f.hub.setReactionHandler(handler)
}

// deliveryPollInterval is how often WaitForDelivery re-checks the queues.
const deliveryPollInterval = 20 * time.Millisecond

// WaitForDelivery blocks until everything already sent has reached the
// sockets, or until within elapses.
//
// This exists for the goodbye. Sending is asynchronous — a message is put on
// each connection's queue and written by that connection's own goroutine — so
// a process that sends and then exits says goodbye to nobody. The room's last
// message was reliably the one message it never delivered.
//
// It waits on the queues draining rather than sleeping a fixed time, so an
// empty room shuts down immediately and a busy one gets as long as it needs up
// to the cap. Draining means handed to the socket, not acknowledged by the
// browser; there is no acknowledgement to wait for, which is why there is still
// a short settle afterwards at the call site.
func (f *Frontend) WaitForDelivery(ctx context.Context, within time.Duration) {
	deadline := time.NewTimer(within)
	defer deadline.Stop()

	poll := time.NewTicker(deliveryPollInterval)
	defer poll.Stop()

	for f.hub.pendingDeliveries() > 0 {
		select {
		case <-poll.C:
		case <-deadline.C:
			f.logger.Warn("Gave up waiting for the last messages to go out",
				zap.Int("stillQueued", f.hub.pendingDeliveries()))

			return
		case <-ctx.Done():
			return
		}
	}
}
