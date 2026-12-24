package core

import (
	"math/rand/v2"
	"strings"
	"sync"
)

// Mood is the room's mood, set by an administrator: it steers the AI DJ's
// picks and the big screen's looks and energy. The web chat's
// ui/src/lib/mood.js holds the same codes and emojis; a test keeps them equal.
type Mood string

// The moods, in menu order.
const (
	MoodLounge     Mood = "lounge"
	MoodDinner     Mood = "dinner"
	MoodParty      Mood = "party"
	MoodFullEnergy Mood = "full-energy"
	MoodCooldown   Mood = "cooldown"
	MoodChristmas  Mood = "christmas"
)

// DefaultMood is what a party starts in unless the flag says otherwise.
const DefaultMood = MoodParty

// Moods lists every mood in menu order.
var Moods = []Mood{MoodLounge, MoodDinner, MoodParty, MoodFullEnergy, MoodCooldown, MoodChristmas}

// moodInfo is what each mood means to the bot.
type moodInfo struct {
	emoji string
	// guidance tells the AI DJ, in English, what the mood asks for.
	guidance string
	// fallback is searched for when there is no AI to ask.
	fallback string
	// facets are flavors of the mood, in English and searchable as they
	// stand. The AI DJ leans toward the next one each time it picks, so the
	// search does not settle on one phrase for the whole night.
	facets []string
}

var moodInfos = map[Mood]moodInfo{
	MoodLounge: {
		emoji: "🍸",
		guidance: "a relaxed lounge: downtempo, chill house, nu-jazz, trip-hop and smooth soul; " +
			"laid-back mid-low energy with a groove, good to talk over",
		fallback: "chill lounge playlist",
		facets: []string{
			"deep house lounge",
			"nu-jazz grooves",
			"trip-hop classics",
			"smooth soul and neo-soul",
			"bossa nova electronica",
			"downtempo chillout",
			"acid jazz",
			"balearic beats",
		},
	},
	MoodDinner: {
		emoji: "🍽️",
		guidance: "quiet, warm background music for a dinner table: soft jazz, bossa nova, acoustic soul " +
			"and gentle singer-songwriters; low energy, nothing that interrupts conversation",
		fallback: "dinner jazz playlist",
		facets: []string{
			"bossa nova classics",
			"soft vocal jazz",
			"acoustic soul",
			"jazz piano trio",
			"gentle singer-songwriter",
			"french chanson",
			"cool jazz",
			"quiet folk",
		},
	},
	MoodParty: {
		emoji: "🎉",
		guidance: "a party: danceable, upbeat and familiar songs people sing along to; " +
			"pop, dance, disco, hip-hop and indie hits with high energy",
		fallback: "party hits playlist",
		facets: []string{
			"70s disco hits",
			"80s pop classics",
			"90s dance hits",
			"2000s party anthems",
			"current pop hits",
			"hip-hop party classics",
			"indie dance hits",
			"funk and soul party",
			"latin party hits",
			"schlager and sing-along classics",
		},
	},
	MoodFullEnergy: {
		emoji: "⚡",
		guidance: "peak time at full energy: big drops, fast tempo and anthems; " +
			"electronic, dance, rock and hip-hop bangers that keep the floor jumping",
		fallback: "peak time bangers playlist",
		facets: []string{
			"big room house",
			"drum and bass anthems",
			"rock anthems",
			"hip-hop bangers",
			"techno peak time",
			"electro house classics",
			"pop punk anthems",
			"hard dance",
		},
	},
	MoodCooldown: {
		emoji: "🌙",
		guidance: "the cooldown at the end of the night: mellow, dreamy and slower songs; " +
			"ambient, chillout, soft indie and slow jams that let people wind down",
		fallback: "chillout after party playlist",
		facets: []string{
			"ambient chillout",
			"dream pop",
			"soft indie",
			"slow jams r&b",
			"lo-fi beats",
			"acoustic covers",
			"post-rock calm",
			"chillwave",
		},
	},
	MoodChristmas: {
		emoji: "🎄",
		guidance: "Christmas time: mostly Christmas and holiday songs, classic and modern pop hits, " +
			"jazz and rock covers people sing along to, mixed with cozy winter and feel-good songs; warm, mid-low energy",
		fallback: "christmas hits playlist",
		facets: []string{
			"crooner and swing christmas",
			"motown and soul christmas",
			"80s christmas pop",
			"christmas rock",
			"indie folk christmas",
			"a cappella christmas",
			"christmas jazz piano",
			"country christmas",
			"reggae christmas",
			"german weihnachtslieder",
			"french chansons de noel",
			"italian canzoni di natale",
			"winter songs not about christmas",
			"modern christmas pop",
		},
	},
}

// ValidMood reports whether m is one of the moods.
func ValidMood(m Mood) bool {
	_, ok := moodInfos[m]

	return ok
}

// Emoji is the mood's sign in the chat and on the big screen.
func (m Mood) Emoji() string { return moodInfos[m].emoji }

// Guidance tells the AI DJ, in English, what the mood asks for; empty for an
// unknown mood.
func (m Mood) Guidance() string { return moodInfos[m].guidance }

// FallbackSearch is what the AI DJ searches for when there is no AI to ask.
func (m Mood) FallbackSearch() string { return moodInfos[m].fallback }

// NameKey is the catalog key of the mood's name.
func (m Mood) NameKey() string { return "format.mood_" + moodKeySuffix(m) }

// moodKeySuffix turns a mood code into a catalog key part.
func moodKeySuffix(m Mood) string {
	if m == MoodFullEnergy {
		return "full_energy"
	}

	return string(m)
}

// Facets are the mood's flavors (moodInfo.facets).
func (m Mood) Facets() []string { return moodInfos[m].facets }

// Steering is what the AI DJ follows when it picks a song itself: the room's
// mood, the flavor of it this pick leans toward, and the styles and artists
// the room keeps out.
type Steering struct {
	Mood       Mood
	Facet      string
	Exclusions Exclusions
}

// Guidance is the mood's guidance for the AI DJ, in English, with this
// pick's flavor and the avoided styles after it; "" for no mood and nothing
// avoided.
func (s *Steering) Guidance() string {
	guidance := s.Mood.Guidance()
	if s.Facet != "" {
		guidance += "; this time lean toward " + s.Facet
	}

	if len(s.Exclusions.Styles) == 0 {
		return guidance
	}

	never := "never play " + strings.Join(s.Exclusions.Styles, ", ") + " (this overrides the mood)"
	if guidance == "" {
		return never
	}

	return guidance + "; " + never
}

// facetCycle hands out a mood's flavors in a shuffled order, every one before
// any comes round again, and starts a new order when the mood changes.
type facetCycle struct {
	mu    sync.Mutex
	mood  Mood
	order []string
}

// next is the mood's next flavor, "" for a mood without any.
func (c *facetCycle) next(mood Mood) string {
	c.mu.Lock()
	defer c.mu.Unlock()

	if mood != c.mood || len(c.order) == 0 {
		c.mood = mood
		c.order = append([]string(nil), mood.Facets()...)
		// #nosec G404 -- shuffling flavors needs no cryptographic randomness.
		rand.Shuffle(len(c.order), func(i, j int) { c.order[i], c.order[j] = c.order[j], c.order[i] })
	}

	if len(c.order) == 0 {
		return ""
	}

	facet := c.order[0]
	c.order = c.order[1:]

	return facet
}
