package webflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire/oneofflist"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
)

// Large: the start order and old records only show across a real server upgrade.
func TestJudgeUpgrade_HeldJudgesStartOldestFirstAndTheOldRecordsSurvive(t *testing.T) {
	t.Parallel()
	r := startWith(t, "judge", nil, "--shape", "upgrade")

	// One judge per unclaimed follow-up, none for the claimed one. Every judge is
	// held and only two run at once, so the claimed ones show who started first.
	var claimed, waiting []string
	testutil.WaitFor(t, judgeWait, "two claimed judges and one waiting", func() bool {
		claimed, waiting = nil, nil
		for _, row := range r.oneOffRows(t) {
			switch {
			case row.Type != "judge":
			case row.Status == oneofflist.OneOffListStatusRunning:
				claimed = append(claimed, row.Title)
			case row.Status == oneofflist.OneOffListStatusQueued:
				waiting = append(waiting, row.Title)
			}
		}
		return len(claimed) == 2 && len(waiting) == 1
	})
	slices.Sort(claimed)
	if want := []string{"Judge: Old follow-up 1001", "Judge: Old follow-up 1003"}; !slices.Equal(claimed, want) {
		t.Errorf("claimed judges = %q, want %q", claimed, want)
	}
	if want := []string{"Judge: Old follow-up 1004"}; !slices.Equal(waiting, want) {
		t.Errorf("waiting judges = %q, want %q", waiting, want)
	}

	record, err := os.ReadFile(filepath.Join(r.Root(), judgeseed.OldTriageRecord))
	if err != nil || string(record) != judgeseed.OldTriageRecordContent {
		t.Errorf("old Triage record changed: %v\n%s", err, record)
	}

	// The migration commit changes only the applied list.
	store := r.Root() + "/data/gx/tickets"
	out, err := exec.Command("git", "-C", store, "show", "--name-only", "--format=%s", "HEAD").CombinedOutput()
	if err != nil {
		t.Fatalf("git show: %v\n%s", err, out)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n")[1:] {
		if line != "" && strings.HasPrefix(line, judgeseed.Demo+"/") && line != judgeseed.Demo+"/applied-migrations.txt" {
			t.Errorf("the migration commit changed %s, want only the applied list", line)
		}
	}
	applied, err := os.ReadFile(store + "/" + judgeseed.Demo + "/applied-migrations.txt")
	if err != nil || !strings.Contains(string(applied), judgeseed.JudgeStep) {
		t.Errorf("applied list lacks %s: %v\n%s", judgeseed.JudgeStep, err, applied)
	}

	// The old sessions list and open, and the old cost shows under Triage.
	list := r.Gx(t, "agents", "list", "--json")
	for _, key := range []string{judgeseed.OldTriageSession, judgeseed.OldTriageSession2} {
		id := r.Filers[key].Session
		if !strings.Contains(list, id) {
			t.Errorf("session %s (%s) is not listed", key, id)
		}
		r.Gx(t, "agents", "chat", id)
	}
	if stats := r.Gx(t, "server", "stats", "--json"); !strings.Contains(stats, `"Triage"`) {
		t.Errorf("stats has no Triage group:\n%s", stats)
	}

	// Release the holds: the judges end and the Judge cost shows.
	if err := os.Remove(r.HoldFile); err != nil {
		t.Fatal(err)
	}
	r.fileFollowUp(t, judgeseed.Demo, "alpha", "ready estimate=2000")
	res := r.waitResult(t, "alpha")
	if strings.Contains(res.Ticket, judgeseed.OldReadyEpic) {
		t.Errorf("the new ready follow-up joined the old ready epic: %s", res.Ticket)
	}
	if stats := r.Gx(t, "server", "stats", "--json"); !strings.Contains(stats, `"Judge"`) || !strings.Contains(stats, `"Triage"`) {
		t.Errorf("stats lacks Judge or Triage:\n%s", stats)
	}
	if got := strings.ToLower(r.Gx(t, "server", "epics", "--all-finished")); strings.Contains(got, "judge") {
		t.Errorf("a judge shows as a finished epic:\n%s", got)
	}
}
