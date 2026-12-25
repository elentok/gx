package judgeseed

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	code := m.Run()
	servertest.RemoveFakeCodex()
	os.Exit(code)
}

func epicsOf(sc *spec.Scenario, project, name string) []spec.Epic {
	var out []spec.Epic
	for _, e := range sc.Epics {
		if e.Project == project && e.Name == name {
			out = append(out, e)
		}
	}
	return out
}

func TestAddJudgingFollowUp_SeedsOneFollowUpItsJudgeAndTheQueue(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	done := []spec.Ticket{
		{ID: "1001", Slug: "f1001", Opts: servertest.TicketOpts{Status: "done"}},
		{ID: "1002", Slug: "f1002", Opts: servertest.TicketOpts{Status: "done"}},
	}
	sc := &spec.Scenario{}
	AddJudgingFollowUp(sc, "blog", "Fix the feed", 3*time.Hour, now, done)
	AddJudgingFollowUp(sc, "shop", "Fix the cart", time.Hour, now, nil)

	ups := epicsOf(sc, "blog", followUps)
	if len(ups) != 1 || len(ups[0].Tickets) != 3 {
		t.Fatalf("blog follow-ups epics = %d, want 1 with 3 tickets: %+v", len(ups), ups)
	}
	first := ups[0].Tickets[0].Opts
	if first.Title != "Fix the feed" {
		t.Errorf("title = %q", first.Title)
	}
	if want := stamp(now.Add(-3 * time.Hour)); first.CreatedAt != want {
		t.Errorf("CreatedAt = %q, want %q", first.CreatedAt, want)
	}
	if ups[0].Tickets[1].ID != "1001" || ups[0].Tickets[2].ID != "1002" {
		t.Errorf("done tickets = %q, %q", ups[0].Tickets[1].ID, ups[0].Tickets[2].ID)
	}

	offs := epicsOf(sc, "blog", oneOffs)
	if len(offs) != 1 || len(offs[0].Tickets) != 1 || offs[0].Tickets[0].Opts.Type != "judge" {
		t.Fatalf("blog one-offs = %+v, want one epic with one judge ticket", offs)
	}
	if n := len(epicsOf(sc, "shop", followUps)); n != 1 {
		t.Errorf("shop follow-ups epics = %d, want 1", n)
	}
	want := spec.JudgeSeed{Judge: "blog:one-offs/01", FollowUp: "blog:follow-ups/2001"}
	if len(sc.Judges) != 2 || sc.Judges[0] != want {
		t.Errorf("Judges = %+v, want first %+v", sc.Judges, want)
	}
	if !sc.Judge.Scripts["blog:one-offs/01"].Hold {
		t.Errorf("judge script not held: %+v", sc.Judge.Scripts)
	}
	if !slices.Equal(sc.Queue, []string{"blog:one-offs", "shop:one-offs"}) {
		t.Errorf("Queue = %v", sc.Queue)
	}
}
