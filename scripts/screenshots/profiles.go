//go:build screenshots

package main

import (
	"context"
	"math"
)

// The staged guests' profiles: made-up stick figures and a few labels, so
// the chat, the people list, the constellation and the cover show faces.

// figure is how one guest drew themselves.
type figure struct {
	pen, bodyPen int
	armsUp       bool
	hair         bool
	smile        bool
}

// profiles are the guests who drew themselves, and what they wear.
var profiles = map[string]struct {
	figure figure
	tags   []string
}{
	"Lena":  {figure{pen: 0, bodyPen: 2, armsUp: true, hair: true, smile: true}, []string{"she", "birthday", "hi", "de", "en"}},
	"Jonas": {figure{pen: 1, bodyPen: 5, smile: true}, []string{"he", "dj", "music"}},
	"Mia":   {figure{pen: 6, bodyPen: 0, armsUp: true, hair: true, smile: true}, []string{"she", "single", "fr"}},
	"Noah":  {figure{pen: 4, bodyPen: 1}, []string{"driver", "music"}},
	"Elif":  {figure{pen: 0, bodyPen: 6, hair: true, smile: true}, []string{"bridesmaid", "hi", "de", "it"}},
	"Zoe":   {figure{pen: 3, bodyPen: 0, armsUp: true, smile: true}, []string{"they", "photo", "it"}},
}

// stageProfiles has the guests draw themselves and pick their labels.
func stageProfiles(ctx context.Context, guests map[string]*guest) {
	for name, profile := range profiles {
		g, ok := guests[name]
		if !ok {
			continue
		}

		g.do(ctx, map[string]any{"type": "setTags", "tags": profile.tags})
		g.do(ctx, map[string]any{"type": "setDrawing", "drawing": profile.figure.strokes()})
	}
}

// strokes draws the figure on the 256 grid, the way a finger would.
func (f figure) strokes() map[string]any {
	const (
		cx, headY, headR = 128, 72, 34
		neck, hip        = 106, 170
		thick            = 1
	)

	head := circle(cx, headY, headR)
	strokes := []map[string]any{
		{"c": f.pen, "w": thick, "p": head},
		{"c": f.bodyPen, "w": thick, "p": []int{cx, neck, cx, hip}},
		{"c": f.bodyPen, "w": thick, "p": []int{cx, hip, 92, 230}},
		{"c": f.bodyPen, "w": thick, "p": []int{cx, hip, 164, 230}},
		{"c": 1, "w": 0, "p": []int{116, 64}},
		{"c": 1, "w": 0, "p": []int{140, 64}},
	}

	if f.armsUp {
		strokes = append(strokes, map[string]any{"c": f.bodyPen, "w": thick, "p": []int{78, 92, cx, 128, 178, 92}})
	} else {
		strokes = append(strokes, map[string]any{"c": f.bodyPen, "w": thick, "p": []int{82, 160, cx, 124, 174, 160}})
	}

	if f.smile {
		strokes = append(strokes, map[string]any{"c": 1, "w": 0, "p": []int{112, 82, 120, 90, 136, 90, 144, 82}})
	} else {
		strokes = append(strokes, map[string]any{"c": 1, "w": 0, "p": []int{114, 86, 142, 86}})
	}

	if f.hair {
		strokes = append(strokes, map[string]any{"c": f.pen, "w": thick, "p": []int{96, 60, 110, 40, 128, 36, 146, 40, 160, 60}})
	}

	return map[string]any{"v": 1, "s": strokes}
}

// circle is a closed ring of points on the grid.
func circle(cx, cy, r int) []int {
	const steps = 16

	points := make([]int, 0, 2*(steps+1))
	for i := 0; i <= steps; i++ {
		angle := 2 * math.Pi * float64(i) / steps
		points = append(points, cx+int(math.Round(float64(r)*math.Cos(angle))), cy+int(math.Round(float64(r)*math.Sin(angle))))
	}

	return points
}
