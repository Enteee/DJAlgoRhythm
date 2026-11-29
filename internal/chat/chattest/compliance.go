package chattest

import (
	"context"
	"testing"
	"time"

	"djalgorhythm/internal/chat"
)

// listenStopTimeout bounds how long Listen may take to notice a canceled
// context before the contract is considered violated.
const listenStopTimeout = 2 * time.Second

// Options configures the contract suite for one chat.Frontend implementation.
type Options struct {
	// New constructs a fresh, unstarted frontend. Required.
	New func(t *testing.T) chat.Frontend

	// WantRoomID is the room the frontend is expected to report.
	WantRoomID string

	// SkipListen omits the Listen contract check. Frontends that build their
	// transport inside Start cannot Listen on an unstarted instance.
	SkipListen bool
}

// RunComplianceSuite checks the parts of the chat.Frontend contract that hold
// for every implementation and that need no network access.
//
// It deliberately does not exercise sending, reacting or approval round-trips:
// those need a live transport and belong in each frontend's own tests. What it
// does pin down are the contracts the dispatcher silently depends on.
func RunComplianceSuite(t *testing.T, opts Options) {
	t.Helper()

	if opts.New == nil {
		t.Fatal("chattest: Options.New is required")
	}

	runRoomIDChecks(t, opts)
	runApprovalChecks(t, opts)

	if !opts.SkipListen {
		runListenCheck(t, opts)
	}
}

// runRoomIDChecks verifies RoomID reports the expected room consistently.
func runRoomIDChecks(t *testing.T, opts Options) {
	t.Helper()

	t.Run("RoomID matches expectation and is stable", func(t *testing.T) {
		frontend := opts.New(t)

		first := frontend.RoomID()
		if first != opts.WantRoomID {
			t.Errorf("RoomID() = %q, want %q", first, opts.WantRoomID)
		}

		if second := frontend.RoomID(); second != first {
			t.Errorf("RoomID() is not stable: %q then %q", first, second)
		}
	})
}

// runApprovalChecks verifies the approval contracts that hold before Start.
func runApprovalChecks(t *testing.T, opts Options) {
	t.Helper()

	t.Run("community approval is disabled by a non-positive threshold", func(t *testing.T) {
		frontend := opts.New(t)

		for _, threshold := range []int{0, -1} {
			approved, err := frontend.AwaitCommunityApproval(context.Background(), "1", threshold, 1, "requester")
			if err != nil {
				t.Errorf("AwaitCommunityApproval(threshold=%d) returned error: %v", threshold, err)
			}
			if approved {
				t.Errorf("AwaitCommunityApproval(threshold=%d) approved; a non-positive threshold must disable it",
					threshold)
			}
		}
	})

	t.Run("IsAdminApprovalEnabled is answerable before Start", func(t *testing.T) {
		frontend := opts.New(t)

		// The dispatcher calls this on every request, so it must not depend on
		// a started transport. We only care that it answers without panicking.
		_ = frontend.IsAdminApprovalEnabled()
	})

	t.Run("queue track decision handler is accepted", func(t *testing.T) {
		frontend := opts.New(t)

		frontend.SetQueueTrackDecisionHandler(func(_ context.Context, _ string, _ bool) {})
	})
}

// runListenCheck verifies Listen honors context cancellation, which the
// dispatcher relies on to shut down.
func runListenCheck(t *testing.T, opts Options) {
	t.Helper()

	t.Run("Listen returns when the context is canceled", func(t *testing.T) {
		frontend := opts.New(t)

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)

		go func() {
			done <- frontend.Listen(ctx, func(*chat.Message) {})
		}()

		cancel()

		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Listen returned error after cancellation: %v", err)
			}
		case <-time.After(listenStopTimeout):
			t.Fatalf("Listen did not return within %s of cancellation; the dispatcher blocks on it", listenStopTimeout)
		}
	})
}
