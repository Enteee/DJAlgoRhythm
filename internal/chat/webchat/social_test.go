package webchat

import (
	"testing"
	"time"

	"djalgorhythm/internal/core"
)

// socialOff switches the social playlist off the way the dispatcher does:
// through the settings the frontend is told.
func socialOff(room *testRoom, on bool) {
	room.frontend.UpdateSettings(core.RoomSettings{FloodLimitPerMinute: 60, PrivateMessages: true, SocialPlaylist: on})
}

func TestWithTheSocialPlaylistOffGuestsOnlyReadAlong(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	socialOff(room, false)

	guest.send(t, &clientAction{Type: actionSend, Text: "play something by Abba"})
	guest.awaitError(t, codeSocialOff)

	select {
	case msg := <-room.inbound:
		t.Fatalf("a guest's message reached the DJ: %q", msg.Text)
	case <-time.After(100 * time.Millisecond):
	}

	for _, action := range []*clientAction{
		{Type: actionReact, MessageID: "m1", Emoji: "👍"},
		{Type: actionVoteQueue, EntryID: "q1", Vote: 1},
		{Type: actionAnswer, QuestionID: "q1"},
	} {
		guest.send(t, action)
		guest.awaitError(t, codeSocialOff)
	}

	// Their own profile is still theirs to change.
	guest.send(t, &clientAction{Type: actionSetTags, Tags: []string{"hi"}})
	guest.await(t, func(e *serverEvent) bool {
		return e.Type == eventHello && e.Self != nil && len(e.Self.Tags) == 1
	})
}

func TestWithTheSocialPlaylistOffAdminsStillChat(t *testing.T) {
	room := newTestRoom(t, nil)
	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
	socialOff(room, false)

	admin.send(t, &clientAction{Type: actionSend, Text: "play something by Abba"})

	select {
	case msg := <-room.inbound:
		if msg.Text != "play something by Abba" {
			t.Fatalf("the DJ got %q", msg.Text)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("an admin's message did not reach the DJ")
	}
}

func TestTheSocialPlaylistComesBackOnTheSameSocket(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	socialOff(room, false)
	guest.send(t, &clientAction{Type: actionSend, Text: "hello?"})
	guest.awaitError(t, codeSocialOff)

	socialOff(room, true)
	guest.send(t, &clientAction{Type: actionSend, Text: "hello!"})

	select {
	case msg := <-room.inbound:
		if msg.Text != "hello!" {
			t.Fatalf("the DJ got %q", msg.Text)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("back on, the guest's message did not reach the DJ")
	}
}

func TestASettingsChangeWithoutTheSocialSwitchKeepsIt(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	control.onSettings = room.frontend.UpdateSettings
	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
	socialOff(room, false)

	// An older page that does not know the switch.
	party := wireParty()
	party.SocialPlaylist = nil
	admin.send(t, &clientAction{Type: actionSetSettings, Settings: party})

	told := admin.await(t, func(e *serverEvent) bool { return e.Type == eventSettings && e.Settings.Mood == "lounge" })
	if told.Settings.SocialPlaylist == nil || *told.Settings.SocialPlaylist {
		t.Fatalf("social playlist = %v after a change that did not name it; want it left off", told.Settings.SocialPlaylist)
	}
}
