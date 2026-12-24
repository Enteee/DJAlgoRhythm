package core

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"
	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/flood"
	"djalgorhythm/internal/i18n"
)

// MusicLinkResolver defines the interface for resolving music links from various providers.
type MusicLinkResolver interface {
	// Resolve attempts to resolve a music link to track information.
	Resolve(ctx context.Context, url string) (*MusicLinkTrackInfo, error)
	// CanResolve checks if this resolver can handle the given URL.
	CanResolve(url string) bool
}

// MusicLinkTrackInfo holds track information extracted from a music provider link.
type MusicLinkTrackInfo struct {
	Title  string // Track title.
	Artist string // Artist name(s).
	ISRC   string // International Standard Recording Code (if available).
}

// Dispatcher handles messages from any chat frontend using the unified interface.
type Dispatcher struct {
	config       *Config
	frontend     chat.Frontend
	spotify      SpotifyClient
	llm          LLMProvider
	dedup        DedupStore
	logger       *zap.Logger
	musicLinkMgr MusicLinkResolver // Music link resolver for multi-provider support.

	// Per-user rate limiting. Lives here rather than in a frontend so that
	// every frontend is protected without reimplementing it.
	floodgate *flood.Floodgate

	// Now-playing publication, and who asked for each track.
	nowPlaying nowPlayingState
	requesters *lru.Cache[string, Requester]

	// trackMessages maps a message to the track it is about, so that reacting
	// to a request, or to the bot's reply, votes that song in the queue.
	trackMessages *lru.Cache[string, string]

	// votesBeforeQueued holds reactions cast while a song was still waiting on
	// confirmation or approval, keyed by the message reacted to.
	votesBeforeQueued *lru.Cache[string, map[string]int]

	// The app-owned ordering of accepted requests, and its publication.
	// Requests wait here so that voting can reorder them and admins can remove
	// them: once handed to Spotify a track is immovable.
	pending *pendingQueue
	queue   queueState
	// settings are what an administrator can change mid-party.
	settings settingsState
	// exclusions are the styles and artists the room keeps out.
	exclusions exclusionsState
	// taste is who stood behind which songs, for the big screen's taste map.
	taste tasteState

	// queueStore keeps the waiting requests across restarts; nil keeps them
	// in memory only.
	queueStore QueueStore
	// persistence is the save loop's lifetime: Stop ends it after a last save.
	persistence persistenceState
	// facets hands out the mood's flavors, one per AI DJ pick.
	facets facetCycle
	// playingClaim is the track last seen playing, whose claim goes back when
	// another starts.
	playingClaim playingClaim

	messageContexts map[string]*MessageContext
	contextMutex    sync.RWMutex

	// Unified admin warning management
	warningManager *AdminWarningManager

	// Queue management approval tracking
	pendingApprovalMessages map[string]*queueApprovalContext // messageID -> approval context for timeout tracking
	queueManagementFlows    map[string]*QueueManagementFlow  // flowID -> flow state for per-flow rejection tracking
	queueManagementMutex    sync.RWMutex
	queueManagementActive   bool // tracks if queue management is currently running

	// Shadow queue tracking for reliable queue management
	shadowQueue             []ShadowQueueItem // tracks we've actually queued to Spotify
	shadowQueueMutex        sync.RWMutex
	lastShadowQueueModified time.Time // when shadow queue was last modified (addition/removal)

	// committed is what has already been used up: handed to Spotify, or taken
	// out of the running order. The playlist walk skips it, and the cursor is
	// derived from it, so the two can never disagree.
	committed *committedTracks

	// pushFailures is which tracks Spotify refused to queue, and during which
	// songs. Guarded by pushMutex.
	pushFailures *pushFailures

	// handedBack is which tracks Spotify lost and we handed over again, each
	// at most once. Guarded by pushMutex.
	handedBack map[string]bool

	// skipMutex serializes skipping, so two administrators pressing together
	// skip one track rather than two.
	skipMutex sync.Mutex

	// pushMutex serializes the whole decision to hand Spotify a track: asking
	// whether we already own what plays next, posting, and recording it.
	// Spotify's queue is append-only, so two overlapping decisions leave an
	// extra track that nobody can take back.
	pushMutex sync.Mutex

	// trackChangePoll is how often a skip asks whether Spotify has moved on
	// (awaitTrackChange); zero means trackChangePoll. Tests shorten it.
	trackChangePoll time.Duration

	// quiz is the song quiz (quiz.go).
	quiz quizState

	// Queue management wake-up channel for event-driven queue filling
	queueManagementWakeup chan struct{} // buffered channel to wake up queue manager when playlist changes
}

