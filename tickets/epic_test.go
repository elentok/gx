package tickets

import (
	"path/filepath"
	"testing"
	"time"
)

func TestBacklogNames_ListsLiveBacklogsOnly(t *testing.T) {
	root := t.TempDir()
	for name, kind := range map[string]string{"ideas": "backlog", "work": "loop", "plan": "map", ".archive/old": "backlog"} {
		writeFile(t, filepath.Join(root, name, "ticket.md"), "---\nkind: "+kind+"\nstatus: open\n---\n# x\n")
	}
	got, err := BacklogNames(root)
	if err != nil || len(got) != 1 || got[0] != "ideas" {
		t.Errorf("BacklogNames = %v, %v, want [ideas]", got, err)
	}
	if got, err := BacklogNames(filepath.Join(root, "missing")); err != nil || len(got) != 0 {
		t.Errorf("missing dir = %v, %v, want none", got, err)
	}
}

func TestEpic_IsPlanEpic(t *testing.T) {
	for name, tc := range map[string]struct {
		epic Epic
		want bool
	}{
		"backlog":    {Epic{IsBacklog: true}, true},
		"initiative": {Epic{IsInitiative: true}, true},
		"map":        {Epic{IsMap: true}, false},
		"plain":      {Epic{}, false},
	} {
		if got := tc.epic.IsPlanEpic(); got != tc.want {
			t.Errorf("%s: IsPlanEpic = %v, want %v", name, got, tc.want)
		}
	}
}

func TestEpic_IsCharting(t *testing.T) {
	for _, c := range []struct {
		isMap bool
		step  string
		want  bool
	}{
		{true, "", true},
		{true, "chart", true},
		{true, "spec", false},
		{false, "", false},
		{false, "chart", false},
	} {
		if got := (Epic{IsMap: c.isMap, DesignStep: c.step}).IsCharting(); got != c.want {
			t.Errorf("map=%v step=%q = %v, want %v", c.isMap, c.step, got, c.want)
		}
	}
}

func TestEpic_DirtyTrunkSuperseded(t *testing.T) {
	for _, c := range []struct {
		name string
		e    Epic
		want bool
	}{
		{"PR and dirty-trunk", Epic{PRNumber: 5, MergeBlockKind: "dirty-trunk"}, true},
		{"no PR and dirty-trunk", Epic{MergeBlockKind: "dirty-trunk"}, false},
		{"PR and pr-dirty-trunk", Epic{PRNumber: 5, MergeBlockKind: "pr-dirty-trunk"}, false},
		{"PR and no kind", Epic{PRNumber: 5}, false},
		{"PR and needs-rebase", Epic{PRNumber: 5, MergeBlockKind: "needs-rebase"}, false},
	} {
		if got := c.e.DirtyTrunkSuperseded(); got != c.want {
			t.Errorf("%s = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestEpic_HoldsLoopWork(t *testing.T) {
	for _, c := range []struct {
		name string
		e    Epic
		want bool
	}{
		{"loop", Epic{}, true},
		{"map", Epic{IsMap: true}, false},
		{"backlog", Epic{IsBacklog: true}, false},
	} {
		if got := c.e.HoldsLoopWork(); got != c.want {
			t.Errorf("%s = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestEpic_QueueRefusal(t *testing.T) {
	for _, c := range []struct {
		name, status string
		want         QueueRefusal
	}{
		{"open", "open", QueueRefusalNone},
		{"one-offs", "open", QueueRefusalNone},
		{"follow-ups", "open", QueueRefusalFollowUps},
		{"follow-ups-archived", "open", QueueRefusalFollowUps},
		{"gx:follow-ups", "open", QueueRefusalFollowUps},
		{"epic", "draft", QueueRefusalNotOpen},
		{"epic", "done", QueueRefusalNotOpen},
		{"epic", "cancelled", QueueRefusalNotOpen},
		{"epic", "", QueueRefusalNotOpen},
	} {
		if got := (Epic{Name: c.name, Status: c.status}).QueueRefusal(); got != c.want {
			t.Errorf("%s (%q) = %q, want %q", c.name, c.status, got, c.want)
		}
	}
}

func TestEpic_AllDone(t *testing.T) {
	cases := []struct {
		name    string
		tickets []Ticket
		want    bool
	}{
		{"zero tickets", nil, false},
		{"all done", []Ticket{{Number: 1, Status: "done"}, {Number: 2, Status: "done"}}, true},
		{"one open", []Ticket{{Number: 1, Status: "done"}, {Number: 2, Status: "open"}}, false},
	}

	for _, c := range cases {
		epic := Epic{Tickets: c.tickets}
		if got := epic.AllDone(); got != c.want {
			t.Errorf("%s: AllDone() = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestEpic_CompletionDuration(t *testing.T) {
	started := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	completed := started.Add(2*time.Hour + 15*time.Minute)

	both := Epic{StartedAt: started, CompletedAt: completed}
	if dur, ok := both.CompletionDuration(); !ok || dur != 2*time.Hour+15*time.Minute {
		t.Errorf("both timestamps set: got dur=%v ok=%v, want 2h15m/true", dur, ok)
	}

	missingCompleted := Epic{StartedAt: started}
	if _, ok := missingCompleted.CompletionDuration(); ok {
		t.Errorf("missing completed_at: got ok=true, want false")
	}

	missingStarted := Epic{CompletedAt: completed}
	if _, ok := missingStarted.CompletionDuration(); ok {
		t.Errorf("missing started_at: got ok=true, want false")
	}

	neither := Epic{}
	if _, ok := neither.CompletionDuration(); ok {
		t.Errorf("neither timestamp set: got ok=true, want false")
	}
}
