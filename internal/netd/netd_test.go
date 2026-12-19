package netd

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	chromecast = "54:60:09:e8:74:02"
	phone      = "fe:f5:bd:00:ad:8d"
)

func TestNormalizeMAC(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"54:60:09:E8:74:02", chromecast},
		{"54-60-09-e8-74-02", chromecast},
		{"  54:60:09:e8:74:02\n", chromecast},
	} {
		got, err := NormalizeMAC(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("NormalizeMAC(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}

	for _, bad := range []string{"", "54:60:09", "zz:60:09:e8:74:02", "54:60:09:e8:74:02:00:00", "../../etc"} {
		if _, err := NormalizeMAC(bad); !errors.Is(err, ErrInvalidMAC) {
			t.Errorf("NormalizeMAC(%q) error = %v, want ErrInvalidMAC", bad, err)
		}
	}
}

func TestParseLeases(t *testing.T) {
	leases := ParseLeases(strings.NewReader(
		"1797402614 54:60:09:e8:74:02 10.42.0.190 Chromecast-Audio *\n" +
			"1797395547 fe:f5:bd:00:ad:8d 10.42.0.120 * 01:fe:f5:bd:00:ad:8d\n" +
			"garbage\n" +
			"1 not-a-mac 10.42.0.9 x *\n"))

	want := []Lease{
		{MAC: chromecast, IP: "10.42.0.190", Hostname: "Chromecast-Audio"},
		{MAC: phone, IP: "10.42.0.120"},
	}
	if !slices.Equal(leases, want) {
		t.Errorf("ParseLeases = %+v, want %+v", leases, want)
	}
}

func TestParseStations(t *testing.T) {
	for name, out := range map[string]string{
		"hostapd_cli": "54:60:09:e8:74:02\nflags=[AUTH][ASSOC]\naid=1\nfe:f5:bd:00:ad:8d\nrx_packets=3\n",
		"iw": "Station 54:60:09:e8:74:02 (on djwl0)\n\tinactive time:\t10 ms\n" +
			"Station fe:f5:bd:00:ad:8d (on djwl0)\n\tsignal:  \t-40 dBm\n",
	} {
		if got := ParseStations(strings.NewReader(out)); !slices.Equal(got, []string{chromecast, phone}) {
			t.Errorf("ParseStations(%s) = %v", name, got)
		}
	}
}

func TestParseOUI(t *testing.T) {
	oui := ParseOUI(strings.NewReader(
		"OUI/MA-L\t\t\tOrganization\n" +
			"54-60-09   (hex)\t\tGoogle, Inc.\n" +
			"546009     (base 16)\t\tGoogle, Inc.\n" +
			"\t\t\t\t1600 Example Street\n"))

	if got := oui.Vendor(chromecast); got != "Google, Inc." {
		t.Errorf("Vendor = %q", got)
	}

	if got := oui.Vendor("00:00:00:00:00:01"); got != "" {
		t.Errorf("unknown prefix Vendor = %q, want empty", got)
	}
}

func TestMergeKnowsEveryDeviceOnce(t *testing.T) {
	devices := Merge(
		[]string{chromecast},
		[]Lease{{MAC: chromecast, IP: "10.42.0.190"}, {MAC: phone, IP: "10.42.0.120"}},
		[]string{chromecast, "aa:00:00:00:00:01"},
		OUI{"54:60:09": "Google, Inc."},
	)

	if len(devices) != 3 {
		t.Fatalf("Merge returned %d devices, want 3: %+v", len(devices), devices)
	}

	want := Device{MAC: chromecast, Vendor: "Google, Inc.", IP: "10.42.0.190", Connected: true, Granted: true}
	if devices[0] != want {
		t.Errorf("connected device first, fully merged; got %+v, want %+v", devices[0], want)
	}

	i := slices.IndexFunc(devices, func(d Device) bool { return d.MAC == phone })
	if i < 0 || !devices[i].Private || devices[i].Vendor != "" {
		t.Errorf("a randomized MAC is private and has no vendor: %+v", devices)
	}
}

// fakeFirewall records what is allowed.
type fakeFirewall struct {
	allowed map[string]bool
	fail    bool
}

func (f *fakeFirewall) Allow(_ context.Context, mac string) error {
	if f.fail {
		return errors.New("nft failed")
	}
	f.allowed[mac] = true

	return nil
}

func (f *fakeFirewall) Deny(_ context.Context, mac string) error {
	if f.fail {
		return errors.New("nft failed")
	}
	delete(f.allowed, mac)

	return nil
}

func mustSet(t *testing.T, grants *Grants, mac string, allow bool) {
	t.Helper()

	if err := grants.Set(t.Context(), mac, allow); err != nil {
		t.Fatalf("Set(%s, %v): %v", mac, allow, err)
	}
}

func TestGrantsAreIdempotentAndRevocable(t *testing.T) {
	fw := &fakeFirewall{allowed: map[string]bool{}}

	grants, err := LoadGrants(t.Context(), filepath.Join(t.TempDir(), "granted"), fw)
	if err != nil {
		t.Fatalf("LoadGrants on a missing file: %v", err)
	}

	mustSet(t, grants, "54:60:09:E8:74:02", true)
	mustSet(t, grants, chromecast, true)
	mustSet(t, grants, phone, true)
	mustSet(t, grants, phone, false)

	if !fw.allowed[chromecast] || fw.allowed[phone] {
		t.Errorf("firewall = %v, want only the Chromecast", fw.allowed)
	}
	if got := grants.List(); !slices.Equal(got, []string{chromecast}) {
		t.Errorf("List = %v", got)
	}
}

func TestGrantsSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "granted")

	grants, err := LoadGrants(t.Context(), path, &fakeFirewall{allowed: map[string]bool{}})
	if err != nil {
		t.Fatal(err)
	}
	mustSet(t, grants, chromecast, true)

	rebooted := &fakeFirewall{allowed: map[string]bool{}}
	if _, err = LoadGrants(t.Context(), path, rebooted); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !rebooted.allowed[chromecast] || len(rebooted.allowed) != 1 {
		t.Errorf("after reload firewall = %v, want only the Chromecast", rebooted.allowed)
	}

	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != grantsFileMode {
		t.Errorf("state file: %v, %v", info, err)
	}
}

