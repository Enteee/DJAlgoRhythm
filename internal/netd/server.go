package netd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
)

// Sources says where the helper finds what the box knows about devices.
type Sources struct {
	// Leases is the dnsmasq lease file.
	Leases string
	// Stations lists the stations associated with the access point; on the
	// appliance, `iw dev djwl0 station dump` (netlink, so it works inside the
	// service's sandbox, where hostapd_cli's /tmp reply socket would not).
	Stations []string
	// Vendors names MAC prefixes; may be nil.
	Vendors VendorLookup
	// Conntrack is the conntrack binary. A grant or revoke forgets the
	// device's tracked connections with it: the kernel keeps a connection's
	// NAT decision for its lifetime, so without this a speaker whose DNS was
	// redirected to the box before the grant keeps getting the box's answers
	// (it reuses the flow), and a revoked device keeps its running stream.
	Conntrack string
}

// Server is the helper's HTTP API on its Unix socket.
//
//	GET  /devices                -> []Device
//	POST /devices/{mac}/grant    -> 204
//	POST /devices/{mac}/revoke   -> 204
//	GET  /devices/by-ip/{ip}     -> {"mac": "..."} or 404
//
// The by-IP lookup is how the web chat recognizes a phone whose captive-portal
// sheet forgot its cookie: nginx passes the phone's address, the lease names
// its MAC.
type Server struct {
	Grants  *Grants
	Sources Sources
	Logger  *slog.Logger
	// stations runs Sources.Stations; replaced in tests.
	stations func(ctx context.Context) []string
	// forget drops a device's tracked connections; replaced in tests.
	forget func(ctx context.Context, ip string) error
}

// Handler returns the API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /devices", s.list)
	mux.HandleFunc("POST /devices/{mac}/grant", func(w http.ResponseWriter, r *http.Request) { s.set(w, r, true) })
	mux.HandleFunc("POST /devices/{mac}/revoke", func(w http.ResponseWriter, r *http.Request) { s.set(w, r, false) })
	mux.HandleFunc("GET /devices/by-ip/{ip}", s.byIP)

	return mux
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	devices := Merge(s.currentStations(r.Context()), s.leases(), s.Grants.List(), s.Sources.Vendors)

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(devices); err != nil {
		s.Logger.Warn("Writing the device list failed", "error", err)
	}
}

// MACByIP is the answer to a by-IP lookup.
type MACByIP struct {
	MAC string `json:"mac"`
}

// byIP answers which device holds the lease for an address. It reads only the
// lease file, so it is cheap enough for every join.
func (s *Server) byIP(w http.ResponseWriter, r *http.Request) {
	ip := net.ParseIP(r.PathValue("ip"))
	if ip == nil {
		http.Error(w, "invalid IP address", http.StatusBadRequest)
		return
	}

	mac, ok := LeaseMAC(s.leases(), ip)
	if !ok {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(MACByIP{MAC: mac}); err != nil {
		s.Logger.Warn("Writing a by-IP answer failed", "error", err)
	}
}

func (s *Server) set(w http.ResponseWriter, r *http.Request, allow bool) {
	mac, err := NormalizeMAC(r.PathValue("mac"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := s.Grants.Set(r.Context(), mac, allow); err != nil {
		s.Logger.Error("Changing a device's internet access failed", "mac", mac, "allow", allow, "error", err)
		http.Error(w, "could not change the device's access", http.StatusInternalServerError)

		return
	}

	s.forgetConnections(r.Context(), mac)

	s.Logger.Info("Device internet access changed", "mac", mac, "allow", allow)
	w.WriteHeader(http.StatusNoContent)
}

// forgetConnections drops what the kernel remembers about the device's
// connections, so the new rules apply to its very next packet. A failure is
// logged, not returned: the grant itself stands, and the old flows expire on
// their own once the device stops reusing them.
func (s *Server) forgetConnections(ctx context.Context, mac string) {
	ip := ""
	for _, lease := range s.leases() {
		if lease.MAC == mac {
			ip = lease.IP
		}
	}

	if ip == "" {
		return
	}

	forget := s.forget
	if forget == nil {
		forget = s.conntrackDelete
	}

	if err := forget(ctx, ip); err != nil {
		s.Logger.Warn("Forgetting a device's connections failed", "mac", mac, "ip", ip, "error", err)
	}
}

// conntrackDelete runs `conntrack -D -s ip`. conntrack exits 1 when there was
// nothing to delete, which is no failure here.
func (s *Server) conntrackDelete(ctx context.Context, ip string) error {
	if s.Sources.Conntrack == "" {
		return nil
	}

	// #nosec G204 G702 -- fixed binary; the IP comes from dnsmasq's lease file.
	cmd := exec.CommandContext(ctx, s.Sources.Conntrack, "-D", "-s", ip)
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return nil
		}

		return err
	}

	return nil
}

// leases reads the lease file; a missing one (no device ever asked) is empty.
func (s *Server) leases() []Lease {
	data, err := os.ReadFile(s.Sources.Leases)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			s.Logger.Warn("Reading the DHCP leases failed", "error", err)
		}

		return nil
	}

	return ParseLeases(bytes.NewReader(data))
}

func (s *Server) currentStations(ctx context.Context) []string {
	if s.stations != nil {
		return s.stations(ctx)
	}

	if len(s.Sources.Stations) == 0 {
		return nil
	}

	// #nosec G204 G702 -- the command comes from the helper's own flags.
	out, err := exec.CommandContext(ctx, s.Sources.Stations[0], s.Sources.Stations[1:]...).Output()
	if err != nil {
		// hostapd not running (incomplete configuration): nobody is connected.
		s.Logger.Debug("Listing WiFi stations failed", "error", err)
		return nil
	}

	return ParseStations(bytes.NewReader(out))
}
