package webchat

import (
	"encoding/json"
	"slices"
	"testing"
)

// stickFigure is a small valid drawing: a head and a body.
const stickFigure = `{"v":1,"s":[{"c":0,"w":1,"p":[128,40,140,52,128,64,116,52,128,40]},` +
	`{"c":3,"w":0,"p":[128,64,128,140]}]}`

// presenceOf waits for a presence that shows userID matching match.
func (c *client) presenceOf(t *testing.T, userID string, match func(*wireUser) bool) {
	t.Helper()

	c.await(t, func(e *serverEvent) bool {
		if e.Type != eventPresence {
			return false
		}

		for i := range e.Presence {
			if e.Presence[i].ID == userID && match(&e.Presence[i]) {
				return true
			}
		}

		return false
	})
}

func TestLabelsAreForEveryoneToSee(t *testing.T) {
	room := newPrivateRoom(t, nil)

	room.mia.send(t, &clientAction{Type: actionSetTags, Tags: []string{"birthday", "single", "fr"}})

	room.third.presenceOf(t, room.mia.self.ID, func(u *wireUser) bool {
		return slices.Equal(u.Tags, []string{"birthday", "single", "fr"})
	})

	self := room.mia.await(t, func(e *serverEvent) bool { return e.Type == eventHello && e.Self != nil })
	if len(self.Self.Tags) != 3 {
		t.Fatalf("own hello tags = %v", self.Self.Tags)
	}
}

func TestLabelsOutsideTheRulesAreRefused(t *testing.T) {
	room := newPrivateRoom(t, nil)

	for _, tags := range [][]string{
		{"nonsense"},
		{"fr", "fr"},
		{"hi", "music"},
		{"birthday", "host"},
		{"she", "they"},
	} {
		room.mia.send(t, &clientAction{Type: actionSetTags, Tags: tags})
		room.mia.awaitError(t, codeInvalidTags)
	}

	// One from each group, and every language someone speaks, are fine.
	room.mia.send(t, &clientAction{Type: actionSetTags, Tags: []string{"hi", "they", "bride", "en", "de", "fr", "it"}})
	room.mia.presenceOf(t, room.mia.self.ID, func(u *wireUser) bool { return len(u.Tags) == 7 })
}

func TestNotChattingRefusesPrivateMessages(t *testing.T) {
	room := newPrivateRoom(t, nil)

	room.jonas.send(t, &clientAction{Type: actionSetTags, Tags: []string{tagQuiet}})
	room.jonas.presenceOf(t, room.jonas.self.ID, func(u *wireUser) bool { return len(u.Tags) == 1 })

	room.mia.whisper(t, room.jonas, "hey")
	room.mia.awaitError(t, codePrivateRefused)
}

func TestADrawingReachesEveryoneAndLateJoiners(t *testing.T) {
	room := newPrivateRoom(t, nil)

	room.mia.send(t, &clientAction{Type: actionSetDrawing, Drawing: json.RawMessage(stickFigure)})

	got := room.third.await(t, func(e *serverEvent) bool {
		return e.Type == eventDrawing && e.Drawing != nil && e.Drawing.UserID == room.mia.self.ID
	})
	if len(got.Drawing.Drawing) == 0 {
		t.Fatal("the drawing arrived empty")
	}

	late := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	if _, ok := late.hello.Drawings[room.mia.self.ID]; !ok {
		t.Fatalf("a late joiner's hello has no drawing: %v", late.hello.Drawings)
	}
}

func TestDrawingsOutsideTheFormatAreRefused(t *testing.T) {
	room := newPrivateRoom(t, nil)

	for _, bad := range []string{
		`{"v":2,"s":[{"c":0,"w":0,"p":[1,1]}]}`,
		`{"v":1,"s":[{"c":0,"w":0,"p":[1,256]}]}`,
		`{"v":1,"s":[{"c":8,"w":0,"p":[1,1]}]}`,
		`{"v":1,"s":[{"c":0,"w":2,"p":[1,1]}]}`,
		`{"v":1,"s":[{"c":0,"w":0,"p":[1,1,1]}]}`,
		`{"v":1,"s":[{"c":0,"w":0,"p":[1,1]}],"x":1}`,
		`"a picture"`,
	} {
		room.mia.send(t, &clientAction{Type: actionSetDrawing, Drawing: json.RawMessage(bad)})
		room.mia.awaitError(t, codeInvalidDrawing)
	}
}

func TestTooManyPointsAreRefused(t *testing.T) {
	points := make([]int, 0, 2*(maxDrawingPoints+1))
	for i := range maxDrawingPoints + 1 {
		points = append(points, i%drawingGrid, i%drawingGrid)
	}

	doc, err := json.Marshal(drawingDoc{Version: drawingVersion, Strokes: []drawingStroke{{Points: points}}})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := parseDrawing(doc); err == nil {
		t.Fatal("a drawing over the point limit was accepted")
	}
}

func TestAnAdminRemovesADrawingForTheNight(t *testing.T) {
	room := newTestRoom(t, nil)
	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	other := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	guest.send(t, &clientAction{Type: actionSetDrawing, Drawing: json.RawMessage(stickFigure)})
	admin.await(t, func(e *serverEvent) bool { return e.Type == eventDrawing && e.Drawing.UserID == guest.self.ID })

	// A guest cannot take someone's drawing away.
	other.send(t, &clientAction{Type: actionRemoveDrawing, UserID: guest.self.ID})
	other.awaitError(t, codeAdminOnly)

	admin.send(t, &clientAction{Type: actionRemoveDrawing, UserID: guest.self.ID})
	other.await(t, func(e *serverEvent) bool {
		return e.Type == eventDrawing && e.Drawing.UserID == guest.self.ID && len(e.Drawing.Drawing) == 0
	})

	guest.send(t, &clientAction{Type: actionSetDrawing, Drawing: json.RawMessage(stickFigure)})
	guest.awaitError(t, codeDrawingRemoved)
}

func TestAProfileSurvivesARestart(t *testing.T) {
	store := newMemoryIdentities()

	before := newPhoneRoom(t, store)
	cookie := before.join(t, before.frontend.invites.guestToken)
	mia := before.connectUnnamed(t, cookie)
	mia.chooseName(t, "Mia")
	mia.send(t, &clientAction{Type: actionSetTags, Tags: []string{"birthday", "fr"}})
	mia.send(t, &clientAction{Type: actionSetDrawing, Drawing: json.RawMessage(stickFigure)})
	mia.await(t, func(e *serverEvent) bool { return e.Type == eventDrawing })

	after := newPhoneRoom(t, store)
	back := after.connectUnnamed(t, cookie)

	if !slices.Equal(back.self.Tags, []string{"birthday", "fr"}) {
		t.Errorf("tags after a restart = %v", back.self.Tags)
	}

	if _, ok := back.hello.Drawings[back.self.ID]; !ok {
		t.Error("the drawing was lost in the restart")
	}
}
