package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/chat/chattest"
)

// memoryExclusionStore keeps what is saved, and what to load.
type memoryExclusionStore struct {
	saved []Exclusions
	load  Exclusions
}

func (m *memoryExclusionStore) LoadExclusions(_ context.Context) (Exclusions, error) {
	return m.load, nil
}

func (m *memoryExclusionStore) SaveExclusions(_ context.Context, e Exclusions) error {
	m.saved = append(m.saved, e)
	return nil
}

// styleAI answers the two style questions; every other question panics
// through the embedded nil interface, so an unexpected call fails loudly.
type styleAI struct {
	LLMProvider

	matches map[string]string // track ID -> avoided style
	named   string
	asked   []string
	// toldGenres and toldKnown are what the style was last named from.
	toldGenres []string
	toldKnown  []string
}

func (s *styleAI) MatchesAvoidedStyle(_ context.Context, track *Track, _ []string) (string, error) {
	s.asked = append(s.asked, track.ID)
	return s.matches[track.ID], nil
}

func (s *styleAI) NameTrackStyle(_ context.Context, _ *Track, genres, known []string) (string, error) {
	s.toldGenres, s.toldKnown = genres, known
	if s.named == "" {
		return "", errors.New("no idea")
	}

	return s.named, nil
}

func sinatra() *Track {
	return &Track{
		ID: "letitsnow", Title: "Let It Snow!", Artist: "Frank Sinatra",
		Artists: []ArtistRef{{ID: "sinatra", Name: "Frank Sinatra"}},
	}
}

func TestStylesAreCleanedOnceEachAndCapped(t *testing.T) {
	ctx := context.Background()
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})

	for _, style := range []string{"  big   band ", "Big Band", "crooners"} {
		if err := dispatcher.AvoidStyle(ctx, style); err != nil {
			t.Fatalf("AvoidStyle(%q): %v", style, err)
		}
	}

	if got := dispatcher.Exclusions().Styles; !slices.Equal(got, []string{"big band", "crooners"}) {
		t.Fatalf("styles = %q, want each once, cleaned", got)
	}

	if err := dispatcher.ForgetStyle(ctx, "BIG BAND"); err != nil || dispatcher.Exclusions().hasStyle("big band") {
		t.Errorf("ForgetStyle did not take it off regardless of case (%v)", err)
	}
}

func TestAStyleTooLongOrOneTooManyIsRefused(t *testing.T) {
	ctx := context.Background()
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})

	for _, bad := range []string{"", "   ", strings.Repeat("x", MaxStyleRunes+1)} {
		if err := dispatcher.AvoidStyle(ctx, bad); !errors.Is(err, ErrInvalidExclusion) {
			t.Errorf("AvoidStyle(%q) = %v, want ErrInvalidExclusion", bad, err)
		}
	}

	for i := len(dispatcher.Exclusions().Styles); i < MaxAvoidStyles; i++ {
		if err := dispatcher.AvoidStyle(ctx, "style "+string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}

	if err := dispatcher.AvoidStyle(ctx, "one too many"); !errors.Is(err, ErrInvalidExclusion) {
		t.Errorf("a full list took another style: %v", err)
	}
}

func TestArtistsAreBlockedByIDOrByName(t *testing.T) {
	e := Exclusions{Artists: []ArtistRef{{ID: "sinatra", Name: "Frank Sinatra"}, {Name: "Dean Martin"}}}

	if artist, blocked := e.Blocks(sinatra()); !blocked || artist.ID != "sinatra" {
		t.Error("not blocked by ID")
	}

	// A track restored from the database only has the joined names.
	restored := &Track{ID: "x", Artist: "Bing Crosby, Frank Sinatra"}
	if _, blocked := e.Blocks(restored); !blocked {
		t.Error("not blocked by name")
	}

	if _, blocked := e.Blocks(&Track{ID: "y", Artist: "dean martin"}); !blocked {
		t.Error("an artist without an ID is not matched by name regardless of case")
	}

	// Another artist who happens to share the name, but not the ID, is not him.
	other := &Track{ID: "z", Artist: "Frank Sinatra", Artists: []ArtistRef{{ID: "impostor", Name: "Frank Sinatra"}}}
	if _, blocked := e.Blocks(other); blocked {
		t.Error("blocked by name although both have IDs")
	}
}

