// Package core provides the main business logic and configuration for DJAlgoRhythm.
package core

import (
	"time"

	"djalgorhythm/internal/i18n"
)

// Default configuration values.
const (
	DefaultServerPort                         = 8080
	DefaultTimeoutSeconds                     = 10
	DefaultConfirmTimeoutSecs                 = 120
	DefaultConfirmAdminTimeoutSecs            = 3600
	DefaultQueueTrackApprovalTimeoutSecs      = 30
	DefaultMaxQueueTrackReplacements          = 3
	DefaultQueueAheadDurationSecs             = 90
	DefaultQueuePushLeadSecs                  = 15
	DefaultQueueCheckIntervalSecs             = 45
	DefaultShadowQueueMaintenanceIntervalSecs = 30
	DefaultShadowQueueMaxAgeHours             = 2
	DefaultQueueSyncWarningTimeoutMinutes     = 30
	DefaultFloodLimitPerMinute                = 6
	DefaultWebchatHistoryLimit                = 200
	DefaultNowPlayingIntervalSecs             = 10
)

// Config represents the main application configuration.
type Config struct {
	Chat     ChatConfig
	Webchat  WebchatConfig
	Telegram TelegramConfig
	Spotify  SpotifyConfig
	LLM      LLMConfig
	Server   ServerConfig
	Log      LogConfig
	App      AppConfig
}

// Chat frontend identifiers accepted by ChatConfig.Frontend.
const (
	// FrontendWebchat serves the built-in, self-hosted web chat.
	FrontendWebchat = "webchat"
	// FrontendTelegram connects to a Telegram group.
	FrontendTelegram = "telegram"
)

// ChatConfig holds settings that apply to every chat frontend.
type ChatConfig struct {
	// Frontend selects the chat implementation to run.
	Frontend string
	// AdminApproval requires an administrator to approve each track.
	AdminApproval bool
	// AdminNeedsApproval makes administrators' own requests need approval too.
	AdminNeedsApproval bool
	// CommunityApproval is the number of 👍 reactions that bypass admin
	// approval. Zero disables community approval.
	CommunityApproval int
}

// WebchatConfig holds configuration specific to the built-in web chat.
type WebchatConfig struct {
	// PublicURL is the externally reachable base URL embedded in invite links
	// and QR codes. Leave empty to derive it from the server's bind address.
	PublicURL string
	// HistoryLimit is how many recent messages a joining client replays.
	HistoryLimit int
	// SessionSecret signs identity cookies. Empty means a fresh random secret
	// each run, which invalidates existing sessions on restart.
	SessionSecret string
}

// TelegramConfig holds configuration specific to the Telegram frontend.
type TelegramConfig struct {
	BotToken string
	GroupID  int64
}

// SpotifyConfig holds Spotify API configuration settings.
type SpotifyConfig struct {
	ClientID      string
	ClientSecret  string
	RedirectURL   string
	OAuthBindHost string // Host to bind OAuth callback server (defaults to Server.Host)
	PlaylistID    string
	TokenPath     string
}

// LLMConfig holds LLM provider configuration settings.
type LLMConfig struct {
	Provider string
	Model    string
	APIKey   string
	BaseURL  string
}

// ServerConfig holds HTTP server configuration settings.
type ServerConfig struct {
	Host         string
	Port         int
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
}

// LogConfig holds logging configuration settings.
type LogConfig struct {
	Level  string
	Format string
}

// AppConfig holds application-specific configuration settings.
type AppConfig struct {
	ConfirmTimeoutSecs            int
	ConfirmAdminTimeoutSecs       int
	QueueTrackApprovalTimeoutSecs int
	MaxQueueTrackReplacements     int
	Language                      string // Bot language for user-facing messages
	QueueAheadDurationSecs        int    // Target queue duration in seconds
	// QueuePushLeadSecs is how long before the current track ends we hand the
	// next one to Spotify. Spotify's queue is append-only, so pushing late is
	// what keeps a track reorderable for as long as possible.
	QueuePushLeadSecs                  int
	QueueCheckIntervalSecs             int // Queue check interval in seconds
	ShadowQueueMaintenanceIntervalSecs int // Shadow queue maintenance interval in seconds
	ShadowQueueMaxAgeHours             int // Maximum age of shadow queue items in hours
	QueueSyncWarningTimeoutMinutes     int // Timeout for queue sync warning in minutes
	FloodLimitPerMinute                int // Maximum messages per user per minute (default: 6)
	NowPlayingIntervalSecs             int // How often to refresh the now-playing display
}

// DefaultConfig returns a new Config instance with sensible default values.
func DefaultConfig() *Config {
	return &Config{
		Chat: ChatConfig{
			// Approval is opt-in; zero CommunityApproval disables it.
			Frontend: FrontendWebchat,
		},
		Webchat: WebchatConfig{
			HistoryLimit: DefaultWebchatHistoryLimit,
		},
		Telegram: TelegramConfig{
			// Credentials must be supplied when the Telegram frontend is selected.
		},
		Spotify: SpotifyConfig{
			RedirectURL: "", // Will be dynamically generated based on server config
			// #nosec G101 -- a path to the cached OAuth token, not a credential.
			TokenPath: "./spotify_token.json",
		},
		LLM: LLMConfig{
			Provider: "", // Must be explicitly configured - no default
			Model:    "",
		},
		Server: ServerConfig{
			Host:         "127.0.0.1",
			Port:         DefaultServerPort,
			ReadTimeout:  DefaultTimeoutSeconds * time.Second,
			WriteTimeout: DefaultTimeoutSeconds * time.Second,
		},
		Log: LogConfig{
			Level:  "info",
			Format: "text",
		},
		App: AppConfig{
			ConfirmTimeoutSecs:                 DefaultConfirmTimeoutSecs,
			ConfirmAdminTimeoutSecs:            DefaultConfirmAdminTimeoutSecs,
			QueueTrackApprovalTimeoutSecs:      DefaultQueueTrackApprovalTimeoutSecs,
			MaxQueueTrackReplacements:          DefaultMaxQueueTrackReplacements,
			Language:                           i18n.DefaultLanguage, // Default to English
			QueueAheadDurationSecs:             DefaultQueueAheadDurationSecs,
			QueuePushLeadSecs:                  DefaultQueuePushLeadSecs,
			QueueCheckIntervalSecs:             DefaultQueueCheckIntervalSecs,
			ShadowQueueMaintenanceIntervalSecs: DefaultShadowQueueMaintenanceIntervalSecs,
			ShadowQueueMaxAgeHours:             DefaultShadowQueueMaxAgeHours,
			QueueSyncWarningTimeoutMinutes:     DefaultQueueSyncWarningTimeoutMinutes,
			FloodLimitPerMinute:                DefaultFloodLimitPerMinute,
			NowPlayingIntervalSecs:             DefaultNowPlayingIntervalSecs,
		},
	}
}
