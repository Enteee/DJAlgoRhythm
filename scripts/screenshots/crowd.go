//go:build screenshots

package main

import (
	"context"
	"fmt"
	"math/rand/v2"
	"time"

	"djalgorhythm/internal/core"
)

// A crowd for measuring the big screen (-guests N): made-up guests who join
// like phones do, each with a stick figure and labels, standing behind songs
// in groups, so the wall has links and crews to draw as a big party would.
// Seeded, so every run stages the same crowd.

// crowdNames are first names; a number keeps a crowd of any size apart.
var crowdNames = []string{
	"Alex", "Bea", "Chris", "Dana", "Emil", "Fritzi", "Gabi", "Hugo", "Iris", "Jule",
	"Kai", "Lou", "Max", "Nora", "Ole", "Pia", "Quinn", "Rosa", "Sven", "Tara",
	"Ugo", "Vera", "Wim", "Xenia", "Yuki", "Zara",
}

// crowdCrewNames name the crowd's crews, as the AI would.
var crowdCrewNames = []string{
	"Bass Faces", "Synth Club", "Late Night Soul", "Guitar Heroes", "Disco Kids",
	"Techno Monks", "Indie Sofa", "Funk Brigade", "Pop Hearts", "Rave Rangers",
	"Jazz Corner", "Hip Hop Hive", "Reggae Raft", "Metal Mates", "Folk Fireside",
}

const (
	// crowdGroupMin and crowdGroupMax bound a group of guests who share songs.
	crowdGroupMin = 6
	crowdGroupMax = 10
	// crowdSongsPerGroup is how many songs a group stands behind together.
	crowdSongsPerGroup = 3
	// crowdBridges is how many songs link two guests of different groups.
	crowdBridgeShare = 4 // one bridge per this many guests
	// crowdCovers is how many generated covers the cover server has.
	crowdCovers = 10
)

// crowdGuest is one of the crowd, as staged.
type crowdGuest struct {
	name string
	*guest
}

// stageCrowd brings in n guests, gives them profiles, and keeps their
// groups for the taste map.
func (p *party) stageCrowd(ctx context.Context, guestLink string, n int) error {
	rng := rand.New(rand.NewPCG(7, 42)) // #nosec G404 -- a staged party, not security.

	members := make([]crowdGuest, 0, n)
	for i := range n {
		name := fmt.Sprintf("%s %d", crowdNames[i%len(crowdNames)], i/len(crowdNames)+1)

		g, err := join(ctx, guestLink, name, p)
		if err != nil {
			return fmt.Errorf("crowd guest %s: %w", name, err)
		}

		members = append(members, crowdGuest{name: name, guest: g})
		g.do(ctx, map[string]any{"type": "setTags", "tags": crowdTags(rng)})
		g.do(ctx, map[string]any{"type": "setDrawing", "drawing": crowdFigure(rng).strokes()})
	}

	// Everyone's user ID is learnt from presence; the map needs them.
	for !p.knowsAll(members) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}

	p.mu.Lock()
	p.crowd = crowdGroups(rng, members)
	p.mu.Unlock()

	return nil
}

// knowsAll reports whether every member's user ID has been seen.
func (p *party) knowsAll(members []crowdGuest) bool {
	for _, m := range members {
		if p.idOf("user:"+m.name) == "" {
			return false
		}
	}

	return true
}

// crowdTags picks valid labels: at most one per group, and a language or two.
func crowdTags(rng *rand.Rand) []string {
	vibes := []string{"hi", "music", "quiet", "", ""}
	loves := []string{"single", "taken", "", "", ""}
	tonight := []string{"birthday", "host", "first", "far", "driver", "crew", "photo", "dj", "plusone", "", ""}
	languages := []string{"en", "de", "fr", "it"}

	var tags []string
	for _, group := range [][]string{vibes, loves, tonight} {
		if tag := group[rng.IntN(len(group))]; tag != "" {
			tags = append(tags, tag)
		}
	}

	for _, lang := range languages {
		if rng.IntN(4) == 0 {
			tags = append(tags, lang)
		}
	}

	return tags
}

// crowdFigure varies the stick figure.
func crowdFigure(rng *rand.Rand) figure {
	const pens = 8

	return figure{
		pen: rng.IntN(pens), bodyPen: rng.IntN(pens),
		armsUp: rng.IntN(2) == 0, hair: rng.IntN(2) == 0, smile: rng.IntN(3) != 0,
	}
}

// crowdSong is a song of the crowd's: who requested it and who stood behind it.
type crowdSong struct {
	id, title string
	cover     int
	names     []string
}

// crowdGroups splits the crowd into groups that share songs, and adds songs
// bridging two groups.
func crowdGroups(rng *rand.Rand, members []crowdGuest) []crowdSong {
	var songs []crowdSong

	var groups [][]string

	for i := 0; i < len(members); {
		size := crowdGroupMin + rng.IntN(crowdGroupMax-crowdGroupMin+1)
		end := min(len(members), i+size)

		var group []string
		for _, m := range members[i:end] {
			group = append(group, m.name)
		}

		groups = append(groups, group)
		i = end
	}

	for g, group := range groups {
		for s := range crowdSongsPerGroup {
			// Most of the group behind each song, the requester first.
			var names []string
			for _, name := range group {
				if rng.IntN(4) != 0 {
					names = append(names, name)
				}
			}

			if len(names) < 2 {
				names = group[:min(2, len(group))]
			}

			songs = append(songs, crowdSong{
				id: fmt.Sprintf("crowd-%d-%d", g, s), title: fmt.Sprintf("Crowd Song %d.%d", g+1, s+1),
				cover: 1 + rng.IntN(crowdCovers), names: names,
			})
		}
	}

	for b := range len(members) / crowdBridgeShare {
		a := members[rng.IntN(len(members))].name
		c := members[rng.IntN(len(members))].name

		if a != c {
			songs = append(songs, crowdSong{
				id: fmt.Sprintf("crowd-bridge-%d", b), title: fmt.Sprintf("Bridge %d", b+1),
				cover: 1 + rng.IntN(crowdCovers), names: []string{a, c},
			})
		}
	}

	return songs
}

// crowdTaste is the crowd's songs as taste songs as of now: a few minutes
// ago, so their links are fresh whenever the map is published.
func (p *party) crowdTaste(now time.Time) []core.TasteSong {
	p.mu.Lock()
	crowd := p.crowd
	p.mu.Unlock()

	out := make([]core.TasteSong, 0, len(crowd))

	for i, song := range crowd {
		ids := make([]string, len(song.names))
		for k, name := range song.names {
			ids[k] = p.idOf("user:" + name)
		}

		out = append(out, core.TasteSong{
			TrackID: song.id, Title: song.title, Artist: "The Crowd", RequesterID: ids[0], Supporters: ids,
			At:         now.Add(-5*time.Minute + time.Duration(i)*time.Second),
			ArtworkURL: fmt.Sprintf("%s/cover/%d.png", p.covers, song.cover),
		})
	}

	return out
}

// crowdCrewName names a crew with a crowd member in it, or "".
func (p *party) crowdCrewName(members []string) string {
	p.mu.Lock()
	crowd := p.crowd
	p.mu.Unlock()

	for g := range crowd {
		for _, member := range members {
			for _, name := range crowd[g].names {
				if member == p.idOf("user:"+name) {
					return crowdCrewNames[g/crowdSongsPerGroup%len(crowdCrewNames)]
				}
			}
		}
	}

	return ""
}