func TestExclusionsAreSavedToldAndTakenBack(t *testing.T) {
	ctx := context.Background()
	store := &memoryExclusionStore{load: Exclusions{Styles: []string{"eurodance"}}}
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dispatcher.SetExclusionStore(ctx, store)

	var heard []Exclusions
	dispatcher.SetExclusionsObserver(func(e Exclusions) { heard = append(heard, e) })

	if err := dispatcher.AvoidStyle(ctx, "big band"); err != nil {
		t.Fatal(err)
	}

	want := []string{"eurodance", "big band"}
	if len(store.saved) != 1 || !slices.Equal(store.saved[0].Styles, want) {
		t.Fatalf("saved %+v, want %q", store.saved, want)
	}

	if len(heard) != 2 || len(heard[0].Styles) != 1 || !slices.Equal(heard[1].Styles, want) {
		t.Fatalf("observer heard %+v, want the restored list, then the change", heard)
	}

	// Nothing to do is not a change.
	if err := dispatcher.AvoidStyle(ctx, "Big Band"); err != nil || len(store.saved) != 1 || len(heard) != 2 {
		t.Errorf("a style already on the list was saved or told again")
	}
}

func TestClearAllEmptiesTheListsButKeepsTheMood(t *testing.T) {
	ctx := context.Background()
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dispatcher.config = &Config{App: AppConfig{Mood: MoodChristmas, FloodLimitPerMinute: 6}}

	if err := dispatcher.AvoidStyle(ctx, "big band"); err != nil {
		t.Fatal(err)
	}

	if err := dispatcher.ClearExclusions(ctx); err != nil {
		t.Fatal(err)
	}

	if !dispatcher.Exclusions().Empty() {
		t.Errorf("exclusions = %+v, want none", dispatcher.Exclusions())
	}

	if dispatcher.Settings().Mood != MoodChristmas {
		t.Errorf("mood = %q, want it kept", dispatcher.Settings().Mood)
	}
}

func TestNotThisKindOfMusicBlocksNamesAnnouncesAndSkips(t *testing.T) {
	ctx := context.Background()
	spotify := &spotifyStub{currentTrack: sinatra(), playlist: playlistOf("next"), artistGenres: []string{"easy listening", "vocal jazz"}}
	dispatcher := newQueueTestDispatcher(t, spotify)
	ai := &styleAI{named: "Big Band Swing"}
	dispatcher.llm = ai
	dispatcher.exclusions.current = Exclusions{Styles: []string{"eurodance"}}
	frontend := chattest.NewFake()
	frontend.Room = "room"
	dispatcher.frontend = frontend

	if err := dispatcher.NotThisMusic(ctx, "letitsnow"); err != nil {
		t.Fatalf("NotThisMusic: %v", err)
	}

	got := dispatcher.Exclusions()
	if len(got.Artists) != 1 || got.Artists[0].ID != "sinatra" {
		t.Errorf("blocked %+v, want Sinatra", got.Artists)
	}

	if !slices.Equal(got.Styles, []string{"eurodance", "big band swing"}) {
		t.Errorf("styles %q, want the named style added, lowercase", got.Styles)
	}

	// Named from Spotify's genres for the artist, knowing the list.
	if !slices.Equal(ai.toldGenres, []string{"easy listening", "vocal jazz"}) || !slices.Equal(ai.toldKnown, []string{"eurodance"}) {
		t.Errorf("named from genres %q and known styles %q", ai.toldGenres, ai.toldKnown)
	}

	sent := frontend.Sent()
	if len(sent) != 1 || !slices.Contains(sent[0].Message.Keys(), "bot.not_this_music_style") {
		t.Fatalf("sent %+v, want one announcement with the style", sent)
	}

	if spotify.skips != 1 {
		t.Errorf("skipped %d times, want once", spotify.skips)
	}
}

