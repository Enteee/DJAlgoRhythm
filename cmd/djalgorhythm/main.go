// Package main provides the DJAlgoRhythm CLI application entry point.
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/subosito/gotenv"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/sync/errgroup"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/chat/webchat"
	"djalgorhythm/internal/core"
	httpserver "djalgorhythm/internal/http"
	"djalgorhythm/internal/i18n"
	"djalgorhythm/internal/llm"
	"djalgorhythm/internal/lyrics"
	"djalgorhythm/internal/playback"
	"djalgorhythm/internal/queuedb"
	"djalgorhythm/internal/spotify"
	"djalgorhythm/internal/store"
)

const (
	defaultServerHost                     = "127.0.0.1"
	defaultServerPort                     = 8080
	defaultConfirmTimeoutSecs             = 120
	defaultAdminConfirmTimeoutSecs        = 3600
	defaultQueueTrackApprovalTimeoutSecs  = 30
	defaultMaxQueueTrackReplacements      = 3
	defaultQueueAheadDurationSecs         = 90
	defaultQueuePushLeadSecs              = 15
	defaultQueueCheckIntervalSecs         = 45
	defaultShadowQueueMaintenanceInterval = 5
	defaultShadowQueueMaxAgeMinutes       = 30
	defaultCommittedTrackMaxAgeHours      = 1.5
	defaultFloodLimitPerMinute            = 6
	defaultNowPlayingIntervalSecs         = 10
	defaultDedupStoreCapacity             = 10000
	defaultDedupStoreFalsePositiveRate    = 0.001
	shutdownTimeoutSecs                   = 30
	shutdownGracePeriod                   = shutdownTimeoutSecs * time.Second
	gracefulShutdownDelay                 = 2
	envExampleFilePermissions             = 0600
)

var (
	cfgFile string
	config  *core.Config
	logger  *zap.Logger
)

var rootCmd = &cobra.Command{
	Use:   "djalgorhythm",
	Short: "DJAlgoRhythm - Live Chat → Spotify DJ",
	Long: `DJAlgoRhythm is an AI-powered music bot service that listens to its self-hosted web chat
and automatically adds requested tracks to a Spotify playlist with AI disambiguation.`,
	RunE: runDJAlgoRhythm,
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

//nolint:gochecknoinits // Required by Cobra CLI framework for flag registration
func init() {
	cobra.OnInitialize(initConfig)

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is .env)")
	rootCmd.PersistentFlags().String("log-level", "info", "log level (debug, info, warn, error)")
	rootCmd.PersistentFlags().String("log-format", "text", "log format (json, text)")
	registerWebchatFlags()
	rootCmd.PersistentFlags().String("spotify-client-id", "", "Spotify client ID")
	rootCmd.PersistentFlags().String("spotify-client-secret", "", "Spotify client secret")
	rootCmd.PersistentFlags().String("spotify-playlist-id", "", "Spotify playlist ID")
	rootCmd.PersistentFlags().String("spotify-oauth-bind-host", "",
		"Host for OAuth callback server to bind to (defaults to server-host, use 0.0.0.0 in containers)")
	rootCmd.PersistentFlags().String("llm-provider", "", "LLM provider (openai, anthropic, ollama) - REQUIRED")
	rootCmd.PersistentFlags().String("llm-model", "", "LLM model name")
	rootCmd.PersistentFlags().String("llm-api-key", "", "LLM API key for whichever provider has no key of its own")
	rootCmd.PersistentFlags().String("llm-openai-api-key", "", "OpenAI API key (overrides --llm-api-key)")
	rootCmd.PersistentFlags().String("llm-anthropic-api-key", "", "Anthropic API key (overrides --llm-api-key)")
	rootCmd.PersistentFlags().String("server-host", defaultServerHost, "HTTP server host")
	rootCmd.PersistentFlags().Int("server-port", defaultServerPort, "HTTP server port")
	rootCmd.PersistentFlags().Int("confirm-timeout-secs", defaultConfirmTimeoutSecs, "Confirmation timeout in seconds")
	rootCmd.PersistentFlags().Int("confirm-admin-timeout-secs", defaultAdminConfirmTimeoutSecs,
		"Admin confirmation timeout in seconds")
	rootCmd.PersistentFlags().Int("queue-track-approval-timeout-secs", defaultQueueTrackApprovalTimeoutSecs,
		"Queue track approval timeout in seconds")
	rootCmd.PersistentFlags().Int("max-queue-track-replacements", defaultMaxQueueTrackReplacements,
		"Maximum queue track replacement attempts before auto-accepting")
	rootCmd.PersistentFlags().Bool("admin-approval", false,
		"Every song needs an admin's OK; admins can switch it in the chat")
	rootCmd.PersistentFlags().Bool("admin-needs-approval", false, "Require approval even for admins (for testing)")
	rootCmd.PersistentFlags().Int("community-approval", 0,
		"Number of 👍 reactions needed to bypass admin approval (0 disables feature); admins can change it in the chat")
	rootCmd.PersistentFlags().Int("queue-ahead-duration-secs", defaultQueueAheadDurationSecs,
		"How far ahead to line up music, which is the window an auto-queued song has to be approved in, in seconds")
	rootCmd.PersistentFlags().Int("queue-push-lead-secs", defaultQueuePushLeadSecs,
		"How long before the current song ends the next one is handed to Spotify, in seconds")
	rootCmd.PersistentFlags().Int("queue-check-interval-secs", defaultQueueCheckIntervalSecs,
		"Queue check interval in seconds")
	rootCmd.PersistentFlags().Int("shadow-queue-maintenance-interval-mins", defaultShadowQueueMaintenanceInterval,
		"Shadow queue maintenance interval in minutes")
	rootCmd.PersistentFlags().Int("shadow-queue-max-age-mins", defaultShadowQueueMaxAgeMinutes,
		"Ceiling on how long a track handed to Spotify may sit unreconciled, in minutes")
	rootCmd.PersistentFlags().String("queue-db", "",
		"SQLite file the room's queue, settings, names and admins are kept in across restarts; empty keeps them in memory only")
	rootCmd.PersistentFlags().Float64("committed-track-max-age-hours", defaultCommittedTrackMaxAgeHours,
		"How long after a song played a guest may not ask for it again, in hours (admins need not wait)")
	supportedLangs := strings.Join(i18n.GetSupportedLanguages(), ", ")
	rootCmd.PersistentFlags().String("language", i18n.DefaultLanguage,
		"Fallback language for a browser that asks for none of "+supportedLangs)
	rootCmd.PersistentFlags().Int("flood-limit-per-minute", defaultFloodLimitPerMinute,
		"Maximum messages per user per minute; admins can change it in the chat")
	rootCmd.PersistentFlags().String("mood", string(core.DefaultMood),
		"The room's starting mood, which steers the AI DJ and the big screen ("+moodNames()+"); admins can change it in the chat")
	rootCmd.PersistentFlags().Bool("song-quiz", false,
		"Start with the song quiz on: the AI DJ plays hidden songs and the room guesses them in the chat; admins can switch it in the chat")
	rootCmd.PersistentFlags().Int("now-playing-interval-secs", defaultNowPlayingIntervalSecs,
		"How often to refresh the web chat now-playing display, in seconds")
	rootCmd.PersistentFlags().Bool("generate-env-example", false,
		"Generate .env.example file from current configuration and exit")

	if err := viper.BindPFlags(rootCmd.PersistentFlags()); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to bind flags: %v\n", err)
		os.Exit(1)
	}
}

