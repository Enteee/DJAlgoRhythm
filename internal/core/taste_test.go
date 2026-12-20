package core

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"
)

// tasteOf builds a taste song supported by the given people, the first being
// its requester.
func tasteOf(trackID string, at time.Time, supporters ...string) TasteSong {
	requester := ""
	if len(supporters) > 0 {
		requester = supporters[0]
	}

	return TasteSong{TrackID: trackID, RequesterID: requester, Supporters: supporters, At: at}
}

func TestTasteGraphWeighsSharedSongsAndKeepsTheNewest(t *testing.T) {
	start := time.Unix(1000, 0)

	graph := buildTasteGraph([]TasteSong{
		tasteOf("old", start, "ana", "ben"),
		tasteOf("new", start.Add(time.Minute), "ben", "ana", "cleo"),
	}, start.Add(time.Minute))

	// "old" played a minute before "new", so it already counts a little less.
	want := []TasteEdge{
		{A: "ana", B: "ben", Weight: 1.95, Songs: 2, TrackIDs: []string{"new", "old"}},
		{A: "ana", B: "cleo", Weight: 1, Songs: 1, TrackIDs: []string{"new"}},
		{A: "ben", B: "cleo", Weight: 1, Songs: 1, TrackIDs: []string{"new"}},
	}

	if !reflect.DeepEqual(graph.edges, want) {
		t.Fatalf("edges = %+v, want %+v", graph.edges, want)
	}
}

// twoCliques is two groups of three who share two songs each, with one song
// shared across them by cleo and dan.
func twoCliques() []TasteSong {
	at := time.Now().Add(-time.Minute)

	return []TasteSong{
		tasteOf("a1", at, "ana", "ben", "cleo"),
		tasteOf("a2", at, "ben", "cleo", "ana"),
		tasteOf("b1", at, "dan", "eva", "finn"),
		tasteOf("b2", at, "eva", "finn", "dan"),
		tasteOf("x", at, "cleo", "dan"),
		tasteOf("pair", at, "gus", "hal"),
	}
}

func TestFindCrewsSeparatesGroupsAndLeavesPairsOut(t *testing.T) {
	crews := findCrews(buildTasteGraph(twoCliques(), time.Now()))

	want := [][]string{{"ana", "ben", "cleo"}, {"dan", "eva", "finn"}}
	if !reflect.DeepEqual(crews, want) {
		t.Fatalf("crews = %v, want %v", crews, want)
	}
}

// TestFindCrewsIsDeterministic: the wall must not reshuffle on a republish
// that changed nothing.
func TestFindCrewsIsDeterministic(t *testing.T) {
	first := findCrews(buildTasteGraph(twoCliques(), time.Now()))

	for range 20 {
		if again := findCrews(buildTasteGraph(twoCliques(), time.Now())); !reflect.DeepEqual(first, again) {
			t.Fatalf("crews changed between runs: %v then %v", first, again)
		}
	}
}

func TestMatchCrewsKeepsIdentityThroughSmallChanges(t *testing.T) {
	previous := []TasteCrew{{ID: "c1", Name: "Disco Revival", Members: []string{"ana", "ben", "cleo"}}}
	next := 1

	crews := matchCrews(previous, [][]string{
		{"ana", "ben", "cleo", "dan"},
		{"eva", "finn", "gus"},
	}, func() string {
		next++

		return crewIDFrom(int64(next))
	})

	if crews[0].ID != "c1" || crews[0].Name != "Disco Revival" {
		t.Errorf("grown crew = %+v, want it to stay c1 with its name", crews[0])
	}

	if crews[1].ID != "c2" || crews[1].Name != "" {
		t.Errorf("new crew = %+v, want a fresh unnamed c2", crews[1])
	}
}

func TestAwardsNeedEvidence(t *testing.T) {
	at := time.Unix(1000, 0)
	songs := []TasteSong{tasteOf("one", at, "ana", "ben")}

	graph := buildTasteGraph(songs, at)
	if awards := computeAwards(graph, nil, songs); len(awards) != 0 {
		t.Fatalf("one shared song earned %+v, want nothing", awards)
	}
}

