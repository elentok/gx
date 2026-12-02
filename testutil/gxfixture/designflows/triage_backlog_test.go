package designflows

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

func TestTriageScenario_OldEpicsRouteListsTheMovesButNotTheOthers(t *testing.T) {
	t.Parallel()
	r := startWith(t, "triage", nil, "--shape", "old-epics")
	var v ops.TriageView
	if !testutil.Poll(60*time.Second, 500*time.Millisecond, func() bool {
		if err := json.Unmarshal([]byte(r.Gx(t, "server", "triage", "show", "gx", "--json")), &v); err != nil {
			t.Fatal(err)
		}
		return v.Summary != nil && len(v.Summary.Moves) > 0
	}) {
		t.Fatalf("the Route saved no old-epic move: step %q, summary %+v", currentStep(v), v.Summary)
	}
	got := map[string]string{}
	for _, m := range v.Summary.Moves {
		got[m.OldEpic] = m.Backlog
	}
	if len(v.Summary.Waiting) != 1 || !strings.Contains(v.Summary.Waiting[0], "stuck-ticket-watchdog") {
		t.Errorf("waiting = %v, want the epic holding a claimed ticket", v.Summary.Waiting)
	}
	want := map[string]string{"test-flakes": "test-health", "agent-guidance": "agent-guidance-and-skills", "ticket-authoring": "ticket-authoring"}
	for epic, backlog := range want {
		if got[epic] != backlog {
			t.Errorf("move of %s = %q, want %q", epic, got[epic], backlog)
		}
	}
	for _, never := range []string{"tickets-cli", "gx-check", "stuck-ticket-watchdog"} {
		if _, ok := got[never]; ok {
			t.Errorf("%s has a move unit", never)
		}
	}
}
