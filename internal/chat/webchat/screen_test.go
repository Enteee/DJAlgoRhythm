package webchat

import (
	"net/http"
	"testing"
)

func TestScreenPageIsServedToMembers(t *testing.T) {
	room := newTestRoom(t, nil)

	if res := room.get(t, chatPrefix+"screen", ""); res.status != http.StatusUnauthorized {
		t.Errorf("Screen without a session returned %d, want %d", res.status, http.StatusUnauthorized)
	}

	cookie := room.join(t, room.frontend.invites.adminToken)
	if res := room.get(t, chatPrefix+"screen", cookie); res.status != http.StatusOK {
		t.Errorf("Screen with a session returned %d, want %d", res.status, http.StatusOK)
	}
}

func TestHelloCarriesTheWifiOnlyWhenConfigured(t *testing.T) {
	plain := newTestRoom(t, nil)
	if got := plain.connect(t, plain.join(t, plain.frontend.invites.guestToken)).hello.Wifi; got != nil {
		t.Errorf("hello wifi without configuration = %+v, want none", got)
	}

	party := newTestRoom(t, &Config{WifiSSID: "DJAlgoRhythm", WifiPSK: "dance-all-night"})
	got := party.connect(t, party.join(t, party.frontend.invites.guestToken)).hello.Wifi

	if got == nil || got.SSID != "DJAlgoRhythm" || got.PSK != "dance-all-night" {
		t.Errorf("hello wifi = %+v, want the configured network", got)
	}
}
