//go:build screenshots

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"djalgorhythm/internal/chat"
	"djalgorhythm/internal/chat/webchat"
	"djalgorhythm/internal/core"
	"djalgorhythm/internal/i18n"
	"djalgorhythm/internal/lyrics"
	"djalgorhythm/internal/playback"
)

// playingID is the made-up song on the turntable.
const playingID = "midnight-static"

// chatterLine is what someone says that is not a request.
const chatterLine = "anyone want a drink? 🍹"

// party is the staged evening: its tracks, its lyrics, where the song is,
// and the message IDs the guests need to react to.
type party struct {
	covers  string
	started time.Time
	// newLinks makes a new link appear in the taste map every little while,
	// for a room that is staged to look around in (the dev room), not
	// photographed: the screenshots must come out the same every time.
	newLinks bool
	// crowdSize is how many made-up guests join besides the named ones
	// (-guests), for measuring the big screen with a big party.
	crowdSize int
	// quiz stages a song quiz round (-quiz guessing or revealed).
	quiz string

	mu  sync.Mutex
	ids map[string]string // message text, or "reply:<title>", to its ID
	// crowd is the crowd's songs, once its guests are in (crowd.go).
	crowd []crowdSong
}

func newParty(covers string) *party {
	return &party{covers: covers, started: time.Now(), ids: map[string]string{}}
}

func (p *party) track(n int, id, artist, title, album string, year int, length time.Duration) core.Track {
	return core.Track{
		ID: id, Artist: artist, Title: title, Album: album, Year: year, Duration: length,
		URL:        "https://open.spotify.com/track/" + id,
		ArtworkURL: fmt.Sprintf("%s/cover/%d.png", p.covers, n),
	}
}

// Position is 74 seconds into the playing song when the party starts, and
// counts on from there: the big screen is mid-chorus when it is photographed.
func (p *party) Position(context.Context) (playback.State, error) {
	return playback.State{
		TrackID:  playingID,
		Position: 74*time.Second + time.Since(p.started),
		Playing:  true,
	}, nil
}

// Find knows the lyrics of exactly one song, which nobody else has written.
func (p *party) Find(_ context.Context, query lyrics.Query) (*lyrics.Lyrics, error) {
	if query.Title != "Midnight Static" {
		return nil, nil
	}

	verses := []string{
		"City lights are humming low", "Every window's got a glow",
		"We're the static on the radio", "Turn it up and let it go",
		"Midnight, midnight static", "Dancing through the frequencies",
		"Nobody's going home tonight", "Hold the signal, hold it tight",
	}

	const lineEvery = 4 * time.Second

	var lines []lyrics.Line
	for at := time.Duration(0); at < 4*time.Minute; at += lineEvery {
		lines = append(lines, lyrics.Line{At: at, Text: verses[int(at/lineEvery)%len(verses)]})
	}

	return &lyrics.Lyrics{Lines: lines}, nil
}

func (p *party) remember(key, id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ids[key] = id
}

func (p *party) idOf(key string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ids[key]
}

