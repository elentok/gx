package prompt_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
)

func (f promptFixture) dismissNotice(t *testing.T, id, kind string) wire.SessionResult {
	t.Helper()
	res, err := f.h.Client.Sessions.DismissNotice(f.ctx, wire.SessionNoticeRequest{ID: id, Kind: kind})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestSessionDismissNotice_RemovesOnlyThatKind(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	const id = "seeded-notices"
	seedSession(t, f, id, wire.SessionIdle)
	setNotices(t, f, id, wire.SessionNoticeUntrustedRead, wire.SessionNoticeNoComposerMarker)

	res := f.dismissNotice(t, id, wire.SessionNoticeUntrustedRead)
	want := []string{wire.SessionNoticeNoComposerMarker}
	if res.Refused || res.Session == nil || !slices.Equal(res.Session.Notices, want) {
		t.Fatalf("dismiss = %+v, want notices %v", res, want)
	}
	waitForSession(f.ctx, t, f.h, f.evs, id, func(s wire.SessionInfo) bool { return slices.Equal(s.Notices, want) })

	// A kind the session no longer holds succeeds and changes nothing.
	again := f.dismissNotice(t, id, wire.SessionNoticeUntrustedRead)
	if again.Refused || again.Session == nil || !slices.Equal(again.Session.Notices, want) {
		t.Errorf("second dismiss = %+v, want notices %v", again, want)
	}
}

func TestSessionDismissNotice_Refusals(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	for name, tc := range map[string]struct{ id, kind, want string }{
		"unknown session": {"nope", wire.SessionNoticeUntrustedRead, wire.ReasonSessionUnknown},
		"bad id":          {"../x", wire.SessionNoticeUntrustedRead, wire.ReasonSessionBadRequest},
		"blank kind":      {f.id, "  ", wire.ReasonSessionBadRequest},
	} {
		if res := f.dismissNotice(t, tc.id, tc.kind); !res.Refused || res.Reason != tc.want {
			t.Errorf("%s: dismiss = %+v, want reason %q", name, res, tc.want)
		}
	}
}

func TestSessionDismissNotice_ARaiseAfterItShowsAgain(t *testing.T) {
	t.Parallel()
	f := fromPrompt(rigs.StartPromptSessionAs(t, firstPromptGrace, wire.CreateSessionRequest{Name: "old"}, servertest.WithEnv(agentfake.ProgramDraftEnv+"=my draft")))
	marker := filepath.Join(f.h.SessionsDir, f.id, holder.ResizeBeforeReadFile)
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	raised := func(s wire.SessionInfo) bool { return slices.Contains(s.Notices, wire.SessionNoticeUntrustedRead) }
	f.rename(t, f.id, "new name")
	waitForSession(f.ctx, t, f.h, f.evs, f.id, raised)

	res := f.dismissNotice(t, f.id, wire.SessionNoticeUntrustedRead)
	if res.Refused || res.Session == nil || raised(*res.Session) {
		t.Fatalf("dismiss = %+v, want the notice gone", res)
	}
	waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return !raised(s) })

	f.rename(t, f.id, "newer name")
	waitForSession(f.ctx, t, f.h, f.evs, f.id, raised)
}

// setNotices puts notices on a seeded session's saved meta.
func setNotices(t *testing.T, f promptFixture, id string, kinds ...string) {
	t.Helper()
	meta := readMeta(t, f.h, id)
	meta["notices"] = kinds
	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.h.SessionsDir, id, "meta.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}