// registerWebchatFlags registers the web chat's and the big screen's flags,
// apart from init to keep it readable.
func registerWebchatFlags() {
	rootCmd.PersistentFlags().String("public-url", "",
		"Externally reachable base URL for web chat invite links (defaults to the LAN address)")
	rootCmd.PersistentFlags().Int("webchat-history-size", core.DefaultWebchatHistoryLimit,
		"Number of recent web chat messages replayed to joining clients")
	rootCmd.PersistentFlags().String("webchat-session-secret", "",
		"Secret signing web chat identity cookies (random each run when empty)")
	rootCmd.PersistentFlags().Bool("webchat-open-join", false,
		"Let anyone who opens /join without a token in as a guest (for captive portals)")
	rootCmd.PersistentFlags().String("webchat-invite-file", "",
		"Write the guest and admin invite links to this file as JSON at startup")
	rootCmd.PersistentFlags().String("webchat-devices-socket", "",
		"Unix socket of the appliance's network helper; enables the admins' Devices panel")
	rootCmd.PersistentFlags().StringSlice("screen-languages", nil,
		"Languages the /chat/screen big screen rotates through, comma-separated (default: all); "+
			"admins can change them in the chat")
	rootCmd.PersistentFlags().Bool("lyrics", true,
		"Show time-synced lyrics from lrclib.net on the /chat/screen big-screen view; admins can switch it in the chat")
	rootCmd.PersistentFlags().Bool("private-messages", true,
		"Let guests send each other private messages in the chat; admins can switch it in the chat")
	rootCmd.PersistentFlags().Bool("social-playlist", true,
		"Let guests chat, request and vote; off, the DJ plays on its own and only admins chat; admins can switch it in the chat")
	rootCmd.PersistentFlags().Bool("big-screen", true,
		"Show the /chat/screen big screen; off, it is black; admins can switch it in the chat")
	rootCmd.PersistentFlags().Bool("visuals", true,
		"Draw the music-reactive background on the /chat/screen big screen; admins can switch it in the chat")
	rootCmd.PersistentFlags().String("playback-state-file", "",
		"File the Spotify app's playback position is written to (appliance); else the Web API's is used")
	rootCmd.PersistentFlags().String("wifi-ssid", "",
		"Party WiFi name, shown as a join QR code on the /chat/screen big-screen view")
	rootCmd.PersistentFlags().String("wifi-psk", "",
		"Party WiFi password for that QR code (visible to everyone in the room)")
}

func initConfig() {
	// Load .env file explicitly using gotenv
	envFile := ".env"
	if cfgFile != "" {
		envFile = cfgFile
	}

	if err := gotenv.Load(envFile); err != nil {
		// Don't exit if .env file doesn't exist, just warn
		if !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "Error loading .env file: %v\n", err)
		}
	}

	viper.SetEnvPrefix("DJALGORHYTHM")
	viper.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	viper.AutomaticEnv()

	config = buildConfig()
	logger = buildLogger(config.Log.Level, config.Log.Format)
}

func buildConfig() *core.Config {
	cfg := core.DefaultConfig()

	configureChat(cfg)
	configureSpotify(cfg)
	configureLLM(cfg)
	configureServer(cfg)
	configureApp(cfg)

	return cfg
}

func configureChat(cfg *core.Config) {
	cfg.Chat.AdminApproval = viper.GetBool("admin-approval")
	cfg.Chat.AdminNeedsApproval = viper.GetBool("admin-needs-approval")
	cfg.Chat.CommunityApproval = viper.GetInt("community-approval")

	cfg.Webchat.PublicURL = viper.GetString("public-url")
	cfg.Webchat.HistoryLimit = viper.GetInt("webchat-history-size")
	if cfg.Webchat.HistoryLimit <= 0 {
		cfg.Webchat.HistoryLimit = core.DefaultWebchatHistoryLimit
	}

	cfg.Webchat.SessionSecret = viper.GetString("webchat-session-secret")
	cfg.Webchat.OpenJoin = viper.GetBool("webchat-open-join")
	cfg.Webchat.InviteFile = viper.GetString("webchat-invite-file")
	cfg.Webchat.DevicesSocket = viper.GetString("webchat-devices-socket")
	cfg.Webchat.Lyrics = viper.GetBool("lyrics")
	cfg.Webchat.PrivateMessages = viper.GetBool("private-messages")
	cfg.Webchat.SocialPlaylist = viper.GetBool("social-playlist")
	cfg.Webchat.ScreenOff = !viper.GetBool("big-screen")
	cfg.Webchat.VisualsOff = !viper.GetBool("visuals")
	cfg.Webchat.PlaybackStateFile = viper.GetString("playback-state-file")
	cfg.Webchat.WifiSSID = viper.GetString("wifi-ssid")
	cfg.Webchat.WifiPSK = viper.GetString("wifi-psk")
}

func configureSpotify(cfg *core.Config) {
	cfg.Spotify.ClientID = viper.GetString("spotify-client-id")
	cfg.Spotify.ClientSecret = viper.GetString("spotify-client-secret")
	cfg.Spotify.RedirectURL = viper.GetString("spotify-redirect-url")
	cfg.Spotify.OAuthBindHost = viper.GetString("spotify-oauth-bind-host")
	cfg.Spotify.PlaylistID = viper.GetString("spotify-playlist-id")
	cfg.Spotify.TokenPath = viper.GetString("spotify-token-path")
	if cfg.Spotify.TokenPath == "" {
		cfg.Spotify.TokenPath = "./spotify_token.json"
	}

	// Build default redirect URL based on server configuration if not explicitly set
	if cfg.Spotify.RedirectURL == "" {
		serverHost := cfg.Server.Host
		if serverHost == defaultServerHost {
			serverHost = "127.0.0.1" // Use localhost for OAuth callback
		}
		cfg.Spotify.RedirectURL = "http://" + net.JoinHostPort(serverHost, strconv.Itoa(cfg.Server.Port)) + "/callback"
	}

	// Default OAuth bind host to server host if not explicitly set
	if cfg.Spotify.OAuthBindHost == "" {
		cfg.Spotify.OAuthBindHost = cfg.Server.Host
	}
}

func configureLLM(cfg *core.Config) {
	cfg.LLM.Provider = viper.GetString("llm-provider")
	cfg.LLM.Model = viper.GetString("llm-model")
	cfg.LLM.APIKey = viper.GetString("llm-api-key")
	cfg.LLM.OpenAIAPIKey = viper.GetString("llm-openai-api-key")
	cfg.LLM.AnthropicAPIKey = viper.GetString("llm-anthropic-api-key")
	cfg.LLM.BaseURL = viper.GetString("llm-base-url")
}

func configureServer(cfg *core.Config) {
	cfg.Server.Host = viper.GetString("server-host")
	if cfg.Server.Host == "" {
		cfg.Server.Host = defaultServerHost
	}
	cfg.Server.Port = viper.GetInt("server-port")
	cfg.Log.Level = viper.GetString("log-level")
	cfg.Log.Format = viper.GetString("log-format")
}

