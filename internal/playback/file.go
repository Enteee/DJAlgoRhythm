package playback

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// maxSampleAge is how old the helper's last sample may be. It writes four
// times a second; anything much older means it stopped.
const maxSampleAge = 2 * time.Second

// sample is what the helper (djalgorhythm-playback in the appliance) writes.
type sample struct {
	TrackID     string `json:"trackId"`
	PositionMs  int64  `json:"positionMs"`
	Playing     bool   `json:"playing"`
	SampledAtMs int64  `json:"sampledAtMs"`
}

// FileSource reads the position the helper in the kiosk session last wrote.
type FileSource struct {
	Path string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Position returns the last sample, moved forward by the time since it was
// taken while playing. A missing, unreadable or stale file is ErrUnavailable.
func (f FileSource) Position(_ context.Context) (State, error) {
	raw, err := os.ReadFile(f.Path)
	if err != nil {
		return State{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}

	var last sample
	if err := json.Unmarshal(raw, &last); err != nil || last.TrackID == "" {
		return State{}, ErrUnavailable
	}

	now := time.Now
	if f.Now != nil {
		now = f.Now
	}

	age := now().Sub(time.UnixMilli(last.SampledAtMs))
	if age > maxSampleAge || age < -maxSampleAge {
		return State{}, ErrUnavailable
	}

	position := time.Duration(last.PositionMs) * time.Millisecond
	if last.Playing && age > 0 {
		position += age
	}

	return State{TrackID: last.TrackID, Position: position, Playing: last.Playing}, nil
}
