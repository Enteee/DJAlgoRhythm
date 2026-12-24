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
	DefaultShadowQueueMaxAgeMinutes           = 30
	DefaultCommittedTrackMaxAgeHours          = 1.5
	DefaultQueueSyncWarningTimeoutMinutes     = 30
	DefaultFloodLimitPerMinute                = 6
	DefaultWebchatHistoryLimit                = 200
	DefaultNowPlayingIntervalSecs             = 10
)

// Config represents the main application configuration.
type Config struct {
	Chat    ChatConfig
	Webchat WebchatConfig
	Spotify SpotifyConfig
	LLM     LLMConfig
	Server  ServerConfig
	Log     LogConfig
	App     AppConfig
}

// ChatConfig holds settings for the chat room.
type ChatConfig struct {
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
	// ScreenLanguages are the languages the big screen starts rotating
	// through; empty means all of them. Admins can change the set live.
	ScreenLanguages []string
	// PublicURL is the externally reachable base URL embedded in invite links
	// and QR codes. Leave empty to derive it from the server's bind address.
	PublicURL string
	// HistoryLimit is how many recent messages a joining client replays.
	HistoryLimit int
	// SessionSecret signs identity cookies. Empty means a fresh random secret
	// each run, which invalidates existing sessions on restart.
	SessionSecret string
	// OpenJoin admits anyone opening the join path without a token as a guest,
	// which is what a captive portal needs. The admin link keeps its token.
	OpenJoin bool
	// InviteFile, when set, is where the guest and admin links are written as
	// JSON at startup, for a local kiosk browser to read.
	InviteFile string
	// DevicesSocket, when set, is the appliance network helper's Unix socket,
	// and admins get a Devices panel to grant WiFi devices internet.
	DevicesSocket string
	// Lyrics shows time-synced lyrics from lrclib.net on the big screen.
	Lyrics bool
	// PrivateMessages lets guests write to each other privately. Admins can
	// switch it live.
	PrivateMessages bool
	// SocialPlaylist lets guests chat, request and vote; off, the DJ plays on
	// its own and only admins chat. Admins can switch it live.
	SocialPlaylist bool
	// ScreenOff blacks out the big screen. Admins can switch it live. Off
	// rather than on, so a config that does not mention it shows the screen.
	ScreenOff bool
	// VisualsOff leaves out the big screen's music-reactive background.
	// Admins can switch it live.
	VisualsOff bool
	// PlaybackStateFile is where the appliance's helper writes the Spotify
	// app's playback position; empty falls back to the Web API's.
	PlaybackStateFile string
	// WifiSSID and WifiPSK describe the network guests join, shown as a QR
	// code on the big screen. Empty SSID shows none. Everyone in the room can
	// read them, so only set them for a network the room may share.
	WifiSSID string
	WifiPSK  string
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

// The AI provider names accepted by --llm-provider.
//
// Here rather than in internal/llm because the name is load-bearing in three
// places that have to agree: the switch that builds a backend, the validation
// that demands an API key, and KeyFor below that decides which key that is.
// Three independent spellings of "anthropic" is one typo away from a key that
// validates and is then not the one sent.
const (
	ProviderOpenAI    = "openai"
	ProviderAnthropic = "anthropic"
	ProviderOllama    = "ollama"
	ProviderNone      = "none"
)

// LLMConfig holds LLM provider configuration settings.
type LLMConfig struct {
	Provider string
	Model    string

	// APIKey is the shared key, used by whichever provider has no key of its
	// own configured.
	APIKey string

	// OpenAIAPIKey and AnthropicAPIKey let both providers be configured at
	// once, so switching between them is a one-word change rather than an
	// exchange of secrets.
	OpenAIAPIKey    string
	AnthropicAPIKey string

	BaseURL string
}

// KeyFor returns the API key the named provider should authenticate with.
//
// Provider-specific first, then the shared key. That order is what matters:
// every existing deployment sets only DJALGORHYTHM_LLM_API_KEY, and all of them
// keep working untouched. The provider-specific keys are an addition, not a
// migration.
//
// One method rather than a lookup at each call site, so the validation that
// says a key is present and the client that sends one cannot disagree about
// which key is in play. An unauthenticated client fails on every call, and
// every caller reads that as a graceful degradation.
func (c *LLMConfig) KeyFor(provider string) string {
	switch provider {
	case ProviderOpenAI:
		if c.OpenAIAPIKey != "" {
			return c.OpenAIAPIKey
		}
	case ProviderAnthropic:
		if c.AnthropicAPIKey != "" {
			return c.AnthropicAPIKey
		}
	}

	return c.APIKey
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
	ShadowQueueMaxAgeMinutes           int // Ceiling on how long a queued track may sit unreconciled
	// QueueDBPath is the SQLite file the waiting requests are kept in across
	// restarts; empty keeps them in memory only.
	QueueDBPath                    string
	CommittedTrackMaxAgeHours      float64 // How long after a song played a guest may not ask for it again, in hours
	QueueSyncWarningTimeoutMinutes int     // Timeout for queue sync warning in minutes
	FloodLimitPerMinute            int     // Maximum messages per user per minute (default: 6)
	// Mood is the room's starting mood, which admins can change in the chat.
	Mood                   Mood
	NowPlayingIntervalSecs int // How often to refresh the now-playing display
	// SongQuiz starts the night with the song quiz on; admins can switch it
	// in the chat's Mood panel.
	SongQuiz bool
}

// DefaultConfig returns a new Config instance with sensible default values.
func DefaultConfig() *Config {
	return &Config{
		// Approval is opt-in; zero CommunityApproval disables it.
		Chat: ChatConfig{},
		Webchat: WebchatConfig{
			HistoryLimit:    DefaultWebchatHistoryLimit,
			Lyrics:          true,
			PrivateMessages: true,
			SocialPlaylist:  true,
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
			ShadowQueueMaxAgeMinutes:           DefaultShadowQueueMaxAgeMinutes,
			CommittedTrackMaxAgeHours:          DefaultCommittedTrackMaxAgeHours,
			QueueSyncWarningTimeoutMinutes:     DefaultQueueSyncWarningTimeoutMinutes,
			FloodLimitPerMinute:                DefaultFloodLimitPerMinute,
			Mood:                               DefaultMood,
			NowPlayingIntervalSecs:             DefaultNowPlayingIntervalSecs,
		},
	}
}
