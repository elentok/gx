package marketingflows

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/gxfixture/spec/statspage"
	"github.com/elentok/gx/tickets"
)

// historyDays are the days, counted back from the seed, on which each project's
// history epic merged and its Design finished. It is an independent copy of the
// seed's offsets on purpose: a seed change that moves a day fails the test and
// must be mirrored here by hand.
var historyDays = map[string]struct{ mergedAgo, designDoneAgo int }{
	webProject:    {mergedAgo: 5, designDoneAgo: 3},
	apiProject:    {mergedAgo: 3, designDoneAgo: 1},
	mobileProject: {mergedAgo: 1, designDoneAgo: 0},
}

func TestMarketingSeededStamps(t *testing.T) {
	r := start(t)
	rows := r.waitEpicRows(t)
	// The snapshot identifies ticket files without exposing all stored timestamps.
	done := r.storedTicket(t, oauthEpic+"/01")
	followUp := r.storedTicket(t, retryFollowUp)
	// A Needs you row shows when the question began waiting.
	decision := r.ticket(t, oauthDesign+"/01")
	oauthMap, err := tickets.ReadEpicTicketMD(filepath.Dir(filepath.Dir(decision.File)))
	if err != nil {
		t.Fatalf("read Design metadata for %s: %v", oauthDesign, err)
	}
	seededAt := r.running.SeededAt
	if seededAt.IsZero() {
		t.Fatal("marketing fixture has no seeded_at")
	}
	for _, stamp := range []struct {
		name   string
		got    time.Time
		offset time.Duration
	}{
		{oauthEpic + " started_at", rows[oauthEpic].TimeStart, -40 * time.Minute},
		{pushEpic + " started_at", rows[pushEpic].TimeStart, -15 * time.Minute},
		{oauthEpic + "/01 claimed_at", done.ClaimedAt, -90 * time.Minute},
		{oauthEpic + "/01 done_at", done.DoneAt, -30 * time.Minute},
		{middlewareEpic + " created_at", rows[middlewareEpic].CreatedAt, -2 * time.Hour},
		{retryFollowUp + " created_at", followUp.CreatedAt, -6 * time.Minute},
		{oauthDesign + " created_at", rows[oauthDesign].CreatedAt, -48 * time.Hour},
		{oauthDesign + " design_started_at", oauthMap.DesignStartedAt, -48 * time.Hour},
		{webhookDesign + " created_at", rows[webhookDesign].CreatedAt, -24 * time.Hour},
		{webhookDesign + " design_started_at", rows[webhookDesign].TimeStart, -24 * time.Hour},
		{darkModeDesign + " created_at", rows[darkModeDesign].CreatedAt, -72 * time.Hour},
		{darkModeDesign + " design_started_at", rows[darkModeDesign].TimeStart, -72 * time.Hour},
	} {
		want := seededAt.Add(stamp.offset)
		if delta := stamp.got.Sub(want).Abs(); delta > 3*time.Second {
			t.Errorf("%s = %s, want %s within 3s (delta %s)", stamp.name, stamp.got, want, delta)
		}
	}
	r.checkHistory(t)
}

// checkHistory checks the Throughput series and the history's stored stamps.
func (v marketingView) checkHistory(t *testing.T) {
	t.Helper()
	v.checkThroughputSeries(t)
	list := v.epicList(t)
	for _, project := range []string{webProject, apiProject, mobileProject} {
		v.checkArchivedProject(t, project, list)
	}
}

func (v marketingView) checkThroughputSeries(t *testing.T) {
	t.Helper()
	s := v.running.Stats(t, 30, "")
	first := len(s.Days) - 8
	tp := s.Throughput
	for name, series := range map[string][]int{
		"tickets_merged": tp.TicketsMerged, "epics_merged": tp.EpicsMerged, "designs_completed": tp.DesignsCompleted,
		"lines_added": tp.LinesAdded, "lines_removed": tp.LinesRemoved,
		"follow_ups_created": tp.FollowUpsCreated, "follow_ups_finished": tp.FollowUpsFinished,
		"forks_code_review": tp.ForksCodeReview, "forks_verify": tp.ForksVerify, "forks_other": tp.ForksOther,
	} {
		if sum(series[first:]) == 0 {
			t.Errorf("%s is all zero in the last 8 days", name)
		}
	}
	if w := tp.WaitingForDesign[first:]; slices.Min(w) == slices.Max(w) {
		t.Errorf("waiting_for_design is flat: %v", w)
	}
}

