package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseLRC(t *testing.T) {
	found, err := ParseLRC(strings.Join([]string{
		"[ar:Somebody]",
		"[offset:+500]",
		"[00:12.50]First line",
		"[00:20.5]Second line",
		"[00:30.250][01:10.00]Chorus",
		"[00:40.00]",
		"not timed at all",
	}, "\n"))
	if err != nil {
		t.Fatal(err)
	}

	// The offset moves everything 500 ms earlier; the chorus appears twice.
	want := []Line{
		{At: 12 * time.Second, Text: "First line"},
		{At: 20 * time.Second, Text: "Second line"},
		{At: 29750 * time.Millisecond, Text: "Chorus"},
		{At: 39500 * time.Millisecond, Text: ""},
		{At: 69500 * time.Millisecond, Text: "Chorus"},
	}

	if len(found.Lines) != len(want) {
		t.Fatalf("lines = %+v, want %+v", found.Lines, want)
	}

	for i := range want {
		if found.Lines[i] != want[i] {
			t.Errorf("line %d = %+v, want %+v", i, found.Lines[i], want[i])
		}
	}
}

func TestParseLRCWithoutTimesIsAnError(t *testing.T) {
	if _, err := ParseLRC("just\nplain\ntext"); err == nil {
		t.Fatal("plain text parsed as synced lyrics")
	}
}

// synced builds LRC text with one sung line every ten seconds from start.
func synced(start time.Duration, count int) string {
	var b strings.Builder

	for i := range count {
		at := start + time.Duration(i)*10*time.Second
		b.WriteString("[" + clock(at) + "]line\n")
	}

	return b.String()
}

func clock(at time.Duration) string {
	minutes := int(at / time.Minute)
	rest := at - time.Duration(minutes)*time.Minute
	seconds := int(rest / time.Second)
	centis := int((rest - time.Duration(seconds)*time.Second) / (10 * time.Millisecond))

	return fmt.Sprintf("%02d:%02d.%02d", minutes, seconds, centis)
}

// fakeLRCLIB answers /api/get with get (nil: 404) and /api/search with search,
// and records the queries it saw.
func fakeLRCLIB(t *testing.T, get *record, search []record) (client *Client, queries *[]string) {
	t.Helper()

	var seen []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.Path+"?"+r.URL.RawQuery)

		switch r.URL.Path {
		case "/api/get":
			if get == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}

			_ = json.NewEncoder(w).Encode(get)
		case "/api/search":
			_ = json.NewEncoder(w).Encode(search)
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	}))
	t.Cleanup(server.Close)

	return NewClient(server.URL), &seen
}

var song = Query{Artist: "Main Artist, Guest", Title: "Song - Remastered 2011", Album: "Album", Duration: 200 * time.Second}

func TestFindTakesTheExactMatch(t *testing.T) {
	client, seen := fakeLRCLIB(t, &record{Duration: 200, SyncedLyrics: synced(10*time.Second, 6)}, nil)

	found, err := client.Find(context.Background(), song)
	if err != nil {
		t.Fatal(err)
	}

	if len(found.Lines) != 6 || found.Lines[0].At != 10*time.Second {
		t.Fatalf("lines = %+v", found.Lines)
	}

	if got := (*seen)[0]; !strings.Contains(got, "artist_name=Main+Artist&") || !strings.Contains(got, "duration=200") {
		t.Errorf("exact lookup sent %q, want the main artist and the duration in seconds", got)
	}
}

func TestFindFallsBackToSearchByBaseTitleAndDuration(t *testing.T) {
	client, seen := fakeLRCLIB(t, nil, []record{
		{Duration: 240, SyncedLyrics: synced(5*time.Second, 6)}, // the live version
		{Duration: 199.4, SyncedLyrics: synced(10*time.Second, 6)},
	})

	found, err := client.Find(context.Background(), song)
	if err != nil {
		t.Fatal(err)
	}

	if found.Lines[0].At != 10*time.Second {
		t.Fatalf("picked the version starting at %v, want the one matching the duration", found.Lines[0].At)
	}

	if got := (*seen)[1]; !strings.Contains(got, "track_name=Song") || strings.Contains(got, "Remastered") {
		t.Errorf("search sent %q, want the title without the version suffix", got)
	}
}

func TestFindRejects(t *testing.T) {
	tests := []struct {
		name   string
		search []record
	}{
		{"nothing", nil},
		{"only plain lyrics", []record{{Duration: 200}}},
		{"instrumental", []record{{Duration: 200, Instrumental: true, SyncedLyrics: synced(0, 6)}}},
		{"another version's length", []record{{Duration: 205, SyncedLyrics: synced(0, 6)}}},
		{"a stub", []record{{Duration: 200, SyncedLyrics: synced(0, 3)}}},
		{"timed past the end", []record{{Duration: 200, SyncedLyrics: synced(150*time.Second, 6)}}},
		{"versions that disagree", []record{
			{Duration: 200, SyncedLyrics: synced(10*time.Second, 6)},
			{Duration: 201, SyncedLyrics: synced(14*time.Second, 6)},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, _ := fakeLRCLIB(t, nil, tt.search)

			if _, err := client.Find(context.Background(), song); !errors.Is(err, ErrNotFound) {
				t.Fatalf("err = %v, want ErrNotFound", err)
			}
		})
	}
}

func TestFindReportsAnUnreachableService(t *testing.T) {
	client := NewClient("http://127.0.0.1:1")

	if _, err := client.Find(context.Background(), song); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want a transport error rather than not found", err)
	}
}

func TestBaseTitle(t *testing.T) {
	for title, want := range map[string]string{
		"Song - Remastered 2011":      "Song",
		"Song (feat. Somebody)":       "Song",
		"Song [with Somebody] - Live": "Song",
		"Plain":                       "Plain",
	} {
		if got := baseTitle(title); got != want {
			t.Errorf("baseTitle(%q) = %q, want %q", title, got, want)
		}
	}
}
