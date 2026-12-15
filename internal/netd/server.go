package netd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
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
}

// Server is the helper's HTTP API on its Unix socket.
//
//	GET  /devices                -> []Device
//	POST /devices/{mac}/grant    -> 204
//	POST /devices/{mac}/revoke   -> 204
type Server struct {
	Grants  *Grants
	Sources Sources
	Logger  *slog.Logger
	// stations runs Sources.Stations; replaced in tests.
	stations func(ctx context.Context) []string
}

// Handler returns the API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /devices", s.list)
	mux.HandleFunc("POST /devices/{mac}/grant", func(w http.ResponseWriter, r *http.Request) { s.set(w, r, true) })
	mux.HandleFunc("POST /devices/{mac}/revoke", func(w http.ResponseWriter, r *http.Request) { s.set(w, r, false) })

	return mux
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	devices := Merge(s.currentStations(r.Context()), s.leases(), s.Grants.List(), s.Sources.Vendors)

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(devices); err != nil {
		s.Logger.Warn("Writing the device list failed", "error", err)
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

	s.Logger.Info("Device internet access changed", "mac", mac, "allow", allow)
	w.WriteHeader(http.StatusNoContent)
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