func TestAwardsGoToTheRightPeople(t *testing.T) {
	songs := twoCliques()
	graph := buildTasteGraph(songs, time.Now())
	crews := matchCrews(nil, findCrews(graph), func() string { return "c" })
	crews[1].ID = "c2"

	got := map[string]TasteAward{}
	for _, award := range computeAwards(graph, crews, songs) {
		got[award.Kind] = award
	}

	if twins := got[AwardTwins]; twins.Count != 2 || len(twins.UserIDs) != 2 {
		t.Errorf("twins = %+v, want a pair with two songs", twins)
	}

	// cleo is in the first crew and shares a song with dan in the second.
	if bridge := got[AwardBridge]; !reflect.DeepEqual(bridge.UserIDs, []string{"cleo"}) || bridge.Count != 2 {
		t.Errorf("bridge = %+v, want cleo linking two crews", bridge)
	}

	// Every song has two upvotes besides its requester except x and pair;
	// ana, ben, dan and eva each requested one such song. Ties go to the
	// smallest ID.
	if trend := got[AwardTrendsetter]; !reflect.DeepEqual(trend.UserIDs, []string{"ana"}) || trend.Count != 2 {
		t.Errorf("trendsetter = %+v, want ana with two upvotes", trend)
	}
}

func TestTasteRecordsPromotedSongsWithUpvotesOnly(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	ctx := context.Background()

	entry := dispatcher.enqueueRequest(ctx, track("liked", 3), "Ana", "ana")
	_ = dispatcher.VoteQueueEntry(ctx, entry.ID, "ben", VoteUp)
	_ = dispatcher.VoteQueueEntry(ctx, entry.ID, "cleo", VoteDown)
	dispatcher.promotePending(ctx, "liked")

	removed := dispatcher.enqueueRequest(ctx, track("removed", 3), "Ana", "ana")
	_ = dispatcher.VoteQueueEntry(ctx, removed.ID, "ben", VoteUp)

	if err := dispatcher.RemoveQueueEntry(ctx, removed.ID); err != nil {
		t.Fatal(err)
	}

	history := dispatcher.tasteHistory(time.Now())
	if len(history) != 1 {
		t.Fatalf("history = %+v, want only the played song", history)
	}

	if want := []string{"ana", "ben"}; !reflect.DeepEqual(history[0].Supporters, want) {
		t.Fatalf("supporters = %v, want %v (no downvoter)", history[0].Supporters, want)
	}
}

func TestTasteForgetsOldParties(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	now := time.Now()

	dispatcher.restoreTaste([]TasteSong{
		tasteOf("last-weekend", now.Add(-tasteWindow-time.Hour), "ana", "ben"),
		tasteOf("tonight", now.Add(-time.Hour), "ana", "ben"),
	})

	history := dispatcher.tasteHistory(now)
	if len(history) != 1 || history[0].TrackID != "tonight" {
		t.Fatalf("history = %+v, want only tonight", history)
	}
}

// tasteRecorder collects published taste maps.
type tasteRecorder struct {
	mu    sync.Mutex
	views []*TasteView
}

func (r *tasteRecorder) observe(view *TasteView) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.views = append(r.views, view)
}

func (r *tasteRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.views)
}

func (r *tasteRecorder) last() *TasteView {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.views[len(r.views)-1]
}

func TestTastePublishesWaitingVotesAndOnlyOnChange(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	recorder := &tasteRecorder{}
	dispatcher.SetTasteObserver(recorder.observe)

	ctx := context.Background()
	entry := dispatcher.enqueueRequest(ctx, track("waiting", 3), "Ana", "ana")
	_ = dispatcher.VoteQueueEntry(ctx, entry.ID, "ben", VoteUp)

	edges := recorder.last().Edges
	if len(edges) != 1 || edges[0].A != "ana" || edges[0].B != "ben" {
		t.Fatalf("edges = %+v, want ana and ben linked while the song waits", edges)
	}

	published := recorder.count()
	dispatcher.publishQueue(ctx)

	if recorder.count() != published {
		t.Fatal("an unchanged taste map was published again")
	}
}

