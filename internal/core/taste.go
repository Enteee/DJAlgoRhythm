package core

import (
	"context"
	"reflect"
	"sort"
	"sync"
	"time"

	"go.uber.org/zap"
)

const (
	// tasteWindow is how far back the taste map looks: who stood behind
	// which song, for the night's awards and activity. Long enough to span a
	// party and a restart in the middle of it, short enough that last
	// weekend's party does not decide tonight's. Links between people fade
	// much sooner (linkHalfLife).
	tasteWindow = 12 * time.Hour
	// crewNameRetry is the least time between two attempts to name one crew,
	// so a failing AI is not asked again on every vote.
	crewNameRetry = 2 * time.Minute
	// crewNameTimeout bounds one naming call.
	crewNameTimeout = 30 * time.Second
	// crewNameSongs caps the songs described to the AI.
	crewNameSongs = 8
)

// tasteState is the dispatcher's taste ledger and what it last published.
type tasteState struct {
	mu sync.Mutex
	// played are songs that left the queue for Spotify, oldest first.
	played []TasteSong
	// crews are the crews last computed, carried into the next computation so
	// they keep their IDs and names.
	crews  []TasteCrew
	nextID int64
	// naming marks crews with a naming call in flight; tried records when
	// each crew was last tried.
	naming map[string]bool
	tried  map[string]time.Time

	observer  func(*TasteView)
	published *TasteView
}

// SetTasteObserver registers a callback invoked whenever the taste map
// changes. Passing nil disables publication.
//
// Like the queue observer this is not part of chat.Frontend: a taste map
// needs a screen to draw on.
func (d *Dispatcher) SetTasteObserver(observer func(*TasteView)) {
	d.taste.mu.Lock()
	defer d.taste.mu.Unlock()

	d.taste.observer = observer
	d.taste.published = nil
}

// tasteSong turns a queue entry into the song, its supporters and its
// downvoters, or reports false when nobody voted on it or asked for it.
func tasteSong(entry *PendingEntry, at time.Time) (TasteSong, bool) {
	song := TasteSong{
		TrackID:     entry.Track.ID,
		Title:       entry.Track.Title,
		Artist:      entry.Track.Artist,
		RequesterID: entry.RequesterID,
		At:          at,
		ArtworkURL:  entry.Track.ArtworkURL,
	}

	if entry.RequesterID != "" {
		song.Supporters = append(song.Supporters, entry.RequesterID)
	}

	upvoters := make([]string, 0, len(entry.Votes))

	for userID, direction := range entry.Votes {
		switch {
		case direction == VoteUp && userID != entry.RequesterID:
			upvoters = append(upvoters, userID)
		case direction == VoteDown:
			song.Downvoters = append(song.Downvoters, userID)
		}
	}

	sort.Strings(upvoters)
	sort.Strings(song.Downvoters)
	song.Supporters = append(song.Supporters, upvoters...)

	return song, len(song.Supporters) > 0 || len(song.Downvoters) > 0
}

// recordTaste keeps a song that is leaving the queue, with whoever stood
// behind it at that moment. After this its supporters are settled.
func (d *Dispatcher) recordTaste(entry *PendingEntry, at time.Time) {
	song, ok := tasteSong(entry, at)
	if !ok {
		return
	}

	d.taste.mu.Lock()
	d.taste.played = append(d.taste.played, song)
	d.taste.mu.Unlock()

	// The queue's own change signal fired before the song landed here.
	d.pending.notifyChanged()
}

// tasteHistory returns the played songs still inside the window, dropping
// the rest for good.
func (d *Dispatcher) tasteHistory(now time.Time) []TasteSong {
	d.taste.mu.Lock()
	defer d.taste.mu.Unlock()

	return d.taste.windowLocked(now)
}

// windowLocked prunes and returns the played songs inside the window.
// Callers hold t.mu.
func (t *tasteState) windowLocked(now time.Time) []TasteSong {
	cutoff := now.Add(-tasteWindow)
	first := 0

	for first < len(t.played) && t.played[first].At.Before(cutoff) {
		first++
	}

	t.played = t.played[first:]

	out := make([]TasteSong, len(t.played))
	copy(out, t.played)

	return out
}

// restoreTaste puts back a saved ledger.
func (d *Dispatcher) restoreTaste(songs []TasteSong) {
	d.taste.mu.Lock()
	defer d.taste.mu.Unlock()

	d.taste.played = append(append([]TasteSong(nil), songs...), d.taste.played...)
	sort.SliceStable(d.taste.played, func(i, j int) bool { return d.taste.played[i].At.Before(d.taste.played[j].At) })
}

