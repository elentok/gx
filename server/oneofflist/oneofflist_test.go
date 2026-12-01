package oneofflist_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/judges/judgestest"
	"github.com/elentok/gx/server/oneofflist"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	wirelist "github.com/elentok/gx/server/wire/oneofflist"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketlog"
)

type diskProjects struct{ store string }

func (p diskProjects) Epics(project string) ([]tickets.Epic, error) {
	return tickets.LoadResolved(project, filepath.Join(p.store, project))
}

type pendingPrompts map[string]bool

func (p pendingPrompts) PermissionCard(addr tickets.Address) (*wire.PermissionCard, error) {
	if p[addr.String()] {
		return &wire.PermissionCard{}, nil
	}
	return nil, nil
}

func write(t *testing.T, store, project, epic, id string, opts servertest.TicketOpts) {
	t.Helper()
	servertest.WriteTicketWith(t, store, project, epic, id, "t"+id, opts)
}

// ageOut moves a written ticket into the aged-out folder of its creation month.
func ageOut(t *testing.T, store, project, epic, id string, created time.Time) {
	t.Helper()
	name := id + "-t" + id + ".md"
	to := tickets.AgedOutPath(filepath.Join(store, project), created, epic, name)
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(store, project, epic, "issues", name), to); err != nil {
		t.Fatal(err)
	}
}

func list(t *testing.T, store string, prompts pendingPrompts) []wirelist.OneOffListRow {
	t.Helper()
	l := &oneofflist.Lister{ProjectCache: tickets.NewProjectCache(store, nil), Projects: diskProjects{store}, Prompts: prompts}
	got, err := l.List(wirelist.Query{})
	if err != nil {
		t.Fatal(err)
	}
	return got.OneOffs
}

func TestOneOffList_MapsEachStoredStatus(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	cases := []struct {
		id   string
		opts servertest.TicketOpts
		want wirelist.OneOffListStatus
	}{
		{"01", servertest.TicketOpts{Status: "claimed"}, wirelist.OneOffListStatusRunning},
		{"02", servertest.TicketOpts{Status: "claimed"}, wirelist.OneOffListStatusNeedsYou},
		{"03", servertest.TicketOpts{Status: "open"}, wirelist.OneOffListStatusQueued},
		{"04", servertest.TicketOpts{Status: "open", BlockedBy: []string{"03"}}, wirelist.OneOffListStatusQueued},
		{"05", servertest.TicketOpts{PauseReason: "blocked-pane"}, wirelist.OneOffListStatusNeedsYou},
		{"06", servertest.TicketOpts{Status: "done"}, wirelist.OneOffListStatusDone},
		{"07", servertest.TicketOpts{Status: "cancelled"}, wirelist.OneOffListStatusCancelled},
		{"08", servertest.TicketOpts{Status: "draft"}, wirelist.OneOffListStatusDraft},
		{"09", servertest.TicketOpts{Status: "no-such-status"}, wirelist.OneOffListStatusNeedsYou},
		// A prompt matters only while the agent holds the claim.
		{"10", servertest.TicketOpts{Status: "done"}, wirelist.OneOffListStatusDone},
	}
	for _, c := range cases {
		write(t, store, "proj", tickets.OneOffsEpic, c.id, c.opts)
	}
	rows := list(t, store, pendingPrompts{"proj:one-offs/02": true, "proj:one-offs/10": true})
	got := map[string]wirelist.OneOffListStatus{}
	for _, r := range rows {
		got[r.Address] = r.Status
	}
	for _, c := range cases {
		addr := "proj:one-offs/" + c.id
		if got[addr] != c.want {
			t.Errorf("%s (%+v) status = %q, want %q", addr, c.opts, got[addr], c.want)
		}
	}
}

func TestOneOffList_AJudgeOutOfRetriesNeedsYouWithTheReason(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write(t, store, "proj", tickets.OneOffsEpic, "01", servertest.TicketOpts{Type: "judge", PauseReason: "retry-exhausted"})
	path := filepath.Join(store, "proj", tickets.OneOffsEpic, "issues", "01-t01.md")
	if _, err := ticketlog.AppendLog(path, ticketlog.LogEvent{
		Type: ticketlog.EventPauseRepair, By: "gx", Reason: "the judge saved no result",
	}); err != nil {
		t.Fatal(err)
	}

	rows := list(t, store, nil)
	if len(rows) != 1 || rows[0].Status != wirelist.OneOffListStatusNeedsYou || rows[0].SecondLine != "the judge saved no result" {
		t.Errorf("rows = %+v, want one that needs you with the reason", rows)
	}
}