func TestNotThisKindOfMusicForASongThatChangedDoesNothing(t *testing.T) {
	spotify := &spotifyStub{currentTrack: sinatra()}
	dispatcher := newQueueTestDispatcher(t, spotify)

	if err := dispatcher.NotThisMusic(context.Background(), "the-song-before"); !errors.Is(err, ErrSongChanged) {
		t.Fatalf("err = %v, want ErrSongChanged", err)
	}

	if !dispatcher.Exclusions().Empty() || spotify.skips != 0 {
		t.Error("a press for another song blocked or skipped something")
	}

	spotify.currentTrack = nil
	if err := dispatcher.NotThisMusic(context.Background(), "letitsnow"); !errors.Is(err, ErrSongChanged) {
		t.Errorf("with nothing playing and nothing queued err = %v, want ErrSongChanged", err)
	}
}

func TestNotThisKindOfMusicTakesAWaitingSongOut(t *testing.T) {
	ctx := context.Background()
	spotify := &spotifyStub{currentTrack: track("now", 3), tracks: map[string]*Track{"letitsnow": sinatra()}}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.dedup = newDedupRecorder()
	dispatcher.pending.add(sinatra(), "ana", "u_ana")
	dispatcher.pending.add(track("fine", 3), "ben", "u_ben")

	if err := dispatcher.NotThisMusic(ctx, "letitsnow"); err != nil {
		t.Fatalf("NotThisMusic: %v", err)
	}

	if _, waiting := dispatcher.pending.entryIDForTrack("letitsnow"); waiting {
		t.Error("the song is still waiting")
	}

	if _, waiting := dispatcher.pending.entryIDForTrack("fine"); !waiting {
		t.Error("another song was taken out too")
	}

	if got := dispatcher.Exclusions().Artists; len(got) != 1 || got[0].ID != "sinatra" {
		t.Errorf("blocked %+v, want Sinatra by ID", got)
	}

	if spotify.skips != 0 {
		t.Error("the playing song was skipped for a waiting one")
	}
}

func TestNotThisKindOfMusicSkipsASongWithSpotifyWhenItStarts(t *testing.T) {
	ctx := context.Background()
	spotify := &spotifyStub{currentTrack: track("now", 3), tracks: map[string]*Track{"letitsnow": sinatra()}}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.addToShadowQueue(sinatra(), sourceAutodj, "now")

	if err := dispatcher.NotThisMusic(ctx, "letitsnow"); err != nil {
		t.Fatalf("NotThisMusic: %v", err)
	}

	if spotify.skips != 0 {
		t.Fatal("skipped before the song started")
	}

	// Something else starting changes nothing; the song itself is skipped once.
	dispatcher.skipIfUnwanted(ctx, "now")
	dispatcher.skipIfUnwanted(ctx, "letitsnow")
	dispatcher.skipIfUnwanted(ctx, "letitsnow")

	waitUntil(t, func() bool {
		dispatcher.skipMutex.Lock()
		defer dispatcher.skipMutex.Unlock()

		return spotify.skips == 1
	})
}

func TestASongByABlockedArtistNobodyAskedForIsNeverQueued(t *testing.T) {
	ctx := context.Background()
	spotify := &spotifyStub{}
	dispatcher := newQueueTestDispatcher(t, spotify)
	dispatcher.exclusions.current = Exclusions{Artists: []ArtistRef{{ID: "sinatra", Name: "Frank Sinatra"}}}

	for _, source := range []string{sourceAutodj, sourceWalk, sourceSpotify} {
		err := dispatcher.queueToSpotifyLocked(ctx, sinatra(), source)
		if !errors.Is(err, ErrExcluded) || !errors.Is(err, ErrUnplayable) {
			t.Errorf("%s: err = %v, want ErrExcluded (and unplayable)", source, err)
		}
	}

	if len(spotify.queued) != 0 {
		t.Fatalf("queued %v, want nothing", spotify.queued)
	}

	// A guest asked, and the room let it in: it plays.
	if err := dispatcher.queueToSpotifyLocked(ctx, sinatra(), sourceRequest); err != nil {
		t.Fatalf("a request was kept out: %v", err)
	}
}

func TestTheAIDJIsSteeredAwayFromWhatTheRoomAvoids(t *testing.T) {
	dispatcher, spotify, _ := newClearTestDispatcher(t)
	dispatcher.exclusions.current = Exclusions{Styles: []string{"crooners"}}

	if err := dispatcher.ClearPlaylist(context.Background()); err != nil {
		t.Fatal(err)
	}

	if len(spotify.recommendSteers) != 1 || !slices.Equal(spotify.recommendSteers[0].Exclusions.Styles, []string{"crooners"}) {
		t.Fatalf("steered by %+v, want the avoid list", spotify.recommendSteers)
	}
}