// NewDispatcher creates a new dispatcher with the provided chat frontend.
func NewDispatcher(
	config *Config,
	frontend chat.Frontend,
	spotify SpotifyClient,
	llm LLMProvider,
	dedup DedupStore,
	musicLinkMgr MusicLinkResolver,
	logger *zap.Logger,
) *Dispatcher {
	d := &Dispatcher{
		config:                  config,
		frontend:                frontend,
		spotify:                 spotify,
		llm:                     llm,
		dedup:                   dedup,
		musicLinkMgr:            musicLinkMgr,
		logger:                  logger,
		floodgate:               flood.New(config.App.FloodLimitPerMinute),
		requesters:              newRequesterCache(),
		trackMessages:           newTrackMessageCache(),
		votesBeforeQueued:       newBufferedVoteCache(),
		pending:                 newPendingQueue(),
		warningManager:          NewAdminWarningManager(frontend, logger),
		messageContexts:         make(map[string]*MessageContext),
		pendingApprovalMessages: make(map[string]*queueApprovalContext),
		queueManagementFlows:    make(map[string]*QueueManagementFlow),
		shadowQueue:             make([]ShadowQueueItem, 0),
		lastShadowQueueModified: time.Now(),
		committed:               newCommittedTracks(),
		pushFailures:            newPushFailures(),
		queueManagementWakeup:   make(chan struct{}, 1), // Buffer size 1 to coalesce multiple events
	}

	return d
}

// Start initializes the dispatcher and begins processing messages.
func (d *Dispatcher) Start(ctx context.Context) error {
	d.logger.Info("Starting message dispatcher")

	// Set target playlist
	if spotifyClient, ok := d.spotify.(interface{ SetTargetPlaylist(_ string) }); ok {
		spotifyClient.SetTargetPlaylist(d.config.Spotify.PlaylistID)
	}

	// Load existing playlist tracks into dedup store
	if err := d.loadPlaylistSnapshot(ctx); err != nil {
		d.logger.Warn("Failed to load playlist snapshot", zap.Error(err))
	}

	// Start the chat frontend
	if err := d.frontend.Start(ctx); err != nil {
		return fmt.Errorf("failed to start chat frontend: %w", err)
	}

	// Set up queue decision handler
	d.frontend.SetQueueTrackDecisionHandler(d.handleQueueTrackDecision)

	// Reacting to a request, or to the reply naming the song, votes it in the
	// room's queue.
	d.frontend.SetReactionHandler(d.handleReaction)

	// The requests that were waiting when the last run ended, minus anything
	// the play history just read shows has played since.
	d.restoreQueue(ctx)
	d.startQueuePersistence(ctx)

	// Send startup message to the group
	d.sendStartupMessage(ctx)

	// Start queue and playlist management
	go d.runQueueAndPlaylistManagement(ctx)

	// Start playback settings monitoring
	go d.runPlaybackSettingsMonitoring(ctx)

	// Start shadow queue maintenance
	go d.runShadowQueueMaintenance(ctx)

	// Start now-playing and queue publication (no-op unless a frontend
	// registered interest)
	go d.runPlaybackMonitoring(ctx)

	// --song-quiz starts the night with the quiz on.
	if d.Settings().SongQuiz {
		d.startQuiz(ctx)
	}

	// Begin listening for messages
	return d.frontend.Listen(ctx, d.handleMessage)
}

// Stop gracefully shuts down the dispatcher.
func (d *Dispatcher) Stop(ctx context.Context) error {
	d.logger.Info("Stopping message dispatcher")

	// Send shutdown message to the group
	d.sendShutdownMessage(ctx)

	// The floodgate runs a cleanup goroutine of its own, and nothing had ever
	// told it to stop. Harmless at process exit, but it leaks in any test or
	// embedding that builds a dispatcher and then discards it.
	d.floodgate.Stop()

	d.stopQueuePersistence(ctx)

	return nil
}

// handleMessage processes incoming chat messages.
func (d *Dispatcher) handleMessage(msg *chat.Message) {
	ctx := context.Background()

	d.logger.Debug("Received message",
		zap.String("messageID", msg.ID),
		zap.String("sender", msg.SenderName),
		zap.String("text", msg.Text),
	)

	if !d.allowMessage(ctx, msg) {
		return
	}

	// Convert chat message to internal format
	inputMsg := d.convertToInputMessage(msg)

	msgCtx := &MessageContext{
		Input:     inputMsg,
		State:     StateDispatch,
		StartTime: time.Now(),
		TimeoutAt: time.Now().Add(time.Duration(d.config.App.ConfirmTimeoutSecs) * time.Second),
	}

	d.contextMutex.Lock()
	d.messageContexts[msg.ID] = msgCtx
	d.contextMutex.Unlock()

	go d.processMessage(ctx, msgCtx, msg)
}

