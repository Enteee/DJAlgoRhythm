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
	"djalgorhythm/internal/chat/telegram"
	"djalgorhythm/internal/chat/webchat"
	"djalgorhythm/internal/core"
	httpserver "djalgorhythm/internal/http"
	"djalgorhythm/internal/i18n"
	"djalgorhythm/internal/llm"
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
	defaultShadowQueueMaxAgeHours         = 2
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
	Long: `DJAlgoRhythm is an AI-powered music bot service that listens to chat messages (Telegram)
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
	rootCmd.PersistentFlags().String("chat-frontend", core.FrontendWebchat,
		fmt.Sprintf("Chat frontend to run (%s, %s)", core.FrontendWebchat, core.FrontendTelegram))
	rootCmd.PersistentFlags().String("public-url", "",
		"Externally reachable base URL for web chat invite links (defaults to the LAN address)")
	rootCmd.PersistentFlags().Int("webchat-history-size", core.DefaultWebchatHistoryLimit,
		"Number of recent web chat messages replayed to joining clients")
	rootCmd.PersistentFlags().String("webchat-session-secret", "",
		"Secret signing web chat identity cookies (random each run when empty)")
	rootCmd.PersistentFlags().String("telegram-bot-token", "", "Telegram bot token")
	rootCmd.PersistentFlags().Int64("telegram-group-id", 0, "Telegram group ID")
	rootCmd.PersistentFlags().String("spotify-client-id", "", "Spotify client ID")
	rootCmd.PersistentFlags().String("spotify-client-secret", "", "Spotify client secret")
	rootCmd.PersistentFlags().String("spotify-playlist-id", "", "Spotify playlist ID")
	rootCmd.PersistentFlags().String("spotify-oauth-bind-host", "",
		"Host for OAuth callback server to bind to (defaults to server-host, use 0.0.0.0 in containers)")
	rootCmd.PersistentFlags().String("llm-provider", "", "LLM provider (openai, anthropic, ollama) - REQUIRED")
	rootCmd.PersistentFlags().String("llm-model", "", "LLM model name")
	rootCmd.PersistentFlags().String("llm-api-key", "", "LLM API key")
	rootCmd.PersistentFlags().String("server-host", defaultServerHost, "HTTP server host")
	rootCmd.PersistentFlags().Int("server-port", defaultServerPort, "HTTP server port")
	rootCmd.PersistentFlags().Int("confirm-timeout-secs", defaultConfirmTimeoutSecs, "Confirmation timeout in seconds")
	rootCmd.PersistentFlags().Int("confirm-admin-timeout-secs", defaultAdminConfirmTimeoutSecs,
		"Admin confirmation timeout in seconds")
	rootCmd.PersistentFlags().Int("queue-track-approval-timeout-secs", defaultQueueTrackApprovalTimeoutSecs,
		"Queue track approval timeout in seconds")
	rootCmd.PersistentFlags().Int("max-queue-track-replacements", defaultMaxQueueTrackReplacements,
		"Maximum queue track replacement attempts before auto-accepting")
	rootCmd.PersistentFlags().Bool("admin-needs-approval", false, "Require approval even for admins (for testing)")
	rootCmd.PersistentFlags().Int("community-approval", 0,
		"Number of 👍 reactions needed to bypass admin approval (0 disables feature)")
	rootCmd.PersistentFlags().Int("queue-ahead-duration-secs", defaultQueueAheadDurationSecs,
		"How far ahead to line up music, which is the window an auto-queued song has to be approved in, in seconds")
	rootCmd.PersistentFlags().Int("queue-push-lead-secs", defaultQueuePushLeadSecs,
		"How long before the current song ends the next one is handed to Spotify, in seconds")
	rootCmd.PersistentFlags().Int("queue-check-interval-secs", defaultQueueCheckIntervalSecs,
		"Queue check interval in seconds")
	rootCmd.PersistentFlags().Int("shadow-queue-maintenance-interval-mins", defaultShadowQueueMaintenanceInterval,
		"Shadow queue maintenance interval in minutes")
	rootCmd.PersistentFlags().Int("shadow-queue-max-age-hours", defaultShadowQueueMaxAgeHours,
		"Maximum age of shadow queue items in hours")
	supportedLangs := strings.Join(i18n.GetSupportedLanguages(), ", ")
	rootCmd.PersistentFlags().String("language", i18n.DefaultLanguage,
		fmt.Sprintf("Bot language (%s)", supportedLangs))
	rootCmd.PersistentFlags().Int("flood-limit-per-minute", defaultFloodLimitPerMinute,
		"Maximum messages per user per minute")
	rootCmd.PersistentFlags().Int("now-playing-interval-secs", defaultNowPlayingIntervalSecs,
		"How often to refresh the web chat now-playing display, in seconds")
	rootCmd.PersistentFlags().Bool("generate-env-example", false,
		"Generate .env.example file from current configuration and exit")

	if err := viper.BindPFlags(rootCmd.PersistentFlags()); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to bind flags: %v\n", err)
		os.Exit(1)
	}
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
	cfg.Chat.Frontend = viper.GetString("chat-frontend")
	if cfg.Chat.Frontend == "" {
		cfg.Chat.Frontend = core.FrontendWebchat
	}

	cfg.Chat.AdminApproval = viper.GetBool("admin-approval")
	cfg.Chat.AdminNeedsApproval = viper.GetBool("admin-needs-approval")
	cfg.Chat.CommunityApproval = viper.GetInt("community-approval")

	cfg.Webchat.PublicURL = viper.GetString("public-url")
	cfg.Webchat.HistoryLimit = viper.GetInt("webchat-history-size")
	if cfg.Webchat.HistoryLimit <= 0 {
		cfg.Webchat.HistoryLimit = core.DefaultWebchatHistoryLimit
	}

	cfg.Webchat.SessionSecret = viper.GetString("webchat-session-secret")

	cfg.Telegram.BotToken = viper.GetString("telegram-bot-token")
	cfg.Telegram.GroupID = viper.GetInt64("telegram-group-id")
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
	cfg.App.ShadowQueueMaxAgeHours = viper.GetInt("shadow-queue-max-age-hours")
	if cfg.App.ShadowQueueMaxAgeHours <= 0 {
		fmt.Printf("Warning: Invalid shadow queue max age (%d), using default (%d)\n",
			cfg.App.ShadowQueueMaxAgeHours, core.DefaultShadowQueueMaxAgeHours)
		cfg.App.ShadowQueueMaxAgeHours = core.DefaultShadowQueueMaxAgeHours
	}

	// Language configuration with validation
	cfg.App.Language = viper.GetString("language")
	if cfg.App.Language == "" {
		cfg.App.Language = i18n.DefaultLanguage
	}

	// Validate that the specified language is supported
	supportedLanguages := i18n.GetSupportedLanguages()
	isSupported := false
	for _, lang := range supportedLanguages {
		if cfg.App.Language == lang {
			isSupported = true
			break
		}
	}
	if !isSupported {
		fmt.Fprintf(os.Stderr, "Warning: Unsupported language '%s', falling back to '%s'. Supported languages: %s\n",
			cfg.App.Language, i18n.DefaultLanguage, strings.Join(supportedLanguages, ", "))
		cfg.App.Language = i18n.DefaultLanguage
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

const noneProvider = "none"

// ollamaProvider is the Ollama LLM provider; it is the one provider that needs no API key.
const ollamaProvider = "ollama"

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
	frontend   chat.Frontend
	spotify    *spotify.Client
	llm        core.LLMProvider
	httpServer *httpserver.Server
	dispatcher *core.Dispatcher
	dedup      *store.DedupStore
}

func initializeServices(ctx context.Context) (*services, error) {
	dedup := store.NewDedupStore(defaultDedupStoreCapacity, defaultDedupStoreFalsePositiveRate)

	selected, err := createChatFrontend()
	if err != nil {
		return nil, err
	}

	llmProvider, err := createLLMProvider()
	if err != nil {
		return nil, err
	}

	spotifyClient := spotify.NewClient(&config.Spotify, logger.Named("spotify"), llmProvider)
	if authErr := spotifyClient.Authenticate(ctx); authErr != nil {
		return nil, fmt.Errorf("failed to authenticate with Spotify: %w", authErr)
	}

	// Create music link manager for multi-provider support.
	musicLinkMgr := core.NewMusicLinkManagerAdapter()

	httpServer := httpserver.NewServer(&config.Server, logger.Named("http"), selected.mounts...)
	dispatcher := core.NewDispatcher(config, selected.frontend, spotifyClient, llmProvider, dedup, musicLinkMgr,
		logger.Named("dispatcher"))

	// Only the web chat can display playback, so the poll behind it stays idle
	// for frontends that did not ask for it.
	if selected.nowPlayingTo != nil {
		dispatcher.SetNowPlayingObserver(selected.nowPlayingTo)
	}

	if selected.queueTo != nil {
		dispatcher.SetQueueObserver(selected.queueTo)
	}

	if selected.controlWith != nil {
		selected.controlWith(dispatcher)
	}

	return &services{
		frontend:   selected.frontend,
		spotify:    spotifyClient,
		llm:        llmProvider,
		httpServer: httpServer,
		dispatcher: dispatcher,
		dedup:      dedup,
	}, nil
}

// createChatFrontend builds the configured chat frontend. The web chat also
// returns HTTP mounts, because it is served by the application's own server.
func createChatFrontend() (*chatFrontend, error) {
	switch config.Chat.Frontend {
	case core.FrontendTelegram:
		return &chatFrontend{frontend: createTelegramFrontend()}, nil
	case core.FrontendWebchat:
		return createWebchatFrontend()
	default:
		return nil, fmt.Errorf("unknown chat frontend %q (expected %q or %q)",
			config.Chat.Frontend, core.FrontendWebchat, core.FrontendTelegram)
	}
}

// chatFrontend is the selected frontend together with anything only that
// implementation can offer: HTTP routes to mount, sinks for playback updates,
// and a hook for playback control. All are nil for frontends that do not want
// them.
type chatFrontend struct {
	frontend     chat.Frontend
	mounts       []httpserver.Mount
	nowPlayingTo func(*core.NowPlaying)
	queueTo      func(*core.QueueView)
	// controlWith hands the frontend the dispatcher once it exists, which is how
	// the queue panel's vote, remove and skip buttons reach playback.
	controlWith func(webchat.QueueController)
}

func createTelegramFrontend() chat.Frontend {
	telegramConfig := &telegram.Config{
		BotToken:           config.Telegram.BotToken,
		GroupID:            config.Telegram.GroupID,
		AdminApproval:      config.Chat.AdminApproval,
		AdminNeedsApproval: config.Chat.AdminNeedsApproval,
		CommunityApproval:  config.Chat.CommunityApproval,
		Language:           config.App.Language,
	}
	frontend := telegram.NewFrontend(telegramConfig, logger.Named("telegram"))

	// Pass pointer to core config's GroupID to enable automatic migration sync
	frontend.SetCoreGroupIDPointer(&config.Telegram.GroupID)

	logger.Info("Using Telegram as chat frontend",
		zap.Bool("admin_approval", config.Chat.AdminApproval),
		zap.String("language", config.App.Language))

	return frontend
}

func createWebchatFrontend() (*chatFrontend, error) {
	publicURL := webchat.ResolvePublicURL(config.Webchat.PublicURL, config.Server.Host, config.Server.Port)

	frontend, err := webchat.NewFrontend(&webchat.Config{
		PublicURL:         publicURL,
		HistoryLimit:      config.Webchat.HistoryLimit,
		SessionSecret:     config.Webchat.SessionSecret,
		AdminApproval:     config.Chat.AdminApproval,
		CommunityApproval: config.Chat.CommunityApproval,
		Language:          config.App.Language,
	}, logger.Named("webchat"))
	if err != nil {
		return nil, fmt.Errorf("failed to create web chat frontend: %w", err)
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
		controlWith:  frontend.SetQueueController,
	}, nil
}

func createLLMProvider() (core.LLMProvider, error) {
	if config.LLM.Provider != noneProvider && config.LLM.Provider != "" {
		provider, err := llm.NewProvider(&config.LLM, logger.Named("llm"))
		if err != nil {
			return nil, fmt.Errorf("failed to create LLM provider: %w", err)
		}
		return provider, nil
	}
	return nil, nil
}

func runServices(ctx context.Context, svcs *services) error {
	g, gCtx := errgroup.WithContext(ctx)

	g.Go(func() error {
		return svcs.httpServer.Start(gCtx)
	})

	g.Go(func() error {
		return svcs.dispatcher.Start(gCtx)
	})

	logger.Info("DJAlgoRhythm started successfully",
		zap.String("http_addr", fmt.Sprintf("%s:%d", config.Server.Host, config.Server.Port)))

	if err := g.Wait(); err != nil {
		logger.Error("DJAlgoRhythm stopped with error", zap.Error(err))
		// Still call Stop to send shutdown message
		shutdownCtx, shutdownCancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownGracePeriod)
		defer shutdownCancel()
		if stopErr := svcs.dispatcher.Stop(shutdownCtx); stopErr != nil {
			logger.Debug("Failed to stop dispatcher gracefully", zap.Error(stopErr))
		}
		return err
	}

	// Graceful shutdown - call Stop to send shutdown message
	shutdownCtx, shutdownCancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownGracePeriod)
	defer shutdownCancel()
	if err := svcs.dispatcher.Stop(shutdownCtx); err != nil {
		logger.Debug("Failed to stop dispatcher gracefully", zap.Error(err))
	}

	logger.Info("DJAlgoRhythm stopped gracefully")
	return nil
}

func promptForTelegramGroup() (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeoutSecs*time.Second)
	defer cancel()

	fmt.Println("\n🤖 DJALGORHYTHM_TELEGRAM_GROUP_ID not set. Scanning for available groups...")

	// Create a temporary Telegram frontend to list groups
	telegramConfig := &telegram.Config{
		BotToken:           config.Telegram.BotToken,
		GroupID:            0, // Temporary - we'll set this after selection
		AdminApproval:      config.Chat.AdminApproval,
		AdminNeedsApproval: config.Chat.AdminNeedsApproval,
		CommunityApproval:  config.Chat.CommunityApproval,
		Language:           config.App.Language,
	}

	tempFrontend := telegram.NewFrontend(telegramConfig, logger.Named("telegram-setup"))
	if err := tempFrontend.Start(ctx); err != nil {
		return 0, fmt.Errorf("failed to initialize Telegram bot: %w", err)
	}

	// Wait a moment for the bot to be ready
	time.Sleep(gracefulShutdownDelay * time.Second)

	// List available groups
	groups, err := tempFrontend.ListAvailableGroups(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to list groups: %w", err)
	}

	if len(groups) == 0 {
		return 0, errors.New("no groups found. Please add the bot to a group first and send some messages")
	}

	// Auto-select if only one group (unambiguous - no need to prompt)
	if len(groups) == 1 {
		selectedGroup := groups[0]
		fmt.Printf("\n✅ Auto-selected group: %s (ID: %d)\n", selectedGroup.Title, selectedGroup.ID)
		fmt.Printf("💡 To skip discovery, set: DJALGORHYTHM_TELEGRAM_GROUP_ID=%d\n\n", selectedGroup.ID)
		return selectedGroup.ID, nil
	}

	// Display available groups
	fmt.Println("\n📋 Available groups:")
	for i, group := range groups {
		fmt.Printf("  %d. %s (ID: %d, Type: %s)\n", i+1, group.Title, group.ID, group.Type)
	}

	// Prompt user for selection
	fmt.Printf("\nSelect a group (1-%d): ", len(groups))
	var selection int
	if _, err := fmt.Scanln(&selection); err != nil {
		// EOF or other read error (e.g., no TTY available)
		fmt.Println() // Newline for formatting
		return 0, fmt.Errorf(
			"failed to read selection (stdin not available): %w\n\n"+
				"Multiple groups found. Set DJALGORHYTHM_TELEGRAM_GROUP_ID to one of the group IDs listed above",
			err)
	}

	if selection < 1 || selection > len(groups) {
		return 0, fmt.Errorf("invalid selection: %d (must be between 1 and %d)", selection, len(groups))
	}

	selectedGroup := groups[selection-1]
	fmt.Printf("\n✅ Selected group: %s (ID: %d)\n", selectedGroup.Title, selectedGroup.ID)
	fmt.Printf("💡 To avoid this prompt in the future, set: DJALGORHYTHM_TELEGRAM_GROUP_ID=%d\n\n", selectedGroup.ID)

	return selectedGroup.ID, nil
}

func validateConfig() error {
	if err := validateChatFrontends(); err != nil {
		return err
	}

	if err := validateSpotifyConfig(); err != nil {
		return err
	}

	if err := validateLLMConfig(); err != nil {
		return err
	}

	return nil
}

func validateChatFrontends() error {
	switch config.Chat.Frontend {
	case core.FrontendWebchat:
		// The web chat needs no credentials; it mints its own invite tokens.
		return nil
	case core.FrontendTelegram:
		return validateTelegramConfig()
	default:
		return fmt.Errorf("unknown chat frontend %q (expected %q or %q)",
			config.Chat.Frontend, core.FrontendWebchat, core.FrontendTelegram)
	}
}

func validateTelegramConfig() error {
	if config.Telegram.BotToken == "" {
		return errors.New("telegram bot token is required when --chat-frontend=telegram")
	}

	if config.Telegram.GroupID == 0 {
		// Interactive group selection if group ID not provided
		groupID, err := promptForTelegramGroup()
		if err != nil {
			return fmt.Errorf("failed to select Telegram group: %w", err)
		}

		config.Telegram.GroupID = groupID
		logger.Info("Selected Telegram group interactively", zap.Int64("groupID", groupID))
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
	validProviders := []string{"openai", "anthropic", ollamaProvider}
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

	// API key required for cloud providers
	if config.LLM.APIKey == "" && config.LLM.Provider != ollamaProvider {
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
	generateTelegramSection(&content, cmd)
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
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Chat Frontend\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --chat-frontend\n")

	frontendDefault := getDefaultValueString(cmd, "chat-frontend")

	fmt.Fprintf(content, "## Which chat frontend to run: %s or %s (default: %s)\n",
		core.FrontendWebchat, core.FrontendTelegram, frontendDefault)
	content.WriteString("## NOTE: existing Telegram deployments must set this to 'telegram' explicitly.\n")
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("chat-frontend"), frontendDefault)
	content.WriteString("\n")

	generateWebchatSection(content, cmd)
	generateApprovalSection(content, cmd)
}

func generateWebchatSection(content *strings.Builder, cmd *cobra.Command) {
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Built-in Web Chat (used when chat-frontend=webchat)\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --public-url, --webchat-history-size, --webchat-session-secret\n")

	content.WriteString("## Base URL that guests reach this server on; embedded in the invite QR code.\n")
	content.WriteString("## Leave empty to auto-detect the LAN address. Set this when behind a proxy.\n")
	fmt.Fprintf(content, "%s=\n", flagToEnvVar("public-url"))

	historyDefault := getDefaultValueString(cmd, "webchat-history-size")

	fmt.Fprintf(content, "## Recent messages replayed to a joining client (default: %s)\n", historyDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("webchat-history-size"), historyDefault)
	content.WriteString("## Secret signing identity cookies. Empty means a new random secret each\n")
	content.WriteString("## run, which signs everyone out on restart. Set it to keep sessions.\n")
	fmt.Fprintf(content, "%s=\n", flagToEnvVar("webchat-session-secret"))

	nowPlayingDefault := getDefaultValueString(cmd, "now-playing-interval-secs")

	content.WriteString("## CLI: --now-playing-interval-secs\n")
	fmt.Fprintf(content, "## How often the now-playing bar refreshes, in seconds (default: %s)\n", nowPlayingDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("now-playing-interval-secs"), nowPlayingDefault)
	content.WriteString("\n")
}

func generateApprovalSection(content *strings.Builder, cmd *cobra.Command) {
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Admin and Community Approval (applies to every frontend)\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --admin-needs-approval, --community-approval\n")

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

func generateTelegramSection(content *strings.Builder, _ *cobra.Command) {
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Telegram Bot Setup (used when chat-frontend=telegram)\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --telegram-bot-token, --telegram-group-id\n")

	content.WriteString("## Bot token from @BotFather (required for the Telegram frontend)\n")
	fmt.Fprintf(content, "%s=123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11\n",
		flagToEnvVar("telegram-bot-token"))
	content.WriteString("## Group ID (auto-detected if not set, get from @userinfobot)\n")
	fmt.Fprintf(content, "%s=-100xxxxxxxxxx\n", flagToEnvVar("telegram-group-id"))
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
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## OpenAI Configuration (Recommended for best results)\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Uncomment these lines and set DJALGORHYTHM_LLM_PROVIDER=openai\n")
	content.WriteString("## OpenAI API key\n")
	fmt.Fprintf(content, "# %s=sk-...\n", flagToEnvVar("llm-api-key"))
	content.WriteString("## Model name (gpt-4o-mini is cost-effective)\n")
	fmt.Fprintf(content, "# %s=gpt-4o-mini\n", flagToEnvVar("llm-model"))
	content.WriteString("\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Anthropic Configuration\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Uncomment these lines and set DJALGORHYTHM_LLM_PROVIDER=anthropic\n")
	content.WriteString("## Anthropic API key\n")
	fmt.Fprintf(content, "# %s=sk-ant-...\n", flagToEnvVar("llm-api-key"))
	content.WriteString("## Model name (Haiku is fastest/cheapest)\n")
	fmt.Fprintf(content, "# %s=claude-3-haiku-20240307\n", flagToEnvVar("llm-model"))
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

	fmt.Fprintf(content, "## Bot language: %s (default: %s)\n", supportedLangs, langDefault)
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
	content.WriteString("## CLI: --queue-ahead-duration-secs, --queue-push-lead-secs, --queue-check-interval-secs\n")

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
	content.WriteString("\n")
}

func generateAppShadowQueueSection(content *strings.Builder, cmd *cobra.Command) {
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Shadow Queue - Maintains reliable queue state tracking\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --shadow-queue-maintenance-interval-mins, --shadow-queue-max-age-hours\n")

	shadowMaintenanceDefault := getDefaultValueString(cmd, "shadow-queue-maintenance-interval-mins")
	shadowMaxAgeDefault := getDefaultValueString(cmd, "shadow-queue-max-age-hours")

	fmt.Fprintf(content, "## Maintenance interval in seconds (CLI uses minutes!) (default: from %s mins)\n",
		shadowMaintenanceDefault)
	fmt.Fprintf(content, "%s=30\n", flagToEnvVar("shadow-queue-maintenance-interval-secs"))
	fmt.Fprintf(content, "## Max age of shadow queue items (default: %s)\n", shadowMaxAgeDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("shadow-queue-max-age-hours"), shadowMaxAgeDefault)
	content.WriteString("\n")
}

func generateAppFloodPreventionSection(content *strings.Builder, cmd *cobra.Command) {
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## Flood Prevention - Anti-spam protection\n")
	content.WriteString("## -----------------------------------------------------------------------------\n")
	content.WriteString("## CLI: --flood-limit-per-minute\n")

	floodDefault := getDefaultValueString(cmd, "flood-limit-per-minute")

	fmt.Fprintf(content, "## Max messages per user per minute (default: %s)\n", floodDefault)
	fmt.Fprintf(content, "%s=%s\n", flagToEnvVar("flood-limit-per-minute"), floodDefault)
	content.WriteString("\n")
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
	generateTroubleshootingSection(content)
}

func generateSetupGuideHeader(content *strings.Builder) {
	content.WriteString("## =============================================================================\n")
	content.WriteString("## QUICK SETUP GUIDE\n")
	content.WriteString("## =============================================================================\n")
	content.WriteString("\n")
}

func generateSetupSteps(content *strings.Builder) {
	content.WriteString("## 1. TELEGRAM SETUP (Recommended):\n")
	content.WriteString("##    - Message @BotFather on Telegram\n")
	content.WriteString("##    - Create bot with /newbot command\n")
	content.WriteString("##    - Copy bot token to DJALGORHYTHM_TELEGRAM_BOT_TOKEN above\n")
	content.WriteString("##    - Add bot to your group as admin\n")
	content.WriteString("##    - Get group ID with @userinfobot and set DJALGORHYTHM_TELEGRAM_GROUP_ID above\n")
	content.WriteString("##    - Optional: Enable admin approval by setting DJALGORHYTHM_ADMIN_APPROVAL=true\n")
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
	content.WriteString("## Issue: \"Bot doesn't respond to messages\"\n")
	content.WriteString("## - Check DJALGORHYTHM_TELEGRAM_GROUP_ID is correct (negative number for groups)\n")
	content.WriteString("## - Ensure bot is admin in the group\n")
	content.WriteString("## - Check bot token is valid with curl: curl https://api.telegram.org/bot<TOKEN>/getMe\n")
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