func configureApp(cfg *core.Config) {
	cfg.App.ConfirmTimeoutSecs = viper.GetInt("confirm-timeout-secs")
	cfg.App.ConfirmAdminTimeoutSecs = viper.GetInt("confirm-admin-timeout-secs")
	cfg.App.QueueTrackApprovalTimeoutSecs = viper.GetInt("queue-track-approval-timeout-secs")
	cfg.App.MaxQueueTrackReplacements = viper.GetInt("max-queue-track-replacements")

	// Queue-ahead configuration
	cfg.App.QueueAheadDurationSecs = viper.GetInt("queue-ahead-duration-secs")
	cfg.App.QueuePushLeadSecs = viper.GetInt("queue-push-lead-secs")
	cfg.App.QueueCheckIntervalSecs = viper.GetInt("queue-check-interval-secs")

	// Shadow queue configuration
	cfg.App.ShadowQueueMaintenanceIntervalSecs = viper.GetInt("shadow-queue-maintenance-interval-secs")
	if cfg.App.ShadowQueueMaintenanceIntervalSecs <= 0 {
		fmt.Printf("Warning: Invalid shadow queue maintenance interval (%d), using default (%d)\n",
			cfg.App.ShadowQueueMaintenanceIntervalSecs, core.DefaultShadowQueueMaintenanceIntervalSecs)
		cfg.App.ShadowQueueMaintenanceIntervalSecs = core.DefaultShadowQueueMaintenanceIntervalSecs
	}
	cfg.App.ShadowQueueMaxAgeMinutes = viper.GetInt("shadow-queue-max-age-mins")
	if cfg.App.ShadowQueueMaxAgeMinutes <= 0 {
		fmt.Printf("Warning: Invalid shadow queue max age (%d), using default (%d)\n",
			cfg.App.ShadowQueueMaxAgeMinutes, core.DefaultShadowQueueMaxAgeMinutes)
		cfg.App.ShadowQueueMaxAgeMinutes = core.DefaultShadowQueueMaxAgeMinutes
	}
	cfg.App.QueueDBPath = viper.GetString("queue-db")
	cfg.App.CommittedTrackMaxAgeHours = viper.GetFloat64("committed-track-max-age-hours")
	if cfg.App.CommittedTrackMaxAgeHours <= 0 {
		fmt.Printf("Warning: Invalid request-again wait (%g), using default (%g)\n",
			cfg.App.CommittedTrackMaxAgeHours, core.DefaultCommittedTrackMaxAgeHours)
		cfg.App.CommittedTrackMaxAgeHours = core.DefaultCommittedTrackMaxAgeHours
	}

	// The language is only the fallback for a browser that asks for nothing we
	// carry: each guest's own language decides what they read. Normalize accepts
	// any spelling, so "de_CH" and the historical "ch_be" both still work.
	requested := viper.GetString("language")

	resolved, ok := i18n.NormalizeOK(requested)
	if !ok && strings.TrimSpace(requested) != "" {
		fmt.Fprintf(os.Stderr, "Warning: Unsupported language %q, falling back to %q. Supported languages: %s\n",
			requested, resolved, strings.Join(i18n.GetSupportedLanguages(), ", "))
	}

	cfg.App.Language = resolved

	languages, unknown := screenLanguages(viper.GetStringSlice("screen-languages"))
	if len(unknown) > 0 {
		fmt.Fprintf(os.Stderr, "Warning: Ignoring unsupported screen languages %q. Supported languages: %s\n",
			unknown, strings.Join(i18n.GetSupportedLanguages(), ", "))
	}

	cfg.Webchat.ScreenLanguages = languages

	cfg.App.Mood = core.Mood(strings.TrimSpace(viper.GetString("mood")))
	cfg.App.SongQuiz = viper.GetBool("song-quiz")
	if !core.ValidMood(cfg.App.Mood) {
		fmt.Fprintf(os.Stderr, "Warning: Unknown mood %q, starting in %q. Moods: %s\n",
			cfg.App.Mood, core.DefaultMood, moodNames())
		cfg.App.Mood = core.DefaultMood
	}

	// Flood prevention configuration
	cfg.App.FloodLimitPerMinute = viper.GetInt("flood-limit-per-minute")
	cfg.App.NowPlayingIntervalSecs = viper.GetInt("now-playing-interval-secs")
	if cfg.App.NowPlayingIntervalSecs <= 0 {
		cfg.App.NowPlayingIntervalSecs = core.DefaultNowPlayingIntervalSecs
	}
	if cfg.App.FloodLimitPerMinute <= 0 {
		cfg.App.FloodLimitPerMinute = core.DefaultFloodLimitPerMinute
	}
}

func buildLogger(level, format string) *zap.Logger {
	var zapLevel zapcore.Level
	switch strings.ToLower(level) {
	case "debug":
		zapLevel = zapcore.DebugLevel
	case "info":
		zapLevel = zapcore.InfoLevel
	case "warn":
		zapLevel = zapcore.WarnLevel
	case "error":
		zapLevel = zapcore.ErrorLevel
	default:
		zapLevel = zapcore.InfoLevel
	}

	var cfg zap.Config
	switch strings.ToLower(format) {
	case "text":
		cfg = zap.NewDevelopmentConfig()
	case "json":
		cfg = zap.NewProductionConfig()
	default:
		cfg = zap.NewDevelopmentConfig() // Default to text format
	}
	cfg.Level = zap.NewAtomicLevelAt(zapLevel)

	builtLogger, err := cfg.Build()
	if err != nil {
		panic(fmt.Sprintf("Failed to build logger: %v", err))
	}

	return builtLogger
}

const noneProvider = core.ProviderNone

// ollamaProvider is the Ollama LLM provider; it is the one provider that needs no API key.
const ollamaProvider = core.ProviderOllama

