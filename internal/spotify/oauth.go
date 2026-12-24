package spotify

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/zmb3/spotify/v2"
	"go.uber.org/zap"
	"golang.org/x/oauth2"

	"djalgorhythm/internal/netx"
)

// CallbackPath is where Spotify sends the browser back after the owner
// authorizes DJAlgoRhythm. The redirect URL configured in the Spotify
// dashboard must end in it.
const CallbackPath = "/callback"

const (
	// callbackReadTimeout bounds the standalone callback listener's reads.
	callbackReadTimeout = 10 * time.Second
	// callbackShutdownTimeout bounds stopping the standalone listener.
	callbackShutdownTimeout = 5 * time.Second
	// defaultHTTPPort is what a redirect URL without a port means.
	defaultHTTPPort = 80
	// apiRequestTimeout bounds every Web API request and token refresh. Without
	// it a request on a connection whose network went away (the cable pulled
	// while a phone's tethering takes over) waits forever, and every later
	// request queues behind it.
	apiRequestTimeout = 30 * time.Second
)

// ErrNoSavedToken means there is no usable token on disk, so the owner has to
// authorize in a browser before the bot can do anything.
var ErrNoSavedToken = errors.New("no usable saved Spotify token")

// authorization is the state of logging the bot into its Spotify account.
//
// Logging in no longer blocks startup: the web server comes up first and
// serves the callback, so the owner can finish from the kiosk browser or the
// admin's chat whenever they get to it. done is closed exactly once, after
// Client.client is set, which is what lets everything that waits on it read
// the client without a lock.
type authorization struct {
	// state is the OAuth state parameter. It is random per run and only ever
	// handed to the terminal and to administrators, so nobody else can start a
	// login whose callback this process would accept.
	state string

	mu   sync.Mutex
	done chan struct{}

	// exchange and whoAmI are seams for tests; Spotify's SDK has no way to
	// point it at a fake accounts service.
	exchange func(ctx context.Context, code string) (*oauth2.Token, error)
	whoAmI   func(ctx context.Context, token *oauth2.Token) (*spotify.Client, string, error)
}

// newAPIClient returns the HTTP client behind the Web API calls, on netx's
// transport so a request on a dead uplink fails fast. The token source
// refreshes with the context it was built with, long after the request that
// completed the login has ended, so that context drops the cancellation and
// carries the client the refreshes (and, as its base, the API calls) use.
func newAPIClient(ctx context.Context, c *Client, token *oauth2.Token) *http.Client {
	refreshCtx := context.WithValue(context.WithoutCancel(ctx), oauth2.HTTPClient,
		netx.NewHTTPClient(apiRequestTimeout))
	client := c.auth.Client(refreshCtx, token)
	client.Timeout = apiRequestTimeout

	return client
}

// newAuthorization prepares a login with a fresh random state.
func newAuthorization(c *Client) *authorization {
	return &authorization{
		state: rand.Text(),
		done:  make(chan struct{}),
		exchange: func(ctx context.Context, code string) (*oauth2.Token, error) {
			return c.auth.Exchange(ctx, code)
		},
		whoAmI: func(ctx context.Context, token *oauth2.Token) (*spotify.Client, string, error) {
			client := spotify.New(newAPIClient(ctx, c, token))

			user, err := client.CurrentUser(ctx)
			if err != nil {
				return nil, "", err
			}

			return client, user.DisplayName, nil
		},
	}
}

// isDone reports whether the login has completed.
func (a *authorization) isDone() bool {
	select {
	case <-a.done:
		return true
	default:
		return false
	}
}

// Authorized is closed once the client holds a working token.
func (c *Client) Authorized() <-chan struct{} {
	return c.authz.done
}

// AuthURL is the Spotify consent page for this run. It embeds the run's state,
// so show it only to the owner.
func (c *Client) AuthURL() string {
	return c.auth.AuthURL(c.authz.state)
}

