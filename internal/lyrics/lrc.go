// Package lyrics finds time-synced lyrics for a track on LRCLIB (lrclib.net)
// and rejects what cannot be the version that is playing.
//
// Spotify's own lyrics are not part of its public API. LRCLIB is free, needs
// no key, and serves line-synced lyrics in the LRC format, looked up by
// artist, title, album and duration. It is maintained by its users, so
// nothing it returns is trusted blindly: the duration has to match the
// playing version, and the lyrics have to be plausible for it (see check).
// The big screen then compares the timing with the singing it hears before
// it lets the lyrics stay.
package lyrics

import (
	"bufio"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Line is one lyric line and the moment it starts. An empty Text marks a
// pause: LRC files time the end of a verse with an empty line.
type Line struct {
	At   time.Duration
	Text string
}

// Lyrics are the timed lines of one track, in order.
type Lyrics struct {
	Lines []Line
}

var (
	// stampPattern matches one [mm:ss.xx] or [mm:ss.xxx] time tag.
	stampPattern = regexp.MustCompile(`^\[(\d{1,3}):(\d{1,2})(?:[.:](\d{1,3}))?\]`)
	// tagPattern matches a metadata tag such as [ar:Artist] or [offset:+250].
	tagPattern = regexp.MustCompile(`^\[([a-zA-Z#]+):(.*)\]\s*$`)
)

// errNoTimedLines means the text held no time tags at all.
var errNoTimedLines = errors.New("lyrics: no timed lines")

const (
	secondsPerMinute = 60
	millisPerSecond  = 1000
	// centisecondDigits and decisecondDigits are the fraction widths LRC files
	// use besides milliseconds.
	centisecondDigits = 2
	decisecondDigits  = 1
	centisToMillis    = 10
	decisToMillis     = 100
)

// ParseLRC reads LRC text into time-ordered lines.
//
// It accepts two- and three-digit fractions, several time tags in front of
// one line (a repeated chorus), and an [offset:±ms] tag, which LRC defines as
// shifting every line earlier by that many milliseconds. Other metadata tags
// are skipped. Empty timed lines are kept: they mark the pauses.
func ParseLRC(text string) (*Lyrics, error) {
	var (
		lines  []Line
		offset time.Duration
	)

	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		raw := strings.TrimSpace(scanner.Text())

		if match := tagPattern.FindStringSubmatch(raw); match != nil && !stampPattern.MatchString(raw) {
			if strings.EqualFold(match[1], "offset") {
				if ms, err := strconv.Atoi(strings.TrimSpace(match[2])); err == nil {
					offset = time.Duration(ms) * time.Millisecond
				}
			}

			continue
		}

		stamps, rest := leadingStamps(raw)
		for _, at := range stamps {
			lines = append(lines, Line{At: at, Text: strings.TrimSpace(rest)})
		}
	}

	if len(lines) == 0 {
		return nil, errNoTimedLines
	}

	for i := range lines {
		lines[i].At -= offset
		if lines[i].At < 0 {
			lines[i].At = 0
		}
	}

	// Stable, so lines sharing a stamp keep the file's order.
	sort.SliceStable(lines, func(a, b int) bool { return lines[a].At < lines[b].At })

	return &Lyrics{Lines: lines}, nil
}

// leadingStamps strips every time tag in front of a line and returns them.
func leadingStamps(raw string) (stamps []time.Duration, rest string) {
	rest = raw

	for {
		match := stampPattern.FindStringSubmatch(rest)
		if match == nil {
			return stamps, rest
		}

		minutes, _ := strconv.Atoi(match[1])
		seconds, _ := strconv.Atoi(match[2])
		millis := fractionMillis(match[3])

		stamps = append(stamps, time.Duration(minutes*secondsPerMinute+seconds)*time.Second+
			time.Duration(millis)*time.Millisecond)
		rest = rest[len(match[0]):]
	}
}

// fractionMillis converts the fraction after the seconds to milliseconds:
// ".5" is 500, ".50" is 500, ".500" is 500.
func fractionMillis(fraction string) int {
	value, err := strconv.Atoi(fraction)
	if err != nil {
		return 0
	}

	switch len(fraction) {
	case decisecondDigits:
		return value * decisToMillis
	case centisecondDigits:
		return value * centisToMillis
	default:
		return value % millisPerSecond
	}
}