// bot answers the room the way the dispatcher would, from the real catalog,
// for the handful of requests this party makes.
func (p *party) bot(ctx context.Context, frontend *webchat.Frontend) func(*chat.Message) {
	added := map[string]core.Track{
		"https://open.spotify.com/track/0ofHAoxe9vBkTCp2UQIavz": p.track(2, "dreams", "Fleetwood Mac", "Dreams", "Rumours", 1977, 257*time.Second),
		"mets du Stromae":                     p.track(3, "alors", "Stromae", "Alors on danse", "Cheese", 2010, 207*time.Second),
		"something to dance to, robyn maybe?": p.track(4, "dancing", "Robyn", "Dancing On My Own", "Body Talk", 2010, 287*time.Second),
	}
	found := p.track(5, "shakeitoff", "Taylor Swift", "Shake It Off", "1989", 2014, 219*time.Second)

	return func(msg *chat.Message) {
		p.remember(msg.Text, msg.ID)

		if track, ok := added[msg.Text]; ok {
			text := i18n.T("success.track_added", track.Artist, track.Title, track.URL)
			// The cover first, as the dispatcher does, so the reply shows it.
			frontend.AnnounceArtwork(track.ID, track.ArtworkURL)
			id, _ := frontend.SendText(ctx, msg.ChatID, msg.ID, text)
			p.remember("reply:"+track.Title, id)
		}

		// Chat, not a request: the bot sets it aside, as the dispatcher does.
		if msg.Text == chatterLine {
			_ = frontend.React(ctx, msg.ChatID, msg.ID, "🙈")
			_ = frontend.MarkIgnored(ctx, msg.ChatID, msg.ID)
		}

		if strings.HasPrefix(msg.Text, "something upbeat by taylor swift") {
			prompt := i18n.T("prompt.enhanced_approval", found.Artist, found.Title,
				i18n.T("format.album", found.Album), i18n.T("format.year", found.Year), found.URL,
				"bright, bouncy pop")
			frontend.AnnounceArtwork(found.ID, found.ArtworkURL)
			go func() { _, _ = frontend.AwaitApproval(ctx, msg, prompt, 600) }()
		}
	}
}

// pinnedLine is the announcement an admin pins for the whole room.
const pinnedLine = "🎂 cake in the kitchen at midnight, don't miss it!"

// stage fills the room: now playing, the queue, guests talking and reacting,
// and one announcement pinned.
func (p *party) stage(ctx context.Context, frontend *webchat.Frontend, guestLink, adminLink string) error {
	frontend.SetSpotifyLogin("")
	frontend.UpdateNowPlaying(&core.NowPlaying{
		TrackID: playingID, Title: "Midnight Static", Artist: "Neon Harbor", Album: "Afterglow City",
		ArtworkURL: p.covers + "/cover/1.png", Duration: 228 * time.Second, RequestedBy: "Lena",
	})
	frontend.UpdateQueue(p.queue())
	// The admins' Settings and Mood panels read these; without them they wait.
	frontend.UpdateSettings(core.RoomSettings{
		FloodLimitPerMinute: core.DefaultFloodLimitPerMinute, ScreenLanguages: i18n.GetSupportedLanguages(),
		Mood: core.DefaultMood, Lyrics: true, PrivateMessages: true, SocialPlaylist: true,
	})
	frontend.UpdateExclusions(core.Exclusions{
		Styles:  []string{"big band", "crooner standards"},
		Artists: []core.ArtistRef{{ID: "demo-artist", Name: "The Velvet Crooners"}},
	})
	go p.stageTaste(ctx, frontend)

	_, _ = frontend.SendText(ctx, webchat.RoomID, "", i18n.T("bot.startup", "https://open.spotify.com/playlist/demo"))

	guests := map[string]*guest{}
	// Four who talk, four who only vote, so the big screen has a crowd.
	for _, name := range []string{"Lena", "Jonas", "Mia", "Noah", "Elif", "Tom", "Zoe", "Luca"} {
		g, err := join(ctx, guestLink, name, p)
		if err != nil {
			return err
		}
		guests[name] = g
	}
	stageProfiles(ctx, guests)

	if p.crowdSize > 0 {
		if err := p.stageCrowd(ctx, guestLink, p.crowdSize); err != nil {
			return err
		}
	}

	script := []struct{ who, text string }{
		{"Lena", pinnedLine},
		{"Lena", "who's ready?? 🎉"},
		{"Jonas", "https://open.spotify.com/track/0ofHAoxe9vBkTCp2UQIavz"},
		{"Mia", "mets du Stromae"},
		{"Noah", "something to dance to, robyn maybe?"},
		{"Jonas", chatterLine},
		{"Lena", "this song is SO good 😍"},
	}
	for _, line := range script {
		guests[line.who].do(ctx, map[string]any{"type": "send", "text": line.text})
		time.Sleep(300 * time.Millisecond)
	}

	reactions := []struct{ who, key, emoji string }{
		{"Mia", "who's ready?? 🎉", "🎉"}, {"Noah", "who's ready?? 🎉", "🎉"},
		{"Lena", "reply:Dreams", "🔥"}, {"Mia", "reply:Dreams", "🔥"}, {"Noah", "reply:Dreams", "❤️"},
		{"Lena", "reply:Alors on danse", "💃"}, {"Jonas", "reply:Alors on danse", "💃"},
		{"Jonas", "this song is SO good 😍", "🙌"},
	}
	for _, r := range reactions {
		if id := p.idOf(r.key); id != "" {
			guests[r.who].do(ctx, map[string]any{"type": "react", "messageId": id, "emoji": r.emoji})
		}
	}

	if id := p.idOf(pinnedLine); id != "" {
		if err := pinAsAdmin(ctx, adminLink, id); err != nil {
			return fmt.Errorf("pinning the announcement: %w", err)
		}
	}

	time.Sleep(time.Second)

	p.stageQuiz(frontend)

	return nil
}

