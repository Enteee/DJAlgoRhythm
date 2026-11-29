package telegram

import (
	"testing"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/chat/chattest"
)

// Frontend must satisfy the interface the dispatcher talks to.
var _ chat.Frontend = (*Frontend)(nil)

func TestTelegramCompliance(t *testing.T) {
	const groupID = -100123456789

	chattest.RunComplianceSuite(t, chattest.Options{
		New: func(_ *testing.T) chat.Frontend {
			return NewFrontend(&Config{
				BotToken:          "test-token",
				GroupID:           groupID,
				CommunityApproval: 0,
			}, zap.NewNop())
		},
		WantRoomID: "-100123456789",
		// Listen delegates to the bot built in Start, so it cannot run on an
		// unstarted frontend without reaching the Telegram API.
		SkipListen: true,
	})
}