func runDJAlgoRhythm(cmd *cobra.Command, _ []string) error {
	// Handle generate-env-example flag
	if viper.GetBool("generate-env-example") {
		return generateEnvExample(cmd)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	logger.Info("Starting DJAlgoRhythm",
		zap.String("version", "2.0.0"),
		zap.String("llm_provider", config.LLM.Provider),
		zap.String("spotify_playlist", config.Spotify.PlaylistID))

	if err := validateConfig(); err != nil {
		return fmt.Errorf("configuration validation failed: %w", err)
	}

	services, err := initializeServices(ctx)
	if err != nil {
		return err
	}

	return runServices(ctx, services)
}

type services struct {
	frontend chat.Frontend
	// spotifyLogin tells the room whether the bot still needs logging into
	// Spotify: the consent URL while it does, empty once it is connected.
	spotifyLogin func(loginURL string)
	spotify      *spotify.Client
	llm          core.LLMProvider
	httpServer   *httpserver.Server
	dispatcher   *core.Dispatcher
	dedup        *store.DedupStore
}

func initializeServices(ctx context.Context) (*services, error) {
	dedup := store.NewDedupStore(defaultDedupStoreCapacity, defaultDedupStoreFalsePositiveRate)

	llmProvider, err := createLLMProvider(ctx)
	if err != nil {
		return nil, err
	}

	spotifyClient := spotify.NewClient(&config.Spotify, logger.Named("spotify"), llmProvider)

	// One file keeps the queue, who is who and the pinned messages; opened
	// before the frontend, which loads the names and the pins as it starts.
	var queueDB *queuedb.DB

	var chatStore webchatStore

	if config.App.QueueDBPath != "" {
		queueDB, err = queuedb.Open(ctx, config.App.QueueDBPath)
		if err != nil {
			return nil, fmt.Errorf("queue database: %w", err)
		}

		chatStore = queueDB
	}

	selected, err := createWebchatFrontend(ctx, playbackSource(spotifyClient), chatStore)
	if err != nil {
		return nil, err
	}

	// Create music link manager for multi-provider support.
	musicLinkMgr := core.NewMusicLinkManagerAdapter()

	mounts := selected.mounts
	if !spotifyClient.CallbackNeedsOwnListener(config.Server.Port) {
		// The Spotify login completes on the main server, so it can happen
		// while the room is already up rather than blocking startup.
		mounts = append(mounts, httpserver.Mount{
			Patterns: []string{spotify.CallbackPath},
			Handler:  spotifyClient.CallbackHandler(),
		})
	}

	httpServer := httpserver.NewServer(&config.Server, logger.Named("http"), mounts...)
	dispatcher := core.NewDispatcher(config, selected.frontend, spotifyClient, llmProvider, dedup, musicLinkMgr,
		logger.Named("dispatcher"))

	if queueDB != nil {
		dispatcher.SetQueueStore(queueDB)
		// The avoid list and blocked artists outlive a restart: a reboot
		// mid-party must not bring the crooners back.
		dispatcher.SetExclusionStore(ctx, queueDB)
		// So do the settings, but a flag edited since they were saved wins
		// for its setting. Before Start, which starts a saved song quiz.
		dispatcher.SetSettingsStore(ctx, queueDB)
	}

	// The playback polls stay idle until something registers interest, which is
	// what these do.
	dispatcher.SetNowPlayingObserver(selected.nowPlayingTo)
	dispatcher.SetQueueObserver(selected.queueTo)
	dispatcher.SetTasteObserver(selected.tasteTo)
	// Called at once with the starting values, so lyrics and the admins'
	// panel start in step with the flags.
	dispatcher.SetSettingsObserver(selected.settingsTo)
	dispatcher.SetExclusionsObserver(selected.exclusionsTo)
	dispatcher.SetQuizObserver(selected.quizTo)
	selected.controlWith(dispatcher)

	return &services{
		frontend:     selected.frontend,
		spotifyLogin: selected.frontend.SetSpotifyLogin,
		spotify:      spotifyClient,
		llm:          llmProvider,
		httpServer:   httpServer,
		dispatcher:   dispatcher,
		dedup:        dedup,
	}, nil
}

// chatFrontend is the web chat together with the parts of it the rest of the
// application wires up: HTTP routes to mount, sinks for playback updates, and
// the hook that hands it the dispatcher.
type chatFrontend struct {
	frontend     *webchat.Frontend
	mounts       []httpserver.Mount
	nowPlayingTo func(*core.NowPlaying)
	queueTo      func(*core.QueueView)
	tasteTo      func(*core.TasteView)
	settingsTo   func(core.RoomSettings)
	quizTo       func(*core.QuizState)
	exclusionsTo func(core.Exclusions)
	// controlWith hands the frontend the dispatcher once it exists, which is how
	// the queue panel's vote, remove and skip buttons reach playback.
	controlWith func(webchat.QueueController)
}

// playbackSourcePollEvery is how often the Web API is asked for the position
// when the Spotify app's own is not available; the lyrics count on in between.
const playbackSourcePollEvery = 3 * time.Second

// playbackSource is where lyrics take the position from: the file the
// appliance's helper writes from the Spotify app (precise, local), else the
// Web API (coarse, rate-limited).
func playbackSource(spotifyClient *spotify.Client) playback.Source {
	api := &playback.Throttled{
		Source: playback.SourceFunc(spotifyClient.PlaybackState),
		Every:  playbackSourcePollEvery,
	}

	if config.Webchat.PlaybackStateFile == "" {
		return api
	}

	return playback.Fallback{Primary: playback.FileSource{Path: config.Webchat.PlaybackStateFile}, Secondary: api}
}

// webchatStore is what the web chat keeps across restarts: who is who and the
// pinned messages.
type webchatStore interface {
	chat.IdentityStore
	chat.PinStore
}

func createWebchatFrontend(ctx context.Context, position playback.Source, chatStore webchatStore) (*chatFrontend, error) {
	publicURL := webchat.ResolvePublicURL(config.Webchat.PublicURL, config.Server.Host, config.Server.Port)

	// Always there, even with --lyrics=false: an admin can switch lyrics on
	// mid-party, and the tracker only looks anything up while they are on.
	finder := lyrics.NewClient(lyrics.DefaultBaseURL)

	frontend, err := webchat.NewFrontend(&webchat.Config{
		PublicURL:     publicURL,
		HistoryLimit:  config.Webchat.HistoryLimit,
		SessionSecret: config.Webchat.SessionSecret,
		Language:      config.App.Language,
		OpenJoin:      config.Webchat.OpenJoin,
		WifiSSID:      config.Webchat.WifiSSID,
		WifiPSK:       config.Webchat.WifiPSK,
		DevicesSocket: config.Webchat.DevicesSocket,
		Lyrics:        finder,
		Playback:      position,
	}, logger.Named("webchat"))
	if err != nil {
		return nil, fmt.Errorf("failed to create web chat frontend: %w", err)
	}

	if chatStore != nil {
		frontend.UseIdentities(ctx, chatStore)
		frontend.UsePins(ctx, chatStore)
	}

	if config.Webchat.InviteFile != "" {
		if writeErr := frontend.WriteInviteFile(config.Webchat.InviteFile); writeErr != nil {
			return nil, fmt.Errorf("failed to write the invite file: %w", writeErr)
		}
	}

	guestInvite, adminInvite := frontend.InviteLinks()
	logger.Info("Using the built-in web chat as chat frontend",
		zap.String("public_url", publicURL),
		zap.Bool("admin_approval", config.Chat.AdminApproval),
		zap.String("language", config.App.Language))
	logger.Info("Share this link with guests", zap.String("guest_invite", guestInvite))
	logger.Info("Keep this link private; it grants playback control",
		zap.String("admin_invite", adminInvite))

	mounts := []httpserver.Mount{{
		Patterns: webchat.MountPaths(),
		Handler:  frontend.Handler(),
		// WebSockets are hijacked connections, which http.Server.Shutdown
		// leaves open; without this, shutdown waits for the full timeout.
		OnShutdown: frontend.Close,
	}}

	return &chatFrontend{
		frontend:     frontend,
		mounts:       mounts,
		nowPlayingTo: frontend.UpdateNowPlaying,
		queueTo:      frontend.UpdateQueue,
		tasteTo:      frontend.UpdateTaste,
		settingsTo:   frontend.UpdateSettings,
		exclusionsTo: frontend.UpdateExclusions,
		quizTo:       frontend.UpdateQuiz,
		controlWith:  frontend.SetQueueController,
	}, nil
}

func createLLMProvider(ctx context.Context) (core.LLMProvider, error) {
	if config.LLM.Provider != noneProvider && config.LLM.Provider != "" {
		provider, err := llm.NewProvider(&config.LLM, logger.Named("llm"))
		if err != nil {
			return nil, fmt.Errorf("failed to create LLM provider: %w", err)
		}

		// One cheap call now, so that a provider the bot cannot reach says so
		// here rather than as six separate graceful degradations later. It does
		// not stop startup: a blip at boot is no reason to keep the room silent.
		provider.Probe(ctx)

		return provider, nil
	}
	return nil, nil
}

func runServices(ctx context.Context, svcs *services) error {
	g, gCtx := errgroup.WithContext(ctx)

	// The web server is deliberately not stopped by gCtx. It outlives the
	// shutdown signal just long enough for the goodbye to reach open browsers:
	// stopping it first closes every socket, and the room's last message
	// became the one message it never delivered.
	httpCtx, stopHTTP := context.WithCancel(context.WithoutCancel(ctx))
	defer stopHTTP()

	g.Go(func() error {
		return svcs.httpServer.Start(httpCtx)
	})

	g.Go(func() error {
		// The room is up and serving the login callback by now; requests are
		// only taken once the bot can actually reach Spotify.
		if err := svcs.authenticateSpotify(gCtx); err != nil {
			if gCtx.Err() != nil {
				// Shut down before anyone logged in, which is not a failure.
				return nil //nolint:nilerr // the error is just the shutdown itself
			}

			return err
		}

		return svcs.dispatcher.Start(gCtx)
	})

	g.Go(func() error {
		<-gCtx.Done()

		svcs.sayGoodbye(ctx)
		stopHTTP()

		return nil
	})

	logger.Info("DJAlgoRhythm started successfully",
		zap.String("http_addr", fmt.Sprintf("%s:%d", config.Server.Host, config.Server.Port)))

	if err := g.Wait(); err != nil {
		logger.Error("DJAlgoRhythm stopped with error", zap.Error(err))

		return err
	}

	logger.Info("DJAlgoRhythm stopped gracefully")

	return nil
}

// authenticateSpotify logs the bot into Spotify, waiting for the owner to
// authorize in a browser when there is no usable saved token. It waits as long
// as it takes: an appliance may sit at this step until someone walks up to it.
func (s *services) authenticateSpotify(ctx context.Context) error {
	err := s.spotify.UseSavedToken(ctx)
	if err == nil {
		return nil
	}

	logger.Info("Spotify login required", zap.Error(err))

	authURL := s.spotify.AuthURL()
	printSpotifyLoginPrompt(authURL, config.Spotify.RedirectURL)
	s.spotifyLogin(authURL)

	if err := s.spotify.AwaitAuthorization(ctx, s.spotify.CallbackNeedsOwnListener(config.Server.Port)); err != nil {
		return fmt.Errorf("failed to authenticate with Spotify: %w", err)
	}

	s.spotifyLogin("")

	return nil
}

// printSpotifyLoginPrompt shows the consent URL on the terminal, for whoever
// runs the bot without opening the chat as admin.
func printSpotifyLoginPrompt(authURL, redirectURL string) {
	fmt.Printf("\n🔐 Spotify Authorization Required\n")
	fmt.Printf("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	fmt.Printf("Open this URL in a browser, or use the button in the chat as admin:\n\n")
	fmt.Printf("  %s\n\n", authURL)
	fmt.Printf("Spotify will redirect to %s\n", redirectURL)
	fmt.Printf("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n\n")
}

// sayGoodbye posts the shutdown message and waits for it to go out.
//
// Both halves matter. Sending is asynchronous, so a process that sends and
// exits says goodbye to nobody; and the wait is bounded, because a browser
// that has wandered off must not hold the shutdown open.
func (s *services) sayGoodbye(ctx context.Context) {
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownGracePeriod)
	defer cancel()

	if err := s.dispatcher.Stop(shutdownCtx); err != nil {
		logger.Debug("Failed to stop dispatcher gracefully", zap.Error(err))
	}

	waiter, ok := s.frontend.(interface {
		WaitForDelivery(ctx context.Context, within time.Duration)
	})
	if !ok {
		return
	}

	waiter.WaitForDelivery(shutdownCtx, gracefulShutdownDelay*time.Second)
}

func validateConfig() error {
	// The web chat needs no credentials; it mints its own invite tokens.
	if err := validateSpotifyConfig(); err != nil {
		return err
	}

	if err := validateLLMConfig(); err != nil {
		return err
	}

	return nil
}

func validateSpotifyConfig() error {
	if config.Spotify.ClientID == "" {
		return errors.New("spotify client ID is required")
	}

	if config.Spotify.ClientSecret == "" {
		return errors.New("spotify client secret is required")
	}

	if config.Spotify.PlaylistID == "" {
		return errors.New("spotify playlist ID is required")
	}

	return nil
}

func validateLLMConfig() error {
	// AI provider is now required
	if config.LLM.Provider == "" || config.LLM.Provider == noneProvider {
		return errors.New("AI provider is required - please configure one of: openai, anthropic, ollama")
	}

	// Validate supported providers
	validProviders := []string{core.ProviderOpenAI, core.ProviderAnthropic, ollamaProvider}
	isValid := false
	for _, provider := range validProviders {
		if config.LLM.Provider == provider {
			isValid = true
			break
		}
	}
	if !isValid {
		return fmt.Errorf("unsupported AI provider '%s' - supported providers: %s",
			config.LLM.Provider, strings.Join(validProviders, ", "))
	}

	// A key is required for the cloud providers. Resolved through KeyFor rather
	// than read off the shared field, so that a provider-specific key satisfies
	// this check exactly when it is the one the client will send.
	if config.LLM.KeyFor(config.LLM.Provider) == "" && config.LLM.Provider != ollamaProvider {
		return fmt.Errorf("API key is required for %s provider", config.LLM.Provider)
	}

	return nil
}

func generateEnvExample(cmd *cobra.Command) error {
	fmt.Println("Generating .env.example file from current configuration...")

	content := generateEnvExampleContent(cmd)

	if err := os.WriteFile(".env.example", []byte(content), envExampleFilePermissions); err != nil {
		return fmt.Errorf("failed to write .env.example: %w", err)
	}

	fmt.Println("✅ Successfully generated .env.example file")
	return nil
}

func generateEnvExampleContent(cmd *cobra.Command) string {
	var content strings.Builder

	// Header
	content.WriteString("## =============================================================================\n")
	content.WriteString("## DJAlgoRhythm Configuration\n")
	content.WriteString("## =============================================================================\n")
	content.WriteString("#\n")
	content.WriteString("## Copy this file to .env and update with your values\n")
	content.WriteString("## All environment variables have CLI flag equivalents (use --help to see them)\n")
	content.WriteString("#\n")
	content.WriteString("## Format: DJALGORHYTHM_<SECTION>_<SETTING>=value\n")
	content.WriteString("## CLI equivalent: --<section>-<setting>\n")
	content.WriteString("#\n")
	content.WriteString("## =============================================================================\n")
	content.WriteString("## CHAT CONFIGURATION - Required\n")
	content.WriteString("## =============================================================================\n\n")

	// Generate sections
	generateChatSection(&content, cmd)
	generateSpotifySection(&content, cmd)
	generateLLMSection(&content, cmd)
	generateAppSection(&content, cmd)
	generateServerSection(&content, cmd)
	generateLoggingSection(&content, cmd)
	generateQuickSetupGuide(&content)

	return content.String()
}

func flagToEnvVar(flagName string) string {
	return "DJALGORHYTHM_" + strings.ToUpper(strings.ReplaceAll(flagName, "-", "_"))
}

func getDefaultValueString(cmd *cobra.Command, flagName string) string {
	if f := cmd.PersistentFlags().Lookup(flagName); f != nil {
		return f.DefValue
	}
	return ""
}

func generateChatSection(content *strings.Builder, cmd *cobra.Command) {
	generateWebchatSection(content, cmd)
	generateApprovalSection(content, cmd)
}

func generateWebchatSection(content *strings.Builder, cmd *cobra.Command) {
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Built-in Web Chat (used when chat-frontend=webchat)\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --public-url, --webchat-history-size, --webchat-session-secret,\n")
	content.WriteString("##      --webchat-open-join, --webchat-invite-file, --webchat-devices-socket,\n")
	content.WriteString("##      --wifi-ssid, --wifi-psk, --lyrics, --private-messages,\n")
	content.WriteString("##      --social-playlist, --playback-state-file\n")

	content.WriteString("## Base URL that guests reach this server on; embedded in the invite QR code.\n")
	content.WriteString("## Leave empty to auto-detect the LAN address. Set this when behind a proxy.\n")
	fmt.Fprintf(content, "%s=\n", flagToEnvVar("public-url"))

	historyDefault := getDefaultValueString(cmd, "webchat-history-size")

	fmt.Fprintf(content, "## Recent messages replayed to a joining client (default: %s)\n", historyDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("webchat-history-size"), historyDefault)
	content.WriteString("## Secret signing identity cookies. Empty means a new random secret each\n")
	content.WriteString("## run, which signs everyone out on restart. Set it to keep sessions.\n")
	fmt.Fprintf(content, "%s=\n", flagToEnvVar("webchat-session-secret"))
	content.WriteString("## Let anyone opening /join without a token in as a guest. Meant for a\n")
	content.WriteString("## closed network such as the appliance's captive portal (default: false)\n")
	fmt.Fprintf(content, "%s=false\n", flagToEnvVar("webchat-open-join"))
	content.WriteString("## File the guest and admin links are written to as JSON at startup, for a\n")
	content.WriteString("## local kiosk browser. It holds the admin token. Empty writes nothing.\n")
	fmt.Fprintf(content, "%s=\n", flagToEnvVar("webchat-invite-file"))
	content.WriteString("## Unix socket of the appliance's network helper (djalgorhythm-netd). When set,\n")
	content.WriteString("## admins get a Devices panel to give WiFi devices internet. Appliance only.\n")
	fmt.Fprintf(content, "%s=\n", flagToEnvVar("webchat-devices-socket"))
	content.WriteString("## Party WiFi shown as a join QR code on /chat/screen. Everyone in the room\n")
	content.WriteString("## can read the password. The appliance's access point uses the same two.\n")
	fmt.Fprintf(content, "%s=\n", flagToEnvVar("wifi-ssid"))
	fmt.Fprintf(content, "%s=\n", flagToEnvVar("wifi-psk"))
	generateWebchatSettings(content)
	content.WriteString("## File the Spotify app's own playback position is written to, for lyrics in\n")
	content.WriteString("## time. Empty uses the Web API's, which is coarser. Appliance only.\n")
	fmt.Fprintf(content, "%s=\n", flagToEnvVar("playback-state-file"))

	nowPlayingDefault := getDefaultValueString(cmd, "now-playing-interval-secs")

	content.WriteString("## CLI: --now-playing-interval-secs\n")
	fmt.Fprintf(content, "## How often the now-playing bar refreshes, in seconds (default: %s)\n", nowPlayingDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("now-playing-interval-secs"), nowPlayingDefault)
	content.WriteString("\n")
}

// generateWebchatSettings writes the web chat's live settings' starting
// values, apart from generateWebchatSection to keep each short.
func generateWebchatSettings(content *strings.Builder) {
	content.WriteString("## Languages the /chat/screen big screen rotates through, comma-separated, e.g.\n")
	content.WriteString("## de-ch,fr,en. Empty: all of them. The starting set: admins can change it in\n")
	content.WriteString("## the chat's Settings panel.\n")
	fmt.Fprintf(content, "%s=\n", flagToEnvVar("screen-languages"))
	content.WriteString("## Time-synced lyrics on /chat/screen, looked up on lrclib.net (each playing\n")
	content.WriteString("## track's artist, title, album and duration are sent there). The starting\n")
	content.WriteString("## value: admins can switch lyrics in the chat's Settings panel. Default: true\n")
	fmt.Fprintf(content, "%s=true\n", flagToEnvVar("lyrics"))
	content.WriteString("## Let guests send each other private messages in the chat. Admins never read\n")
	content.WriteString("## them and can switch them off in the Settings panel. Default: true\n")
	fmt.Fprintf(content, "%s=true\n", flagToEnvVar("private-messages"))
	content.WriteString("## Let guests chat, request songs and vote. Off, the DJ plays on its own: guests\n")
	content.WriteString("## only read along, only admins chat, and the big screen shows just the music.\n")
	content.WriteString("## Admins can switch it in the Settings panel. Default: true\n")
	fmt.Fprintf(content, "%s=true\n", flagToEnvVar("social-playlist"))
	content.WriteString("## Show the /chat/screen big screen. Off, it is black: nothing on it at all.\n")
	content.WriteString("## Admins can switch it in the Settings panel. Default: true\n")
	fmt.Fprintf(content, "%s=true\n", flagToEnvVar("big-screen"))
	content.WriteString("## Draw the music-reactive background on the big screen. Off, it stays plain\n")
	content.WriteString("## dark behind the rest. Admins can switch it in the Settings panel. Default: true\n")
	fmt.Fprintf(content, "%s=true\n", flagToEnvVar("visuals"))
}

func generateApprovalSection(content *strings.Builder, cmd *cobra.Command) {
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Admin and Community Approval (applies to every frontend)\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --admin-approval, --admin-needs-approval, --community-approval\n")
	content.WriteString("## Admin approval and community approval are starting values: admins can\n")
	content.WriteString("## change both in the chat's Settings panel until the next restart.\n")

	adminDefault := getDefaultValueString(cmd, "admin-needs-approval")
	communityDefault := getDefaultValueString(cmd, "community-approval")

	content.WriteString("## Require admin approval for all songs (default: false)\n")
	fmt.Fprintf(content, "%s=false\n", flagToEnvVar("admin-approval"))
	fmt.Fprintf(content, "## Require approval even from admins - for testing (default: %s)\n", adminDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("admin-needs-approval"), adminDefault)
	fmt.Fprintf(content, "## 👍 reactions to bypass admin approval, 0=disabled (default: %s)\n", communityDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("community-approval"), communityDefault)
	content.WriteString("\n")
}

func generateSpotifySection(content *strings.Builder, _ *cobra.Command) {
	content.WriteString("## =============================================================================\n")
	content.WriteString("## SPOTIFY CONFIGURATION - Required\n")
	content.WriteString("## =============================================================================\n")
	content.WriteString("## Get these from https://developer.spotify.com/dashboard\n")
	content.WriteString("## CLI: --spotify-client-id, --spotify-client-secret, --spotify-playlist-id\n")
	content.WriteString("\n")

	content.WriteString("## Spotify app client ID\n")
	fmt.Fprintf(content, "%s=your_spotify_client_id_here\n", flagToEnvVar("spotify-client-id"))
	content.WriteString("## Spotify app client secret\n")
	fmt.Fprintf(content, "%s=your_spotify_client_secret_here\n", flagToEnvVar("spotify-client-secret"))
	content.WriteString("## Target playlist ID (from Spotify URL)\n")
	fmt.Fprintf(content, "%s=your_target_playlist_id_here\n", flagToEnvVar("spotify-playlist-id"))
	content.WriteString("## OAuth callback URL (default: auto-generated)\n")
	fmt.Fprintf(content, "%s=http://127.0.0.1:8080/callback\n", flagToEnvVar("spotify-redirect-url"))
	content.WriteString("## OAuth server bind address (default: same as server-host, use 0.0.0.0 in containers)\n")
	fmt.Fprintf(content, "# %s=0.0.0.0\n", flagToEnvVar("spotify-oauth-bind-host"))
	content.WriteString("## Token storage path (default: ./spotify_token.json)\n")
	fmt.Fprintf(content, "%s=./spotify_token.json\n", flagToEnvVar("spotify-token-path"))
	content.WriteString("\n")
}

func generateLLMSection(content *strings.Builder, _ *cobra.Command) {
	content.WriteString("## =============================================================================\n")
	content.WriteString("## AI/LLM CONFIGURATION - Required for song disambiguation\n")
	content.WriteString("## =============================================================================\n")
	content.WriteString("\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## LLM Provider Selection\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --llm-provider, --llm-api-key, --llm-model\n")
	content.WriteString("## Provider: openai, anthropic, ollama (REQUIRED)\n")
	fmt.Fprintf(content, "%s=openai\n", flagToEnvVar("llm-provider"))
	content.WriteString("\n")
	content.WriteString("## API key for whichever provider has no key of its own set below.\n")
	content.WriteString("## Setting just this one is enough if you only ever use one provider.\n")
	fmt.Fprintf(content, "# %s=sk-...\n", flagToEnvVar("llm-api-key"))
	content.WriteString("\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## OpenAI Configuration\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Uncomment these lines and set DJALGORHYTHM_LLM_PROVIDER=openai\n")
	content.WriteString("## OpenAI API key. Takes precedence over the shared key above, so both\n")
	content.WriteString("## providers can stay configured and switching is a one-word change.\n")
	fmt.Fprintf(content, "# %s=sk-...\n", flagToEnvVar("llm-openai-api-key"))
	content.WriteString("## Model name (leave unset for the provider's default: gpt-6-luna for OpenAI,\n")
	content.WriteString("## claude-haiku-5-5 for Anthropic; both cost-effective)\n")
	fmt.Fprintf(content, "# %s=gpt-6-luna\n", flagToEnvVar("llm-model"))
	content.WriteString("\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Anthropic Configuration\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Uncomment these lines and set DJALGORHYTHM_LLM_PROVIDER=anthropic\n")
	content.WriteString("## Anthropic API key. Takes precedence over the shared key above.\n")
	fmt.Fprintf(content, "# %s=sk-ant-...\n", flagToEnvVar("llm-anthropic-api-key"))
	content.WriteString("## Model name (leave unset for claude-haiku-5-5, which is what Anthropic\n")
	content.WriteString("## recommends for classification and extraction, and the cheapest of them)\n")
	fmt.Fprintf(content, "# %s=claude-haiku-5-5\n", flagToEnvVar("llm-model"))
	content.WriteString("\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Ollama Configuration (Local/Self-hosted)\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Uncomment these lines and set DJALGORHYTHM_LLM_PROVIDER=ollama\n")
	content.WriteString("## Ollama server URL (default: http://localhost:11434)\n")
	fmt.Fprintf(content, "# %s=http://localhost:11434\n", flagToEnvVar("llm-base-url"))
	content.WriteString("## Model name (must be installed in Ollama)\n")
	fmt.Fprintf(content, "# %s=llama3.2\n", flagToEnvVar("llm-model"))
	content.WriteString("\n")
}

func generateAppSection(content *strings.Builder, cmd *cobra.Command) {
	content.WriteString("## =============================================================================\n")
	content.WriteString("## APPLICATION SETTINGS\n")
	content.WriteString("## =============================================================================\n")
	content.WriteString("\n")
	generateAppLocalizationSection(content, cmd)
	generateAppTimeoutsSection(content, cmd)
	generateAppQueueSection(content, cmd)
	generateAppShadowQueueSection(content, cmd)
	generateAppFloodPreventionSection(content, cmd)
}

func generateAppLocalizationSection(content *strings.Builder, cmd *cobra.Command) {
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Localization\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --language\n")

	langDefault := getDefaultValueString(cmd, "language")
	supportedLangs := strings.Join(i18n.GetSupportedLanguages(), ", ")

	content.WriteString("## Each guest reads the room in their own language, picked from their browser\n")
	content.WriteString("## and changeable in the interface. This is only the fallback for a browser\n")
	fmt.Fprintf(content, "## that asks for none of: %s (default: %s)\n", supportedLangs, langDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("language"), langDefault)
	content.WriteString("\n")
}

func generateAppTimeoutsSection(content *strings.Builder, cmd *cobra.Command) {
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Timeouts and Retries (all values in seconds)\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --confirm-timeout-secs, --confirm-admin-timeout-secs, etc.\n")

	confirmDefault := getDefaultValueString(cmd, "confirm-timeout-secs")
	confirmAdminDefault := getDefaultValueString(cmd, "confirm-admin-timeout-secs")
	queueApprovalDefault := getDefaultValueString(cmd, "queue-track-approval-timeout-secs")
	maxReplacementsDefault := getDefaultValueString(cmd, "max-queue-track-replacements")

	fmt.Fprintf(content, "## User confirmation timeout (default: %s)\n", confirmDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("confirm-timeout-secs"), confirmDefault)
	fmt.Fprintf(content, "## Admin confirmation timeout (default: %s)\n", confirmAdminDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("confirm-admin-timeout-secs"), confirmAdminDefault)
	fmt.Fprintf(content, "## Queue track approval timeout (default: %s)\n", queueApprovalDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("queue-track-approval-timeout-secs"), queueApprovalDefault)
	fmt.Fprintf(content, "## Max replacement attempts before auto-accept (default: %s)\n", maxReplacementsDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("max-queue-track-replacements"), maxReplacementsDefault)
	content.WriteString("\n")
}

func generateAppQueueSection(content *strings.Builder, cmd *cobra.Command) {
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Queue Management - Ensures continuous playback\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --queue-ahead-duration-secs, --queue-push-lead-secs, --queue-check-interval-secs,\n")
	content.WriteString("##      --queue-db\n")

	queueAheadDefault := getDefaultValueString(cmd, "queue-ahead-duration-secs")
	queuePushLeadDefault := getDefaultValueString(cmd, "queue-push-lead-secs")
	queueCheckDefault := getDefaultValueString(cmd, "queue-check-interval-secs")

	fmt.Fprintf(content, "## How far ahead to line up the next song, which is the window an\n")
	fmt.Fprintf(content, "## auto-queued song has to be approved in (default: %s)\n", queueAheadDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("queue-ahead-duration-secs"), queueAheadDefault)
	fmt.Fprintf(content, "## How long before the current song ends the next one is handed to\n")
	fmt.Fprintf(content, "## Spotify. Later keeps it votable for longer; too late and Spotify\n")
	fmt.Fprintf(content, "## plays its own pick instead (default: %s)\n", queuePushLeadDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("queue-push-lead-secs"), queuePushLeadDefault)
	fmt.Fprintf(content, "## How often to check queue status (default: %s)\n", queueCheckDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("queue-check-interval-secs"), queueCheckDefault)
	content.WriteString("## Warning timeout for queue sync issues (default: 30)\n")
	fmt.Fprintf(content, "%s=30\n", flagToEnvVar("queue-sync-warning-timeout-minutes"))
	content.WriteString("## SQLite file the waiting requests (order, votes, who asked) are saved to\n")
	content.WriteString("## after every change and restored from at startup. Empty keeps them in\n")
	content.WriteString("## memory only, and a restart loses them. The same file keeps the taste\n")
	content.WriteString("## map, the chat's names, the room settings and who was made an admin,\n")
	content.WriteString("## so nobody has to set them up again after a reboot.\n")
	fmt.Fprintf(content, "%s=\n", flagToEnvVar("queue-db"))
	content.WriteString("\n")
}

func generateAppShadowQueueSection(content *strings.Builder, cmd *cobra.Command) {
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Shadow Queue - Maintains reliable queue state tracking\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --shadow-queue-maintenance-interval-mins, --shadow-queue-max-age-mins\n")

	shadowMaintenanceDefault := getDefaultValueString(cmd, "shadow-queue-maintenance-interval-mins")
	shadowMaxAgeDefault := getDefaultValueString(cmd, "shadow-queue-max-age-mins")

	fmt.Fprintf(content, "## Maintenance interval in seconds (CLI uses minutes!) (default: from %s mins)\n",
		shadowMaintenanceDefault)
	fmt.Fprintf(content, "%s=30\n", flagToEnvVar("shadow-queue-maintenance-interval-secs"))
	content.WriteString("## How long a track handed to Spotify may sit unreconciled before we assume\n")
	content.WriteString("## it slipped past us and allow another to be queued. Also the longest the\n")
	fmt.Fprintf(content, "## room can be left to Spotify's own autoplay if that happens (default: %s)\n",
		shadowMaxAgeDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("shadow-queue-max-age-mins"), shadowMaxAgeDefault)

	committedMaxAgeDefault := getDefaultValueString(cmd, "committed-track-max-age-hours")

	content.WriteString("## How long after a song played a guest may not ask for it again, in hours\n")
	content.WriteString("## (fractions allowed). Admins need not wait; the autodj never replays the\n")
	fmt.Fprintf(content, "## playlist either way (default: %s)\n", committedMaxAgeDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("committed-track-max-age-hours"), committedMaxAgeDefault)

	content.WriteString("\n")
}

func generateAppFloodPreventionSection(content *strings.Builder, cmd *cobra.Command) {
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Flood Prevention - Anti-spam protection\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --flood-limit-per-minute\n")

	floodDefault := getDefaultValueString(cmd, "flood-limit-per-minute")

	fmt.Fprintf(content, "## Max messages per user per minute, a starting value admins can change in\n")
	fmt.Fprintf(content, "## the chat's Settings panel (default: %s)\n", floodDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("flood-limit-per-minute"), floodDefault)
	content.WriteString("\n")

	content.WriteString("## CLI: --mood\n")
	fmt.Fprintf(content, "## The room's starting mood: %s.\n", moodNames())
	content.WriteString("## It steers the AI DJ's picks and the big screen's looks; admins can change\n")
	content.WriteString("## it in the chat's Settings panel\n")
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("mood"), getDefaultValueString(cmd, "mood"))
	content.WriteString("\n")

	content.WriteString("## CLI: --song-quiz\n")
	content.WriteString("## Start with the song quiz on: the AI DJ plays songs without showing them and\n")
	content.WriteString("## the room guesses title, artist and year in the chat. Admins can switch it in\n")
	content.WriteString("## the chat's Mood panel. Default: false\n")
	fmt.Fprintf(content, "%s=false\n", flagToEnvVar("song-quiz"))
	content.WriteString("\n")
}

