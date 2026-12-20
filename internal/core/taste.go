package core

import (
	"context"
	"reflect"
	"slices"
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
	// crewNameMinAge is how long a name stays up before anything may replace
	// it, so a crew's label does not flicker as people come and go.
	crewNameMinAge = 10 * time.Minute
	// crewNameMaxAge is when a name is renewed whatever happened: a party
	// moves on, and a name from the first hour should not see the last.
	crewNameMaxAge = 30 * time.Minute
	// crewRenameDrift is how much of what a name was based on (its members,
	// its songs) must still be there for it to fit: below it, the crew has
	// moved on and gets a new one.
	crewRenameDrift = 0.5
	// crewFormerNames is how many of its previous names a crew remembers, so
	// a renamed crew does not get its old name back.
	crewFormerNames = 3
)

// crewNaming is what a crew's name was based on when it was given.
type crewNaming struct {
	at      time.Time
	members []string
	tracks  []string
	// former are the crew's previous names, newest first.
	former []string
}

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
	// named is what each named crew's name was based on (renameDue).
	named map[string]crewNaming

	observer  func(*TasteView)
	published *TasteView
	// publishing serializes publishTaste from building the map to sending
	// it. Two overlapping publishes could otherwise send in the wrong order:
	// a crew's naming call republishes as soon as the name lands, and the
	// map built just before it, still unnamed, could arrive last and
	// overwrite it until the next tick.
	publishing sync.Mutex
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
	crews := d.settleCrews(ctx, findCrews(graph), songs, now)

	return &TasteView{
		Songs:  songs,
		Edges:  graph.edges,
		Crews:  crews,
		Awards: computeAwards(graph, crews, songs),
	}
}

// settleCrews matches fresh groups to the crews already known, remembers the
// result, and asks for names: for crews without one, and for crews whose
// name no longer fits or has been up long enough (renameDue). A crew keeps
// its old name until the new one arrives.
func (d *Dispatcher) settleCrews(ctx context.Context, groups [][]string, songs []TasteSong, now time.Time) []TasteCrew {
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
		d.taste.named = make(map[string]crewNaming)
	}

	d.forgetDissolvedCrewsLocked(crews)

	for i := range crews {
		crew := crews[i]
		if d.llm == nil || d.taste.naming[crew.ID] || now.Sub(d.taste.tried[crew.ID]) < crewNameRetry {
			continue
		}

		tracks := crewTracks(crew.Members, songs)

		if _, known := d.taste.named[crew.ID]; crew.Name != "" && !known {
			// Named, but not by this run's bookkeeping: its age starts now.
			d.taste.named[crew.ID] = crewNaming{at: now, members: slices.Clone(crew.Members), tracks: idsOfTracks(tracks)}
		}

		reason := "unnamed"
		if crew.Name != "" {
			basis := d.taste.named[crew.ID]
			if reason = renameDue(&crew, &basis, tracks, now); reason == "" {
				continue
			}
		}

		d.taste.naming[crew.ID] = true
		d.taste.tried[crew.ID] = now

		go d.nameCrew(context.WithoutCancel(ctx), crew, tracks, d.avoidedNamesLocked(crew), reason)
	}

	out := make([]TasteCrew, len(crews))
	copy(out, crews)

	return out
}

// renameDue reports why a named crew should get a new name, or "" when its
// name still fits: never before crewNameMinAge; then when its members or
// the songs it shares have drifted from those the name was given for, or
// once the name is crewNameMaxAge old.
func renameDue(crew *TasteCrew, basis *crewNaming, tracks []Track, now time.Time) string {
	age := now.Sub(basis.at)

	switch {
	case age < crewNameMinAge:
		return ""
	case age >= crewNameMaxAge:
		return "old"
	case jaccard(crew.Members, basis.members) < crewRenameDrift:
		return "members"
	case sharedFraction(tracks, basis.tracks) < crewRenameDrift:
		return "songs"
	}

	return ""
}

// idsOfTracks lists tracks by ID.
func idsOfTracks(tracks []Track) []string {
	ids := make([]string, 0, len(tracks))
	for i := range tracks {
		ids = append(ids, tracks[i].ID)
	}

	return ids
}