// stageQuiz shows a song quiz round, for looking at the big screen and the
// phone during one: hidden while guessed, or revealed with Lena as winner.
func (p *party) stageQuiz(frontend *webchat.Frontend) {
	if p.quiz == "" {
		return
	}

	frontend.UpdateSettings(core.RoomSettings{
		FloodLimitPerMinute: core.DefaultFloodLimitPerMinute, ScreenLanguages: i18n.GetSupportedLanguages(),
		Mood: core.DefaultMood, Lyrics: true, PrivateMessages: true, SocialPlaylist: true, SongQuiz: true,
	})
	frontend.UpdateQueue(&core.QueueView{})

	state := &core.QuizState{
		On: true, Round: 3, HiddenID: playingID,
		Scores: []core.QuizScore{{UserID: "lena", Name: "Lena", Points: 5}, {UserID: "noah", Name: "Noah", Points: 3}},
	}
	if p.quiz == core.QuizGuessing {
		state.Phase, state.MaskedID = core.QuizGuessing, "quiz-3"
		state.GuessEndsAt = time.Now().Add(72 * time.Second)
		frontend.UpdateQuiz(state)
		frontend.UpdateNowPlaying(&core.NowPlaying{TrackID: "quiz-3", Duration: 228 * time.Second})

		return
	}

	state.Phase, state.Year, state.WinnerID, state.WinnerName = core.QuizRevealed, 2024, "lena", "Lena"
	state.SkipAt = time.Now().Add(20 * time.Second)
	frontend.UpdateQuiz(state)
}

func (p *party) queue() *core.QueueView {
	now := time.Now()
	entry := func(seq int64, t core.Track, by string, score int) core.PendingEntry {
		return core.PendingEntry{ID: t.ID, Track: t, RequestedBy: by, Score: score, Sequence: seq,
			Votes: map[string]int{}, QueuedAt: now}
	}

	return &core.QueueView{
		Committed: []core.CommittedEntry{{
			Track:       p.track(6, "onemoretime", "Daft Punk", "One More Time", "Discovery", 2000, 320*time.Second),
			RequestedBy: "Lena", PlaysIn: 154 * time.Second,
		}},
		Pending: []core.PendingEntry{
			entry(1, p.track(2, "dreams", "Fleetwood Mac", "Dreams", "Rumours", 1977, 257*time.Second), "Jonas", 3),
			entry(2, p.track(3, "alors", "Stromae", "Alors on danse", "Cheese", 2010, 207*time.Second), "Mia", 2),
			entry(3, p.track(4, "dancing", "Robyn", "Dancing On My Own", "Body Talk", 2010, 287*time.Second), "Noah", 1),
			entry(4, p.track(7, "wanna", "Arctic Monkeys", "Do I Wanna Know?", "AM", 2013, 272*time.Second), "Sam", 0),
		},
		PendingStartsIn: 474 * time.Second,
	}
}

