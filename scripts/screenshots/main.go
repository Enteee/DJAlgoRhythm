//go:build screenshots

// Command screenshots stages a party in the real web chat and photographs it
// for the README:
//
//	go run -tags screenshots ./scripts/screenshots            # writes docs/screenshots/*.png
//	go run -tags screenshots ./scripts/screenshots -serve     # and keeps the room open
//
// The room is the real webchat.Frontend with the real UI (build it first:
// make build-frontend). Guests are WebSocket clients, the bot's replies are
// the real catalog messages, and headless Chromium, driven over the DevTools
// protocol, joins as two more people and takes the pictures. Cover art is
// generated and served over local TLS; the playing song and its lyrics are
// made up. Nothing reaches Spotify, an AI or the internet.
//
// It sits behind a build tag so the linters and tests of the real program do
// not carry a staging script.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"go.uber.org/zap"

	"djalgorhythm/internal/chat/webchat"
)

func main() {
	out := flag.String("out", "docs/screenshots", "directory the screenshots are written to")
	serve := flag.Bool("serve", false, "keep the room open after the screenshots, to look around")
	flag.Parse()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := run(ctx, *out, *serve); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, out string, serve bool) error {
	covers, err := startCoverServer()
	if err != nil {
		return err
	}
	defer covers.Close()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}

	base := "http://" + listener.Addr().String()

	party := newParty(covers.URL)

	frontend, err := webchat.NewFrontend(&webchat.Config{
		PublicURL:     base,
		Language:      "en",
		SessionSecret: "screenshots-only-not-a-secret",
		WifiSSID:      "DJAlgoRhythm Party",
		WifiPSK:       "dance-all-night",
		Lyrics:        party,
		Playback:      party,
	}, zap.NewNop())
	if err != nil {
		return err
	}

	mux := http.NewServeMux()
	for _, path := range webchat.MountPaths() {
		mux.Handle(path, frontend.Handler())
	}

	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()

	if err := frontend.Start(ctx); err != nil {
		return err
	}

	go func() { _ = frontend.Listen(ctx, party.bot(ctx, frontend)) }()

	guestLink, adminLink := frontend.InviteLinks()
	if err := party.stage(ctx, frontend, guestLink); err != nil {
		return fmt.Errorf("staging the party: %w", err)
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}

	if err := photograph(ctx, base, guestLink, adminLink, out); err != nil {
		return fmt.Errorf("taking the screenshots: %w", err)
	}

	abs, _ := filepath.Abs(out)
	log.Printf("screenshots written to %s", abs)

	if serve {
		log.Printf("the room stays open: guest %s  admin %s  (Ctrl+C ends it)", guestLink, adminLink)
		<-ctx.Done()
	}

	return nil
}