// moodNames lists the moods for the help text.
func moodNames() string {
	names := make([]string, 0, len(core.Moods))
	for _, mood := range core.Moods {
		names = append(names, string(mood))
	}

	return strings.Join(names, ", ")
}

func generateServerSection(content *strings.Builder, cmd *cobra.Command) {
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## HTTP Server Configuration\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --server-host, --server-port\n")

	hostDefault := getDefaultValueString(cmd, "server-host")
	portDefault := getDefaultValueString(cmd, "server-port")

	fmt.Fprintf(content, "## Server bind address (default: %s)\n", hostDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("server-host"), "127.0.0.1")
	fmt.Fprintf(content, "## Server port (default: %s)\n", portDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("server-port"), portDefault)
	content.WriteString("\n")
}

func generateLoggingSection(content *strings.Builder, cmd *cobra.Command) {
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Logging Configuration\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --log-level\n")

	logDefault := getDefaultValueString(cmd, "log-level")

	fmt.Fprintf(content, "## Log level: debug, info, warn, error (default: %s)\n", logDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("log-level"), logDefault)
	content.WriteString("## Log format: json, text (default: text)\n")
	fmt.Fprintf(content, "%s=text\n", flagToEnvVar("log-format"))
	content.WriteString("\n")
}

func generateQuickSetupGuide(content *strings.Builder) {
	generateSetupGuideHeader(content)
	generateSetupSteps(content)
	generateApplianceGuide(content)
	generateTroubleshootingSection(content)
}

