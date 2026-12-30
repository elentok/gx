package lifecycle_test

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/server/lifecycle"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
)

func TestBlockers_ListsLaunchesAndMergesOnce(t *testing.T) {
	t.Parallel()
	reg, _, err := runs.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	guards := runs.NewGuards()
	reg.PutRunIn("p:a/01", "p:a", "", "pty", true)
	reg.PutRunIn("p:a/02", "p:a", "", "pty", true)
	reg.SetLaunchStep("p:a/02", runs.StepCheckingMocks)
	reg.PutRunIn("p:a/03", "p:a", "", "pty", false) // a working agent blocks nothing
	reg.PutRunIn("p:a/04", "p:a", "", "pty", true)
	runs.MarkLoginHold(reg, "p:a/04", &claudeauth.LoginHold{}) // a login wait does no work
	// One root in both records, and short work that is no merge.
	guards.Merges.Begin("p:b")
	guards.Merges.Begin("")
	guards.TrunkMerges.Set("p:b", true)
	guards.TrunkMerges.Set("p:c", true)

	want := []ops.RestartBlocker{
		{Kind: ops.RestartBlockerKindAgentStarting, Label: "p:a/01"},
		{Kind: ops.RestartBlockerKindMerge, Label: "p:b"},
		{Kind: ops.RestartBlockerKindMerge, Label: "p:c"},
		{Kind: ops.RestartBlockerKindMockCheck, Label: "p:a/02"},
	}
	if got := lifecycle.Blockers(reg, guards); !reflect.DeepEqual(got, want) {
		t.Errorf("blockers = %+v, want %+v", got, want)
	}

	guards.Merges.End("p:b")
	guards.Merges.End("")
	guards.TrunkMerges.Set("p:b", false)
	guards.TrunkMerges.Set("p:c", false)
	reg.Delete("p:a/01")
	reg.Delete("p:a/02")
	if got := lifecycle.Blockers(reg, guards); got == nil || len(got) != 0 {
		t.Errorf("blockers after the work ended = %#v, want an empty list", got)
	}
}

func TestRestart_RunningWorkIsRefusedAndListed(t *testing.T) {
	t.Parallel()
	f := newRestartFixture(t)
	f.h.PutRunIn("proj:epic-a/01", "proj:epic-a", "", true)

	code, body := servertest.WebDo(t, f.h, http.MethodGet, f.base+"/v1/restart/blockers")
	const want = `{"blockers":[{"kind":"agent_starting","label":"proj:epic-a/01"}]}`
	if code != http.StatusOK || strings.TrimSpace(body) != want {
		t.Errorf("blockers = %d %s, want %s", code, body, want)
	}
	_, res := f.post(t, confirmedBody)
	if !res.Refused || res.Reason != ops.ReasonRestartBlocked || !strings.Contains(res.Message, "Agent starting: proj:epic-a/01") {
		t.Errorf("res = %+v", res)
	}
	if len(f.spawned()) != 0 {
		t.Errorf("spawned while blocked: %v", f.spawned())
	}

	// The refusal does not keep the restart claim.
	f.h.Server.Registry().Delete("proj:epic-a/01")
	if _, res := f.post(t, confirmedBody); !res.Started {
		t.Errorf("after the work ended = %+v", res)
	}
}
