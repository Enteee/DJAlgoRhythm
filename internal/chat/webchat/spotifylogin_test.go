package webchat

import (
	"testing"
)

const testLoginURL = "https://accounts.spotify.com/authorize?state=secret-state"

func TestSpotifyIsConnectedUnlessToldOtherwise(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	if guest.hello.Spotify == nil || !guest.hello.Spotify.Connected {
		t.Errorf("hello spotify = %+v, want connected", guest.hello.Spotify)
	}
}

func TestOnlyAdminsLearnTheSpotifyLoginURL(t *testing.T) {
	room := newTestRoom(t, nil)
	room.frontend.SetSpotifyLogin(testLoginURL)

	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))

	if got := guest.hello.Spotify; got == nil || got.Connected || got.LoginURL != "" {
		t.Errorf("Guest hello spotify = %+v, want disconnected without a login URL", got)
	}

	if got := admin.hello.Spotify; got == nil || got.Connected || got.LoginURL != testLoginURL {
		t.Errorf("Admin hello spotify = %+v, want disconnected with the login URL", got)
	}
}

func TestSpotifyLoginChangesReachEveryone(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))

	room.frontend.SetSpotifyLogin(testLoginURL)

	guestEvent := guest.await(t, func(e *serverEvent) bool { return e.Type == eventSpotify })
	if guestEvent.Spotify.Connected || guestEvent.Spotify.LoginURL != "" {
		t.Errorf("Guest spotify event = %+v, want disconnected without a login URL", guestEvent.Spotify)
	}

	adminEvent := admin.await(t, func(e *serverEvent) bool { return e.Type == eventSpotify })
	if adminEvent.Spotify.LoginURL != testLoginURL {
		t.Errorf("Admin spotify event = %+v, want the login URL", adminEvent.Spotify)
	}

	room.frontend.SetSpotifyLogin("")

	connected := guest.await(t, func(e *serverEvent) bool { return e.Type == eventSpotify })
	if !connected.Spotify.Connected {
		t.Errorf("Guest spotify event = %+v, want connected", connected.Spotify)
	}
}

func TestPromotionRevealsTheSpotifyLoginURL(t *testing.T) {
	room := newTestRoom(t, nil)
	room.frontend.SetSpotifyLogin(testLoginURL)

	guestCookie := room.join(t, room.frontend.invites.guestToken)
	member := room.connect(t, guestCookie)

	// The same browser opens the admin link, which promotes its open socket.
	room.get(t, joinPath+"?t="+room.frontend.invites.adminToken, guestCookie)

	promoted := member.await(t, func(e *serverEvent) bool { return e.Type == eventHello && e.Spotify != nil })
	if promoted.Spotify.LoginURL != testLoginURL {
		t.Errorf("Promoted hello spotify = %+v, want the login URL", promoted.Spotify)
	}
}