// guideRule frames a section heading of the appliance guide.
const guideRule = "## ============================================================================="

// applianceGuide explains the parts of this file the appliance reads, one
// line per entry.
var applianceGuide = []string{
	guideRule,
	"## APPLIANCE (NixOS USB stick for an Intel NUC, see README \"Appliance\")",
	guideRule,
	"",
	"## `build-appliance --env .env --device /dev/sdX [--installer]` seals this file into",
	"## the stick's encrypted root (it asks for the disk password, which every boot asks",
	"## for again, on a US keyboard layout). Change it later by rebuilding, or over SSH in",
	"## /var/lib/djalgorhythm-secrets/djalgorhythm.env.",
	"## The appliance needs, beyond Spotify and the LLM:",
	"##   DJALGORHYTHM_WIFI_SSID  the party WiFi's name (at most 32 bytes)",
	"##   DJALGORHYTHM_WIFI_PSK   its WPA2 password (8 to 63 characters)",
	"## Optional, for remote access:",
	"##   DJALGORHYTHM_SSH_AUTHORIZED_KEYS  public keys allowed to log in as root over",
	"##                                     SSH, separated by \";\". Without it there is no",
	"##                                     SSH server. Never reachable from the party WiFi.",
	"##   DJALGORHYTHM_TAILSCALE_AUTHKEY    a Tailscale auth key: the box joins that tailnet on",
	"##                                     its own. Without it, click Tailscale in the box's",
	"##                                     panel and scan the code; whoever approves it adds the",
	"##                                     box to their tailnet. Either way the tailnet gets the",
	"##                                     chat on http://djalgorhythm.<tailnet>.ts.net and root",
	"##                                     over Tailscale SSH (allow \"root\" in its SSH policy).",
	"## The box sets the server address, public URL, open join, invite file, token",
	"## path and redirect URL itself; values for those here are overridden or unused.",
	"## Register http://127.0.0.1:8080/callback as the redirect URI of your Spotify app,",
	"## and do the Spotify login on the box (the Connect Spotify button on its screen).",
	"## Plain KEY=value lines only: systemd reads this file, and `export` is not allowed.",
	"",
}

