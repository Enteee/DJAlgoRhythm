package webchat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/netd"
)

// The Devices panel: admins see who is on the party WiFi and grant or revoke
// a device's internet access -- the appliance's Chromecast speakers, or a
// phone that needs internet for a few minutes to set them up. The web chat
// has no privileges of its own; it asks the appliance's network helper
// (djalgorhythm-netd) over a Unix socket. Without a socket configured the
// panel does not exist.

// Errors returned by the device actions.
var (
	errNoDeviceControl    = errors.New("webchat: device control is not available here")
	errDevicesUnavailable = errors.New("webchat: the network helper did not answer, try again")
)

// DeviceController lists the WiFi's devices and changes their internet access.
type DeviceController interface {
	List(ctx context.Context) ([]netd.Device, error)
	SetInternet(ctx context.Context, mac string, allow bool) error
	// MACForIP names the device holding the lease for ip, or "" when none
	// does. It is how a phone whose portal sheet lost its cookie is known.
	MACForIP(ctx context.Context, ip string) (string, error)
}

// deviceTimeout bounds one call to the helper, which answers from local files
// and one nft command.
const deviceTimeout = 5 * time.Second

// socketDevices talks to djalgorhythm-netd over its Unix socket.
type socketDevices struct {
	client *http.Client
}

// newSocketDevices returns a controller for the helper listening on path.
func newSocketDevices(path string) *socketDevices {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", path)
		},
	}

	return &socketDevices{client: &http.Client{Transport: transport, Timeout: deviceTimeout}}
}

// helperURL is the base for requests; the host is ignored by the socket dialer.
const helperURL = "http://netd"

func (s *socketDevices) List(ctx context.Context) ([]netd.Device, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, helperURL+"/devices", http.NoBody)
	if err != nil {
		return nil, err
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("netd: list returned %s", resp.Status)
	}

	var devices []netd.Device
	if err := json.NewDecoder(resp.Body).Decode(&devices); err != nil {
		return nil, fmt.Errorf("netd: decode devices: %w", err)
	}

	return devices, nil
}

func (s *socketDevices) SetInternet(ctx context.Context, mac string, allow bool) error {
	verb := "revoke"
	if allow {
		verb = "grant"
	}

	target := helperURL + "/devices/" + url.PathEscape(mac) + "/" + verb

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, http.NoBody)
	if err != nil {
		return err
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("netd: %s returned %s", verb, resp.Status)
	}

	return nil
}

func (s *socketDevices) MACForIP(ctx context.Context, ip string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, helperURL+"/devices/by-ip/"+url.PathEscape(ip), http.NoBody)
	if err != nil {
		return "", err
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return "", nil
	default:
		return "", fmt.Errorf("netd: by-ip returned %s", resp.Status)
	}

	var answer netd.MACByIP
	if err := json.NewDecoder(resp.Body).Decode(&answer); err != nil {
		return "", fmt.Errorf("netd: decode by-ip: %w", err)
	}

	return answer.MAC, nil
}

// sendDevices answers an admin's listDevices with the current list, to that
// admin only: MAC addresses are nothing for a guest's eyes.
func (h *Hub) sendDevices(ctx context.Context, userID string) error {
	if !h.roleOf(userID).IsAdmin() {
		return errAdminOnly
	}

	if h.devices == nil {
		return errNoDeviceControl
	}

	callCtx, cancel := context.WithTimeout(ctx, deviceTimeout)
	defer cancel()

	devices, err := h.devices.List(callCtx)
	if err != nil {
		h.logger.Warn("Listing WiFi devices failed", zap.Error(err))
		return errDevicesUnavailable
	}

	if devices == nil {
		devices = []netd.Device{}
	}

	h.deliver(&serverEvent{Type: eventDevices, Devices: &devices}, userID)

	return nil
}

// setDeviceInternet grants or revokes one device's internet access on an
// administrator's behalf, then sends them the updated list.
func (h *Hub) setDeviceInternet(ctx context.Context, userID, mac string, allow bool) error {
	if !h.roleOf(userID).IsAdmin() {
		return errAdminOnly
	}

	if h.devices == nil {
		return errNoDeviceControl
	}

	normalized, err := netd.NormalizeMAC(mac)
	if err != nil {
		return errDevicesUnavailable
	}

	callCtx, cancel := context.WithTimeout(ctx, deviceTimeout)
	defer cancel()

	if err := h.devices.SetInternet(callCtx, normalized, allow); err != nil {
		h.logger.Warn("Changing a device's internet access failed", zap.String("mac", normalized), zap.Error(err))
		return errDevicesUnavailable
	}

	h.logger.Info("Device internet access changed from the chat",
		zap.String("by", userID), zap.String("mac", normalized), zap.Bool("allow", allow))

	return h.sendDevices(ctx, userID)
}