// UseSavedToken authenticates with the token on disk. It returns
// ErrNoSavedToken (wrapped) when there is none or Spotify rejects it, in which
// case the owner has to go through AuthURL.
func (c *Client) UseSavedToken(ctx context.Context) error {
	token, err := c.loadToken()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNoSavedToken, err)
	}

	c.authz.mu.Lock()
	defer c.authz.mu.Unlock()

	if c.authz.isDone() {
		return nil
	}

	client, user, err := c.authz.whoAmI(ctx, token)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNoSavedToken, err)
	}

	c.client = client
	close(c.authz.done)

	c.logger.Info("Authenticated with the saved Spotify token", zap.String("user", user))

	return nil
}

// AwaitAuthorization blocks until the owner has authorized or ctx ends.
//
// The callback is normally served by the main web server (mount
// CallbackHandler on CallbackPath). When the redirect URL points at a
// different port than the web server listens on, pass ownListener and a
// temporary listener on that port is run until the login completes.
func (c *Client) AwaitAuthorization(ctx context.Context, ownListener bool) error {
	if ownListener {
		return c.serveCallbackUntilAuthorized(ctx)
	}

	select {
	case <-c.authz.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// CallbackNeedsOwnListener reports whether the redirect URL's port differs
// from the web server's, so the main server would never see the callback.
func (c *Client) CallbackNeedsOwnListener(serverPort int) bool {
	return redirectPort(c.config.RedirectURL) != serverPort
}

// redirectPort is the port the redirect URL points at, or -1 if it does not
// parse.
func redirectPort(redirectURL string) int {
	parsed, err := url.Parse(redirectURL)
	if err != nil {
		return -1
	}

	if parsed.Port() == "" {
		return defaultHTTPPort
	}

	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		return -1
	}

	return port
}

// serveCallbackUntilAuthorized runs a temporary callback listener on the
// redirect URL's port, bound to OAuthBindHost.
func (c *Client) serveCallbackUntilAuthorized(ctx context.Context) error {
	port := redirectPort(c.config.RedirectURL)
	if port < 0 {
		return fmt.Errorf("invalid Spotify redirect URL %q", c.config.RedirectURL)
	}

	mux := http.NewServeMux()
	mux.Handle(CallbackPath, c.CallbackHandler())

	server := &http.Server{
		Addr:              net.JoinHostPort(c.config.OAuthBindHost, strconv.Itoa(port)),
		Handler:           mux,
		ReadHeaderTimeout: callbackReadTimeout,
	}

	failed := make(chan error, 1)

	go func() {
		c.logger.Debug("Starting the Spotify callback listener", zap.String("addr", server.Addr))

		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			failed <- fmt.Errorf("spotify callback listener failed: %w", err)
		}
	}()

	//nolint:contextcheck // Shutdown must complete even when ctx is what ended.
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), callbackShutdownTimeout)
		defer cancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			c.logger.Warn("Failed to stop the Spotify callback listener", zap.Error(err))
		}
	}()

	select {
	case <-c.authz.done:
		return nil
	case err := <-failed:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// CallbackHandler completes the login when Spotify redirects back. A failed
// attempt leaves the login open, so the owner can simply try again.
func (c *Client) CallbackHandler() http.Handler {
	return http.HandlerFunc(c.handleCallback)
}

func (c *Client) handleCallback(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	if query.Get("state") != c.authz.state {
		http.Error(w, "This Spotify login was not started here, or belongs to an earlier run.", http.StatusBadRequest)

		return
	}

	if reason := query.Get("error"); reason != "" {
		c.logger.Warn("Spotify login was declined", zap.String("reason", reason))
		http.Error(w, "Spotify did not authorize DJAlgoRhythm: "+reason, http.StatusBadRequest)

		return
	}

	code := query.Get("code")
	if code == "" {
		http.Error(w, "Spotify sent no authorization code.", http.StatusBadRequest)

		return
	}

	user, err := c.completeAuthorization(r.Context(), code)
	if err != nil {
		c.logger.Error("Spotify login failed", zap.Error(err))
		http.Error(w, "Could not finish the Spotify login; please try again.", http.StatusBadGateway)

		return
	}

	writeConnectedPage(w, c.logger, user)
}

// completeAuthorization exchanges the code, verifies the token and saves it.
// It is serialized so that two racing callbacks cannot both install a client.
func (c *Client) completeAuthorization(ctx context.Context, code string) (string, error) {
	c.authz.mu.Lock()
	defer c.authz.mu.Unlock()

	if c.authz.isDone() {
		// A reload of the callback page; the first one already won.
		return "", nil
	}

	token, err := c.authz.exchange(ctx, code)
	if err != nil {
		return "", fmt.Errorf("failed to exchange the code for a token: %w", err)
	}

	client, user, err := c.authz.whoAmI(ctx, token)
	if err != nil {
		return "", fmt.Errorf("failed to verify the new token: %w", err)
	}

	if saveErr := c.saveToken(token); saveErr != nil {
		// Still usable for this run; the next start just asks again.
		c.logger.Warn("Failed to save the Spotify token", zap.Error(saveErr))
	}

	c.client = client
	close(c.authz.done)

	c.logger.Info("Spotify login completed", zap.String("user", user))

	return user, nil
}

// connectedPage is shown after a successful login. It returns to the room
// page the login started from, which the chat's Connect button keeps in the
// tab's sessionStorage (SpotifyBanner.svelte): the big screen goes back to the
// big screen rather than to the phone page, which would ask it for a name.
// Only a page under /chat is accepted; anything else, or nothing, is /chat.
const connectedPage = `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<noscript><meta http-equiv="refresh" content="3; url=/chat"></noscript>
<title>DJAlgoRhythm – Spotify connected</title>
<style>
  body { font-family: system-ui, sans-serif; display: flex; justify-content: center; align-items: center;
         min-height: 100vh; margin: 0; background: #1DB954; }
  main { text-align: center; background: #fff; padding: 2.5rem; border-radius: 12px; max-width: 28rem; }
  h1 { color: #1DB954; margin: 0 0 1rem; }
  p { color: #333; font-size: 1.1rem; }
</style>
</head>
<body>
<main>
  <h1>Spotify connected</h1>
  <p>DJAlgoRhythm is ready to take requests.</p>
  <p><a id="back" href="/chat">Back to the chat</a> – or close this window.</p>
</main>
<script>
  let back = "/chat";
  try {
    const saved = sessionStorage.getItem("djalgorhythm.spotifyReturn") || "";
    sessionStorage.removeItem("djalgorhythm.spotifyReturn");
    if (/^\/chat(\/[a-z]+)*$/.test(saved)) back = saved;
  } catch (e) {}
  document.getElementById("back").href = back;
  setTimeout(() => location.replace(back), 3000);
</script>
</body>
</html>`

// writeConnectedPage answers the browser after a successful login.
func writeConnectedPage(w http.ResponseWriter, logger *zap.Logger, user string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	if _, err := io.WriteString(w, connectedPage); err != nil {
		logger.Debug("Failed to write the Spotify connected page", zap.Error(err), zap.String("user", user))
	}
}

func (c *Client) loadToken() (*oauth2.Token, error) {
	data, err := os.ReadFile(c.config.TokenPath)
	if err != nil {
		return nil, err
	}

	var tokenData TokenData
	if err := json.Unmarshal(data, &tokenData); err != nil {
		return nil, err
	}

	if tokenData.Token == nil {
		return nil, errors.New("token file holds no token")
	}

	return tokenData.Token, nil
}

func (c *Client) saveToken(token *oauth2.Token) error {
	data, err := json.MarshalIndent(TokenData{Token: token}, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(c.config.TokenPath, data, FilePermission)
}