// generateApplianceGuide writes applianceGuide.
func generateApplianceGuide(content *strings.Builder) {
	for _, line := range applianceGuide {
		content.WriteString(line + "\n")
	}
}

func generateSetupGuideHeader(content *strings.Builder) {
	content.WriteString("## =============================================================================\n")
	content.WriteString("## QUICK SETUP GUIDE\n")
	content.WriteString("## =============================================================================\n")
	content.WriteString("\n")
}

func generateSetupSteps(content *strings.Builder) {
	content.WriteString("## 1. WEB CHAT SETUP:\n")
	content.WriteString("##    - Nothing to register: the room is served by this app itself\n")
	content.WriteString("##    - Set DJALGORHYTHM_SERVER_HOST=0.0.0.0 so phones on the network can reach it\n")
	content.WriteString("##    - Two invite links are printed at startup; share the guest one, keep the admin one\n")
	content.WriteString("##    - Set DJALGORHYTHM_PUBLIC_URL if the auto-detected address is wrong\n")
	content.WriteString("##    - Optional: Enable admin approval by setting DJALGORHYTHM_ADMIN_APPROVAL=true\n")
	content.WriteString("##    - Optional: Set DJALGORHYTHM_WEBCHAT_SESSION_SECRET to keep guests signed in across restarts\n")
	content.WriteString("\n")
	content.WriteString("## 2. SPOTIFY SETUP (Required):\n")
	content.WriteString("##    - Go to https://developer.spotify.com/dashboard\n")
	content.WriteString("##    - Create new app with name \"DJAlgoRhythm\"\n")
	content.WriteString("##    - Add redirect URI: http://127.0.0.1:8080/callback\n")
	content.WriteString("##    - Copy Client ID and Secret to config above\n")
	content.WriteString("##    - Get target playlist ID from Spotify URL (the part after /playlist/)\n")
	content.WriteString("##    - Make sure playlist is public or owned by the authenticating user\n")
	content.WriteString("\n")
	content.WriteString("## 3. AI SETUP (Required):\n")
	content.WriteString("##    - For OpenAI: Get API key from https://platform.openai.com/api-keys\n")
	content.WriteString("##    - For Anthropic: Get API key from https://console.anthropic.com/\n")
	content.WriteString("##    - For Ollama: Install locally and run `ollama pull llama3.2`\n")
	content.WriteString("##    - Set provider and credentials above\n")
	content.WriteString("\n")
	content.WriteString("## 4. TEST CONFIGURATION:\n")
	content.WriteString("##    go run ./cmd/djalgorhythm --help                        # See all CLI options\n")
	content.WriteString("##    go run ./cmd/djalgorhythm --log-level=debug            # Run with debug logging\n")
	content.WriteString("##    make build && ./bin/djalgorhythm                       # Build and run\n")
	content.WriteString("\n")
}

