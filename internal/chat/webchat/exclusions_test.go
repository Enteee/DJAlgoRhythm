package webchat

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"djalgorhythm/internal/core"
)

func TestOnlyAdminsChangeWhatTheRoomKeepsOut(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	for _, action := range []*clientAction{
		{Type: actionAvoidStyle, Style: "big band"},
		{Type: actionForgetStyle, Style: "big band"},
		{Type: actionUnblockArtist, ArtistID: "sinatra"},
		{Type: actionClearExclusions},
		{Type: actionNotThisMusic, TrackID: "t1"},
	} {
		guest.send(t, action)

		refusal := guest.await(t, func(e *serverEvent) bool { return e.Type == eventError })
		if refusal.Code != codeAdminOnly {
			t.Fatalf("a guest's %s got %q, want %q", action.Type, refusal.Code, codeAdminOnly)
		}
	}

	control.mu.Lock()
	defer control.mu.Unlock()

	if len(control.exclusions) != 0 {
		t.Fatalf("a guest's changes reached the dispatcher: %v", control.exclusions)
	}
}

func TestAnAdminsExclusionsReachTheDispatcher(t *testing.T) {
	room := newTestRoom(t, nil)
	control := withControl(room)
	admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))

	actions := []*clientAction{
		{Type: actionAvoidStyle, Style: "big band"},
		{Type: actionForgetStyle, Style: "crooners"},
		{Type: actionUnblockArtist, ArtistID: "sinatra"},
		{Type: actionClearExclusions},
		{Type: actionNotThisMusic, TrackID: "t1"},
	}
	for _, action := range actions {
		admin.send(t, action)
	}

	want := []string{"avoid:big band", "forget:crooners", "unblock:sinatra", "clear:", "notThis:t1"}
	waitFor(t, func() bool {
		control.mu.Lock()
		defer control.mu.Unlock()

		return slices.Equal(control.exclusions, want)
	}, "every admin action to reach the dispatcher")
}

func TestARefusedExclusionSaysWhy(t *testing.T) {
	cases := map[error]string{
		core.ErrInvalidExclusion: codeInvalidExclusion,
		core.ErrSongChanged:      codeSongChanged,
		core.ErrNothingPlaying:   codeNothingPlaying,
		core.ErrNoActiveDevice:   codeNoPlayback,
	}

	for cause, code := range cases {
		room := newTestRoom(t, nil)
		control := withControl(room)
		control.exclusionErr = fmt.Errorf("wrapped: %w", cause)
		admin := room.connect(t, room.join(t, room.frontend.invites.adminToken))

		admin.send(t, &clientAction{Type: actionNotThisMusic, TrackID: "t1"})

		refusal := admin.await(t, func(e *serverEvent) bool { return e.Type == eventError })
		if refusal.Code != code {
			t.Errorf("%v gave %q, want %q", cause, refusal.Code, code)
		}
	}
}

func TestEveryoneSeesWhatTheRoomKeepsOut(t *testing.T) {
	room := newTestRoom(t, nil)
	guest := room.connect(t, room.join(t, room.frontend.invites.guestToken))

	room.frontend.UpdateExclusions(core.Exclusions{
		Styles:  []string{"big band"},
		Artists: []core.ArtistRef{{ID: "sinatra", Name: "Frank Sinatra"}},
	})

	want := &wireExclusions{Styles: []string{"big band"}, Artists: []wireArtist{{ID: "sinatra", Name: "Frank Sinatra"}}}
	told := guest.await(t, func(e *serverEvent) bool { return e.Type == eventExclusions })
	if !reflect.DeepEqual(told.Exclusions, want) {
		t.Fatalf("told %+v, want %+v", told.Exclusions, want)
	}

	late := room.connect(t, room.join(t, room.frontend.invites.guestToken))
	if !reflect.DeepEqual(late.hello.Exclusions, want) {
		t.Fatalf("hello carried %+v, want %+v", late.hello.Exclusions, want)
	}

	// Nothing kept out is two empty lists, never null.
	if wire := toWireExclusions(core.Exclusions{}); wire.Styles == nil || wire.Artists == nil {
		t.Errorf("empty exclusions rendered as %+v", wire)
	}
}
