package webchat

import (
	"bytes"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/coder/websocket"
	"go.uber.org/zap"

	"djalgorhythm/internal/i18n"
)

// Routes served by the web chat. They are deliberately scoped under /chat so
// that "/" keeps serving the existing service page.
const (
	// chatPath serves the single-page application.
	chatPath = "/chat"
	// chatPrefix is the mount point for everything chat-related.
	chatPrefix = "/chat/"
	// joinPath exchanges an invite token for a session cookie.
	joinPath = "/join"
	// socketPath upgrades to the room's WebSocket.
	socketPath = "/chat/ws"
	// assetPrefix serves the built SPA bundle.
	assetPrefix = "/chat/assets/"
	// faviconPath is the room's tab icon, copied to the bundle root by Vite.
	faviconPath = "/chat/favicon.png"
	// artPrefix serves proxied album covers.
	artPrefix = "/chat/art/"
)

// uiFiles holds the built single-page application. The directory holds only a
// placeholder until `make build-frontend` runs; handleApp falls back to a
// built-in page in that case.
//
// It is named "public" rather than "dist" because .gitignore carries a bare
// "dist/" for GoReleaser output, which would silently exclude the placeholder
// and break //go:embed on a clean checkout.
//
//go:embed all:public
var uiFiles embed.FS

// fallbackPage is a minimal self-contained client used when the SPA bundle has
// not been built. It keeps the room usable from a plain checkout.
//
// favicon is the tab icon, embedded from its source rather than from the
// bundle Vite copies it into: it then exists in every build, including the
// tests' and a checkout without the UI built, and the fallback page has one too.
//
//go:embed ui/public/favicon.png
var favicon []byte

//go:embed fallback.html
var fallbackPage []byte

// Handler returns the HTTP routes the web chat needs. Mount it for both
// joinPath and chatPrefix.
func (f *Frontend) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+joinPath, f.handleJoin)
	mux.HandleFunc("GET "+socketPath, f.handleSocket)
	mux.HandleFunc("GET "+assetPrefix, f.handleAssets)
	// Needs its own route: Vite copies anything in ui/public to the bundle
	// root rather than under assets/, so without this the icon request falls
	// through to the subtree pattern below and is answered with the page.
	mux.HandleFunc("GET "+faviconPath, f.handleFavicon)
	mux.HandleFunc("GET "+artPrefix, f.handleArt)
	mux.HandleFunc("GET "+chatPath, f.handleApp)
	mux.HandleFunc("GET "+chatPrefix, f.handleApp)

	return mux
}

// MountPaths lists the path patterns Handler expects to receive.
//
// chatPath is listed alongside chatPrefix so that "/chat" is served directly;
// with only the subtree pattern registered, ServeMux answers "/chat" with a
// redirect to "/chat/".
func MountPaths() []string {
	return []string{joinPath, chatPath, chatPrefix}
}

// handleJoin validates an invite token, issues a session cookie and redirects
// into the room, or to the room page named by ?next=.
func (f *Frontend) handleJoin(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("t")

	role, ok := f.invites.roleFor(token)
	if !ok {
		f.logger.Debug("Rejected join with an unknown invite token")
		http.Error(w, "invalid or expired invite link", http.StatusForbidden)

		return
	}

	// Reuse an existing identity so that re-scanning a QR code does not create
	// a second guest, but let the admin link upgrade an existing guest.
	sess, err := f.sessions.read(r)
	if err != nil {
		userID, idErr := newUserID()
		if idErr != nil {
			f.logger.Error("Failed to mint a user ID", zap.Error(idErr))
			http.Error(w, "could not start a session", http.StatusInternalServerError)

			return
		}

		sess = session{UserID: userID}
	}

	if role.IsAdmin() {
		sess.Role = role
	} else if sess.Role == "" {
		sess.Role = role
	}

	sess.Lang = negotiateLanguage(r, sess.Lang)

	if role.IsAdmin() {
		// Promote any socket this identity already has open, so the controls
		// appear in a tab that joined as a guest instead of only after a
		// reconnect.
		f.hub.promote(sess.UserID, role)
	}

	if err := f.sessions.write(w, sess); err != nil {
		f.logger.Error("Failed to issue a session cookie", zap.Error(err))
		http.Error(w, "could not start a session", http.StatusInternalServerError)

		return
	}

	// #nosec G710 -- joinDestination only ever returns a path under /chat.
	http.Redirect(w, r, joinDestination(r.URL.Query().Get("next")), http.StatusSeeOther)
}

