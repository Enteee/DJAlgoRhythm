package webchat

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"djalgorhythm/internal/chat"
)

const (
	// sessionCookieName identifies the signed identity cookie.
	sessionCookieName = "djalgorhythm_session"
	// sessionSecretSize is the length of the HMAC key in bytes.
	sessionSecretSize = 32
	// userIDSize is the length of a generated user ID in bytes.
	userIDSize = 8
	// inviteTokenSize is the length of an invite token in bytes.
	inviteTokenSize = 16
	// sessionMaxAge bounds how long a browser keeps its identity. With a fixed
	// session secret a cookie survives a restart, and with an identity store
	// so does the name behind it.
	sessionMaxAge = 7 * 24 * time.Hour
)

// errBadSession reports a cookie that is missing, malformed or unsigned.
var errBadSession = errors.New("webchat: invalid session cookie")

// session is the identity carried in a signed cookie. The display name is
// deliberately absent: it is mutable room state, not identity.
type session struct {
	UserID string    `json:"uid"`
	Role   chat.Role `json:"role"`
	// Lang is the language this person reads the room in, negotiated from the
	// browser at /join. Optional, so cookies minted before it existed still
	// verify and simply carry nothing.
	Lang string `json:"lang,omitempty"`
}

// sessionCodec signs and verifies session cookies with HMAC-SHA256.
type sessionCodec struct {
	secret []byte
	// secure marks cookies Secure, which is only appropriate when the room is
	// served over HTTPS.
	secure bool
}

// newSessionCodec returns a codec over the given secret.
func newSessionCodec(secret []byte, secure bool) *sessionCodec {
	return &sessionCodec{secret: secret, secure: secure}
}

// randomBytes returns n cryptographically random bytes.
func randomBytes(n int) ([]byte, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return nil, fmt.Errorf("webchat: failed to read random bytes: %w", err)
	}

	return buf, nil
}

// randomHex returns a hex-encoded string of n random bytes.
func randomHex(n int) (string, error) {
	buf, err := randomBytes(n)
	if err != nil {
		return "", err
	}

	return hex.EncodeToString(buf), nil
}

// newUserID mints an opaque user ID. It is not numeric: the frontend-agnostic
// interface treats user IDs as opaque strings precisely so this is allowed.
func newUserID() (string, error) {
	suffix, err := randomHex(userIDSize)
	if err != nil {
		return "", err
	}

	return "u_" + suffix, nil
}

// sign returns the HMAC of payload.
func (c *sessionCodec) sign(payload []byte) []byte {
	mac := hmac.New(sha256.New, c.secret)
	mac.Write(payload)

	return mac.Sum(nil)
}

// encode renders a session as a signed cookie value.
func (c *sessionCodec) encode(s session) (string, error) {
	payload, err := json.Marshal(s)
	if err != nil {
		return "", fmt.Errorf("webchat: failed to encode session: %w", err)
	}

	encoding := base64.RawURLEncoding

	return encoding.EncodeToString(payload) + "." + encoding.EncodeToString(c.sign(payload)), nil
}

// decode verifies a cookie value and returns the session it carries.
func (c *sessionCodec) decode(value string) (session, error) {
	encoding := base64.RawURLEncoding

	rawPayload, rawSignature, found := strings.Cut(value, ".")
	if !found {
		return session{}, errBadSession
	}

	payload, err := encoding.DecodeString(rawPayload)
	if err != nil {
		return session{}, errBadSession
	}

	signature, err := encoding.DecodeString(rawSignature)
	if err != nil {
		return session{}, errBadSession
	}

	if !hmac.Equal(signature, c.sign(payload)) {
		return session{}, errBadSession
	}

	var s session
	if err := json.Unmarshal(payload, &s); err != nil {
		return session{}, errBadSession
	}

	if s.UserID == "" {
		return session{}, errBadSession
	}

	return s, nil
}

// write sets the signed session cookie on the response.
func (c *sessionCodec) write(w http.ResponseWriter, s session) error {
	value, err := c.encode(s)
	if err != nil {
		return err
	}

	// #nosec G124 -- Secure is set only for HTTPS public URLs; a LAN party over
	// plain HTTP would be unable to join at all with Secure forced on.
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   int(sessionMaxAge.Seconds()),
		HttpOnly: true,
		Secure:   c.secure,
		SameSite: http.SameSiteLaxMode,
	})

	return nil
}

// read extracts and verifies the session carried by a request.
func (c *sessionCodec) read(r *http.Request) (session, error) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return session{}, errBadSession
	}

	return c.decode(cookie.Value)
}