// checkArchivedProject checks one project's archived history and follow-ups.
func (v marketingView) checkArchivedProject(t *testing.T, project string, list wire.EpicList) {
	t.Helper()
	day := statspage.NewBuilder(v.running.SeededAt).At
	wantAt := func(name string, got time.Time, ago int) {
		t.Helper()
		if want := day(ago); got.Format(time.RFC3339) != want {
			t.Errorf("%s = %s, want %s", name, got.Format(time.RFC3339), want)
		}
	}
	store := filepath.Join(v.running.Root(), "data", "gx", "tickets", project)
	impl := tickets.LoadEpicAt(filepath.Join(store, ".archive", "history-impl"))
	design := tickets.LoadEpicAt(filepath.Join(store, ".archive", "history-design"))
	if len(impl.Tickets) != 6 || design.CompletedAt.IsZero() || design.CreatedAt.Equal(design.CompletedAt) {
		t.Fatalf("%s history = %d tickets, map created %s completed %s, want 6 tickets and a map completed on another day", project, len(impl.Tickets), design.CreatedAt, design.CompletedAt)
	}
	if impl.MergedAt.IsZero() || impl.LinesAdded == nil || impl.LinesRemoved == nil {
		t.Errorf("%s history epic = merged %s, lines %v/%v, want merged with lines", project, impl.MergedAt, impl.LinesAdded, impl.LinesRemoved)
	}
	for _, row := range list.Epics {
		if strings.HasPrefix(row.Address, project+":history-") {
			t.Errorf("sidebar lists archived history epic %s", row.Address)
		}
	}
	var doneAgo, forkAgo, forkCreatedAgo = -1, -1, -1
	for ago := 0; ago <= 7; ago++ {
		for _, tk := range impl.Tickets {
			if tk.Identifier == "03" && tk.DoneAt.Format(time.RFC3339) == day(ago) {
				doneAgo = ago
			}
			if tk.Identifier == "03a" && tk.DoneAt.Format(time.RFC3339) == day(ago) {
				forkAgo = ago
			}
			if tk.Identifier == "03a" && tk.CreatedAt.Format(time.RFC3339) == day(ago) {
				forkCreatedAgo = ago
			}
		}
	}
	if doneAgo < 0 || forkAgo < 0 || forkCreatedAgo < 0 {
		t.Errorf("%s done ticket, fork done and fork created days = %d/%d/%d, want each on a day of the rule", project, doneAgo, forkAgo, forkCreatedAgo)
	}
	wantAt(project+" merged_at", impl.MergedAt, historyDays[project].mergedAgo)
	wantAt(project+" Design completed_at", design.CompletedAt, historyDays[project].designDoneAgo)

	followUps := tickets.LoadEpicAt(filepath.Join(store, "follow-ups"))
	wantTickets := 2
	if project == apiProject {
		wantTickets = 3 // the judging follow-up and two done ones
		entries, err := os.ReadDir(store)
		if err != nil {
			t.Fatalf("read %s store: %v", project, err)
		}
		n := 0
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "follow-ups") {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s has %d follow-ups epics, want 1", project, n)
		}
	}
	if len(followUps.Tickets) != wantTickets {
		t.Errorf("%s follow-ups epic has %d follow-ups, want %d", project, len(followUps.Tickets), wantTickets)
	}
	for _, tk := range followUps.Tickets {
		if tk.IsDone() && tk.CreatedAt.Format("2006-01-02") == tk.DoneAt.Format("2006-01-02") {
			t.Errorf("%s/%s created and finished on the same day %s", project, tk.Identifier, tk.DoneAt)
		}
	}
}
