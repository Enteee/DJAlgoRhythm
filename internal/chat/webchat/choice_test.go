package webchat

import (
	"context"
	"slices"
	"testing"
	"time"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/i18n"
)

func TestAwaitChoiceTakesOnlyTheRequestersValidPick(t *testing.T) {
	room := newTestRoom(t, nil)

	requester := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	bystander := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	origin := &chat.Message{ID: "m1", ChatID: RoomID, SenderID: requester.self.ID}

	choices := make(chan int, 1)
	go func() {
		choice, _ := room.frontend.AwaitChoice(context.Background(), origin, i18n.Raw("Maybe one of these?"),
			[]i18n.Text{i18n.Raw("1"), i18n.Raw("2"), i18n.T("prompt.none_of_those")}, 30)
		choices <- choice
	}()

	prompt := requester.awaitMessage(t, func(m *wireMessage) bool { return m.Question != nil })

	if prompt.Question.Kind != questionChoice || !prompt.Private {
		t.Fatalf("question kind %q, private %v; want a private %q", prompt.Question.Kind, prompt.Private,
			questionChoice)
	}

	// The labels arrive rendered, in the viewer's language.
	if want := []string{"1", "2", "None of those"}; !slices.Equal(prompt.Question.Options, want) {
		t.Fatalf("options = %q, want %q", prompt.Question.Options, want)
	}

	pick := func(c *client, choice *int) {
		c.send(t, &clientAction{Type: actionAnswer, QuestionID: prompt.Question.ID, Choice: choice})
	}
	index := func(i int) *int { return &i }

	// Neither a bystander, nor no index, nor one past the buttons may answer;
	// none of them uses the question up.
	pick(bystander, index(0))
	bystander.await(t, func(e *serverEvent) bool { return e.Type == eventError })
	pick(requester, nil)
	requester.await(t, func(e *serverEvent) bool { return e.Type == eventError })
	pick(requester, index(3))
	requester.await(t, func(e *serverEvent) bool { return e.Type == eventError })

	select {
	case choice := <-choices:
		t.Fatalf("an invalid answer resolved the question as %d", choice)
	case <-time.After(negativeWaitWindow):
	}

	// Index 0 is a real answer, not a missing one.
	pick(requester, index(0))

	select {
	case choice := <-choices:
		if choice != 0 {
			t.Errorf("AwaitChoice returned %d, want 0", choice)
		}
	case <-time.After(eventWaitTimeout):
		t.Fatal("AwaitChoice never returned")
	}
}

func TestAwaitChoiceTimesOutAsNoChoice(t *testing.T) {
	room := newTestRoom(t, nil)
	requester := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	origin := &chat.Message{ID: "m1", ChatID: RoomID, SenderID: requester.self.ID}

	choice, err := room.frontend.AwaitChoice(context.Background(), origin, i18n.Raw("Which?"),
		[]i18n.Text{i18n.Raw("1")}, 0)
	if err != nil {
		t.Fatalf("AwaitChoice returned error: %v", err)
	}

	if choice != chat.NoChoice {
		t.Errorf("a timed-out choice returned %d, want NoChoice", choice)
	}
}
