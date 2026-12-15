package spotify

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/zmb3/spotify/v2"
	"go.uber.org/zap"
	"golang.org/x/oauth2"

	"djalgorhythm/internal/core"
)

// newAuthTestClient returns a client whose accounts-service calls are faked,
// and a counter of how many codes it exchanged.
func newAuthTestClient(t *testing.T) (*Client, *atomic.Int32) {
	t.Helper()

	config := &core.SpotifyConfig{
		ClientID:     "id",
		ClientSecret: "secret",
		RedirectURL:  "http://127.0.0.1:8080/callback",
		TokenPath:    filepath.Join(t.TempDir(), "token.json"),
	}

	client := NewClient(config, zap.NewNop(), nil)
	exchanges := &atomic.Int32{}

	client.authz.exchange = func(_ context.Context, code string) (*oauth2.Token, error) {
		exchanges.Add(1)

		if code == "bad" {
			return nil, errors.New("invalid_grant")
		}

		return &oauth2.Token{AccessToken: "access-" + code, RefreshToken: "refresh"}, nil
	}
	client.authz.whoAmI = func(context.Context, *oauth2.Token) (*spotify.Client, string, error) {
		return spotify.New(http.DefaultClient), "Party Owner", nil
	}

	return client, exchanges
}

// callback sends a request to the callback handler with the given query.
func callback(client *Client, query url.Values) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet,
		CallbackPath+"?"+query.Encode(), http.NoBody)

	client.CallbackHandler().ServeHTTP(recorder, request)

	return recorder
}

func isAuthorized(client *Client) bool {
	select {
	case <-client.Authorized():
		return true
	default:
		return false
	}
}

func TestCallbackCompletesTheLogin(t *testing.T) {
	client, _ := newAuthTestClient(t)

	res := callback(client, url.Values{"state": {client.authz.state}, "code": {"good"}})

	if res.Code != http.StatusOK {
		t.Fatalf("Callback returned %d, want %d: %s", res.Code, http.StatusOK, res.Body.String())
	}

	if !isAuthorized(client) {
		t.Fatal("Client is not authorized after a successful callback")
	}

	if client.client == nil {
		t.Error("Client holds no Spotify client after a successful callback")
	}

	if _, err := os.Stat(client.config.TokenPath); err != nil {
		t.Errorf("Token was not saved: %v", err)
	}
}

func TestCallbackRejectsAForeignState(t *testing.T) {
	client, exchanges := newAuthTestClient(t)

	res := callback(client, url.Values{"state": {"djalgorhythm-auth-state"}, "code": {"good"}})

	if res.Code != http.StatusBadRequest {
		t.Errorf("Callback with a foreign state returned %d, want %d", res.Code, http.StatusBadRequest)
	}

	if isAuthorized(client) || exchanges.Load() != 0 {
		t.Error("A callback with a foreign state must not exchange a code or authorize")
	}
}

func TestDeclinedOrFailedLoginCanBeRetried(t *testing.T) {
	client, _ := newAuthTestClient(t)
	state := client.authz.state

	if res := callback(client, url.Values{"state": {state}, "error": {"access_denied"}}); res.Code != http.StatusBadRequest {
		t.Errorf("Declined login returned %d, want %d", res.Code, http.StatusBadRequest)
	}

	if res := callback(client, url.Values{"state": {state}, "code": {"bad"}}); res.Code != http.StatusBadGateway {
		t.Errorf("Failed exchange returned %d, want %d", res.Code, http.StatusBadGateway)
	}

	if isAuthorized(client) {
		t.Fatal("A failed login must leave the client unauthorized")
	}

	if res := callback(client, url.Values{"state": {state}, "code": {"good"}}); res.Code != http.StatusOK {
		t.Errorf("Retried login returned %d, want %d", res.Code, http.StatusOK)
	}

	if !isAuthorized(client) {
		t.Error("The retried login did not authorize the client")
	}
}

func TestReloadedCallbackDoesNotExchangeTwice(t *testing.T) {
	client, exchanges := newAuthTestClient(t)
	query := url.Values{"state": {client.authz.state}, "code": {"good"}}

	callback(client, query)

	if res := callback(client, query); res.Code != http.StatusOK {
		t.Errorf("Reloaded callback returned %d, want %d", res.Code, http.StatusOK)
	}

	if got := exchanges.Load(); got != 1 {
		t.Errorf("Exchanged %d codes, want 1", got)
	}
}

func TestUseSavedToken(t *testing.T) {
	client, _ := newAuthTestClient(t)

	if err := client.UseSavedToken(context.Background()); !errors.Is(err, ErrNoSavedToken) {
		t.Fatalf("UseSavedToken without a token file = %v, want ErrNoSavedToken", err)
	}

	if err := client.saveToken(&oauth2.Token{AccessToken: "a", RefreshToken: "r"}); err != nil {
		t.Fatalf("Failed to seed the token: %v", err)
	}

	if err := client.UseSavedToken(context.Background()); err != nil {
		t.Fatalf("UseSavedToken with a token file returned %v", err)
	}

	if !isAuthorized(client) {
		t.Error("A working saved token must authorize the client")
	}
}

func TestAwaitAuthorizationEndsWithTheContext(t *testing.T) {
	client, _ := newAuthTestClient(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := client.AwaitAuthorization(ctx, false); !errors.Is(err, context.Canceled) {
		t.Errorf("AwaitAuthorization after cancel = %v, want context.Canceled", err)
	}
}

func TestAuthURLCarriesTheRunsState(t *testing.T) {
	client, _ := newAuthTestClient(t)

	parsed, err := url.Parse(client.AuthURL())
	if err != nil {
		t.Fatalf("AuthURL does not parse: %v", err)
	}

	if got := parsed.Query().Get("state"); got != client.authz.state || got == "" {
		t.Errorf("AuthURL state = %q, want the run's state", got)
	}
}

func TestCallbackNeedsOwnListener(t *testing.T) {
	client, _ := newAuthTestClient(t)

	if client.CallbackNeedsOwnListener(8080) {
		t.Error("Redirect on the server's own port needs no listener of its own")
	}

	if !client.CallbackNeedsOwnListener(9090) {
		t.Error("Redirect on another port needs a listener of its own")
	}
}