func TestAGuestsRequestByABlockedArtistIsRefused(t *testing.T) {
	ctx := context.Background()
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	dedup := newDedupRecorder()
	dispatcher.dedup = dedup
	frontend := chattest.NewFake()
	dispatcher.frontend = frontend
	dispatcher.exclusions.current = Exclusions{Artists: []ArtistRef{{ID: "sinatra", Name: "Frank Sinatra"}}}

	dedup.Add("letitsnow")
	msgCtx := &MessageContext{Candidates: []Track{*sinatra()}}
	request := &chat.Message{ID: "m1", ChatID: "room", SenderID: "ana", Text: "let it snow"}

	if !dispatcher.refuseBlocked(ctx, msgCtx, request, "letitsnow") {
		t.Fatal("the request was not refused")
	}

	if dedup.Has("letitsnow") {
		t.Error("the claim on the song was not given back")
	}

	sent := frontend.Sent()
	if len(sent) != 1 || !slices.Contains(sent[0].Message.Keys(), "bot.request_blocked_artist") {
		t.Errorf("told %+v, want the blocked-artist reply", sent)
	}

	if dispatcher.refuseBlocked(ctx, &MessageContext{Candidates: []Track{*track("fine", 3)}}, request, "fine") {
		t.Error("a song by somebody else was refused")
	}
}

func TestAGuestsRequestInAnAvoidedStyleNeedsApproval(t *testing.T) {
	ctx := context.Background()
	dispatcher := newQueueTestDispatcher(t, &spotifyStub{})
	ai := &styleAI{matches: map[string]string{"letitsnow": "crooners"}}
	dispatcher.llm = ai
	msgCtx := &MessageContext{Candidates: []Track{*sinatra(), *track("fine", 3)}}

	if got := dispatcher.avoidedStyleOf(ctx, msgCtx, "letitsnow"); got != "" {
		t.Errorf("with nothing avoided got %q and asked %v", got, ai.asked)
	}

	dispatcher.exclusions.current = Exclusions{Styles: []string{"crooners"}}

	if got := dispatcher.avoidedStyleOf(ctx, msgCtx, "letitsnow"); got != "crooners" {
		t.Errorf("style = %q, want crooners", got)
	}

	if got := dispatcher.avoidedStyleOf(ctx, msgCtx, "fine"); got != "" {
		t.Errorf("a song in no avoided style got %q", got)
	}
}

// waitUntil waits for something a goroutine does, failing after a while.
func waitUntil(t *testing.T, done func() bool) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}

		time.Sleep(5 * time.Millisecond)
	}
}

// TestVariousArtistsIsNeverBlocked: Spotify's placeholder on compilations is
// no artist, and blocking it would block every compilation.
func TestVariousArtistsIsNeverBlocked(t *testing.T) {
	ctx := context.Background()
	compilation := &Track{
		ID: "61NcooPUwSPSwSyzF8UfYv", Title: "Jingle Bells", Artist: "Various Artists",
		Artists: []ArtistRef{{ID: variousArtistsID, Name: "Various Artists"}},
	}
	spotify := &spotifyStub{currentTrack: compilation}
	dispatcher := newQueueTestDispatcher(t, spotify)

	if err := dispatcher.NotThisMusic(ctx, compilation.ID); err != nil {
		t.Fatal(err)
	}

	if got := dispatcher.Exclusions().Artists; len(got) != 0 {
		t.Errorf("blocked %+v, want nobody", got)
	}

	// One blocked by an older build matches nothing, by ID or by name.
	e := Exclusions{Artists: []ArtistRef{{ID: variousArtistsID, Name: "Various Artists"}, {Name: "various artists"}}}
	if _, blocked := e.Blocks(compilation); blocked {
		t.Error("a compilation is blocked by its placeholder artist")
	}

	if _, blocked := e.Blocks(&Track{ID: "x", Artist: "Various Artists"}); blocked {
		t.Error("a compilation without IDs is blocked by name")
	}
}
