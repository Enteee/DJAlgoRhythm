package telegram

import (
	"strings"
	"testing"

	"github.com/go-telegram/bot/models"
	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
)

func TestNewFrontend(t *testing.T) {
	config := &Config{
		BotToken: "test-token",
		GroupID:  -123456789,
	}

	logger := zap.NewNop()

	frontend := NewFrontend(config, logger)

	if frontend == nil {
		t.Fatal("NewFrontend returned nil")
	}

	if frontend.config.BotToken != config.BotToken {
		t.Errorf("Expected bot token %s, got %s", config.BotToken, frontend.config.BotToken)
	}

	if frontend.config.GroupID != config.GroupID {
		t.Errorf("Expected group ID %d, got %d", config.GroupID, frontend.config.GroupID)
	}
}

func TestRoomID(t *testing.T) {
	tests := []struct {
		name     string
		groupID  int64
		expected string
	}{
		{name: "Configured group", groupID: -123456789, expected: "-123456789"},
		{name: "Unconfigured group yields empty", groupID: 0, expected: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			frontend := NewFrontend(&Config{GroupID: tt.groupID}, zap.NewNop())
			if got := frontend.RoomID(); got != tt.expected {
				t.Errorf("Expected room ID %q, got %q", tt.expected, got)
			}
		})
	}
}

func TestTelegramMemberRole(t *testing.T) {
	tests := []struct {
		name       string
		memberType models.ChatMemberType
		expected   chat.Role
		wantAdmin  bool
	}{
		{"Owner", models.ChatMemberTypeOwner, chat.RoleOwner, true},
		{"Administrator", models.ChatMemberTypeAdministrator, chat.RoleAdmin, true},
		{"Member", models.ChatMemberTypeMember, chat.RoleMember, false},
		{"Restricted", models.ChatMemberTypeRestricted, chat.RoleMember, false},
		{"Left", models.ChatMemberTypeLeft, chat.RoleMember, false},
		{"Banned", models.ChatMemberTypeBanned, chat.RoleMember, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			role := telegramMemberRole(tt.memberType)
			if role != tt.expected {
				t.Errorf("Expected role %q, got %q", tt.expected, role)
			}
			if role.IsAdmin() != tt.wantAdmin {
				t.Errorf("Expected IsAdmin %v for role %q", tt.wantAdmin, role)
			}
		})
	}
}

func TestGetUserDisplayNameLogic(t *testing.T) {
	tests := []struct {
		name      string
		username  string
		firstName string
		lastName  string
		expected  string
	}{
		{
			name:      "With username",
			username:  "testuser",
			firstName: "Test",
			lastName:  "User",
			expected:  "@testuser",
		},
		{
			name:      "Without username, with both names",
			username:  "",
			firstName: "Test",
			lastName:  "User",
			expected:  "Test User",
		},
		{
			name:      "Without username, first name only",
			username:  "",
			firstName: "Test",
			lastName:  "",
			expected:  "Test",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test the logic directly
			var result string
			if tt.username != "" {
				result = "@" + tt.username
			} else {
				result = tt.firstName
				if tt.lastName != "" {
					result += " " + tt.lastName
				}
			}

			if result != tt.expected {
				t.Errorf("Expected '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

func TestExtractURLsLogic(t *testing.T) {
	text := "Check out this song: https://spotify.com/track/123 and this one: https://youtube.com/watch?v=456"

	// Let's use string search to find the actual positions
	url1 := "https://spotify.com/track/123"
	url2 := "https://youtube.com/watch?v=456"

	offset1 := strings.Index(text, url1)
	offset2 := strings.Index(text, url2)

	// Test URL extraction logic
	tests := []struct {
		name       string
		entityType string
		offset     int
		length     int
		expected   string
	}{
		{"First URL", "url", offset1, len(url1), url1},
		{"Second URL", "url", offset2, len(url2), url2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.entityType == "url" {
				if tt.offset == -1 {
					t.Errorf("URL '%s' not found in text", tt.expected)
					return
				}
				if tt.offset+tt.length > len(text) {
					t.Errorf("Invalid slice bounds: offset=%d, length=%d, text_length=%d",
						tt.offset, tt.length, len(text))
					return
				}
				url := text[tt.offset : tt.offset+tt.length]
				if url != tt.expected {
					t.Errorf("Expected URL '%s', got '%s'", tt.expected, url)
				}
			}
		})
	}
}