// crewNamer answers only NameCrew; the taste map asks nothing else.
type crewNamer struct {
	LLMProvider

	asked chan []Track
}

func (c *crewNamer) NameCrew(_ context.Context, tracks []Track, _ []string) (string, error) {
	c.asked <- tracks

	return "Disco Revival", nil
}

func TestCrewsGetNamedAndRepublished(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	namer := &crewNamer{asked: make(chan []Track, 1)}
	dispatcher.llm = namer
	recorder := &tasteRecorder{}
	dispatcher.SetTasteObserver(recorder.observe)
	dispatcher.restoreTaste(twoCliques()[:2])

	dispatcher.publishTaste(context.Background())

	select {
	case tracks := <-namer.asked:
		if len(tracks) != 2 {
			t.Errorf("asked about %d songs, want the crew's two", len(tracks))
		}
	case <-time.After(time.Second):
		t.Fatal("the crew was never named")
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if crews := recorder.last().Crews; len(crews) == 1 && crews[0].Name == "Disco Revival" {
			return
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatalf("crews = %+v, want the name republished", recorder.last().Crews)
}

func TestTasteSurvivesARestart(t *testing.T) {
	ctx := context.Background()
	store := &memoryQueueStore{}

	before := newQueueTestDispatcher(t, &spotifyStub{})
	before.SetQueueStore(store)
	before.startQueuePersistence(ctx)

	entry := before.enqueueRequest(ctx, track("played", 3), "Ana", "ana")
	_ = before.VoteQueueEntry(ctx, entry.ID, "ben", VoteUp)
	before.promotePending(ctx, "played")
	before.stopQueuePersistence(ctx)

	after := newQueueTestDispatcher(t, &spotifyStub{})
	after.SetQueueStore(store)
	after.restoreQueue(ctx)

	history := after.tasteHistory(time.Now())
	if len(history) != 1 || !reflect.DeepEqual(history[0].Supporters, []string{"ana", "ben"}) {
		t.Fatalf("history after restart = %+v, want ana and ben behind the played song", history)
	}
}

// TestTheBridgeReachesAcrossMostStrongly: one shared song with another crew
// is a link; the bridge is whoever shares the most with the other side.
func TestTheBridgeReachesAcrossMostStrongly(t *testing.T) {
	at := time.Now()
	songs := []TasteSong{
		tasteOf("a1", at, "ana", "ben", "cleo"),
		tasteOf("a2", at, "ben", "cleo", "ana"),
		tasteOf("b1", at, "dan", "eva", "finn"),
		tasteOf("b2", at, "eva", "finn", "dan"),
		// finn shares three songs with the first crew, ana one with the second.
		tasteOf("x1", at, "finn", "ben"),
		tasteOf("x2", at, "finn", "cleo"),
		tasteOf("x3", at, "finn", "ana"),
	}

	view := TasteViewOf(songs, time.Now())

	for _, award := range view.Awards {
		if award.Kind == AwardBridge {
			if !reflect.DeepEqual(award.UserIDs, []string{"finn"}) {
				t.Fatalf("bridge = %v, want finn", award.UserIDs)
			}

			return
		}
	}

	t.Fatalf("awards = %+v, want a bridge", view.Awards)
}

func TestDownvotesEarnABadgeButNeverALink(t *testing.T) {
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	ctx := context.Background()

	for _, id := range []string{"one", "two"} {
		entry := dispatcher.enqueueRequest(ctx, track(id, 3), "Ana", "ana")
		_ = dispatcher.VoteQueueEntry(ctx, entry.ID, "ben", VoteDown)
		_ = dispatcher.VoteQueueEntry(ctx, entry.ID, "cleo", VoteDown)
		dispatcher.promotePending(ctx, id)
	}

	// Nobody but ana stood behind it, and only cleo voted it down: a song
	// with downvoters alone is still recorded.
	lonely := dispatcher.enqueueRequest(ctx, track("lonely", 3), "", "")
	_ = dispatcher.VoteQueueEntry(ctx, lonely.ID, "cleo", VoteDown)
	dispatcher.promotePending(ctx, "lonely")

	view := dispatcher.TasteSnapshot(ctx)

	if len(view.Edges) != 0 {
		t.Fatalf("edges = %+v, want none: downvoting the same songs is not shared taste", view.Edges)
	}

	if len(view.Songs) != 3 {
		t.Fatalf("songs = %d, want all three, the downvoted-only one too", len(view.Songs))
	}

	for _, award := range view.Awards {
		if award.Kind == AwardDownvoter {
			if !reflect.DeepEqual(award.UserIDs, []string{"cleo"}) || award.Count != 3 {
				t.Fatalf("downvoter = %+v, want cleo with three", award)
			}

			return
		}
	}

	t.Fatalf("awards = %+v, want a downvoter", view.Awards)
}

func TestTheUpvoterCountsOnlyOtherPeoplesSongs(t *testing.T) {
	at := time.Now()
	songs := []TasteSong{
		// ana requests three songs of her own: no upvotes given.
		tasteOf("a1", at, "ana", "ben"),
		tasteOf("a2", at, "ana", "ben"),
		tasteOf("a3", at, "ana"),
	}

	view := TasteViewOf(songs, time.Now())

	for _, award := range view.Awards {
		if award.Kind == AwardUpvoter {
			if !reflect.DeepEqual(award.UserIDs, []string{"ben"}) || award.Count != 2 {
				t.Fatalf("upvoter = %+v, want ben with two", award)
			}

			return
		}
	}

	t.Fatalf("awards = %+v, want an upvoter", view.Awards)
}

// anaAndBen is how strongly ana and ben are linked in a graph, 0 when not at all.
func anaAndBen(graph tasteGraph) float64 {
	return graph.adjacency["ana"]["ben"]
}

func TestALinkFadesWithAFifteenMinuteHalfLife(t *testing.T) {
	played := time.Unix(10_000, 0)
	songs := []TasteSong{tasteOf("one", played, "ana", "ben")}

	for _, tc := range []struct {
		after time.Duration
		want  float64
	}{
		{0, 1},
		{5 * time.Minute, 0.8},
		{10 * time.Minute, 0.65},
		{15 * time.Minute, 0.5},
	} {
		if got := anaAndBen(buildTasteGraph(songs, played.Add(tc.after))); got != tc.want {
			t.Errorf("after %v the link is %v, want %v", tc.after, got, tc.want)
		}
	}
}

func TestOneSharedUpvoteIsGoneFifteenMinutesAfterItsSongPlayed(t *testing.T) {
	played := time.Unix(10_000, 0)
	one := []TasteSong{tasteOf("one", played, "ana", "ben")}

	if graph := buildTasteGraph(one, played.Add(16*time.Minute)); len(graph.edges) != 0 {
		t.Fatalf("one shared song still links %+v after 16 minutes", graph.edges)
	}

	// Two songs a quarter of an hour apart hold longer.
	two := []TasteSong{one[0], tasteOf("two", played.Add(15*time.Minute), "ana", "ben")}
	if got := anaAndBen(buildTasteGraph(two, played.Add(30*time.Minute))); got == 0 {
		t.Fatal("two shared songs no longer link anyone 15 minutes after the second")
	}
}

func TestAWaitingRequestLinksAtFullStrength(t *testing.T) {
	queued := time.Unix(10_000, 0)
	song := tasteOf("waiting", queued, "ana", "ben")
	song.Waiting = true

	if got := anaAndBen(buildTasteGraph([]TasteSong{song}, queued.Add(2*time.Hour))); got != 1 {
		t.Fatalf("a request waiting two hours links at %v, want 1: its votes are live", got)
	}
}

func TestCrewsFollowTheFading(t *testing.T) {
	now := time.Unix(100_000, 0)
	songs := []TasteSong{
		// An hour ago: ana, ben and cleo were a crew.
		tasteOf("old1", now.Add(-time.Hour), "ana", "ben", "cleo"),
		tasteOf("old2", now.Add(-time.Hour), "ben", "cleo", "ana"),
		// Now: dan, eva and finn are.
		tasteOf("new1", now, "dan", "eva", "finn"),
		tasteOf("new2", now, "eva", "finn", "dan"),
	}

	want := [][]string{{"dan", "eva", "finn"}}
	if crews := findCrews(buildTasteGraph(songs, now)); !reflect.DeepEqual(crews, want) {
		t.Fatalf("crews = %v, want only the one voting together now", crews)
	}
}

func TestTheTwinsAreTheStrongestPairNowAndCountTheirSongs(t *testing.T) {
	now := time.Unix(100_000, 0)
	songs := []TasteSong{
		// ana and ben share three songs, but half an hour ago and more.
		tasteOf("a1", now.Add(-40*time.Minute), "ana", "ben"),
		tasteOf("a2", now.Add(-35*time.Minute), "ana", "ben"),
		tasteOf("a3", now.Add(-30*time.Minute), "ana", "ben"),
		// dan and eva share two, just now.
		tasteOf("b1", now.Add(-time.Minute), "dan", "eva"),
		tasteOf("b2", now, "dan", "eva"),
	}

	for _, award := range TasteViewOf(songs, now).Awards {
		if award.Kind == AwardTwins {
			if !reflect.DeepEqual(award.UserIDs, []string{"dan", "eva"}) || award.Count != 2 {
				t.Fatalf("twins = %+v, want dan and eva with their two songs", award)
			}

			return
		}
	}

	t.Fatal("no twins award")
}

func TestAnUnchangedMinuteRepublishesNothing(t *testing.T) {
	played := time.Unix(10_000, 0)
	songs := []TasteSong{tasteOf("one", played, "ana", "ben", "cleo")}

	// Within a twentieth of a song the map is the same, so publishTaste's
	// comparison holds it back instead of resending on every tick.
	first := buildTasteGraph(songs, played.Add(2*time.Second))
	again := buildTasteGraph(songs, played.Add(3*time.Second))
	if !reflect.DeepEqual(first.edges, again.edges) {
		t.Fatalf("a second later the links changed: %+v then %+v", first.edges, again.edges)
	}
}

func TestDownvotingTheirNextSongCutsALinkOfOneUpvote(t *testing.T) {
	now := time.Unix(100_000, 0)
	upvoted := tasteOf("first", now.Add(-5*time.Minute), "ana", "ben")
	next := tasteOf("next", now, "ana")
	next.Downvoters = []string{"ben"}
	next.Waiting = true

	if got := anaAndBen(buildTasteGraph([]TasteSong{upvoted, next}, now)); got != 0 {
		t.Fatalf("ben upvoted ana's song and voted her next one down, yet they are linked at %v", got)
	}
}

func TestOneDisagreementWeakensAStrongLinkWithoutCuttingIt(t *testing.T) {
	now := time.Unix(100_000, 0)
	against := tasteOf("next", now, "ana")
	against.Downvoters = []string{"ben"}

	shared := []TasteSong{
		tasteOf("a1", now, "ana", "ben"),
		tasteOf("a2", now, "ana", "ben"),
		tasteOf("a3", now, "ana", "ben"),
	}
	withDownvote := make([]TasteSong, 0, len(shared)+1)
	withDownvote = append(withDownvote, shared...)
	withDownvote = append(withDownvote, against)

	strong := anaAndBen(buildTasteGraph(shared, now))
	weakened := anaAndBen(buildTasteGraph(withDownvote, now))

	if weakened == 0 || weakened >= strong {
		t.Fatalf("three shared songs and one downvote: %v before, %v after; want weaker but still there", strong, weakened)
	}
}

func TestADownvoteNeverMakesALink(t *testing.T) {
	now := time.Unix(100_000, 0)
	song := tasteOf("one", now, "ana")
	song.Downvoters = []string{"ben"}

	if graph := buildTasteGraph([]TasteSong{song}, now); len(graph.edges) != 0 {
		t.Fatalf("a downvote linked %+v", graph.edges)
	}
}

// renamingNamer hands out names in turn and remembers what it was told to
// avoid; with fail set it refuses.
type renamingNamer struct {
	LLMProvider

	mu      sync.Mutex
	names   []string
	avoided [][]string
	fail    bool
	asked   int
}

func (n *renamingNamer) NameCrew(_ context.Context, _ []Track, avoid []string) (string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.asked++
	n.avoided = append(n.avoided, avoid)

	if n.fail {
		return "", errNamerRefused
	}

	name := n.names[0]
	n.names = n.names[1:]

	return name, nil
}

func (n *renamingNamer) timesAsked() int {
	n.mu.Lock()
	defer n.mu.Unlock()

	return n.asked
}

var errNamerRefused = errors.New("no name today")

// settleAndWait settles groups as of now and waits for any naming call to
// land, then returns the crews as they stand.
func settleAndWait(t *testing.T, d *Dispatcher, groups [][]string, songs []TasteSong, now time.Time) []TasteCrew {
	t.Helper()

	d.settleCrews(context.Background(), groups, songs, now)

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		d.taste.mu.Lock()
		busy := len(d.taste.naming) > 0
		crews := slices.Clone(d.taste.crews)
		d.taste.mu.Unlock()

		if !busy {
			return crews
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatal("a naming call never finished")

	return nil
}

func newNamingDispatcher(t *testing.T, names ...string) (*Dispatcher, *renamingNamer) {
	t.Helper()

	namer := &renamingNamer{names: names}
	d := newQueueTestDispatcher(t, &spotifyStub{})
	d.llm = namer

	return d, namer
}

func TestAYoungNameStaysWhateverTheCrewDoes(t *testing.T) {
	d, namer := newNamingDispatcher(t, "Alpha", "Beta")
	start := time.Now()

	settleAndWait(t, d, [][]string{{"a", "b", "c"}}, nil, start)
	settleAndWait(t, d, [][]string{{"a", "b", "c", "d"}}, nil, start.Add(3*time.Minute))
	crews := settleAndWait(t, d, [][]string{{"b", "c", "d", "e"}}, nil, start.Add(6*time.Minute))

	if namer.timesAsked() != 1 || crews[0].Name != "Alpha" {
		t.Fatalf("asked %d times, crew %+v: a name under ten minutes old must stay", namer.timesAsked(), crews[0])
	}
}

func TestACrewWhosePeopleMovedOnIsRenamed(t *testing.T) {
	d, namer := newNamingDispatcher(t, "Alpha", "Beta")
	start := time.Now()

	first := settleAndWait(t, d, [][]string{{"a", "b", "c"}}, nil, start)
	settleAndWait(t, d, [][]string{{"a", "b", "c", "d"}}, nil, start.Add(3*time.Minute))
	// Each step kept the crew (half its members overlap the last), but only
	// two of the five are still the ones it was named for.
	crews := settleAndWait(t, d, [][]string{{"b", "c", "d", "e"}}, nil, start.Add(11*time.Minute))

	if crews[0].ID != first[0].ID {
		t.Fatalf("the crew changed identity: %s then %s", first[0].ID, crews[0].ID)
	}

	if crews[0].Name != "Beta" {
		t.Fatalf("crew %+v, want it renamed", crews[0])
	}

	if !slices.Contains(namer.avoided[1], "Alpha") {
		t.Fatalf("the rename was not told to avoid the old name: %v", namer.avoided[1])
	}
}

func TestACrewWhoseMusicMovedOnIsRenamed(t *testing.T) {
	d, _ := newNamingDispatcher(t, "Alpha", "Beta")
	start := time.Now()
	members := []string{"a", "b", "c"}

	before := []TasteSong{tasteOf("old1", start, "a", "b", "c"), tasteOf("old2", start, "a", "b")}
	settleAndWait(t, d, [][]string{members}, before, start)

	later := start.Add(11 * time.Minute)
	after := []TasteSong{tasteOf("new1", later, "a", "b", "c"), tasteOf("new2", later, "b", "c")}
	crews := settleAndWait(t, d, [][]string{members}, after, later)

	if crews[0].Name != "Beta" {
		t.Fatalf("crew %+v, want a new name for the same people sharing other songs", crews[0])
	}
}

func TestAnOldNameIsRenewedEvenIfNothingChanged(t *testing.T) {
	d, _ := newNamingDispatcher(t, "Alpha", "Beta")
	start := time.Now()
	group := [][]string{{"a", "b", "c"}}

	settleAndWait(t, d, group, nil, start)

	if crews := settleAndWait(t, d, group, nil, start.Add(20*time.Minute)); crews[0].Name != "Alpha" {
		t.Fatalf("renamed at 20 minutes with nothing changed: %+v", crews[0])
	}

	if crews := settleAndWait(t, d, group, nil, start.Add(31*time.Minute)); crews[0].Name != "Beta" {
		t.Fatalf("crew %+v, want its half-hour-old name renewed", crews[0])
	}
}

func TestAFailedRenameKeepsTheOldNameAndWaitsToTryAgain(t *testing.T) {
	d, namer := newNamingDispatcher(t, "Alpha")
	start := time.Now()
	group := [][]string{{"a", "b", "c"}}

	settleAndWait(t, d, group, nil, start)

	namer.mu.Lock()
	namer.fail = true
	namer.mu.Unlock()

	if crews := settleAndWait(t, d, group, nil, start.Add(31*time.Minute)); crews[0].Name != "Alpha" {
		t.Fatalf("a failed rename lost the name: %+v", crews[0])
	}

	settleAndWait(t, d, group, nil, start.Add(32*time.Minute))

	if got := namer.timesAsked(); got != 2 {
		t.Fatalf("asked %d times, want no second try within %v", got, crewNameRetry)
	}
}

func TestARenameAvoidsTheOtherCrewsNamesAndItsFormerOnes(t *testing.T) {
	d, namer := newNamingDispatcher(t, "N1", "N2", "N3", "N4", "N5", "N6")
	start := time.Now()
	groups := [][]string{{"a", "b", "c"}, {"x", "y", "z"}}

	// Both crews are named, then both renamed at half an hour, then again.
	first := settleAndWait(t, d, groups, nil, start)
	second := settleAndWait(t, d, groups, nil, start.Add(31*time.Minute))
	third := settleAndWait(t, d, groups, nil, start.Add(62*time.Minute))

	// The third round's call for the first crew must have avoided both names
	// on the wall then and the first crew's former name.
	want := []string{second[0].Name, second[1].Name, first[0].Name}

	for _, avoided := range namer.avoided[4:] {
		if slices.Contains(avoided, first[0].Name) {
			for _, name := range want {
				if !slices.Contains(avoided, name) {
					t.Fatalf("the first crew's rename avoided %v, want %v among them", avoided, want)
				}
			}

			if third[0].Name == first[0].Name || third[0].Name == second[0].Name {
				t.Fatalf("the first crew got an old name back: %s", third[0].Name)
			}

			return
		}
	}

	t.Fatalf("no third-round call avoided the first crew's former name: %v", namer.avoided)
}

func TestADissolvedCrewIsForgotten(t *testing.T) {
	d, _ := newNamingDispatcher(t, "Alpha")
	start := time.Now()

	settleAndWait(t, d, [][]string{{"a", "b", "c"}}, nil, start)
	settleAndWait(t, d, nil, nil, start.Add(time.Minute))

	d.taste.mu.Lock()
	defer d.taste.mu.Unlock()

	if len(d.taste.named) != 0 || len(d.taste.tried) != 0 {
		t.Fatalf("named %v, tried %v: a crew that dissolved is still remembered", d.taste.named, d.taste.tried)
	}
}
