package prflows

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

// Large: these scenarios are read by the PR card and Attach PR work, and each
// row asserts what makes its scenario what it is.
func TestPRFlowCardScenarios(t *testing.T) {
	t.Parallel()
	sliced := []string{"search", "ticket-search", "ticket-search-ui"}
	cases := []struct {
		scenario string
		epics    []string
		check    func(t *testing.T, r *running)
	}{
		{"pr-screen-no-pr", sliced, func(t *testing.T, r *running) { r.wantScreen(t, false, 0) }},
		{"pr-screen-empty", sliced, func(t *testing.T, r *running) { r.wantScreen(t, true, 0) }},
		{"pr-flow-open-activity", sliced, func(t *testing.T, r *running) { r.wantScreen(t, true, 3) }},
		{"pr-screen-ci-failing", sliced, wantCIFailing},
		{"pr-flow-later-slice", []string{"search", "search-index", "search-box"}, wantLaterSlice},
		{"pr-flow-attach-kinds", []string{
			// The one-offs inbox, a backlog and an Initiative have no row;
			// wantAttachKinds reads them from the store.
			"a-map", "a-draft", "a-merged", "has-pr",
			"running", "merge-open", "merge-claimed",
		}, wantAttachKinds},
		{"pr-flow-merged-pr", []string{"ticket-search"}, wantMergedPR},
	}
	for _, tc := range cases {
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			r := start(t, tc.scenario)
			defer r.Stop(t)
			list := r.epicList(t)
			for _, name := range tc.epics {
				if !slices.ContainsFunc(list.Epics, func(row wire.EpicListRow) bool {
					return row.Name == name || slices.Contains(row.Addresses, "demo:"+name) || slices.Contains(row.Slices, "demo:"+name)
				}) {
					t.Errorf("`server epics` lacks %s: %+v", name, list.Epics)
				}
			}
			tc.check(t, r)
		})
	}
}

func (r *running) epics(t *testing.T) map[string]tickets.Epic {
	t.Helper()
	loaded, err := tickets.Load(filepath.Join(r.Root(), "data", "gx", "tickets", "demo"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]tickets.Epic{}
	for _, e := range loaded {
		out[e.Name] = e
	}
	return out
}

// wantScreen asserts ticket-search is Slice 1 of 2, with or without an open PR.
func (r *running) wantScreen(t *testing.T, hasPR bool, activity int) {
	t.Helper()
	d := r.detail(t, "demo:ticket-search")
	if p := d.SlicePlace; p == nil || p.Number != 1 || p.Of != 2 {
		t.Errorf("slice place = %+v, want 1 of 2", p)
	}
	if got := len(r.ghPRs(t)) == 1; got != hasPR {
		t.Errorf("gh PRs = %+v, want one: %v", r.ghPRs(t), hasPR)
	}
	if got := r.epics(t)["ticket-search"].PRNumber != 0; got != hasPR {
		t.Errorf("epic has a PR number: %v, want %v", got, hasPR)
	}
	if len(d.PRActivity) != activity {
		t.Errorf("activity = %+v, want %d entries", d.PRActivity, activity)
	}
}

func wantCIFailing(t *testing.T, r *running) {
	var d wire.EpicDetail
	if !testutil.Poll(30*time.Second, 100*time.Millisecond, func() bool {
		d = r.detail(t, "demo:ticket-search")
		return d.StatusWords == "CI failing"
	}) {
		t.Fatalf("status words = %q, want CI failing", d.StatusWords)
	}
	if p := d.SlicePlace; p == nil || p.Number != 1 || p.Of != 2 {
		t.Errorf("slice place = %+v, want 1 of 2", p)
	}
	fixes := 0
	for _, tk := range r.epics(t)["ticket-search"].Tickets {
		if tk.Type == "ci-fix" {
			fixes++
		}
	}
	if fixes != 2 {
		t.Errorf("ci-fix tickets = %d, want 2", fixes)
	}
}

func wantLaterSlice(t *testing.T, r *running) {
	epics := r.epics(t)
	if got := epics["search"].Slices; len(got) != 2 || got[0].Epic != "search-index" || got[1].Epic != "search-box" {
		t.Errorf("slices = %+v, want search-index then search-box", got)
	}
	second := epics["search-box"]
	if second.CompletedAt.IsZero() || !second.MergedAt.IsZero() || second.PRNumber != 0 {
		t.Errorf("second Slice completed %v, merged %v, PR %d; want complete, unmerged, no PR", second.CompletedAt, second.MergedAt, second.PRNumber)
	}
	if d := r.detail(t, "demo:search-index"); d.Queued {
		t.Error("the first Slice is queued")
	}
	if prs := r.ghPRs(t); len(prs) != 0 {
		t.Errorf("gh PRs = %+v, want none", prs)
	}
}

func wantAttachKinds(t *testing.T, r *running) {
	epics := r.epics(t)
	if !epics["a-map"].IsMap || !epics["a-backlog"].IsBacklog || !epics["an-initiative"].IsInitiative {
		t.Errorf("kinds: map %v, backlog %v, initiative %v", epics["a-map"].IsMap, epics["a-backlog"].IsBacklog, epics["an-initiative"].IsInitiative)
	}
	if len(epics[tickets.OneOffsEpic].Tickets) == 0 {
		t.Error("the one-offs epic has no ticket")
	}
	if got := epics["a-draft"].Status; got != "draft" {
		t.Errorf("a-draft status = %q", got)
	}
	if epics["a-merged"].MergedAt.IsZero() {
		t.Error("a-merged has no merged_at")
	}
	if epics["has-pr"].PRNumber == 0 || len(r.ghPRs(t)) != 1 {
		t.Errorf("has-pr PR number = %d, gh PRs = %+v", epics["has-pr"].PRNumber, r.ghPRs(t))
	}
	for name, status := range map[string]string{"merge-open": "open", "merge-claimed": "claimed"} {
		if !slices.ContainsFunc(epics[name].Tickets, func(tk tickets.Ticket) bool {
			return tk.Type == "merge" && tk.Status == status
		}) {
			t.Errorf("%s has no %s merge ticket: %+v", name, status, epics[name].Tickets)
		}
	}
	if !testutil.Poll(30*time.Second, 100*time.Millisecond, func() bool {
		return slices.ContainsFunc(r.epics(t)["running"].Tickets, func(tk tickets.Ticket) bool { return tk.Status == "claimed" })
	}) {
		t.Errorf("running epic's ticket is not claimed: %+v", r.epics(t)["running"].Tickets)
	}
}

func wantMergedPR(t *testing.T, r *running) {
	if prs := r.ghPRs(t); len(prs) != 1 || prs[0].State != "MERGED" {
		t.Errorf("gh PRs = %+v, want one merged", prs)
	}
	d := r.detail(t, "demo:ticket-search")
	if d.PR == nil || len(d.PRActivity) == 0 {
		t.Errorf("pr = %+v, activity = %+v; want the PR card", d.PR, d.PRActivity)
	}
	if r.epics(t)["ticket-search"].MergedAt.IsZero() {
		t.Error("the epic is not merged")
	}
}
