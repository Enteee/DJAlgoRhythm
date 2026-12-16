// Package netx provides the HTTP client every outgoing API call uses.
//
// The box can switch uplinks under a running process: the cable is pulled
// and a phone's USB tethering takes over. Connections opened over the old
// uplink keep its source address, their packets go out the new one and are
// silently dropped, and a request on such a connection waits for a reply
// that never comes. Go's and the SDKs' own timeouts notice that only after
// 30 seconds to 10 minutes, and the chat is serialized behind it.
//
// The client here has the kernel close a connection whose data stays
// unacknowledged for a few seconds, and probe idle ones, so a request on a
// dead connection fails fast and the retry dials over the uplink that works.
package netx

import (
	"net"
	"net/http"
	"syscall"
	"time"
)

const (
	// userTimeout is how long sent data may stay unacknowledged before the
	// kernel gives up on the connection. Generous for a slow mobile link,
	// short next to a chat user waiting for an answer.
	userTimeout = 10 * time.Second
	// dialTimeout bounds connecting.
	dialTimeout = 10 * time.Second
	// keepAliveIdle, keepAliveInterval and keepAliveCount find dead idle
	// connections before a request is sent on one.
	keepAliveIdle     = 15 * time.Second
	keepAliveInterval = 5 * time.Second
	keepAliveCount    = 2
)

// NewHTTPClient returns a client whose connections fail fast when the network
// under them goes away. timeout bounds whole requests; zero leaves that to the
// caller (the LLM SDKs set their own per-request deadlines).
func NewHTTPClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{
		Timeout: dialTimeout,
		KeepAliveConfig: net.KeepAliveConfig{
			Enable:   true,
			Idle:     keepAliveIdle,
			Interval: keepAliveInterval,
			Count:    keepAliveCount,
		},
		Control: func(_, _ string, raw syscall.RawConn) error {
			var sockErr error
			if err := raw.Control(func(fd uintptr) {
				sockErr = setUserTimeout(fd, userTimeout)
			}); err != nil {
				return err
			}

			return sockErr
		},
	}

	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		base = &http.Transport{}
	}

	transport := base.Clone()
	transport.DialContext = dialer.DialContext

	return &http.Client{Transport: transport, Timeout: timeout}
}
