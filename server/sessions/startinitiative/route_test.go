package startinitiative_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	wireinitiative "github.com/elentok/gx/server/wire/initiative"
)

const initiativeMD = "---\nstatus: open\nkind: initiative\n---\n\n## Destination\n\nGo.\n\n## Milestones\n\n"

func call(t *testing.T, f rigs.DesignsFixture, address string) wire.SessionResult {
	t.Helper()
	res, err := f.H.Client.Sessions.StartInitiative(f.Ctx, wireinitiative.StartSessionRequest{Address: address})
	if err != nil {
		t.Fatalf("StartInitiative(%s): %v", address, err)
	}
	return res
}

func sessionID(t *testing.T, res wire.SessionResult) string {
	t.Helper()
	if res.Refused || res.Session == nil {
		t.Fatalf("result = %+v, want a session", res)
	}
	return res.Session.ID
}

func requireRefused(t *testing.T, f rigs.DesignsFixture, address string) {
	t.Helper()
	res := call(t, f, address)
	if !res.Refused || res.Message == "" || res.Session != nil {
		t.Errorf("%s = %+v, want a refusal with a message", address, res)
	}
}

func startError(f rigs.DesignsFixture) string {
	return server.InitiativeStarter(f.H.Server).StartError("proj", "finisher", "")
}

