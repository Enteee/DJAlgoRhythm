// Package netd is the appliance's network helper: it lists the devices on the
// party WiFi and grants or revokes internet access for them.
//
// It runs as root on the appliance only, and DJAlgoRhythm reaches it over a
// Unix socket, so the web chat itself never needs privileges. A granted device
// gets internet through the box's upstream and may talk to other granted
// devices (a Chromecast speaker group, or the phone setting one up); every
// other device stays a guest that only sees the chat.
package netd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strings"
)

// ErrInvalidMAC reports a MAC address that is not six colon- or dash-separated
// hex bytes.
var ErrInvalidMAC = errors.New("netd: invalid MAC address")

// Device is one device the box knows about: on the WiFi now, holding a lease,
// or granted earlier.
type Device struct {
	MAC       string `json:"mac"`
	Vendor    string `json:"vendor,omitempty"`
	Hostname  string `json:"hostname,omitempty"`
	IP        string `json:"ip,omitempty"`
	Connected bool   `json:"connected"`
	Granted   bool   `json:"granted"`
	// Private is true for a randomized (locally administered) address, which
	// phones use per network; it has no vendor and may change if the phone
	// forgets the network.
	Private bool `json:"private,omitempty"`
}

// Lease is one line of the dnsmasq lease file.
type Lease struct {
	MAC      string
	IP       string
	Hostname string
}

const (
	macBytes = 6
	// localBit is the "locally administered" bit of the first octet.
	localBit = 0x02
	// leaseFields is how many fields a dnsmasq lease line has at least:
	// expiry, MAC, IP, hostname, client ID.
	leaseFields = 4
)

// NormalizeMAC returns mac as lower-case colon-separated hex, or
// ErrInvalidMAC.
func NormalizeMAC(mac string) (string, error) {
	hw, err := net.ParseMAC(strings.TrimSpace(mac))
	if err != nil || len(hw) != macBytes {
		return "", fmt.Errorf("%w: %q", ErrInvalidMAC, mac)
	}

	return hw.String(), nil
}

// isPrivate reports whether a normalised MAC is locally administered.
func isPrivate(mac string) bool {
	hw, err := net.ParseMAC(mac)

	return err == nil && hw[0]&localBit != 0
}

// ParseLeases reads a dnsmasq lease file. Malformed lines are skipped: the
// file is written by dnsmasq, and one bad line must not hide every device.
func ParseLeases(r io.Reader) []Lease {
	var leases []Lease

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < leaseFields {
			continue
		}

		mac, err := NormalizeMAC(fields[1])
		if err != nil {
			continue
		}

		hostname := fields[3]
		if hostname == "*" {
			hostname = ""
		}

		leases = append(leases, Lease{MAC: mac, IP: fields[2], Hostname: hostname})
	}

	return leases
}

// LeaseMAC returns the MAC holding the lease for ip. Two leases naming the
// same address with different MACs (a stale line) answer nothing rather than
// a guess: whoever asks hands identities out by it.
func LeaseMAC(leases []Lease, ip net.IP) (string, bool) {
	var found string

	for _, lease := range leases {
		leased := net.ParseIP(lease.IP)
		if leased == nil || !leased.Equal(ip) {
			continue
		}

		if found != "" && found != lease.MAC {
			return "", false
		}

		found = lease.MAC
	}

	return found, found != ""
}

// ParseStations reads the MAC addresses of associated stations out of
// either `iw dev <ap> station dump` ("Station 54:60:09:… (on djwl0)") or
// `hostapd_cli all_sta` (each MAC alone on a line, then key=value lines).
func ParseStations(r io.Reader) []string {
	var macs []string

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())

		var candidate string

		switch {
		case len(fields) >= 2 && fields[0] == "Station":
			candidate = fields[1]
		case len(fields) == 1:
			candidate = fields[0]
		default:
			continue
		}

		if mac, err := NormalizeMAC(candidate); err == nil {
			macs = append(macs, mac)
		}
	}

	return macs
}

// Merge combines what the WiFi, DHCP and the grant list each know into one
// list: connected devices first, then by vendor and MAC.
func Merge(stations []string, leases []Lease, granted []string, vendors VendorLookup) []Device {
	byMAC := map[string]*Device{}

	get := func(mac string) *Device {
		if d, ok := byMAC[mac]; ok {
			return d
		}

		d := &Device{MAC: mac, Private: isPrivate(mac)}
		if !d.Private && vendors != nil {
			d.Vendor = vendors.Vendor(mac)
		}
		byMAC[mac] = d

		return d
	}

	for _, mac := range stations {
		get(mac).Connected = true
	}

	for _, lease := range leases {
		d := get(lease.MAC)
		d.IP = lease.IP
		d.Hostname = lease.Hostname
	}

	for _, mac := range granted {
		get(mac).Granted = true
	}

	out := make([]Device, 0, len(byMAC))
	for _, d := range byMAC {
		out = append(out, *d)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Connected != out[j].Connected {
			return out[i].Connected
		}
		if out[i].Vendor != out[j].Vendor {
			return out[i].Vendor < out[j].Vendor
		}

		return out[i].MAC < out[j].MAC
	})

	return out
}
