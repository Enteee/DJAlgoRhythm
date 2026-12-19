package core

// maxPushFailures is how many songs a track may be refused during before it
// is given up on. Two rather than one: a single 502 can be Spotify having a
// moment, the same refusal at the end of two different songs is not.
const maxPushFailures = 2

// pushFailures remembers which tracks Spotify refused to queue, and during
// which songs.
//
// It exists because a refused track used to stay first in line for good: the
// push took the first candidate, logged the failure and tried the same track
// at the next song change, and the one after, while every request voted in
// behind it waited forever. Now a refusal skips the track for the rest of the
// song, and a track refused during maxPushFailures different songs is dropped.
//
// Failures are counted per song (the track playing when the push failed), not
// per attempt: once a push is overdue the loop looks again every few seconds,
// and those retries must not use up a track's chances within one song.
//
// A track is only blamed once Spotify has taken some other track since it was
// first refused. When every push fails (a Spotify Connect device that rejects
// all commands, which is what "Take Me Out" turned out to be) the fault is not
// the track's, and dropping the room's requests one by one with "Spotify would
// not play this" would be both wrong and the only thing anyone saw.
//
// It has no lock of its own. Every push happens with pushMutex held, and so
// does every use of this.
type pushFailures struct {
	// refused maps a refused track to what is known about its refusals.
	refused map[string]*refusal
	// accepted counts the tracks Spotify has taken, which is how a refusal
	// tells a bad track from a bad device.
	accepted int
}

// refusal is one track's record.
type refusal struct {
	// songs are the songs it was refused during.
	songs map[string]bool
	// acceptedBefore is pushFailures.accepted when it was first refused.
	acceptedBefore int
}

// newPushFailures returns an empty record.
func newPushFailures() *pushFailures {
	return &pushFailures{refused: make(map[string]*refusal)}
}

// record notes that trackID was refused while anchor was playing, and reports
// whether it is now to blame: refused during maxPushFailures different songs,
// with Spotify taking another track in the meantime.
func (p *pushFailures) record(trackID, anchor string) (toBlame bool) {
	r, ok := p.refused[trackID]
	if !ok {
		r = &refusal{songs: make(map[string]bool), acceptedBefore: p.accepted}
		p.refused[trackID] = r
	}

	r.songs[anchor] = true

	return len(r.songs) >= maxPushFailures && p.accepted > r.acceptedBefore
}

// failedDuring reports whether trackID was already refused while anchor was
// playing.
func (p *pushFailures) failedDuring(trackID, anchor string) bool {
	r, ok := p.refused[trackID]

	return ok && r.songs[anchor]
}

// accept notes that Spotify took trackID, which clears its record and shows
// the device is working.
func (p *pushFailures) accept(trackID string) {
	delete(p.refused, trackID)
	p.accepted++
}

// clear forgets a track's refusals, once it is given up on.
func (p *pushFailures) clear(trackID string) {
	delete(p.refused, trackID)
}
