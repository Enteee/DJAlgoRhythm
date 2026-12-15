package netd

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// NftSet names one nftables set of MAC addresses: family, table and set, as
// in `nft add element inet djalgorhythm-portal granted { ... }`.
type NftSet struct {
	Family string
	Table  string
	Set    string
}

// ParseNftSet reads "family table set".
func ParseNftSet(spec string) (NftSet, error) {
	const parts = 3

	fields := strings.Fields(spec)
	if len(fields) != parts {
		return NftSet{}, fmt.Errorf("netd: nft set %q is not \"family table set\"", spec)
	}

	return NftSet{Family: fields[0], Table: fields[1], Set: fields[2]}, nil
}

// Nft keeps MAC addresses in nftables sets by running the nft binary. Every
// set gets every grant: the portal's rules and the isolation rules each
// consult their own copy.
type Nft struct {
	Binary string
	Sets   []NftSet
	// run executes a command; replaced in tests.
	run func(ctx context.Context, name string, args ...string) error
}

// NewNft returns an Nft that runs binary for the given sets.
func NewNft(binary string, sets []NftSet) *Nft {
	return &Nft{Binary: binary, Sets: sets, run: runCommand}
}

// Allow adds mac to every set. Adding an element that is already there is
// not an error in nftables.
func (n *Nft) Allow(ctx context.Context, mac string) error {
	return n.each(ctx, "add", mac)
}

// Deny removes mac from every set; "destroy" rather than "delete", so a MAC
// that is not there is not an error either.
func (n *Nft) Deny(ctx context.Context, mac string) error {
	return n.each(ctx, "destroy", mac)
}

func (n *Nft) each(ctx context.Context, verb, mac string) error {
	for _, s := range n.Sets {
		if err := n.run(ctx, n.Binary, verb, "element", s.Family, s.Table, s.Set, "{", mac, "}"); err != nil {
			return fmt.Errorf("nft %s %s in %s %s %s: %w", verb, mac, s.Family, s.Table, s.Set, err)
		}
	}

	return nil
}

func runCommand(ctx context.Context, name string, args ...string) error {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput() // #nosec G204 G702 -- fixed binary, MAC validated.
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}

	return nil
}