// allowMessage reports whether msg is within the sender's rate limit. Blocked
// messages get a yawn reaction so the sender sees why nothing happened.
func (d *Dispatcher) allowMessage(ctx context.Context, msg *chat.Message) bool {
	if d.floodgate.CheckMessage(msg.ChatID, msg.SenderID) {
		return true
	}

	d.logger.Debug("Message blocked due to flood prevention",
		zap.String("chatID", msg.ChatID),
		zap.String("userID", msg.SenderID),
		zap.String("userName", msg.SenderName))

	if err := d.frontend.React(ctx, msg.ChatID, msg.ID, chat.ReactionYawning); err != nil {
		d.logger.Debug("Failed to add flood reaction to message", zap.Error(err))
	}

	return false
}

// processMessage handles the main message processing logic.
func (d *Dispatcher) processMessage(ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message) {
	defer d.cleanupContext(msgCtx.Input.MessageID)

	d.logger.Debug("Processing message",
		zap.String("messageID", msgCtx.Input.MessageID),
		zap.String("sender", msgCtx.Input.SenderJID),
		zap.String("text", msgCtx.Input.Text),
	)

	// During the song quiz a message is a guess or chat, never a request.
	if d.handleQuizMessage(ctx, msgCtx.Input.Type, originalMsg) {
		return
	}

	// Add "eyes" reaction to show the message is being processed
	d.reactProcessing(ctx, originalMsg)

	switch msgCtx.Input.Type {
	case MessageTypeSpotifyLink:
		d.handleSpotifyLink(ctx, msgCtx, originalMsg)
	case MessageTypeNonSpotifyLink:
		d.handleNonSpotifyLink(ctx, msgCtx, originalMsg)
	case MessageTypeFreeText:
		// Filter out obvious chatter
		if d.isNotMusicRequest(ctx, msgCtx.Input.Text) {
			d.logger.Debug("Message filtered out as chatter",
				zap.String("text", msgCtx.Input.Text))
			// Check if this is a help request
			if d.isHelpRequest(ctx, msgCtx.Input.Text) {
				d.logger.Debug("Help request detected",
					zap.String("text", msgCtx.Input.Text))
				// React with OK hand emoji to acknowledge the help request
				if err := d.frontend.React(ctx, originalMsg.ChatID, originalMsg.ID, "👌"); err != nil {
					d.logger.Debug("Failed to add OK hand reaction", zap.Error(err))
				}
				d.replyHelp(ctx, originalMsg)
				return
			}
			d.reactIgnored(ctx, originalMsg)
			return
		}
		d.llmDisambiguate(ctx, msgCtx, originalMsg)
	}
}

// handleSpotifyLink processes Spotify links.
func (d *Dispatcher) handleSpotifyLink(ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message) {
	msgCtx.State = StateHandleSpotifyLink

	var trackID string
	var err error

	for _, url := range msgCtx.Input.URLs {
		if trackID, err = d.spotify.ExtractTrackID(url); err == nil && trackID != "" {
			break
		}
	}

	if trackID == "" {
		d.replyError(ctx, msgCtx, originalMsg, i18n.T("error.spotify.extract_track_id"))
		return
	}

	// Claimed, not merely checked. Between asking and recording lies an
	// approval round trip, and two people asking for the same track both got
	// through that gap and both were approved.
	if !d.claimRequest(ctx, msgCtx, originalMsg, trackID) {
		return
	}

	d.addToPlaylist(ctx, msgCtx, originalMsg, trackID)
}

// handleNonSpotifyLink processes non-Spotify music links by resolving them to Spotify tracks.
func (d *Dispatcher) handleNonSpotifyLink(ctx context.Context, msgCtx *MessageContext, originalMsg *chat.Message) {
	if len(msgCtx.Input.URLs) == 0 {
		d.logger.Debug("No URLs found in non-Spotify link message")
		d.askWhichSong(ctx, msgCtx, originalMsg)
		return
	}

	// Try to resolve the first URL (handle one link at a time).
	linkURL := msgCtx.Input.URLs[0]

	// If no music link manager is available, fall back to AI disambiguation.
	if d.musicLinkMgr == nil {
		d.logger.Debug("No music link manager available, falling back to AI disambiguation")
		d.askWhichSong(ctx, msgCtx, originalMsg)
		return
	}

	// Check if we can resolve this link.
	if !d.musicLinkMgr.CanResolve(linkURL) {
		d.logger.Debug("Music link manager cannot resolve this URL, falling back to AI disambiguation",
			zap.String("url", linkURL))
		d.askWhichSong(ctx, msgCtx, originalMsg)
		return
	}

	// Resolve the link to track information.
	trackInfo, err := d.musicLinkMgr.Resolve(ctx, linkURL)
	if err != nil {
		d.logger.Warn("Failed to resolve music link, falling back to AI disambiguation",
			zap.String("url", linkURL),
			zap.Error(err))
		d.askWhichSong(ctx, msgCtx, originalMsg)
		return
	}

	// Try to find the track on Spotify.
	track, err := d.searchSpotifyForTrack(ctx, trackInfo)
	if err != nil {
		d.logger.Warn("Failed to find track on Spotify, falling back to AI disambiguation",
			zap.String("url", linkURL),
			zap.String("title", trackInfo.Title),
			zap.String("artist", trackInfo.Artist),
			zap.Error(err))
		d.askWhichSong(ctx, msgCtx, originalMsg)
		return
	}

	// Claimed before prompting, because the prompt is a round trip during which
	// somebody else can ask for the same track.
	if !d.claimRequest(ctx, msgCtx, originalMsg, track.ID) {
		return
	}

	// Store track and prompt for user approval.
	msgCtx.Candidates = []Track{*track}
	d.promptEnhancedApproval(ctx, msgCtx, originalMsg, track)
}