func generateTroubleshootingSection(content *strings.Builder) {
	content.WriteString("## =============================================================================\n")
	content.WriteString("## TROUBLESHOOTING\n")
	content.WriteString("## =============================================================================\n")
	content.WriteString("\n")
	content.WriteString("## Issue: \"Nobody can reach the web chat\"\n")
	content.WriteString("## - Check DJALGORHYTHM_SERVER_HOST is 0.0.0.0, not 127.0.0.1\n")
	content.WriteString("## - Check the invite link host is reachable from a phone, and set\n")
	content.WriteString("##   DJALGORHYTHM_PUBLIC_URL explicitly behind a proxy or tunnel\n")
	content.WriteString("\n")
	content.WriteString("## Issue: \"Spotify authentication fails\"\n")
	content.WriteString("## - Verify redirect URL in Spotify app matches DJALGORHYTHM_SPOTIFY_REDIRECT_URL\n")
	content.WriteString("## - Check client ID and secret are correct\n")
	content.WriteString("## - Ensure playlist exists and is accessible\n")
	content.WriteString("\n")
	content.WriteString("## Issue: \"LLM not working\"\n")
	content.WriteString("## - Check API key is valid for chosen provider\n")
	content.WriteString("## - For Ollama: ensure model is pulled with `ollama pull <model>`\n")
	content.WriteString("## - Check rate limits and quotas for paid providers\n")
	content.WriteString("\n")
	content.WriteString("## Issue: \"Songs not being added\"\n")
	content.WriteString("## - Check playlist permissions (must be public or owned by auth user)\n")
	content.WriteString("## - Verify Spotify Premium account (required for queue manipulation)\n")
	content.WriteString("## - Check logs with DJALGORHYTHM_LOG_LEVEL=debug\n")
}

// screenLanguages reads --screen-languages: canonical codes in menu order,
// plus the entries it did not recognize. Each value is split on commas as
// well, because viper hands an environment variable over as one string;
// nothing at all means every language, which the dispatcher fills in.
func screenLanguages(values []string) (languages, unknown []string) {
	var codes []string

	for _, value := range values {
		for _, code := range strings.Split(value, ",") {
			if code = strings.TrimSpace(code); code != "" {
				codes = append(codes, code)
			}
		}
	}

	return core.ScreenLanguagesFrom(codes)
}
