//go:build screenshots

// Command screenshots stages a party in the real web chat and photographs it
// for the README:
//
//	go run -tags screenshots ./scripts/screenshots            # writes docs/screenshots/*.png
//	go run -tags screenshots ./scripts/screenshots -serve     # and keeps the room open
//
// With -photos=false -serve -addr 127.0.0.1:8080 -invite-file FILE it is the
// fake backend of the dev room (scripts/dev-room.sh, DJALGO_DEV=fake devenv up):
// the staged party stays open on a fixed address, no Chromium needed.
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
	photos := flag.Bool("photos", true, "take the screenshots (false: only stage the room, needs no Chromium)")
	addr := flag.String("addr", "127.0.0.1:0", "address the room listens on")
	inviteFile := flag.String("invite-file", "", "write the guest and admin links to this file as JSON")
	guests := flag.Int("guests", 0, "made-up guests who join besides the named ones, for measuring the big screen")
	quiz := flag.String("quiz", "", "stage a song quiz round: guessing or revealed (only for looking around)")
	flag.Parse()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	opts := options{
		out: *out, serve: *serve, photos: *photos, addr: *addr, inviteFile: *inviteFile, guests: *guests, quiz: *quiz,
	}
	if err := run(ctx, opts); err != nil {
		log.Fatal(err)
	}
}

// options are the command line's choices.
type options struct {
	out        string
	serve      bool
	photos     bool
	addr       string
	inviteFile string
	guests     int
	quiz       string
}

func run(ctx context.Context, opts options) error {
	covers, err := startCoverServer()
	if err != nil {
		return err
	}
	defer covers.Close()

	listener, err := net.Listen("tcp", opts.addr)
	if err != nil {
		return err
	}

	base := "http://" + listener.Addr().String()

	party := newParty(covers.URL)
	party.crowdSize = opts.guests
	party.quiz = opts.quiz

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
	if err := party.stage(ctx, frontend, guestLink, adminLink); err != nil {
		return fmt.Errorf("staging the party: %w", err)
	}

	if !opts.photos {
		// A room to look around in, not to photograph: new links may come and go.
		party.newLinks = true

		// Sam and Ana are otherwise the two browsers taking the pictures, and
		// the taste map (links, crews, awards) waits for both to be here.
		if err := joinWithoutBrowsers(ctx, party, guestLink, adminLink); err != nil {
			return fmt.Errorf("staging the party: %w", err)
		}
	}

	if opts.photos {
		if err := os.MkdirAll(opts.out, 0o755); err != nil {
			return err
		}

		if err := photograph(ctx, base, guestLink, adminLink, opts.out); err != nil {
			return fmt.Errorf("taking the screenshots: %w", err)
		}

		abs, _ := filepath.Abs(opts.out)
		log.Printf("screenshots written to %s", abs)
	}

	// Written once the party is staged, so whoever waits for it finds a full room.
	if opts.inviteFile != "" {
		if err := frontend.WriteInviteFile(opts.inviteFile); err != nil {
			return fmt.Errorf("writing the invite file: %w", err)
		}
	}

	if opts.serve {
		log.Printf("the room stays open: guest %s  admin %s  (Ctrl+C ends it)", guestLink, adminLink)
		<-ctx.Done()
	}

	return nil
}

// joinWithoutBrowsers brings in Sam, an admin, and Ana, a guest, as plain
// WebSocket clients, for a room that is staged but not photographed.
func joinWithoutBrowsers(ctx context.Context, party *party, guestLink, adminLink string) error {
	if _, err := join(ctx, adminLink, "Sam", party); err != nil {
		return err
	}

	_, err := join(ctx, guestLink, "Ana", party)

	return err
}