func TestOneOffList_RowsAcrossProjectsAndEpics(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	at := func(month time.Month, day int) (time.Time, string) {
		v := time.Date(2026, month, day, 12, 0, 0, 0, time.UTC)
		return v, v.Format(time.RFC3339)
	}
	oldParent, oldParentAt := at(time.March, 1)
	oldChild, oldChildAt := at(time.April, 1)
	archivedOld, archivedOldAt := at(time.May, 1)
	_, parentAt := at(time.June, 1)
	_, childAt := at(time.June, 2)
	_, archivedAt := at(time.July, 1)
	_, otherAt := at(time.August, 1)

	write(t, store, "alpha", tickets.OneOffsEpic, "01", servertest.TicketOpts{CreatedAt: oldParentAt, Status: "done"})
	write(t, store, "alpha", tickets.OneOffsEpic, "02", servertest.TicketOpts{CreatedAt: oldChildAt, Status: "done", Parent: "01"})
	write(t, store, "alpha", tickets.OneOffsEpic, "03", servertest.TicketOpts{CreatedAt: parentAt, Type: "prompt"})
	write(t, store, "alpha", tickets.OneOffsEpic, "03a", servertest.TicketOpts{CreatedAt: childAt, Parent: "03"})
	write(t, store, "alpha", tickets.ArchivedOneOffsEpic, "01", servertest.TicketOpts{CreatedAt: archivedOldAt, Status: "done"})
	write(t, store, "alpha", tickets.ArchivedOneOffsEpic, "02", servertest.TicketOpts{CreatedAt: archivedAt, Status: "done", Parent: "01"})
	write(t, store, "beta", tickets.OneOffsEpic, "01", servertest.TicketOpts{CreatedAt: otherAt})
	write(t, store, "beta", "epic-a", "01", servertest.TicketOpts{CreatedAt: otherAt})
	write(t, store, "beta", ".archive/"+tickets.OneOffsEpic, "09", servertest.TicketOpts{CreatedAt: otherAt})
	ageOut(t, store, "alpha", tickets.OneOffsEpic, "01", oldParent)
	ageOut(t, store, "alpha", tickets.OneOffsEpic, "02", oldChild)
	write(t, store, "alpha", tickets.ArchivedOneOffsEpic, "03", servertest.TicketOpts{CreatedAt: archivedOldAt, Status: "done"})
	ageOut(t, store, "alpha", tickets.ArchivedOneOffsEpic, "03", archivedOld)

	rows := list(t, store, nil)
	type row struct{ address, parent, project, typ string }
	var got []row
	for _, r := range rows {
		got = append(got, row{r.Address, r.Parent, r.Project, r.Type})
	}
	want := []row{
		{"beta:one-offs/01", "", "beta", "implement"},
		{"alpha:one-offs/03", "", "alpha", "prompt"},
		{"alpha:one-offs/03a", "alpha:one-offs/03", "alpha", "implement"},
		{"alpha:one-offs-archived/01", "", "alpha", "implement"},
		{"alpha:one-offs-archived/02", "alpha:one-offs-archived/01", "alpha", "implement"},
		{"alpha:one-offs-archived/03", "", "alpha", "implement"},
		{"alpha:one-offs/01", "", "alpha", "implement"},
		{"alpha:one-offs/02", "alpha:one-offs/01", "alpha", "implement"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("rows =\n%v\nwant\n%v", got, want)
	}
	if rows[0].Title == "" || rows[0].CreatedAt.Format(time.RFC3339) != otherAt {
		t.Errorf("first row title %q, created %v; want a title and %s", rows[0].Title, rows[0].CreatedAt, otherAt)
	}
}

// The route is wired to the live server: its projects and its prompt lookup,
// which runs for a claimed row.
func TestOneOffList_ServedByTheServer(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write(t, store, "proj", tickets.OneOffsEpic, "01", servertest.TicketOpts{Status: "done", Result: "Shipped it."})
	h := servertest.StartWithStore(t, store)
	write(t, store, "proj", tickets.OneOffsEpic, "02", servertest.TicketOpts{Status: "claimed"})
	h.Server.Rescan()

	got, err := h.Client.Reads.OneOffs(context.Background(), wirelist.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.OneOffs) != 2 {
		t.Fatalf("rows = %+v, want 2", got.OneOffs)
	}
	if !slices.ContainsFunc(got.OneOffs, func(r wirelist.OneOffListRow) bool { return r.SecondLine == "Shipped it." }) {
		t.Errorf("rows = %+v, want the done one-off's Result line", got.OneOffs)
	}
}

func TestOneOffList_OnlyTheCurrentAskingJudgeNeedsYouWithTheQuestion(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	for _, id := range []string{"01", "02", "03"} {
		write(t, store, "proj", tickets.OneOffsEpic, id, servertest.TicketOpts{Type: "judge", Status: "done", Result: "r" + id})
	}
	// Follow-up 01 asks through judge 02, so judge 01 is an older one of it. Follow-up
	// 02 was asked by judge 03 and has answered since.
	judgestest.WriteAskingFollowUp(t, store, "proj", "01", "proj:one-offs/02", "Which way?")
	judgestest.WriteAskingFollowUp(t, store, "proj", "02", "proj:one-offs/03", "Settled?")
	judgestest.AnswerFollowUp(t, store, "proj", "02", "proj:one-offs/09")

	got := map[string]wirelist.OneOffListRow{}
	for _, r := range list(t, store, nil) {
		got[r.Address] = r
	}
	if r := got["proj:one-offs/02"]; r.Status != wirelist.OneOffListStatusNeedsYou || r.SecondLine != "Which way?" {
		t.Errorf("current asking judge = %q %q, want Needs you with the question", r.Status, r.SecondLine)
	}
	for _, id := range []string{"01", "03"} {
		if r := got["proj:one-offs/"+id]; r.Status != wirelist.OneOffListStatusDone || r.SecondLine != "r"+id {
			t.Errorf("judge %s = %q %q, want Done with its result", id, r.Status, r.SecondLine)
		}
	}
	l := &oneofflist.Lister{ProjectCache: tickets.NewProjectCache(store, nil), Projects: diskProjects{store}}
	filtered, err := l.List(wirelist.Query{Statuses: []string{string(wirelist.OneOffListStatusNeedsYou)}})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.OneOffs) != 1 || filtered.OneOffs[0].Address != "proj:one-offs/02" {
		t.Errorf("Needs you filter = %+v, want only the asking judge", filtered.OneOffs)
	}
}