// sharedFraction is how many of the songs a crew shares now were among the
// songs its name was given for. A crew sharing nothing now has not drifted.
func sharedFraction(now []Track, then []string) float64 {
	if len(now) == 0 {
		return 1
	}

	known := make(map[string]bool, len(then))
	for _, id := range then {
		known[id] = true
	}

	kept := 0

	for i := range now {
		if known[now[i].ID] {
			kept++
		}
	}

	return float64(kept) / float64(len(now))
}

// avoidedNamesLocked is what a naming call must not answer: every name on the
// wall, and this crew's former ones, so crews do not share a name and a
// renamed one does not get its old name back. Callers hold d.taste.mu.
func (d *Dispatcher) avoidedNamesLocked(crew TasteCrew) []string {
	var avoid []string

	for i := range d.taste.crews {
		if name := d.taste.crews[i].Name; name != "" && !slices.Contains(avoid, name) {
			avoid = append(avoid, name)
		}
	}

	for _, name := range d.taste.named[crew.ID].former {
		if !slices.Contains(avoid, name) {
			avoid = append(avoid, name)
		}
	}

	return avoid
}

// forgetDissolvedCrewsLocked drops what is remembered about crews that no
// longer exist, so the bookkeeping does not grow over a night. Callers hold
// d.taste.mu.
func (d *Dispatcher) forgetDissolvedCrewsLocked(crews []TasteCrew) {
	alive := make(map[string]bool, len(crews))
	for i := range crews {
		alive[crews[i].ID] = true
	}

	for id := range d.taste.named {
		if !alive[id] {
			delete(d.taste.named, id)
		}
	}

	for id := range d.taste.tried {
		if !alive[id] && !d.taste.naming[id] {
			delete(d.taste.tried, id)
		}
	}
}

// applyCrewNameLocked gives a crew its new name and records what the name is
// based on, its former name moving into the crew's memory. It reports the
// name the crew had and whether the crew still exists. Callers hold
// d.taste.mu.
func (d *Dispatcher) applyCrewNameLocked(crewID, name string, tracks []Track) (previous string, applied bool) {
	for i := range d.taste.crews {
		if d.taste.crews[i].ID != crewID {
			continue
		}

		previous = d.taste.crews[i].Name
		d.taste.crews[i].Name = name

		former := d.taste.named[crewID].former
		if previous != "" {
			former = append([]string{previous}, former...)
		}

		if len(former) > crewFormerNames {
			former = former[:crewFormerNames]
		}

		d.taste.named[crewID] = crewNaming{
			at: time.Now(), members: slices.Clone(d.taste.crews[i].Members), tracks: idsOfTracks(tracks), former: former,
		}

		return previous, true
	}

	return "", false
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

// nameCrew asks the AI for a crew's name, avoiding the names in avoid, and
// republishes once it has one. On success it records what the name was
// based on, so renameDue can tell when it no longer fits; on failure the
// crew keeps whatever name it had.
func (d *Dispatcher) nameCrew(ctx context.Context, crew TasteCrew, tracks []Track, avoid []string, reason string) {
	callCtx, cancel := context.WithTimeout(ctx, crewNameTimeout)
	defer cancel()

	name, err := d.llm.NameCrew(callCtx, tracks, avoid)

	d.taste.mu.Lock()
	delete(d.taste.naming, crew.ID)

	named, previous := false, ""
	if err == nil && name != "" {
		previous, named = d.applyCrewNameLocked(crew.ID, name, tracks)
	}
	d.taste.mu.Unlock()

	if err != nil {
		d.logger.Debug("Could not name a crew", zap.String("crew", crew.ID), zap.String("reason", reason), zap.Error(err))

		return
	}

	if named && previous != "" {
		d.logger.Info("Renamed a crew",
			zap.String("crew", crew.ID), zap.String("from", previous), zap.String("to", name), zap.String("reason", reason))
	}

	if named {
		d.publishTaste(ctx)
	}
}

// publishTaste sends the taste map to the observer when it changed. It runs
// on every queue publication, which includes the playback tick, so an
// unchanged map is not sent again.
func (d *Dispatcher) publishTaste(ctx context.Context) {
	d.taste.publishing.Lock()
	defer d.taste.publishing.Unlock()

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
