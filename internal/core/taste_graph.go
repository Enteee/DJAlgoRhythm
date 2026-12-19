package core

import (
	"math"
	"sort"
	"strconv"
	"time"
)

const (
	// minCrewSize is the smallest group called a crew. Two people sharing a
	// song are taste twins, not a crew.
	minCrewSize = 3
	// crewPropagationRounds bounds label propagation. A party's graph settles
	// in a handful of rounds; the bound only guards against oscillation.
	crewPropagationRounds = 20
	// crewInheritJaccard is how much a group must overlap a previous crew to
	// carry on as that crew, keeping its color and name.
	crewInheritJaccard = 0.5
	// edgeTracksShown caps the songs an edge carries, newest first.
	edgeTracksShown = 3
	// minAwardCount is the least evidence an award needs. One shared song is
	// coincidence; two is taste.
	minAwardCount = 2
	// linkHalfLife is how fast a shared song stops linking two people once it
	// has played: it counts 1 then, half after this long, a quarter after
	// twice that. A link that held for the whole 12-hour window made the
	// graph and its crews stand still after the first hour of a party.
	linkHalfLife = 15 * time.Minute
	// linkFloor is the strength below which a link is gone. Half a song: one
	// shared upvote lasts one half-life after its song played; people who
	// keep voting alike top their link up and stay together.
	linkFloor = 0.5
	// linkStepsPerSong is how finely a link's strength is rounded: to a
	// twentieth of a song, so the map, rebuilt on every playback tick, only
	// changes (and is only resent) when a link visibly has. Divided rather
	// than multiplied back, so the values come out exact.
	linkStepsPerSong = 20
)

// Award kinds, as sent to frontends.
const (
	// AwardTwins goes to the two people who share the most songs.
	AwardTwins = "twins"
	// AwardBridge goes to whoever links the most crews.
	AwardBridge = "bridge"
	// AwardTrendsetter goes to whoever requested what the room upvoted most.
	AwardTrendsetter = "trendsetter"
	// AwardUpvoter goes to whoever upvoted the most of other people's songs.
	AwardUpvoter = "upvoter"
	// AwardDownvoter goes to whoever downvoted the most songs.
	AwardDownvoter = "downvoter"
)

// TasteSong is one song and the people who stood behind it: who asked for
// it and who upvoted it. Downvoters are kept apart: they earn a badge on the
// big screen, and a downvote weakens (never makes) the downvoter's links to
// the song's supporters.
type TasteSong struct {
	TrackID string
	Title   string
	Artist  string
	// RequesterID is empty when the bot queued the song.
	RequesterID string
	// Supporters lists the requester first, then the upvoters, each once.
	Supporters []string
	// Downvoters lists who voted the song down, sorted.
	Downvoters []string
	// At is when the song left the queue for Spotify, or when it was queued
	// for a song still waiting.
	At time.Time
	// Waiting marks a request still in the queue. Its votes are live, so it
	// links its supporters at full strength until it plays.
	Waiting bool
	// ArtworkURL is the song's album cover, empty when it has none. The big
	// screen shows it on a new link, with the song's title.
	ArtworkURL string
}

// TasteEdge links two people who supported the same songs.
type TasteEdge struct {
	// A and B are user IDs with A < B.
	A, B string
	// Weight is how strongly they are linked now: each song they both
	// supported, faded by how long ago it played (linkHalfLife), rounded to
	// a twentieth. Never below linkFloor; a weaker link is not in the graph.
	Weight float64
	// Songs is how many songs they both supported in the window, for the
	// awards' "N songs in common".
	Songs int
	// TrackIDs are some of those songs, newest first.
	TrackIDs []string
}

// TasteCrew is a group of people with overlapping taste.
type TasteCrew struct {
	// ID is stable for as long as the group stays recognizably the same.
	ID string
	// Name is a short label from the AI, empty until it has one.
	Name    string
	Members []string
}

// TasteAward is one small title for the awards ticker.
type TasteAward struct {
	Kind    string
	UserIDs []string
	// TrackID is a song behind the award, empty when none stands out.
	TrackID string
	Count   int
}

// TasteView is the room's taste map: the songs, who is linked to whom, the
// crews that form and the awards they earn.
type TasteView struct {
	Songs  []TasteSong
	Edges  []TasteEdge
	Crews  []TasteCrew
	Awards []TasteAward
}

