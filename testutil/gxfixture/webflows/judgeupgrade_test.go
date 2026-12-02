package webflows

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire/oneofflist"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
)

func TestJudgeUpgrade_HeldJudgesStartOldestFirstAndTheOldRecordsSurvive(t *testing.T) {
	t.Parallel()
	r := startWith(t, "judge", nil, "--shape", "upgrade")

	// One judge per unclaimed follow-up, oldest first, none for the claimed one.
	var titles []string
	testutil.WaitFor(t, judgeWait, "a judge per unclaimed follow-up", func() bool {
		titles = nil
		rows := r.oneOffRows(t)
		slices.SortFunc(rows, func(a, b oneofflist.OneOffListRow) int { return strings.Compare(a.Address, b.Address) })
		for _, row := range rows {
			if row.Type == "judge" {
				titles = append(titles, row.Title)
			}
		}
		return len(titles) == 3
	})
	want := []string{"Judge: Old follow-up 1001", "Judge: Old follow-up 1003", "Judge: Old follow-up 1004"}
	if !slices.Equal(titles, want) {
		t.Errorf("judges = %q, want %q", titles, want)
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
