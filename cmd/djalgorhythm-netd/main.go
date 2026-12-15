// Command djalgorhythm-netd is the appliance's network helper. It runs as
// root, listens on a Unix socket that only the djalgorhythm group can reach,
// and lets the web chat's admins see the devices on the party WiFi and grant
// or revoke their internet access. See internal/netd.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"os/user"
	"strconv"
	"strings"
	"syscall"
	"time"

	"djalgorhythm/internal/netd"
)

const (
	socketMode        = 0o660
	readHeaderTimeout = 5 * time.Second
	shutdownTimeout   = 5 * time.Second
)

type options struct {
	socket      string
	socketGroup string
	state       string
	leases      string
	oui         string
	nft         string
	sets        string
	stations    string
	conntrack   string
}

func main() {
	opts := options{}
	flag.StringVar(&opts.socket, "socket", "/run/djalgorhythm-netd/sock", "Unix socket to listen on")
	flag.StringVar(&opts.socketGroup, "socket-group", "", "group that may use the socket (mode 0660)")
	flag.StringVar(&opts.state, "state", "/var/lib/djalgorhythm-netd/granted", "file of granted MAC addresses")
	flag.StringVar(&opts.leases, "leases", "/var/lib/dnsmasq/dnsmasq.leases", "dnsmasq lease file")
	flag.StringVar(&opts.oui, "oui", "", "IEEE oui.txt for vendor names (optional)")
	flag.StringVar(&opts.nft, "nft", "nft", "nft binary")
	flag.StringVar(&opts.sets, "sets", "", `nftables sets to keep granted MACs in, "family table set" separated by commas`)
	flag.StringVar(&opts.stations, "stations", "", "command listing associated stations (iw dev <ap> station dump)")
	flag.StringVar(&opts.conntrack, "conntrack", "", "conntrack binary, to forget a device's connections on a change")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))

	if err := run(logger, &opts); err != nil {
		logger.Error("djalgorhythm-netd failed", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, opts *options) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	sets, err := parseSets(opts.sets)
	if err != nil {
		return err
	}

	grants, err := netd.LoadGrants(ctx, opts.state, netd.NewNft(opts.nft, sets))
	if err != nil {
		return err
	}
	logger.Info("Grants applied", "devices", len(grants.List()))

	server := &netd.Server{
		Grants: grants,
		Logger: logger,
		Sources: netd.Sources{
			Leases:    opts.leases,
			Stations:  strings.Fields(opts.stations),
			Vendors:   loadOUI(logger, opts.oui),
			Conntrack: opts.conntrack,
		},
	}

	go reapplyOnHangup(ctx, logger, grants)

	listener, err := listen(ctx, opts.socket, opts.socketGroup)
	if err != nil {
		return err
	}

	httpServer := &http.Server{Handler: server.Handler(), ReadHeaderTimeout: readHeaderTimeout}

	go func() {
		<-ctx.Done()

		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()

	logger.Info("Listening", "socket", opts.socket)
	if err := httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}

// reapplyOnHangup re-applies every grant on SIGHUP: a firewall reload starts
// from an empty ruleset, and systemd propagates that reload as a hangup.
func reapplyOnHangup(ctx context.Context, logger *slog.Logger, grants *netd.Grants) {
	hangup := make(chan os.Signal, 1)
	signal.Notify(hangup, syscall.SIGHUP)
	defer signal.Stop(hangup)

	for {
		select {
		case <-ctx.Done():
			return
		case <-hangup:
			if err := grants.Reapply(ctx); err != nil {
				logger.Error("Re-applying grants failed", "error", err)
				continue
			}
			logger.Info("Grants re-applied", "devices", len(grants.List()))
		}
	}
}

func parseSets(spec string) ([]netd.NftSet, error) {
	var sets []netd.NftSet

	for _, part := range strings.Split(spec, ",") {
		if strings.TrimSpace(part) == "" {
			continue
		}

		set, err := netd.ParseNftSet(part)
		if err != nil {
			return nil, err
		}
		sets = append(sets, set)
	}

	return sets, nil
}

// loadOUI reads the vendor list. Without it devices are listed by MAC only,
// which is worse but not broken.
func loadOUI(logger *slog.Logger, path string) netd.VendorLookup {
	if path == "" {
		return nil
	}

	file, err := os.Open(path) // #nosec G304 -- the path comes from the helper's own flags.
	if err != nil {
		logger.Warn("No vendor names", "error", err)
		return nil
	}
	defer func() { _ = file.Close() }()

	return netd.ParseOUI(file)
}

// listen opens the socket, replacing a stale one, and hands it to group.
func listen(ctx context.Context, path, group string) (net.Listener, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("remove stale socket: %w", err)
	}

	var config net.ListenConfig

	listener, err := config.Listen(ctx, "unix", path)
	if err != nil {
		return nil, fmt.Errorf("listen: %w", err)
	}

	if group != "" {
		g, lookupErr := user.LookupGroup(group)
		if lookupErr != nil {
			return nil, fmt.Errorf("socket group: %w", lookupErr)
		}

		gid, convErr := strconv.Atoi(g.Gid)
		if convErr != nil {
			return nil, fmt.Errorf("socket group: %w", convErr)
		}

		if chownErr := os.Chown(path, -1, gid); chownErr != nil {
			return nil, fmt.Errorf("socket group: %w", chownErr)
		}
	}

	// #nosec G302 -- a socket, not a file: the djalgorhythm group must reach it.
	if err := os.Chmod(path, socketMode); err != nil {
		return nil, fmt.Errorf("socket mode: %w", err)
	}

	return listener, nil
}
