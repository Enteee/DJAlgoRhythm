package chattest

import (
	"context"
	"errors"
	"testing"
	"time"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/i18n"
)

// FakeFrontend must satisfy the interface it stands in for.
var _ chat.Frontend = (*FakeFrontend)(nil)

func TestFakeFrontendCompliance(t *testing.T) {
	RunComplianceSuite(t, Options{
		New: func(_ *testing.T) chat.Frontend {
			fake := NewFake()
			fake.Room = "room-1"

			return fake
		},
		WantRoomID: "room-1",
	})
}

func TestFakeRecordsSends(t *testing.T) {
	fake := NewFake()
	ctx := context.Background()

	broadcastID, err := fake.SendText(ctx, "room-1", "", i18n.Raw("hello room"))
	if err != nil {
		t.Fatalf("SendText returned error: %v", err)
	}

	directID, err := fake.SendDirectMessage(ctx, "user-7", i18n.Raw("only for you"))
	if err != nil {
		t.Fatalf("SendDirectMessage returned error: %v", err)
	}

	if broadcastID == directID {
		t.Errorf("Expected distinct message IDs, got %q twice", broadcastID)
	}

	sent := fake.Sent()
	if len(sent) != 2 {
		t.Fatalf("Expected 2 recorded messages, got %d", len(sent))
	}

	if sent[0].Direct {
		t.Error("Expected the first message to be a broadcast")
	}
	if !sent[1].Direct {
		t.Error("Expected the second message to be direct")
	}
	if sent[1].ChatID != "user-7" {
		t.Errorf("Expected direct message addressed to user-7, got %q", sent[1].ChatID)
	}
}

func TestFakeSendErrPropagates(t *testing.T) {
	fake := NewFake()
	sentinel := errors.New("transport down")
	fake.SendErr = sentinel

	if _, err := fake.SendText(context.Background(), "room-1", "", i18n.Raw("hello")); !errors.Is(err, sentinel) {
		t.Errorf("Expected SendErr to propagate, got %v", err)
	}

	if sent := fake.Sent(); len(sent) != 0 {
		t.Errorf("Expected no recorded messages on failure, got %d", len(sent))
	}
}

func TestFakeDeliverRoutesToListenHandler(t *testing.T) {
	fake := NewFake()

	if fake.Deliver(&chat.Message{ID: "1"}) {
		t.Error("Expected Deliver to report no handler before Listen")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	received := make(chan *chat.Message, 1)
	go func() {
		_ = fake.Listen(ctx, func(msg *chat.Message) { received <- msg })
	}()

	// Listen registers the handler before it blocks, so poll until it lands
	// rather than assuming the goroutine has been scheduled.
	var delivered bool
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
		if fake.Deliver(&chat.Message{ID: "42", Text: "play something"}) {
			delivered = true

			break
		}

		time.Sleep(time.Millisecond)
	}

	if !delivered {
		t.Fatal("Deliver never found a registered handler")
	}

	msg := <-received
	if msg.ID != "42" {
		t.Errorf("Expected message 42, got %q", msg.ID)
	}
}

func TestFakeAdminScripting(t *testing.T) {
	fake := NewFake()
	fake.Admins["admin-1"] = true
	ctx := context.Background()

	isAdmin, err := fake.IsUserAdmin(ctx, "room-1", "admin-1")
	if err != nil || !isAdmin {
		t.Errorf("Expected admin-1 to be an admin, got %v (err %v)", isAdmin, err)
	}

	isAdmin, err = fake.IsUserAdmin(ctx, "room-1", "guest-1")
	if err != nil || isAdmin {
		t.Errorf("Expected guest-1 not to be an admin, got %v (err %v)", isAdmin, err)
	}

	member, err := fake.GetMember(ctx, "room-1", "admin-1")
	if err != nil {
		t.Fatalf("GetMember returned error: %v", err)
	}
	if !member.Role.IsAdmin() {
		t.Errorf("Expected admin role, got %q", member.Role)
	}

	ids, err := fake.GetAdminUserIDs(ctx, "room-1")
	if err != nil {
		t.Fatalf("GetAdminUserIDs returned error: %v", err)
	}
	if len(ids) != 1 || ids[0] != "admin-1" {
		t.Errorf("Expected [admin-1], got %v", ids)
	}
}

func TestFakeQueueTrackDecision(t *testing.T) {
	fake := NewFake()
	ctx := context.Background()

	if fake.DecideQueueTrack(ctx, "track-1", true) {
		t.Error("Expected DecideQueueTrack to report no handler before registration")
	}

	type decision struct {
		trackID  string
		approved bool
	}
	decisions := make(chan decision, 1)

	fake.SetQueueTrackDecisionHandler(func(_ context.Context, trackID string, approved bool) {
		decisions <- decision{trackID: trackID, approved: approved}
	})

	if !fake.DecideQueueTrack(ctx, "track-1", true) {
		t.Fatal("Expected DecideQueueTrack to reach the registered handler")
	}

	got := <-decisions
	if got.trackID != "track-1" || !got.approved {
		t.Errorf("Expected approval of track-1, got %+v", got)
	}
}

func TestFakeEditSentinelIsRecorded(t *testing.T) {
	fake := NewFake()

	// An empty newText means "strip the controls, keep the text"; the fake has
	// to preserve that distinction so callers can assert on it.
	if err := fake.RemoveMessageControls(context.Background(), "room-1", "7"); err != nil {
		t.Fatalf("EditMessage returned error: %v", err)
	}

	edits := fake.Edits()
	if len(edits) != 1 {
		t.Fatalf("Expected 1 recorded edit, got %d", len(edits))
	}
	if edits[0].Text != "" {
		t.Errorf("Expected the empty-text sentinel to survive, got %q", edits[0].Text)
	}
}
