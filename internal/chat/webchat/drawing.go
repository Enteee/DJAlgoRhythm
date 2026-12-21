package webchat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
)

// Someone's finger-drawn avatar: strokes on a 256×256 grid, not pixels, so
// it is a few KB, sharp at any size, and the big screen can draw it in stroke
// by stroke. The client simplifies while drawing (ui/src/lib/drawing.js);
// the server only checks the bounds and keeps a canonical copy.

const (
	// drawingVersion is the only format there is so far.
	drawingVersion = 1
	// drawingGrid is the grid's size; points run from 0 to drawingGrid-1.
	drawingGrid = 256
	// drawingPens is how many pens there are; pen 0 is the person's own color (ui/src/lib/mark.js).
	drawingPens = 8
	// drawingWidths is how many line widths there are.
	drawingWidths = 2
	// maxDrawingStrokes and maxDrawingPoints bound a drawing.
	maxDrawingStrokes = 80
	maxDrawingPoints  = 2000
	// maxDrawingBytes bounds what a client may send, well under readLimit.
	maxDrawingBytes = 16 * 1024
	// coordsPerPoint is x and y.
	coordsPerPoint = 2
)

var (
	// errInvalidDrawing reports a drawing outside the format or its bounds.
	errInvalidDrawing = errors.New("webchat: that drawing cannot be used")
	// errDrawingRemoved refuses a new drawing from someone whose last one an
	// admin removed, until the box restarts.
	errDrawingRemoved = errors.New("webchat: an admin removed your drawing")
)

// drawingStroke is one line: a pen, a width and its points as x, y pairs.
type drawingStroke struct {
	Pen    int   `json:"c"`
	Width  int   `json:"w"`
	Points []int `json:"p"`
}

// drawingDoc is a whole drawing.
type drawingDoc struct {
	Version int             `json:"v"`
	Strokes []drawingStroke `json:"s"`
}

// parseDrawing checks a drawing a client sent and returns its canonical
// JSON. Empty input (or null) means no drawing and returns "".
func parseDrawing(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", nil
	}

	if len(trimmed) > maxDrawingBytes {
		return "", errInvalidDrawing
	}

	var doc drawingDoc

	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&doc); err != nil {
		return "", errInvalidDrawing
	}

	if !doc.valid() {
		return "", errInvalidDrawing
	}

	if len(doc.Strokes) == 0 {
		return "", nil
	}

	canonical, err := json.Marshal(doc)
	if err != nil {
		return "", errInvalidDrawing
	}

	return string(canonical), nil
}

// valid reports whether a drawing keeps to the format and its bounds.
func (doc *drawingDoc) valid() bool {
	if doc.Version != drawingVersion || len(doc.Strokes) > maxDrawingStrokes {
		return false
	}

	points := 0

	for i := range doc.Strokes {
		stroke := &doc.Strokes[i]
		if !stroke.valid() {
			return false
		}

		points += len(stroke.Points) / coordsPerPoint
	}

	return points <= maxDrawingPoints
}

// valid reports whether one stroke has a known pen and width and at least
// one point, all on the grid.
func (stroke *drawingStroke) valid() bool {
	if stroke.Pen < 0 || stroke.Pen >= drawingPens || stroke.Width < 0 || stroke.Width >= drawingWidths {
		return false
	}

	if len(stroke.Points) < coordsPerPoint || len(stroke.Points)%coordsPerPoint != 0 {
		return false
	}

	for _, value := range stroke.Points {
		if value < 0 || value >= drawingGrid {
			return false
		}
	}

	return true
}

// setDrawing replaces someone's drawing, or removes it, and tells the room.
func (h *Hub) setDrawing(ctx context.Context, userID string, raw json.RawMessage) error {
	drawing, err := parseDrawing(raw)
	if err != nil {
		return err
	}

	h.mu.Lock()

	user, ok := h.users[userID]
	if !ok {
		h.mu.Unlock()

		return errUnknownUser
	}

	if user.drawingLocked && drawing != "" {
		h.mu.Unlock()

		return errDrawingRemoved
	}

	user.drawing = drawing
	h.rememberLocked(user)
	h.mu.Unlock()

	h.persistIdentities(ctx)
	h.announceDrawing(userID, drawing)

	return nil
}

// removeDrawing takes someone's drawing away on an admin's behalf, and keeps
// them from drawing a new one until the box restarts.
func (h *Hub) removeDrawing(ctx context.Context, actorID, userID string) error {
	if !h.roleOf(actorID).IsAdmin() {
		return errAdminOnly
	}

	h.mu.Lock()

	user, ok := h.users[userID]
	if !ok {
		h.mu.Unlock()

		return errUnknownUser
	}

	user.drawing = ""
	user.drawingLocked = true
	h.rememberLocked(user)
	h.mu.Unlock()

	h.persistIdentities(ctx)
	h.announceDrawing(userID, "")

	return nil
}

// announceDrawing tells everyone someone's drawing, or that it is gone.
func (h *Hub) announceDrawing(userID, drawing string) {
	h.broadcast(&serverEvent{Type: eventDrawing, Drawing: &wireDrawing{UserID: userID, Drawing: rawDrawing(drawing)}})
}

// rawDrawing is a stored drawing as it goes on the wire; nil for none.
func rawDrawing(drawing string) json.RawMessage {
	if drawing == "" {
		return nil
	}

	return json.RawMessage(drawing)
}

// drawingsLocked is everyone's drawing, for a hello. Callers must hold h.mu.
func (h *Hub) drawingsLocked() map[string]json.RawMessage {
	out := make(map[string]json.RawMessage)

	for id, user := range h.users {
		if user.drawing != "" {
			out[id] = rawDrawing(user.drawing)
		}
	}

	return out
}
