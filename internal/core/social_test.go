package core

import (
	"context"
	"slices"
	"testing"

	"djalgorhythm/internal/chat/chattest"
)

func TestTheSocialPlaylistStartsFromTheFlag(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)
	dispatcher.config.Webchat.SocialPlaylist = true

	if !dispatcher.Settings().SocialPlaylist {
		t.Fatal("the social playlist started off although the flag says on")
	}

	none := newQueueTestDispatcher(t, &spotifyStub{})
	none.config = nil
	if !none.Settings().SocialPlaylist {
		t.Fatal("without a config the social playlist started off; it is on by default")
	}
}

func TestTheRoomIsToldWhenTheSocialPlaylistSwitches(t *testing.T) {
	dispatcher := newSettingsTestDispatcher(t)
	dispatcher.config.Webchat.SocialPlaylist = true
	frontend := chattest.NewFake()
	frontend.Room = "room"
	dispatcher.frontend = frontend

	next := dispatcher.Settings()
	next.SocialPlaylist = false
	if err := dispatcher.UpdateSettings(context.Background(), next); err != nil {
		t.Fatal(err)
	}

	if dispatcher.Settings().SocialPlaylist {
		t.Fatal("switching the social playlist off did not take")
	}

	// Another setting changing says nothing about it.
	next.Lyrics = !next.Lyrics
	if err := dispatcher.UpdateSettings(context.Background(), next); err != nil {
		t.Fatal(err)
	}

	next.SocialPlaylist = true
	if err := dispatcher.UpdateSettings(context.Background(), next); err != nil {
		t.Fatal(err)
	}

	sent := frontend.Sent()
	if len(sent) != 2 ||
		!slices.Contains(sent[0].Message.Keys(), "bot.social_off") ||
		!slices.Contains(sent[1].Message.Keys(), "bot.social_on") {
		t.Fatalf("sent %+v, want the switch off and then on announced, once each", sent)
	}
}