// tasteGraph is the weighted co-support graph.
type tasteGraph struct {
	// nodes are every supporter, sorted.
	nodes []string
	edges []TasteEdge
	// adjacency maps a node to its neighbors and the weight between them.
	adjacency map[string]map[string]float64
}

// edgeKey orders a pair so each pair has one key.
func edgeKey(a, b string) [2]string {
	if b < a {
		a, b = b, a
	}

	return [2]string{a, b}
}

// linkContribution is what one song adds to its supporters' links at now:
// 1 while it waits or the moment it plays, halving every linkHalfLife after.
func linkContribution(song *TasteSong, now time.Time) float64 {
	age := now.Sub(song.At)
	if song.Waiting || age <= 0 {
		return 1
	}

	return math.Exp2(-float64(age) / float64(linkHalfLife))
}

// buildTasteGraph links every pair of people who supported the same song,
// as strongly as those songs still count at now. Only who is linked fades:
// who stood behind which song stays in the window for the awards.
func buildTasteGraph(songs []TasteSong, now time.Time) tasteGraph {
	ordered := make([]TasteSong, len(songs))
	copy(ordered, songs)
	// Newest first, so the songs an edge carries are its most recent ones.
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].At.After(ordered[j].At) })

	byKey := make(map[[2]string]*TasteEdge)
	seen := make(map[string]bool)

	for i := range ordered {
		supporters := ordered[i].Supporters
		for _, id := range supporters {
			seen[id] = true
		}

		contribution := linkContribution(&ordered[i], now)

		for x := range supporters {
			for y := x + 1; y < len(supporters); y++ {
				if supporters[x] == supporters[y] {
					continue
				}

				key := edgeKey(supporters[x], supporters[y])

				edge := byKey[key]
				if edge == nil {
					edge = &TasteEdge{A: key[0], B: key[1]}
					byKey[key] = edge
				}

				edge.Weight += contribution
				edge.Songs++
				if len(edge.TrackIDs) < edgeTracksShown {
					edge.TrackIDs = append(edge.TrackIDs, ordered[i].TrackID)
				}
			}
		}
	}

	disagree(ordered, byKey, now)

	// Faded below the floor: no longer a link. Rounded after, so the floor
	// is the real cut-off and not the rounding's.
	for key, edge := range byKey {
		if edge.Weight < linkFloor {
			delete(byKey, key)
			continue
		}

		edge.Weight = math.Round(edge.Weight*linkStepsPerSong) / linkStepsPerSong
	}

	return assembleGraph(seen, byKey)
}

// disagree takes downvotes off the links they contradict: whoever voted a
// song down is linked less to everyone who stood behind it, by what the song
// still counts (linkContribution). Upvote someone's song and then vote their
// next one down, and the link is gone; a link built on three shared songs
// survives one disagreement, weakened. A downvote never makes a link.
func disagree(songs []TasteSong, byKey map[[2]string]*TasteEdge, now time.Time) {
	for i := range songs {
		if len(songs[i].Downvoters) == 0 {
			continue
		}

		contribution := linkContribution(&songs[i], now)

		for _, against := range songs[i].Downvoters {
			for _, supporter := range songs[i].Supporters {
				if edge := byKey[edgeKey(against, supporter)]; edge != nil && against != supporter {
					edge.Weight -= contribution
				}
			}
		}
	}
}

// assembleGraph orders the nodes and edges and indexes who neighbors whom.
func assembleGraph(seen map[string]bool, byKey map[[2]string]*TasteEdge) tasteGraph {
	graph := tasteGraph{adjacency: make(map[string]map[string]float64, len(seen))}

	for id := range seen {
		graph.nodes = append(graph.nodes, id)
		graph.adjacency[id] = make(map[string]float64)
	}

	sort.Strings(graph.nodes)

	for _, edge := range byKey {
		graph.edges = append(graph.edges, *edge)
		graph.adjacency[edge.A][edge.B] = edge.Weight
		graph.adjacency[edge.B][edge.A] = edge.Weight
	}

	sort.Slice(graph.edges, func(i, j int) bool {
		if graph.edges[i].A != graph.edges[j].A {
			return graph.edges[i].A < graph.edges[j].A
		}

		return graph.edges[i].B < graph.edges[j].B
	})

	return graph
}

