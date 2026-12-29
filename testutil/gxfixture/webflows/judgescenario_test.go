package webflows

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/server/wire/oneofflist"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
)

func (r *running) followUps(t *testing.T) followuplist.FollowUpList {
	t.Helper()
	var list followuplist.FollowUpList
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "follow-ups", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	return list
}

// urgentMarks reads the stored marks of a project's follow-ups, open and
// archived, by ticket id. Unmarked follow-ups are left out.
func (r *running) urgentMarks(t *testing.T, project string) map[string]schema.UrgentMark {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(r.Root(), "data", "gx", "tickets", project, "follow-ups*", "issues", "*.md"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no follow-up files in %s: %v", project, err)
	}
	marks := map[string]schema.UrgentMark{}
	for _, path := range paths {
		ticket, err := schema.ParseTicket(path)
		if err != nil {
			t.Fatal(err)
		}
		if ticket.UrgentMark != (schema.UrgentMark{}) {
			marks[string(ticket.ID)] = ticket.UrgentMark
		}
	}
	return marks
}

type judgeCounts struct{ asking, failed, judging, waiting, results, ready int }

func (r *running) judgeCounts(t *testing.T) judgeCounts {
	t.Helper()
	l := r.followUps(t)
	c := judgeCounts{len(l.Asking), len(l.Failed), len(l.Judging), len(l.Waiting), len(l.Results), 0}
	for _, e := range l.ReadyEpics {
		c.ready += e.FollowUps
	}
	return c
}

// Large: the server could read the seeded judges into wrong counts, marks or statuses, or move them on a tick;
// only a running server shows it.
func TestJudgeScenario_BoardHoldsEveryState(t *testing.T) {
	t.Parallel()
	r := startWith(t, "judge", nil)

	want := judgeCounts{asking: 2, failed: 1, judging: 2, waiting: 5, results: 5, ready: 6}
	testutil.WaitFor(t, 30*time.Second, "the seeded board", func() bool { return r.judgeCounts(t) == want })

	wantMarks := map[string]schema.UrgentMark{
		"1053": schema.AgentUrgentMark("Every Waiting epic hides its blocker, so the Person cannot tell what to unblock."),
		"1054": schema.PersonUrgentMark(),
		"1055": schema.AgentUrgentMark("A typed note is lost, and nothing else keeps a copy of it."),
		"1057": schema.AgentUrgentMark("A failed Schedule run cannot be started again in any other way."),
		"1059": schema.PersonUrgentMark(),
		"1060": schema.AgentUrgentMark("Every new search starts with old text that must be deleted first."),
	}
	if got := r.urgentMarks(t, judgeseed.Project); !maps.Equal(got, wantMarks) {
		t.Errorf("urgent marks = %v, want %v", got, wantMarks)
	}
	wantOther := map[string]schema.UrgentMark{"2001": schema.PersonUrgentMark()}
	if got := r.urgentMarks(t, judgeseed.OtherProject); !maps.Equal(got, wantOther) {
		t.Errorf("%s urgent marks = %v, want %v", judgeseed.OtherProject, got, wantOther)
	}

	meta, err := os.ReadFile(filepath.Join(r.Root(), "data", "gx", "tickets", judgeseed.Project, judgeseed.ReadyEpic, "ticket.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got := schema.Section(string(meta), "Summary"); got != readyepic.OpenSummary {
		t.Errorf("Ready epic ## Summary = %q, want %q:\n%s", got, readyepic.OpenSummary, meta)
	}

	// The two asking judges and the retry-exhausted one need the person.
	statuses := map[string]oneofflist.OneOffListStatus{}
	for _, row := range r.oneOffRows(t) {
		statuses[row.Address] = row.Status
		if row.Type == "research" && row.Title != judgeseed.ResearchTitle {
			t.Errorf("research one-off %q", row.Title)
		}
	}
	wantStatuses := map[string]oneofflist.OneOffListStatus{
		"gx:one-offs/01": oneofflist.OneOffListStatusDone, "gx:one-offs/02": oneofflist.OneOffListStatusNeedsYou,
		"gx:one-offs/03": oneofflist.OneOffListStatusNeedsYou, "gx:one-offs/04": oneofflist.OneOffListStatusNeedsYou,
		"gx:one-offs/05": oneofflist.OneOffListStatusRunning, "gx:one-offs/07": oneofflist.OneOffListStatusQueued,
		"gx:one-offs/08": oneofflist.OneOffListStatusQueued, "gx:one-offs/09": oneofflist.OneOffListStatusQueued,
		"dotfiles:one-offs/01": oneofflist.OneOffListStatusRunning,
	}
	if !maps.Equal(statuses, wantStatuses) {
		t.Errorf("one-off statuses = %v, want %v", statuses, wantStatuses)
	}

	// Nothing moves while the server ticks.
	var moved judgeCounts
	if testutil.Poll(3*time.Second, 200*time.Millisecond, func() bool { moved = r.judgeCounts(t); return moved != want }) {
		t.Errorf("counts moved to %+v, want %+v", moved, want)
	}
}

func TestJudgeScenario_EmptyHasNoFollowUpsAndKeepsWebPerf(t *testing.T) {
	t.Parallel()
	r := startWith(t, "judge", nil, "--shape", "empty")
	if got := r.judgeCounts(t); got != (judgeCounts{}) {
		t.Errorf("counts = %+v, want none", got)
	}
	if _, ok := r.epicRows(t)[judgeseed.WebPerf]; !ok {
		t.Errorf("epic %s is missing", judgeseed.WebPerf)
	}
}

func TestJudgeScenario_QueuedReadyEpicWaitsForASlot(t *testing.T) {
	t.Parallel()
	r := startWith(t, "judge", nil, "--shape", "queued")
	rows := r.waitRows(t, func(rows map[string]wire.EpicListRow) bool { return rows[judgeseed.ReadyEpic].Name != "" })
	// The epic list says "queued" for an epic holding a queue item that no slot runs.
	if got := rows[judgeseed.ReadyEpic].State; got != "queued" {
		t.Errorf("Ready epic state = %q, want queued", got)
	}
	if got := r.judgeCounts(t).ready; got != 0 {
		t.Errorf("a queued Ready epic still counts %d follow-ups as ready", got)
	}
	meta, err := os.ReadFile(filepath.Join(r.Root(), "data", "gx", "tickets", judgeseed.Project, judgeseed.ReadyEpic, "ticket.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(meta), readyepic.QueuedSummary) {
		t.Errorf("epic has no queued description:\n%s", meta)
	}
}

func TestJudgeScenario_UnknownShapeFails(t *testing.T) {
	t.Parallel()
	out, err := exec.Command(fixturetest.FixtureBin, "--gx", fixturetest.GxBin, "--fakeclaude", fixturetest.FakeBin, "--shape", "nope", "judge").CombinedOutput()
	if err == nil {
		t.Fatalf("--shape nope started:\n%s", out)
	}
	for _, shape := range judgeseed.Shapes {
		if !strings.Contains(string(out), shape) {
			t.Errorf("error does not list %q:\n%s", shape, out)
		}
	}
}