// breakTrunk makes every start fail: the project file loses its repo.
func breakTrunk(t *testing.T, store string) {
	t.Helper()
	// No "repo" key at all: an empty one resolves the current folder.
	if err := os.WriteFile(filepath.Join(store, "proj", "project.json"), []byte(`{"name":"proj"}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestStartSessionRoute_AnswersTheRunningSessionUntilItExits(t *testing.T) {
	t.Parallel()
	f, _ := start(t)
	res := call(t, f, initiative)
	first := sessionID(t, res)
	wantLink := wire.BackLink{Initiative: "finisher", InitiativeAddress: initiative}
	if res.Session.BackLink != wantLink {
		t.Errorf("shaping session back-link = %+v, want %+v", res.Session.BackLink, wantLink)
	}
	if again := sessionID(t, call(t, f, initiative)); again != first {
		t.Errorf("second call = %s, want %s", again, first)
	}
	if res, err := f.H.Client.Sessions.Stop(f.Ctx, first); err != nil || res.Refused {
		t.Fatalf("stop = %+v, %v", res, err)
	}
	if next := sessionID(t, call(t, f, initiative)); next == first {
		t.Errorf("call after stop = %s, want a new session", next)
	}
}

func TestStartSessionRoute_TwoCallsAtOnceStartOneSession(t *testing.T) {
	t.Parallel()
	f, _ := start(t)
	var results [2]wire.SessionResult
	var errs [2]error
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			results[i], errs[i] = f.H.Client.Sessions.StartInitiative(f.Ctx, wireinitiative.StartSessionRequest{Address: initiative})
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if a, b := sessionID(t, results[0]), sessionID(t, results[1]); a != b {
		t.Errorf("IDs = %s and %s, want one", a, b)
	}
	if live := f.Live(t); len(live) != 1 {
		t.Errorf("live sessions = %+v, want one", live)
	}
}

func TestStartSessionRoute_AfterARestartAnswersASession(t *testing.T) {
	t.Parallel()
	f, _ := start(t)
	first := sessionID(t, call(t, f, initiative))
	if err := f.H.Stop(); err != nil {
		t.Fatal(err)
	}
	f.H.Restart(t)
	next := sessionID(t, call(t, f, initiative))
	live := f.Live(t)
	if len(live) != 1 || live[0].ID != next {
		t.Errorf("live = %+v, want only the answered %s (first was %s)", live, next, first)
	}
}

func TestStartSessionRoute_RefusesWhatIsNotAnUnshapedInitiative(t *testing.T) {
	t.Parallel()
	f, _ := start(t)
	for _, address := range []string{"proj:alpha", "proj:db", "proj:nothing", "nowhere:finisher", "garbage"} {
		requireRefused(t, f, address)
	}
	if live := f.Live(t); len(live) != 0 {
		t.Errorf("live sessions = %+v, want none", live)
	}
	if msg := server.InitiativeStarter(f.H.Server).StartError("proj", "alpha", ""); msg != "" {
		t.Errorf("start error of proj:alpha = %q, want none", msg)
	}
}

func TestStartSessionRoute_RefusesAShapedInitiative(t *testing.T) {
	t.Parallel()
	f, store := start(t)
	write := func(name, milestone string) {
		rigs.WriteEpicFiles(t, store, name, initiativeMD+milestone, nil)
		// WriteEpicFiles drops the project's repo.
		servertest.SetProjectRepoNoAutoMerge(t, store, "proj", f.Repo)
	}
	write("broken", "- m | m name | goal: gm | design: gone\n")
	requireRefused(t, f, "proj:broken")

	sessionID(t, call(t, f, initiative))
	write("finisher", "- m | m name | goal: gm | design: db\n")
	requireRefused(t, f, initiative)
	if live := f.Live(t); len(live) != 1 {
		t.Errorf("live sessions = %+v, want only the first", live)
	}
}

func TestStartSessionRoute_FindsAnInitiativeWrittenAfterTheStart(t *testing.T) {
	t.Parallel()
	f, store := start(t)
	rigs.WriteEpicFiles(t, store, "fresh", initiativeMD+"- m | m name | goal: gm\n", nil)
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", f.Repo)
	sessionID(t, call(t, f, "proj:fresh"))
}

func TestStartSessionRoute_PlansInANewSessionAfterReview(t *testing.T) {
	t.Parallel()
	f, store := start(t)
	const milestones = "- first | First | goal: prove it | design: first-design\n- second | Second | goal: ship it\n"
	const address = "proj:next"
	rigs.WriteEpicFiles(t, store, "next", initiativeMD+milestones, nil)
	rigs.WriteEpicFiles(t, store, "first-design", "---\nstatus: open\nkind: map\ninitiative: next\nmilestone: first\nslices:\n  - epic: first-design-impl\n    branch: first-design-impl\n---\n", nil)
	rigs.WriteEpicFiles(t, store, ".archive/first-design-impl", "---\nstatus: open\nmerged_at: 2026-01-01T10:00:00Z\n---\n", nil)
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", f.Repo)

	review := wireinitiative.MilestoneAction{Kind: "review", Milestone: "first"}
	plan := wireinitiative.MilestoneAction{Kind: "plan", Milestone: "second"}
	launch := func(action wireinitiative.MilestoneAction) wire.SessionResult {
		t.Helper()
		res, err := f.H.Client.Sessions.StartInitiative(f.Ctx, wireinitiative.StartSessionRequest{Address: address, MilestoneAction: &action})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	checkPage := func(action wireinitiative.MilestoneAction, id string) {
		t.Helper()
		p, err := f.H.Client.Reads.InitiativeDetail(f.Ctx, address)
		if err != nil {
			t.Fatal(err)
		}
		if p.MilestoneAction == nil || *p.MilestoneAction != action || p.SessionID != id {
			t.Errorf("page action = %+v, session = %q, want %+v and %q", p.MilestoneAction, p.SessionID, action, id)
		}
	}

	if res := launch(plan); !res.Refused {
		t.Fatalf("plan before Gate = %+v, want refusal", res)
	}
	checkPage(review, "")
	reviewed := launch(review)
	reviewID := sessionID(t, reviewed)
	wantLink := wire.BackLink{Milestone: 1, Initiative: "next", InitiativeAddress: address}
	if got := reviewed.Session.BackLink; got != wantLink {
		t.Errorf("review session back-link = %+v, want %+v", got, wantLink)
	}
	checkPage(review, reviewID)

	rigs.WriteEpicFiles(t, store, "next", initiativeMD+milestones+"\n## Gate notes\n\n### first\noutcome: continue\n", nil)
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", f.Repo)
	if res := launch(review); !res.Refused {
		t.Fatalf("review after Gate = %+v, want refusal", res)
	}
	checkPage(plan, "")
	planID := sessionID(t, launch(plan))
	checkPage(plan, planID)
	if planID == reviewID {
		t.Fatal("planning reused the review session")
	}
	if again := sessionID(t, launch(plan)); again != planID {
		t.Errorf("second planning request = %s, want %s", again, planID)
	}
}

func TestStartError_IsKeptUntilAStartSucceeds(t *testing.T) {
	t.Parallel()
	f, store := start(t)
	breakTrunk(t, store)
	res := call(t, f, initiative)
	if !res.Refused || res.Message == "" || startError(f) != res.Message {
		t.Errorf("result = %+v, start error = %q, want the same message", res, startError(f))
	}
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", f.Repo)
	sessionID(t, call(t, f, initiative))
	if msg := startError(f); msg != "" {
		t.Errorf("start error after a success = %q, want none", msg)
	}
}

func TestStartError_IsGoneAfterARestart(t *testing.T) {
	t.Parallel()
	f, store := start(t)
	breakTrunk(t, store)
	call(t, f, initiative)
	if startError(f) == "" {
		t.Fatal("no start error after a failed start")
	}
	if err := f.H.Stop(); err != nil {
		t.Fatal(err)
	}
	f.H.Restart(t)
	if msg := startError(f); msg != "" {
		t.Errorf("start error after restart = %q, want none", msg)
	}
}