// searchSpotifyForTrack searches for a track on Spotify using the provided track information.
func (d *Dispatcher) searchSpotifyForTrack(ctx context.Context, trackInfo *MusicLinkTrackInfo) (*Track, error) {
	// If we have an ISRC, use that for exact matching.
	if trackInfo.ISRC != "" {
		// Check if the Spotify client supports ISRC search.
		if spotifyClient, ok := d.spotify.(interface {
			SearchTrackByISRC(ctx context.Context, isrc string) (*Track, error)
		}); ok {
			track, err := spotifyClient.SearchTrackByISRC(ctx, trackInfo.ISRC)
			if err == nil && track != nil {
				d.logger.Info("Found track on Spotify using ISRC",
					zap.String("isrc", trackInfo.ISRC),
					zap.String("trackID", track.ID),
					zap.String("title", track.Title),
					zap.String("artist", track.Artist))
				return track, nil
			}
			d.logger.Debug("ISRC search failed, falling back to title/artist search",
				zap.String("isrc", trackInfo.ISRC),
				zap.Error(err))
		}
	}

	// Fall back to title/artist search.
	if trackInfo.Title == "" {
		return nil, errors.New("no title available for search")
	}

	// Check if the Spotify client supports title/artist search.
	if spotifyClient, ok := d.spotify.(interface {
		SearchTrackByTitleArtist(ctx context.Context, title, artist string) (*Track, error)
	}); ok {
		track, err := spotifyClient.SearchTrackByTitleArtist(ctx, trackInfo.Title, trackInfo.Artist)
		if err != nil {
			return nil, fmt.Errorf("title/artist search failed: %w", err)
		}
		if track == nil {
			return nil, errors.New("no track found for title/artist")
		}

		d.logger.Info("Found track on Spotify using title/artist",
			zap.String("title", trackInfo.Title),
			zap.String("artist", trackInfo.Artist),
			zap.String("trackID", track.ID),
			zap.String("foundTitle", track.Title),
			zap.String("foundArtist", track.Artist))

		return track, nil
	}

	return nil, errors.New("spotify client does not support enhanced search methods")
}

// cleanupContext removes message context from memory.
func (d *Dispatcher) cleanupContext(messageID string) {
	d.contextMutex.Lock()
	delete(d.messageContexts, messageID)
	d.contextMutex.Unlock()
}

// isNotMusicRequest checks if a message is chatter that should be filtered out.
func (d *Dispatcher) isNotMusicRequest(ctx context.Context, text string) bool {
	// If no LLM provider is available, always return false (let everything through)
	if d.llm == nil {
		return false
	}

	// Use LLM to determine if this is chatter
	isNotMusicRequest, err := d.llm.IsNotMusicRequest(ctx, text)
	if err != nil {
		d.logger.Warn("LLM chatter detection failed, defaulting to false (letting message through)",
			zap.Error(err),
			zap.String("text", text))
		return false
	}

	return isNotMusicRequest
}

// isHelpRequest checks if a message is asking for help or instructions.
func (d *Dispatcher) isHelpRequest(ctx context.Context, text string) bool {
	// If no LLM provider is available, always return false
	if d.llm == nil {
		return false
	}

	// Use LLM to determine if this is a help request
	isHelpRequest, err := d.llm.IsHelpRequest(ctx, text)
	if err != nil {
		d.logger.Warn("LLM help request detection failed, defaulting to false",
			zap.Error(err),
			zap.String("text", text))
		return false
	}

	return isHelpRequest
}

const (
	playbackSettingsCheckInterval = 30 * time.Second // Check playback settings every 30 seconds
	maxPlaylistTracksToQueue      = 10               // Maximum playlist tracks to queue at once
)
