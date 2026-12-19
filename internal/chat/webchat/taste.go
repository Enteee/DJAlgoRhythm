package webchat

import "djalgorhythm/internal/core"

// UpdateTaste publishes the room's taste map to everyone in the room.
//
// Like UpdateQueue this is a concrete method rather than part of
// chat.Frontend: only a frontend with a big screen has anywhere to draw it.
func (f *Frontend) UpdateTaste(view *core.TasteView) {
	if view == nil {
		return
	}

	f.hub.publishTaste(toWireTaste(view, f.art))
}

// toWireTaste renders a taste map for clients. Each song's cover is
// announced to the cover proxy, as the queue's are, so the big screen can
// show it on the link a song makes.
func toWireTaste(view *core.TasteView, art *artStore) *wireTaste {
	out := &wireTaste{
		Songs:  make([]wireTasteSong, 0, len(view.Songs)),
		Edges:  make([]wireTasteEdge, 0, len(view.Edges)),
		Crews:  make([]wireTasteCrew, 0, len(view.Crews)),
		Awards: make([]wireTasteAward, 0, len(view.Awards)),
	}

	for i := range view.Songs {
		song := &view.Songs[i]
		out.Songs = append(out.Songs, wireTasteSong{
			TrackID:    song.TrackID,
			Title:      song.Title,
			Artist:     song.Artist,
			Requester:  song.RequesterID,
			ArtPath:    art.announce(song.TrackID, song.ArtworkURL),
			Supporters: nonNil(song.Supporters),
			Downvoters: nonNil(song.Downvoters),
		})
	}

	for i := range view.Edges {
		edge := &view.Edges[i]
		out.Edges = append(out.Edges, wireTasteEdge{A: edge.A, B: edge.B, Weight: edge.Weight, Songs: edge.Songs, TrackIDs: edge.TrackIDs})
	}

	for i := range view.Crews {
		crew := &view.Crews[i]
		out.Crews = append(out.Crews, wireTasteCrew{ID: crew.ID, Name: crew.Name, Members: crew.Members})
	}

	for i := range view.Awards {
		award := &view.Awards[i]
		out.Awards = append(out.Awards, wireTasteAward{
			Kind: award.Kind, UserIDs: award.UserIDs, TrackID: award.TrackID, Count: award.Count,
		})
	}

	return out
}

// nonNil keeps an empty list a list on the wire, not null.
func nonNil(ids []string) []string {
	if ids == nil {
		return []string{}
	}

	return ids
}