// guest is one phone in the room: a WebSocket with a session cookie.
type guest struct {
	conn *websocket.Conn
}

func join(ctx context.Context, guestLink, name string, p *party) (*guest, error) {
	conn, err := dialRoom(ctx, guestLink, "")
	if err != nil {
		return nil, err
	}

	g := &guest{conn: conn}
	go g.listen(ctx, p)
	g.do(ctx, map[string]any{"type": "setName", "name": name})
	g.do(ctx, map[string]any{"type": "setLang", "lang": "en"})

	return g, nil
}

// dialRoom joins through an invite link and opens the chat's socket with the
// session it gave; query is added to the socket's URL.
func dialRoom(ctx context.Context, inviteLink, query string) (*websocket.Conn, error) {
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp, err := client.Get(inviteLink)
	if err != nil {
		return nil, err
	}
	_ = resp.Body.Close()

	link, _ := url.Parse(inviteLink)
	header := http.Header{}
	for _, c := range jar.Cookies(link) {
		header.Add("Cookie", c.String())
	}

	conn, _, err := websocket.Dial(ctx, "ws://"+link.Host+"/chat/ws"+query, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(-1)

	return conn, nil
}

// pinAsAdmin pins a message the way an admin does, from a big screen's
// connection, which stays out of who is here.
func pinAsAdmin(ctx context.Context, adminLink, messageID string) error {
	conn, err := dialRoom(ctx, adminLink, "?screen=1")
	if err != nil {
		return err
	}

	g := &guest{conn: conn}
	g.do(ctx, map[string]any{"type": "pinMessage", "messageId": messageID})
	// Long enough for the pin to land before the socket closes.
	time.Sleep(300 * time.Millisecond)

	return conn.Close(websocket.StatusNormalClosure, "")
}

func (g *guest) do(ctx context.Context, action map[string]any) {
	data, _ := json.Marshal(action)
	_ = g.conn.Write(ctx, websocket.MessageText, data)
}

// listen learns message IDs, so the guests can react to what others said.
func (g *guest) listen(ctx context.Context, p *party) {
	for {
		_, data, err := g.conn.Read(ctx)
		if err != nil {
			return
		}

		var event struct {
			Type    string `json:"type"`
			Message *struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			} `json:"message"`
			Presence []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"presence"`
		}
		if json.Unmarshal(data, &event) != nil {
			continue
		}
		if event.Message != nil {
			p.remember(event.Message.Text, event.Message.ID)
		}
		for _, user := range event.Presence {
			p.remember("user:"+user.Name, user.ID)
		}
	}
}

// tasteNames are the stub AI's names for the staged crews, by a member.
var tasteNames = map[string]string{"Lena": "Disco Revival", "Jonas": "Indie Heartbreak"}

// stageTaste publishes the evening's taste map once Sam and Ana, who join
// from the browsers, are in the room: the map links people by user ID, and
// theirs only exist once they have joined.
func (p *party) stageTaste(ctx context.Context, frontend *webchat.Frontend) {
	for p.idOf("user:Sam") == "" || p.idOf("user:Ana") == "" {
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}

	// The last few minutes: links fade within a quarter of an hour of their
	// song playing, so an evening staged an hour back would show no links.
	at := time.Now().Add(-8 * time.Minute)
	// cover is the number of the generated cover a song wears in the queue.
	tasteOf := func(cover int, id, title, artist string, supporters ...string) core.TasteSong {
		ids := make([]string, len(supporters))
		for i, name := range supporters {
			ids[i] = p.idOf("user:" + name)
		}
		at = at.Add(time.Minute)

		return core.TasteSong{
			TrackID: id, Title: title, Artist: artist, RequesterID: ids[0], Supporters: ids, At: at,
			ArtworkURL: fmt.Sprintf("%s/cover/%d.png", p.covers, cover),
		}
	}
	downvotedBy := func(song core.TasteSong, names ...string) core.TasteSong {
		for _, name := range names {
			song.Downvoters = append(song.Downvoters, p.idOf("user:"+name))
		}

		return song
	}

	// Requester first, then who upvoted.
	songs := []core.TasteSong{
		tasteOf(6, "onemoretime", "One More Time", "Daft Punk", "Lena", "Mia", "Zoe", "Sam"),
		tasteOf(3, "alors", "Alors on danse", "Stromae", "Mia", "Lena", "Zoe", "Ana"),
		// Tom is not one for the soft stuff: the top downvoter's badge.
		downvotedBy(tasteOf(2, "dreams", "Dreams", "Fleetwood Mac", "Jonas", "Ana", "Noah", "Elif"), "Tom"),
		downvotedBy(tasteOf(4, "dancing", "Dancing On My Own", "Robyn", "Noah", "Jonas", "Elif", "Ana"), "Tom", "Luca"),
		tasteOf(7, "wanna", "Do I Wanna Know?", "Arctic Monkeys", "Sam", "Tom", "Luca"),
		// Tom and Luca share more with each other than with Sam: a pair, not
		// part of Sam's crew.
		tasteOf(8, "afterglow", "Afterglow City", "Neon Harbor", "Tom", "Luca"),
		tasteOf(1, playingID, "Midnight Static", "Neon Harbor", "Lena", "Mia", "Sam", "Zoe"),
	}
	if p.crowdSize > 0 {
		// Measuring a crowd: the playing song is the bot's pick, so no crew
		// holds the middle and the whole crowd is on the wall, the worst case.
		songs[len(songs)-1].RequesterID = ""
	}
	p.publishTaste(frontend, songs)

	if !p.newLinks {
		return
	}

	// A little story every newLinkEvery, so the dev room shows what the
	// graph does: Tom and Zoe both stand behind a made-up song and a new link
	// flashes with its cover; then Tom votes Zoe's next request down, which
	// cuts that one-song link (it snaps), and Lena does too, which only
	// shakes her link to Zoe, built on three songs; then all is as it was.
	staged := time.Now()
	shared := tasteOf(9, "static-hearts", "Static Hearts", "Neon Harbor", "Tom", "Zoe")
	disliked := tasteOf(10, "neon-rain", "Neon Rain", "Neon Harbor", "Zoe")
	disliked.Downvoters = []string{p.idOf("user:Tom"), p.idOf("user:Lena")}
	disliked.Waiting = true

	ticker := time.NewTicker(newLinkEvery)
	defer ticker.Stop()

	for step := 0; ; step = (step + 1) % 3 {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		// The evening moves along with the clock, so its links do not fade
		// away under a dev room left running.
		now := time.Now()
		tonight := make([]core.TasteSong, 0, len(songs)+2)
		for _, song := range songs {
			song.At = song.At.Add(now.Sub(staged))
			tonight = append(tonight, song)
		}

		switch step {
		case 0:
			shared.At = now
			tonight = append(tonight, shared)
		case 1:
			tonight = append(tonight, shared, disliked)
		}

		p.publishTaste(frontend, tonight)
	}
}

// newLinkEvery is how often the dev room's little story moves on.
const newLinkEvery = 20 * time.Second

// publishTaste builds the taste map of songs as of now, names its crews,
// and sends it.
func (p *party) publishTaste(frontend *webchat.Frontend, songs []core.TasteSong) {
	now := time.Now()
	view := core.TasteViewOf(append(songs, p.crowdTaste(now)...), now)

	for i := range view.Crews {
		view.Crews[i].Name = p.crowdCrewName(view.Crews[i].Members)

		for name, crewName := range tasteNames {
			for _, member := range view.Crews[i].Members {
				if member == p.idOf("user:"+name) {
					view.Crews[i].Name = crewName
				}
			}
		}
	}

	frontend.UpdateTaste(view)
}
