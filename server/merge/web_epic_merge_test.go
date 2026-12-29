package merge_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

func TestEpicMerge_RefusesAnInitiative(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "ini", "01", "stray", "")
	if err := os.WriteFile(filepath.Join(store, "proj", "ini", "ticket.md"), []byte("---\nkind: initiative\nstatus: open\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store)
	res, err := h.Client.Tickets.EpicMerge(t.Context(), "proj:ini")
	if err != nil || !res.Refused || res.Reason != wire.ReasonInitiativeEpic {
		t.Fatalf("res = %+v, err %v; want refusal %s", res, err, wire.ReasonInitiativeEpic)
	}
}

// ticketLines counts the Ralph-Loop-Ticket lines in the commits of revRange.
func (f *schedFixture) ticketLines(t *testing.T, revRange string) int {
	t.Helper()
	return strings.Count(f.Git(t, "log", "--format=%B", revRange), "Ralph-Loop-Ticket:")
}

func (f *schedFixture) commitsIn(t *testing.T, revRange string) string {
	t.Helper()
	return strings.TrimSpace(f.Git(t, "rev-list", "--count", revRange))
}

func (f *schedFixture) squashedRefs(t *testing.T) []string {
	t.Helper()
	return strings.Fields(f.Git(t, "for-each-ref", "--format=%(refname)", "refs/gx/squashed/"))
}

// assertSquashedOnto checks that main got one commit over before, with both
// ticket lines.
func (f *schedFixture) assertSquashedOnto(t *testing.T, before string) {
	t.Helper()
	rng := strings.TrimSpace(before) + "..main"
	if got := f.commitsIn(t, rng); got != "1" {
		t.Errorf("new commits on main = %s, want 1", got)
	}
	if got := f.ticketLines(t, rng); got != 2 {
		t.Errorf("ticket lines on main = %d, want 2", got)
	}
}

// Large: the web merge could skip the squash, which needs the web API and a real merge.
func TestWeb_EpicMergeSquashesTheBranch(t *testing.T) {
	t.Parallel()
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": {}, "02": {}},
		func(_ *schedFixture, p *servertest.Turn, id string) { commitFiles(t, p, id+".txt") },
		func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	servertest.SetProjectRepoNoAutoMerge(t, f.Store, "proj", f.Repo)
	f.runEpic(t, wire.EventRootCompleted)

	// Left unmerged, so not squashed.
	if got := f.commitsIn(t, "main.."+schedEpic); got != "2" || f.ticketLines(t, "main.."+schedEpic) != 2 {
		t.Fatalf("branch has %s commits and %d ticket lines, want 2 and 2", got, f.ticketLines(t, "main.."+schedEpic))
	}
	if refs := f.squashedRefs(t); len(refs) != 0 {
		t.Fatalf("squashed refs = %v, want none before the merge", refs)
	}
	main, tip := f.Git(t, "rev-parse", "main"), f.Git(t, "rev-parse", schedEpic)

	hs, err := f.H.Client.Handshake(t.Context())
	if err != nil || hs.WebURL == "" {
		t.Fatalf("handshake web_url = %q (err %v)", hs.WebURL, err)
	}
	body := `{"address":"proj:` + schedEpic + `","state":"` + string(wire.EpicStateAwaitingMerge) + `"}`
	code, res := servertest.WebPostJSON(t, hs.WebURL+"/v1/epics/merge", body, servertest.Login(t, f.H.StateDir, hs.WebURL), "", servertest.JSONPost(hs.WebURL))
	if code != http.StatusOK || servertest.ReasonOf(t, res) != "" {
		t.Fatalf("merge = %d %s", code, res)
	}

	f.assertSquashedOnto(t, main)
	if got := f.Git(t, "rev-parse", "refs/gx/squashed/"+schedEpic); got != tip {
		t.Errorf("saved tip = %s, want %s", got, tip)
	}
	for _, id := range []string{"01", "02"} {
		if md := servertest.ReadFile(t, f.TicketFile(t, id)); !strings.Contains(md, "status: done") {
			t.Errorf("ticket %s is not done:\n%s", id, md)
		}
	}
	f.AssertStamps(t, true)
}

func TestWeb_EpicMergeChecksTheShownState(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	// A done commitless epic is awaiting merge and has no branch to merge.
	servertest.WriteTicketWith(t, store, "proj", "research", "01", "t", servertest.TicketOpts{Status: "done", Type: "research"})
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	hs, err := h.Client.Handshake(t.Context())
	if err != nil || hs.WebURL == "" {
		t.Fatalf("handshake web_url = %q (err %v)", hs.WebURL, err)
	}
	base := hs.WebURL
	cookie := servertest.Login(t, h.StateDir, base)
	merge := func(state string, headers map[string]string) (int, string) {
		body := `{"address":"proj:research"`
		if state != "" {
			body += `,"state":"` + state + `"`
		}
		return servertest.WebPostJSON(t, base+"/v1/epics/merge", body+"}", cookie, "", headers)
	}
	merged := func() bool {
		return !tickets.LoadEpicTicketMD(filepath.Join(store, "proj", "research")).MergedAt.IsZero()
	}

	if code, body := merge(string(wire.EpicStateRunning), servertest.JSONPost(base)); code != http.StatusOK || servertest.ReasonOf(t, body) != wire.ReasonStale {
		t.Errorf("stale state = %d %s, want the stale refusal", code, body)
	}
	if code, body := merge("", servertest.JSONPost(base)); code != http.StatusOK || servertest.ReasonOf(t, body) != wire.ReasonStale {
		t.Errorf("no state = %d %s, want the stale refusal", code, body)
	}
	foreign := map[string]string{"Origin": "http://evil.example", "Content-Type": "application/json"}
	if code, _ := merge(string(wire.EpicStateAwaitingMerge), foreign); code != http.StatusForbidden {
		t.Errorf("foreign origin = %d, want 403", code)
	}
	if merged() {
		t.Fatal("a refused request merged the epic")
	}

	code, body := merge(string(wire.EpicStateAwaitingMerge), servertest.JSONPost(base))
	if code != http.StatusOK || servertest.ReasonOf(t, body) != "" || !merged() {
		t.Errorf("matching state = %d %s (merged %v), want a merge", code, body, merged())
	}
}
