package core

import (
	"testing"
	"time"

	"go.uber.org/zap"
)

// newFlowTestDispatcher builds a dispatcher wired for recommendation flows, with
// the shipped approval settings so the test exercises the real TTL arithmetic.
func newFlowTestDispatcher(t *testing.T) *Dispatcher {
	t.Helper()

	return &Dispatcher{
		config: &Config{App: AppConfig{
			QueueTrackApprovalTimeoutSecs: DefaultQueueTrackApprovalTimeoutSecs,
			MaxQueueTrackReplacements:     DefaultMaxQueueTrackReplacements,
		}},
		logger:                  zap.NewNop(),
		queueManagementFlows:    make(map[string]*QueueManagementFlow),
		pendingApprovalMessages: make(map[string]*queueApprovalContext),
	}
}

// TestOnlyOneRecommendationIsInFlight is the approval-prompt flood.
//
// The guard used to be released by a deferred call at the end of every tick, so
// one exhausted playlist produced a flow, a recommendation call and a message to
// the room every two seconds for the whole thirty-second approval window — the
// loop aims at the end of the playing track, and with the push already due the
// delay floors at two seconds.
func TestOnlyOneRecommendationIsInFlight(t *testing.T) {
	dispatcher := newFlowTestDispatcher(t)

	first := dispatcher.beginQueueManagementFlow()
	if first == nil {
		t.Fatal("the first recommendation was refused")
	}

	// Ten ticks' worth of attempts while the first is still unanswered.
	for i := range 10 {
		if again := dispatcher.beginQueueManagementFlow(); again != nil {
			t.Fatalf("attempt %d started a second flow %q while one was unanswered", i+1, again.FlowID)
		}
	}

	if got := len(dispatcher.queueManagementFlows); got != 1 {
		t.Fatalf("flows = %d, want exactly 1", got)
	}

	// Once it resolves, the next one may go ahead.
	dispatcher.removeQueueManagementFlow(first.FlowID)

	if next := dispatcher.beginQueueManagementFlow(); next == nil {
		t.Fatal("no recommendation could start after the first resolved")
	}
}

// TestAnAbandonedFlowIsReaped is what makes a guard spanning the approval round
// trip safe to have at all.
//
// Without the sweep, a flow left behind by a missed cleanup blocks every further
// recommendation for good and the bot goes quiet — strictly worse than the flood
// the guard exists to stop.
func TestAnAbandonedFlowIsReaped(t *testing.T) {
	dispatcher := newFlowTestDispatcher(t)

	flow := dispatcher.beginQueueManagementFlow()
	flow.PendingTracks["abandoned"] = "Artist - Title"

	// Still inside its window, so it must survive: reaping a flow somebody is
	// still answering produces a duplicate suggestion.
	if reaped := dispatcher.reapStaleQueueManagementFlows(); reaped != 0 {
		t.Fatalf("reaped %d flows inside the approval window, want 0", reaped)
	}

	dispatcher.queueManagementMutex.Lock()
	flow.CreatedAt = time.Now().Add(-dispatcher.queueManagementFlowTTL() - time.Second)
	dispatcher.queueManagementMutex.Unlock()

	if reaped := dispatcher.reapStaleQueueManagementFlows(); reaped != 1 {
		t.Fatalf("reaped %d flows past the TTL, want 1", reaped)
	}

	if next := dispatcher.beginQueueManagementFlow(); next == nil {
		t.Fatal("an abandoned flow still blocks recommendations after the sweep")
	}
}

// TestTheFlowTTLOutlastsEveryApprovalWindow guards the arithmetic. A flow
// legitimately spans one approval window per rejection, plus the first.
func TestTheFlowTTLOutlastsEveryApprovalWindow(t *testing.T) {
	dispatcher := newFlowTestDispatcher(t)

	approval := time.Duration(DefaultQueueTrackApprovalTimeoutSecs) * time.Second
	longestLegitimate := time.Duration(DefaultMaxQueueTrackReplacements+1) * approval

	if got := dispatcher.queueManagementFlowTTL(); got <= longestLegitimate {
		t.Fatalf("flow TTL = %v, want more than the %v a flow may legitimately take",
			got, longestLegitimate)
	}
}

// TestAFlowTTLHasAFloor keeps a misconfigured approval timeout from making the
// sweep reap flows that are still being answered.
func TestAFlowTTLHasAFloor(t *testing.T) {
	dispatcher := newFlowTestDispatcher(t)
	dispatcher.config.App.QueueTrackApprovalTimeoutSecs = 0
	dispatcher.config.App.MaxQueueTrackReplacements = 0

	if got := dispatcher.queueManagementFlowTTL(); got != minFlowTTL {
		t.Fatalf("flow TTL with a zero approval timeout = %v, want the %v floor", got, minFlowTTL)
	}
}

// TestATimedOutApprovalAndALateClickAddTheTrackOnce is the double-add.
//
// The timeout handler used to delete only the message record and leave the track
// in its flow, so a button click arriving after the auto-accept found it still
// pending and added the same track again.
func TestATimedOutApprovalAndALateClickAddTheTrackOnce(t *testing.T) {
	dispatcher := newFlowTestDispatcher(t)

	flow := dispatcher.beginQueueManagementFlow()
	flow.PendingTracks["suggested"] = "Artist - Title"
	dispatcher.pendingApprovalMessages["msg-1"] = &queueApprovalContext{
		trackID: "suggested",
		chatID:  "room",
	}

	trackID, chatID, flowID, claimed := dispatcher.claimTimedOutApproval("msg-1")
	if !claimed || trackID != "suggested" || chatID != "room" || flowID != flow.FlowID {
		t.Fatalf("the timeout did not claim the track: %q %q %q %v", trackID, chatID, flowID, claimed)
	}

	// The late click. It finds nothing to act on, which is the whole point: the
	// claim took the track out of the flow under the same lock that removed the
	// message record, so exactly one of the two can ever own it.
	if _, _, stillPending, _ := dispatcher.cleanupTrackFromFlow("suggested"); stillPending {
		t.Fatal("a click after the auto-accept found the track still pending, so it would be added twice")
	}

	// And a second timeout for the same message claims nothing either.
	if _, _, _, againClaimed := dispatcher.claimTimedOutApproval("msg-1"); againClaimed {
		t.Fatal("the same timed-out approval was claimed twice")
	}
}
