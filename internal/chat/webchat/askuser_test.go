package webchat

import (
	"context"
	"testing"
	"time"

	"djalgorhythm/internal/i18n"
)

func TestAskUserAnsweredThroughThePrompt(t *testing.T) {
	room := newTestRoom(t, nil)

	target := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	bystander := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	answers := make(chan string, 1)
	go func() {
		answer, _ := room.frontend.AskUser(context.Background(), RoomID, target.self.ID,
			i18n.Raw("Which song do you mean?"), 30)
		answers <- answer
	}()

	prompt := target.awaitMessage(t, func(m *wireMessage) bool { return m.Question != nil })

	if prompt.Question.Kind != questionText {
		t.Errorf("Question kind = %q, want %q", prompt.Question.Kind, questionText)
	}

	if !prompt.Private {
		t.Error("A directed question must be private to its target")
	}

	// Someone else must not be able to answer it.
	bystander.send(t, &clientAction{
		Type: actionAnswer, QuestionID: prompt.Question.ID, Answer: "not mine to answer",
	})
	bystander.await(t, func(e *serverEvent) bool { return e.Type == eventError })

	select {
	case answer := <-answers:
		t.Fatalf("A bystander answered a directed question: %q", answer)
	case <-time.After(negativeWaitWindow):
	}

	target.send(t, &clientAction{
		Type: actionAnswer, QuestionID: prompt.Question.ID, Answer: "Do I Wanna Know",
	})

	select {
	case answer := <-answers:
		if answer != "Do I Wanna Know" {
			t.Errorf("AskUser returned %q", answer)
		}
	case <-time.After(eventWaitTimeout):
		t.Fatal("AskUser never returned")
	}
}

func TestAskUserConsumesTheNextMessage(t *testing.T) {
	room := newTestRoom(t, nil)
	target := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	answers := make(chan string, 1)
	go func() {
		answer, _ := room.frontend.AskUser(context.Background(), RoomID, target.self.ID,
			i18n.Raw("Which song do you mean?"), 30)
		answers <- answer
	}()

	target.awaitMessage(t, func(m *wireMessage) bool { return m.Question != nil })

	// Answering with an ordinary message must resolve the question and must NOT
	// also reach the dispatcher, or the reply would be processed twice.
	target.send(t, &clientAction{Type: actionSend, Text: "the arctic monkeys one"})

	select {
	case answer := <-answers:
		if answer != "the arctic monkeys one" {
			t.Errorf("AskUser returned %q", answer)
		}
	case <-time.After(eventWaitTimeout):
		t.Fatal("An ordinary message did not answer the pending question")
	}

	select {
	case inbound := <-room.inbound:
		t.Errorf("The answer was also delivered to the dispatcher as %q", inbound.Text)
	case <-time.After(negativeWaitWindow):
	}
}

func TestAskUserTimesOutEmpty(t *testing.T) {
	room := newTestRoom(t, nil)
	target := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	answer, err := room.frontend.AskUser(context.Background(), RoomID, target.self.ID, i18n.Raw("Which song?"), 0)
	if err != nil {
		t.Fatalf("AskUser returned error: %v", err)
	}

	if answer != "" {
		t.Errorf("A timed-out question returned %q, want an empty answer", answer)
	}
}