// findCrews groups the graph by weighted label propagation and returns the
// groups of at least minCrewSize, each sorted, ordered by first member.
//
// Deterministic on purpose: the same graph must give the same crews, or the
// wall would reshuffle on every republish.
func findCrews(graph tasteGraph) [][]string {
	labels := make(map[string]string, len(graph.nodes))
	for _, id := range graph.nodes {
		labels[id] = id
	}

	for range crewPropagationRounds {
		if !propagateLabels(graph, labels) {
			break
		}
	}

	groups := make(map[string][]string)
	for _, id := range graph.nodes {
		groups[labels[id]] = append(groups[labels[id]], id)
	}

	crews := make([][]string, 0, len(groups))

	for _, members := range groups {
		if len(members) >= minCrewSize {
			crews = append(crews, members)
		}
	}

	sort.Slice(crews, func(i, j int) bool { return crews[i][0] < crews[j][0] })

	return crews
}

// propagateLabels moves each node to its neighbors' heaviest label, ties to
// the smallest, and reports whether anything moved.
func propagateLabels(graph tasteGraph, labels map[string]string) bool {
	changed := false

	for _, id := range graph.nodes {
		neighbors := graph.adjacency[id]
		if len(neighbors) == 0 {
			continue
		}

		weights := make(map[string]float64, len(neighbors))
		for neighbor, weight := range neighbors {
			weights[labels[neighbor]] += weight
		}

		best, bestWeight := labels[id], weights[labels[id]]

		for label, weight := range weights {
			if weight > bestWeight || (weight == bestWeight && label < best) {
				best, bestWeight = label, weight
			}
		}

		if best != labels[id] {
			labels[id] = best
			changed = true
		}
	}

	return changed
}

// jaccard is the overlap of two member lists.
func jaccard(a, b []string) float64 {
	in := make(map[string]bool, len(a))
	for _, id := range a {
		in[id] = true
	}

	shared := 0

	for _, id := range b {
		if in[id] {
			shared++
		}
	}

	union := len(a) + len(b) - shared
	if union == 0 {
		return 0
	}

	return float64(shared) / float64(union)
}

// matchCrews turns fresh groups into crews, letting each group carry on as
// the previous crew it most resembles, so colors and names survive a vote.
// newID is called for every group that resembles none.
func matchCrews(previous []TasteCrew, groups [][]string, newID func() string) []TasteCrew {
	type candidate struct {
		group, crew int
		score       float64
	}

	var candidates []candidate

	for g := range groups {
		for c := range previous {
			if score := jaccard(groups[g], previous[c].Members); score >= crewInheritJaccard {
				candidates = append(candidates, candidate{group: g, crew: c, score: score})
			}
		}
	}

	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })

	out := make([]TasteCrew, len(groups))
	groupTaken := make([]bool, len(groups))
	crewTaken := make([]bool, len(previous))

	for _, c := range candidates {
		if groupTaken[c.group] || crewTaken[c.crew] {
			continue
		}

		groupTaken[c.group], crewTaken[c.crew] = true, true
		out[c.group] = TasteCrew{ID: previous[c.crew].ID, Name: previous[c.crew].Name, Members: groups[c.group]}
	}

	for g := range groups {
		if !groupTaken[g] {
			out[g] = TasteCrew{ID: newID(), Members: groups[g]}
		}
	}

	return out
}

// computeAwards hands out the titles the evidence supports. An award whose
// best candidate falls short of minAwardCount is left out.
func computeAwards(graph tasteGraph, crews []TasteCrew, songs []TasteSong) []TasteAward {
	var awards []TasteAward

	if award, ok := twinsAward(graph); ok {
		awards = append(awards, award)
	}

	if award, ok := bridgeAward(graph, crews); ok {
		awards = append(awards, award)
	}

	if award, ok := trendsetterAward(songs); ok {
		awards = append(awards, award)
	}

	if award, ok := voterAward(AwardUpvoter, songs, upvotersOf); ok {
		awards = append(awards, award)
	}

	if award, ok := voterAward(AwardDownvoter, songs, func(song *TasteSong) []string { return song.Downvoters }); ok {
		awards = append(awards, award)
	}

	return awards
}

// twinsAward picks the pair linked most strongly now, among those who share
// at least minAwardCount songs; its count is those songs.
func twinsAward(graph tasteGraph) (TasteAward, bool) {
	var best *TasteEdge

	for i := range graph.edges {
		if graph.edges[i].Songs < minAwardCount {
			continue
		}

		if best == nil || graph.edges[i].Weight > best.Weight {
			best = &graph.edges[i]
		}
	}

	if best == nil {
		return TasteAward{}, false
	}

	return TasteAward{Kind: AwardTwins, UserIDs: []string{best.A, best.B}, TrackID: best.TrackIDs[0], Count: best.Songs}, true
}