func TestReapplyRestoresAFlushedFirewall(t *testing.T) {
	fw := &fakeFirewall{allowed: map[string]bool{}}

	grants, err := LoadGrants(t.Context(), filepath.Join(t.TempDir(), "granted"), fw)
	if err != nil {
		t.Fatal(err)
	}
	mustSet(t, grants, chromecast, true)

	clear(fw.allowed) // what `flush ruleset` does to the sets

	if err = grants.Reapply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !fw.allowed[chromecast] {
		t.Error("Reapply did not restore the grant")
	}
}

func TestGrantThatTheFirewallRefusesIsNotShownAsGiven(t *testing.T) {
	grants, err := LoadGrants(t.Context(), filepath.Join(t.TempDir(), "granted"), &fakeFirewall{fail: true})
	if err != nil {
		t.Fatal(err)
	}

	if err = grants.Set(t.Context(), chromecast, true); err == nil {
		t.Fatal("grant succeeded although the firewall failed")
	}
	if len(grants.List()) != 0 {
		t.Errorf("List = %v after a failed grant", grants.List())
	}
}

func TestNftRunsEverySet(t *testing.T) {
	var calls []string

	nft := NewNft("nft", []NftSet{{"inet", "portal", "granted"}, {"bridge", "isolation", "granted"}})
	nft.run = func(_ context.Context, name string, args ...string) error {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return nil
	}

	if err := nft.Allow(t.Context(), chromecast); err != nil {
		t.Fatal(err)
	}
	if err := nft.Deny(t.Context(), chromecast); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"nft add element inet portal granted { 54:60:09:e8:74:02 }",
		"nft add element bridge isolation granted { 54:60:09:e8:74:02 }",
		"nft destroy element inet portal granted { 54:60:09:e8:74:02 }",
		"nft destroy element bridge isolation granted { 54:60:09:e8:74:02 }",
	}
	if !slices.Equal(calls, want) {
		t.Errorf("nft calls:\n%s\nwant:\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
}

// testServer runs the API with one lease, one connected Chromecast and a
// fake firewall.
func testServer(t *testing.T) (*httptest.Server, *fakeFirewall) {
	t.Helper()

	dir := t.TempDir()
	leases := filepath.Join(dir, "leases")
	if err := os.WriteFile(leases, []byte("1 54:60:09:e8:74:02 10.42.0.190 * *\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	fw := &fakeFirewall{allowed: map[string]bool{}}
	grants, err := LoadGrants(t.Context(), filepath.Join(dir, "granted"), fw)
	if err != nil {
		t.Fatal(err)
	}

	server := &Server{
		Grants:   grants,
		Logger:   slog.New(slog.DiscardHandler),
		Sources:  Sources{Leases: leases},
		stations: func(context.Context) []string { return []string{chromecast} },
		forget: func(_ context.Context, ip string) error {
			forgotten = append(forgotten, ip)
			return nil
		},
	}
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)

	return ts, fw
}

// forgotten records the IPs whose connections testServer's helper dropped.
var forgotten []string

// do sends a request and returns its status and body.
func do(t *testing.T, method, url string) (status int, body []byte) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err = io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	return resp.StatusCode, body
}

func TestServerGrantsByMAC(t *testing.T) {
	ts, fw := testServer(t)

	if code, _ := do(t, http.MethodPost, ts.URL+"/devices/54-60-09-E8-74-02/grant"); code != http.StatusNoContent {
		t.Errorf("grant status %d", code)
	}
	if code, _ := do(t, http.MethodPost, ts.URL+"/devices/not-a-mac/grant"); code != http.StatusBadRequest {
		t.Errorf("bad MAC status %d", code)
	}
	if !fw.allowed[chromecast] {
		t.Error("the grant did not reach the firewall")
	}
}

func TestChangingAccessForgetsTheDevicesConnections(t *testing.T) {
	ts, _ := testServer(t)
	forgotten = nil

	do(t, http.MethodPost, ts.URL+"/devices/"+chromecast+"/grant")
	do(t, http.MethodPost, ts.URL+"/devices/"+chromecast+"/revoke")

	if !slices.Equal(forgotten, []string{"10.42.0.190", "10.42.0.190"}) {
		t.Errorf("forgotten = %v, want the lease's IP on grant and on revoke", forgotten)
	}
}

func TestServerListsDevices(t *testing.T) {
	ts, _ := testServer(t)
	do(t, http.MethodPost, ts.URL+"/devices/"+chromecast+"/grant")

	_, body := do(t, http.MethodGet, ts.URL+"/devices")

	var devices []Device
	if err := json.Unmarshal(body, &devices); err != nil {
		t.Fatal(err)
	}

	want := []Device{{MAC: chromecast, IP: "10.42.0.190", Connected: true, Granted: true}}
	if !slices.Equal(devices, want) {
		t.Errorf("devices = %+v, want %+v", devices, want)
	}
}

func TestServerFindsTheMACByIP(t *testing.T) {
	ts, _ := testServer(t)

	code, body := do(t, http.MethodGet, ts.URL+"/devices/by-ip/10.42.0.190")
	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}

	var answer MACByIP
	if err := json.Unmarshal(body, &answer); err != nil {
		t.Fatal(err)
	}

	if answer.MAC != chromecast {
		t.Errorf("mac = %q, want %q", answer.MAC, chromecast)
	}

	if code, _ := do(t, http.MethodGet, ts.URL+"/devices/by-ip/10.42.0.191"); code != http.StatusNotFound {
		t.Errorf("unleased address: status %d, want 404", code)
	}

	if code, _ := do(t, http.MethodGet, ts.URL+"/devices/by-ip/not-an-ip"); code != http.StatusBadRequest {
		t.Errorf("bad address: status %d, want 400", code)
	}
}

func TestLeaseMACRefusesAnAmbiguousAddress(t *testing.T) {
	ip := net.ParseIP("10.42.0.150")
	leases := []Lease{
		{MAC: "aa:aa:aa:aa:aa:aa", IP: "10.42.0.150"},
		{MAC: "bb:bb:bb:bb:bb:bb", IP: "10.42.0.150"},
	}

	if mac, ok := LeaseMAC(leases, ip); ok {
		t.Errorf("two MACs on one address answered %q", mac)
	}

	if mac, ok := LeaseMAC(leases[:1], ip); !ok || mac != "aa:aa:aa:aa:aa:aa" {
		t.Errorf("one lease: got %q, %v", mac, ok)
	}
}
