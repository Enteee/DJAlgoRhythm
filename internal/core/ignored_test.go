package core

import (
	"context"
	"reflect"
	"testing"
)

// TestAnIgnoredMessageIsMarkedNotJustReactedTo: the monkey alone sat next
// to the "looking at it" eyes and was easy to miss, so the frontend is told
// plainly too.
func TestAnIgnoredMessageIsMarkedNotJustReactedTo(t *testing.T) {
	dispatcher, frontend := newReplyTestDispatcher(t)
	msg := requestFrom("u_ben")

	dispatcher.reactIgnored(context.Background(), msg)

	if got := frontend.IgnoredMessages(); !reflect.DeepEqual(got, []string{msg.ID}) {
		t.Fatalf("ignored messages = %v, want %v", got, []string{msg.ID})
	}

	if reactions := frontend.Reactions(); len(reactions) != 1 {
		t.Fatalf("reactions = %+v, want the one monkey", reactions)
	}
}
