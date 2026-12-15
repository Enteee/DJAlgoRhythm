package netd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// Firewall applies a grant to the running system: on the appliance, an
// element in the nftables sets that the portal and isolation rules consult.
type Firewall interface {
	Allow(ctx context.Context, mac string) error
	Deny(ctx context.Context, mac string) error
}

// Grants is the remembered list of devices with internet, kept in a file so
// a reboot does not cut the speakers off, and mirrored into the firewall.
type Grants struct {
	path     string
	firewall Firewall

	mu   sync.Mutex
	macs []string
}

const grantsFileMode = 0o600

// LoadGrants reads the list at path (a missing file is an empty list) and
// applies every entry to the firewall, which is how grants survive reboots
// and firewall reloads.
func LoadGrants(ctx context.Context, path string, firewall Firewall) (*Grants, error) {
	g := &Grants{path: path, firewall: firewall}

	data, err := os.ReadFile(path) // #nosec G304 -- the path is the helper's own state file, from a flag.
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read grants: %w", err)
	}

	for _, line := range strings.Split(string(data), "\n") {
		mac, macErr := NormalizeMAC(line)
		if macErr != nil || slices.Contains(g.macs, mac) {
			continue
		}

		if allowErr := firewall.Allow(ctx, mac); allowErr != nil {
			return nil, allowErr
		}
		g.macs = append(g.macs, mac)
	}

	return g, nil
}

// Reapply pushes every grant into the firewall again, for when the firewall
// was reloaded and its sets came back empty.
func (g *Grants) Reapply(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	for _, mac := range g.macs {
		if err := g.firewall.Allow(ctx, mac); err != nil {
			return err
		}
	}

	return nil
}

// List returns the granted MACs.
func (g *Grants) List() []string {
	g.mu.Lock()
	defer g.mu.Unlock()

	return slices.Clone(g.macs)
}

// Set grants (allow) or revokes internet for mac. Doing what is already the
// case is not an error.
func (g *Grants) Set(ctx context.Context, mac string, allow bool) error {
	mac, err := NormalizeMAC(mac)
	if err != nil {
		return err
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	has := slices.Contains(g.macs, mac)
	if has == allow {
		return nil
	}

	next := slices.DeleteFunc(slices.Clone(g.macs), func(m string) bool { return m == mac })
	if allow {
		next = append(next, mac)
	}

	// File first: if the firewall then fails, a restart re-applies what the
	// file says, rather than the box forgetting a grant it showed as given.
	if saveErr := g.save(next); saveErr != nil {
		return saveErr
	}

	if allow {
		err = g.firewall.Allow(ctx, mac)
	} else {
		err = g.firewall.Deny(ctx, mac)
	}
	if err != nil {
		return err
	}

	g.macs = next

	return nil
}

// save writes the list atomically: a half-written file after a power cut
// would lose every grant.
func (g *Grants) save(macs []string) error {
	tmp, err := os.CreateTemp(filepath.Dir(g.path), ".grants-*")
	if err != nil {
		return fmt.Errorf("save grants: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()

	content := strings.Join(macs, "\n")
	if content != "" {
		content += "\n"
	}

	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("save grants: %w", err)
	}

	if err := tmp.Chmod(grantsFileMode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("save grants: %w", err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("save grants: %w", err)
	}

	if err := os.Rename(tmp.Name(), g.path); err != nil {
		return fmt.Errorf("save grants: %w", err)
	}

	return nil
}