// TasteSnapshot builds the current taste map: the songs played inside the
// window plus the ones still waiting, whose votes can still change.
func (d *Dispatcher) TasteSnapshot(ctx context.Context) *TasteView {
	now := time.Now()
	songs := d.tasteHistory(now)

	waiting := d.pending.snapshot()
	for i := range waiting {
		if song, ok := tasteSong(&waiting[i], waiting[i].QueuedAt); ok {
			song.Waiting = true
			songs = append(songs, song)
		}
	}

	graph := buildTasteGraph(songs, now)
	crews := d.settleCrews(ctx, findCrews(graph), songs)

	return &TasteView{
		Songs:  songs,
		Edges:  graph.edges,
		Crews:  crews,
		Awards: computeAwards(graph, crews, songs),
	}
}

// settleCrews matches fresh groups to the crews already known, remembers the
// result, and asks for names the crews do not have yet.
func (d *Dispatcher) settleCrews(ctx context.Context, groups [][]string, songs []TasteSong) []TasteCrew {
	d.taste.mu.Lock()
	defer d.taste.mu.Unlock()

	crews := matchCrews(d.taste.crews, groups, func() string {
		d.taste.nextID++

		return crewIDFrom(d.taste.nextID)
	})
	d.taste.crews = crews

	if d.taste.naming == nil {
		d.taste.naming = make(map[string]bool)
		d.taste.tried = make(map[string]time.Time)
	}

	now := time.Now()

	for i := range crews {
		crew := crews[i]
		if d.llm == nil || crew.Name != "" || d.taste.naming[crew.ID] || now.Sub(d.taste.tried[crew.ID]) < crewNameRetry {
			continue
		}

		d.taste.naming[crew.ID] = true
		d.taste.tried[crew.ID] = now

		go d.nameCrew(context.WithoutCancel(ctx), crew.ID, crewTracks(crew.Members, songs))
	}

	out := make([]TasteCrew, len(crews))
	copy(out, crews)

	return out
}

// crewTracks returns the songs at least two of the members stood behind,
// newest first, which is what the crew has in common.
func crewTracks(members []string, songs []TasteSong) []Track {
	in := make(map[string]bool, len(members))
	for _, id := range members {
		in[id] = true
	}

	var tracks []Track

	for i := len(songs) - 1; i >= 0 && len(tracks) < crewNameSongs; i-- {
		count := 0

		for _, id := range songs[i].Supporters {
			if in[id] {
				count++
			}
		}

		if count >= minAwardCount {
			tracks = append(tracks, Track{ID: songs[i].TrackID, Title: songs[i].Title, Artist: songs[i].Artist})
		}
	}

	return tracks
}

// nameCrew asks the AI for a crew's name and republishes once it has one.
// A failure leaves the crew unnamed, which the screen shows as no label.
func (d *Dispatcher) nameCrew(ctx context.Context, crewID string, tracks []Track) {
	callCtx, cancel := context.WithTimeout(ctx, crewNameTimeout)
	defer cancel()

	name, err := d.llm.NameCrew(callCtx, tracks)

	d.taste.mu.Lock()
	delete(d.taste.naming, crewID)

	named := false

	if err == nil && name != "" {
		for i := range d.taste.crews {
			if d.taste.crews[i].ID == crewID {
				d.taste.crews[i].Name = name
				named = true
			}
		}
	}
	d.taste.mu.Unlock()

	if err != nil {
		d.logger.Debug("Could not name a crew", zap.String("crew", crewID), zap.Error(err))

		return
	}

	if named {
		d.publishTaste(ctx)
	}
}

// publishTaste sends the taste map to the observer when it changed. It runs
// on every queue publication, which includes the playback tick, so an
// unchanged map is not sent again.
func (d *Dispatcher) publishTaste(ctx context.Context) {
	d.taste.mu.Lock()
	hasObserver := d.taste.observer != nil
	d.taste.mu.Unlock()

	if !hasObserver {
		return
	}

	view := d.TasteSnapshot(ctx)

	d.taste.mu.Lock()
	observer := d.taste.observer

	if reflect.DeepEqual(d.taste.published, view) {
		observer = nil
	} else {
		d.taste.published = view
	}
	d.taste.mu.Unlock()

	if observer != nil {
		observer(view)
	}
}