// joinDestination picks where a join lands. A requested page is honored only
// when it is one of the room's own, so the join link cannot be turned into an
// open redirect to another site.
func joinDestination(next string) string {
	if next == "" || strings.ContainsAny(next, "\\?#") || strings.HasPrefix(next, "//") {
		return chatPath
	}

	cleaned := path.Clean(next)
	if cleaned == chatPath || strings.HasPrefix(cleaned, chatPrefix) {
		return cleaned
	}

	return chatPath
}

// negotiateLanguage decides what language a joining browser reads the room in.
//
// This is the only handler that sees HTTP headers — /chat/ws hands the hub
// nothing but the session — so Accept-Language has to be read here. A language
// already settled on wins over the header, since re-scanning a QR code must not
// undo a switch made in the room, and an explicit ?lang= wins over both, which
// is what makes a localized invite link possible.
func negotiateLanguage(r *http.Request, current string) string {
	if requested := r.URL.Query().Get("lang"); requested != "" {
		if canonical, ok := i18n.NormalizeOK(requested); ok {
			return canonical
		}
	}

	if current != "" {
		return current
	}

	return i18n.Match(r.Header.Get("Accept-Language"))
}

// handleSocket upgrades an authenticated request to a WebSocket and serves the
// room until the connection ends.
func (f *Frontend) handleSocket(w http.ResponseWriter, r *http.Request) {
	sess, err := f.sessions.read(r)
	if err != nil {
		http.Error(w, "join through an invite link first", http.StatusUnauthorized)

		return
	}

	// The default origin check requires Origin to match Host, which is what we
	// want: the client is served from this same origin.
	socket, err := websocket.Accept(w, r, nil)
	if err != nil {
		f.logger.Debug("WebSocket upgrade failed", zap.Error(err))

		return
	}

	defer func() {
		_ = socket.CloseNow()
	}()

	// The big screen says so, and is then left out of who is here: it is a
	// wall, not a guest, and listing it showed an unnamed "guest-…".
	screen := r.URL.Query().Get("screen") == "1"

	f.hub.serveConn(r.Context(), socket, sess, screen)
}

// handleApp serves the single-page application shell.
func (f *Frontend) handleApp(w http.ResponseWriter, r *http.Request) {
	if _, err := f.sessions.read(r); err != nil {
		http.Error(w, "join through an invite link first", http.StatusUnauthorized)

		return
	}

	page, err := fs.ReadFile(uiFiles, "public/index.html")
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			f.logger.Warn("Failed to read the SPA shell", zap.Error(err))
		}

		page = fallbackPage
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	if _, err := w.Write(page); err != nil {
		f.logger.Debug("Failed to write the chat page", zap.Error(err))
	}
}

// handleAssets serves the built SPA bundle.
func (f *Frontend) handleAssets(w http.ResponseWriter, r *http.Request) {
	assets, err := fs.Sub(uiFiles, "public/assets")
	if err != nil {
		http.NotFound(w, r)

		return
	}

	http.StripPrefix(assetPrefix, http.FileServerFS(assets)).ServeHTTP(w, r)
}

// handleFavicon serves the room's tab icon.
//
// Cached hard, unlike the page: it is part of the bundle and changes only when
// the binary does, and a party is a lot of phones fetching it at once over one
// access point.
func (f *Frontend) handleFavicon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")

	http.ServeContent(w, r, "favicon.png", time.Time{}, bytes.NewReader(favicon))
}
