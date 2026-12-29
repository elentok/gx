package epics

import (
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
)

func TestDesignRuns_ReadsOnlyTheMapsDesignSessionsLiveFirst(t *testing.T) {
	info := func(id, ticket string, state string, day int) wire.SessionInfo {
		at := time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC)
		return wire.SessionInfo{
			ID: id, Design: true, Ticket: ticket, Harness: "claude",
			Status: wire.SessionStatus{State: state}, RunStartedAt: at, StatusChangedAt: at,
		}
	}
	calls := 0
	d := fakeEpics()
	d.Sessions = fakeSessions{calls: &calls, list: []wire.SessionInfo{
		info("exited", "p:map/01", wire.SessionExited, 3),
		info("other", "p:other/01", wire.SessionWorking, 4),
		info("live", "p:map", wire.SessionWorking, 1),
		info("failed", "p:map/02", wire.SessionIdle, 2),
	}}
	d.SubagentRuns = func(id string) ([]chat.SubagentRun, *wire.SessionInFlightTool, error) {
		return []chat.SubagentRun{{}}, nil, nil
	}

	runs, main := New(d).designRuns("p:map")

	var ids []string
	for _, r := range runs {
		ids = append(ids, r.SessionID)
	}
	if want := []string{"failed", "live", "exited"}; !slices.Equal(ids, want) {
		t.Errorf("run sessions = %v, want %v", ids, want)
	}
	if main.SessionID != "failed" || main.Working {
		t.Errorf("main = %+v, want the newest live session, not working", main)
	}
	if calls != 0 {
		t.Errorf("ListSessions calls = %d, want 0", calls)
	}
}