// bridgeAward picks whoever reaches into the most crews, their own included,
// and among those whoever reaches across most strongly: one shared song with
// another crew is a link, three are a bridge.
func bridgeAward(graph tasteGraph, crews []TasteCrew) (TasteAward, bool) {
	crewOf := make(map[string]string)

	for _, crew := range crews {
		for _, id := range crew.Members {
			crewOf[id] = crew.ID
		}
	}

	bestID, bestCrews, bestAcross := "", 0, 0.0

	for _, id := range graph.nodes {
		reached, across := reachAcross(graph, crewOf, id)
		if reached > bestCrews || (reached == bestCrews && across > bestAcross) {
			bestID, bestCrews, bestAcross = id, reached, across
		}
	}

	if bestCrews < minAwardCount {
		return TasteAward{}, false
	}

	return TasteAward{Kind: AwardBridge, UserIDs: []string{bestID}, Count: bestCrews}, true
}

// reachAcross counts the crews someone touches, their own included, and the
// weight of their links into crews other than their own.
func reachAcross(graph tasteGraph, crewOf map[string]string, id string) (crews int, across float64) {
	own, inCrew := crewOf[id]
	reached := make(map[string]bool)

	if inCrew {
		reached[own] = true
	}

	for neighbor, weight := range graph.adjacency[id] {
		crew, ok := crewOf[neighbor]
		if !ok || (inCrew && crew == own) {
			continue
		}

		reached[crew] = true
		across += weight
	}

	return len(reached), across
}

// trendsetterAward picks the requester whose songs gathered the most upvotes.
func trendsetterAward(songs []TasteSong) (TasteAward, bool) {
	upvotes := make(map[string]int)
	topSong := make(map[string]TasteSong)

	for i := range songs {
		requester := songs[i].RequesterID
		if requester == "" {
			continue
		}

		count := upvotesOf(&songs[i])
		upvotes[requester] += count

		if top, ok := topSong[requester]; !ok || count > upvotesOf(&top) {
			topSong[requester] = songs[i]
		}
	}

	bestID, best, ok := topCount(upvotes)
	if !ok {
		return TasteAward{}, false
	}

	return TasteAward{Kind: AwardTrendsetter, UserIDs: []string{bestID}, TrackID: topSong[bestID].TrackID, Count: best}, true
}

// voterAward picks whoever appears in the most songs' voters, as voters
// reads them.
func voterAward(kind string, songs []TasteSong, voters func(*TasteSong) []string) (TasteAward, bool) {
	counts := make(map[string]int)

	for i := range songs {
		for _, id := range voters(&songs[i]) {
			counts[id]++
		}
	}

	bestID, best, ok := topCount(counts)
	if !ok {
		return TasteAward{}, false
	}

	return TasteAward{Kind: kind, UserIDs: []string{bestID}, Count: best}, true
}

// topCount returns the highest count, ties to the smallest ID, and whether
// it reaches minAwardCount.
func topCount(counts map[string]int) (id string, count int, ok bool) {
	for candidate, n := range counts {
		if n > count || (n == count && candidate < id) {
			id, count = candidate, n
		}
	}

	return id, count, count >= minAwardCount
}

// upvotersOf returns a song's supporters other than its requester.
func upvotersOf(song *TasteSong) []string {
	if song.RequesterID == "" || len(song.Supporters) == 0 {
		return song.Supporters
	}

	return song.Supporters[1:]
}

// upvotesOf counts a song's supporters other than its requester.
func upvotesOf(song *TasteSong) int {
	return len(upvotersOf(song))
}

// TasteViewOf builds a taste map from songs alone, with fresh, unnamed
// crews. The running room uses TasteSnapshot, which also keeps crews' IDs and
// names from one map to the next; this is for staging one, as at now.
func TasteViewOf(songs []TasteSong, now time.Time) *TasteView {
	graph := buildTasteGraph(songs, now)

	var next int64

	crews := matchCrews(nil, findCrews(graph), func() string {
		next++

		return crewIDFrom(next)
	})

	return &TasteView{Songs: songs, Edges: graph.edges, Crews: crews, Awards: computeAwards(graph, crews, songs)}
}

// crewIDFrom formats a crew counter as an ID.
func crewIDFrom(n int64) string {
	return "c" + strconv.FormatInt(n, 10)
}
