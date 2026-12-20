package spotify

import (
	"errors"
	"testing"

	"github.com/zmb3/spotify/v2"
	"go.uber.org/zap"
)

// TestAnUnplayableTrackIsNeverOffered: the AI DJ once queued a song the
// account could not play, and Spotify stopped dead when it came up.
func TestAnUnplayableTrackIsNeverOffered(t *testing.T) {
	yes, no := true, false
	tracks := []spotify.FullTrack{
		{SimpleTrack: spotify.SimpleTrack{ID: "fine"}, IsPlayable: &yes},
		{SimpleTrack: spotify.SimpleTrack{ID: "blocked"}, IsPlayable: &no},
		{SimpleTrack: spotify.SimpleTrack{ID: "unsaid"}},
	}

	got := playableOnly(tracks)
	if len(got) != 2 || got[0].ID != "fine" || got[1].ID != "unsaid" {
		t.Fatalf("offered %v, want the blocked track left out", got)
	}
}

// TestALoginWithoutTheMarketScopeStillSearches: asking in the account's
// market needs a scope older logins lack, and searching stopped altogether.
func TestALoginWithoutTheMarketScopeStillSearches(t *testing.T) {
	client := &Client{logger: zap.NewNop()}
	calls := 0

	err := client.inMarket(func(opts ...spotify.RequestOption) error {
		calls++
		if len(opts) > 0 {
			return errors.New("search failed: Insufficient client scope")
		}
		return nil
	})
	if err != nil || calls != 2 {
		t.Fatalf("err = %v after %d calls, want a retry without the market", err, calls)
	}

	calls = 0
	if err := client.inMarket(func(opts ...spotify.RequestOption) error {
		calls++
		if len(opts) > 0 {
			t.Error("asked in the market again after it was refused")
		}
		return nil
	}); err != nil || calls != 1 {
		t.Fatalf("err = %v after %d calls, want one call without the market", err, calls)
	}
}
