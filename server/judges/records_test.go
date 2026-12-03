package judges_test

import (
	"net/url"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// Records already on disk must keep reading, so the keys are written literally.
func TestSavedRecordStillReads(t *testing.T) {
	t.Parallel()
	store, state := t.TempDir(), t.TempDir()
	write(t, store, "follow-ups", "05", "judged", servertest.TicketOpts{})
	closed := tickets.Address{Project: "proj", Epic: "one-offs", ID: "02"}
	for _, a := range []tickets.Address{judge, closed} {
		write(t, store, a.Epic, a.ID, "judge-"+a.ID, servertest.TicketOpts{Type: "judge"})
	}
	save := func(a tickets.Address, record string) {
		testutil.WriteFile(t, filepath.Join(state, "judges"), url.QueryEscape(a.String())+".json", record)
	}
	save(judge, `{"judge":"proj:one-offs/01","followUp":"proj:follow-ups/05","ready":true,`+
		`"moved_to":"proj:later/01","max_part":1234,"codex_home":"/codex/home"}`)
	save(closed, `{"judge":"proj:one-offs/02","followUp":"proj:follow-ups/05","closed":true}`)
	j := judges.New(judges.Deps{StateDir: state, Projects: storeProjects(store)})

	if got, err := j.Records.FollowUp(judge); err != nil || got != judged.String() {
		t.Errorf("FollowUp = %q, %v; want %s", got, err, judged)
	}
	if got := j.FollowUps.FollowUpOf(judge.String()); got != "proj:later/01" {
		t.Errorf("FollowUpOf = %q, want where the follow-up moved", got)
	}
	if got, err := j.Records.IsReady(judge); err != nil || !got {
		t.Errorf("IsReady = %v, %v; want true", got, err)
	}
	if got, err := j.Records.MaxPart(judge); err != nil || got != 1234 {
		t.Errorf("MaxPart = %d, %v; want 1234", got, err)
	}
	if got, err := j.Records.SavedCodexHome(judge); err != nil || got != "/codex/home" {
		t.Errorf("SavedCodexHome = %q, %v; want /codex/home", got, err)
	}
	// The follow-up names no current judge, so only the saved outcome can finish.
	for _, a := range []tickets.Address{judge, closed} {
		if err := j.FinishSaved(a); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(store, "proj", a.Epic, "issues", a.ID+"-judge-"+a.ID+".md")
		tk, err := schema.ParseTicket(path)
		if err != nil {
			t.Fatal(err)
		}
		if tk.IterationStatus != schema.IterationStatusFinished {
			t.Errorf("%s iteration status = %q, want finished", a, tk.IterationStatus)
		}
	}
}
