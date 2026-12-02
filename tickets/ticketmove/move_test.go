package ticketmove

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/tickettest"
)

func planFrom(t *testing.T, root, epic, dst string, opts MoveOpts) (MovePlan, error) {
	t.Helper()
	epics, err := tickets.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range epics {
		if e.Name == epic {
			return PlanMove(root, tickets.Address{Project: "p", Epic: epic, ID: "01"}, e.Tickets[0], dst, "", opts)
		}
	}
	t.Fatalf("no epic %s", epic)
	return MovePlan{}, nil
}

func TestPlanMove_SourceKinds(t *testing.T) {
	const tk = "---\nid: \"01\"\nstatus: open\ntype: implement\noriginal_address: p:src/09\n---\n\n# 01\n"
	for _, tc := range []struct {
		name, meta string
		archive    bool
		refused    bool
	}{
		{"map without step", "kind: map\n", false, false},
		{"map charting", "kind: map\ndesign_step: chart\n", false, false},
		{"map past chart", "kind: map\ndesign_step: spec\n", false, true},
		{"map past chart archived", "kind: map\ndesign_step: spec\n", true, false},
		{"backlog", "kind: backlog\n", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			tickettest.WriteFile(t, filepath.Join(root, "src", "ticket.md"), "---\nstatus: open\n"+tc.meta+"---\n\n# src\n")
			tickettest.WriteFile(t, filepath.Join(root, "src", "issues", "01-a.md"), tk)
			tickettest.WriteFile(t, filepath.Join(root, "dst", "ticket.md"), "---\nstatus: open\nkind: backlog\n---\n\n# dst\n")
			tickettest.WriteFile(t, filepath.Join(root, "other", "issues", "01-b.md"),
				"---\nid: \"01\"\nstatus: done\ntype: implement\nblocked_by:\n  - src/01\n---\n\n# b\n")

			plan, err := planFrom(t, root, "src", "dst", MoveOpts{Archive: tc.archive})
			if tc.refused {
				var ae *tickets.AddressError
				if !errors.As(err, &ae) || ae.Code != tickets.CodeMoveMapSource || !strings.Contains(err.Error(), "Design has started") {
					t.Fatalf("err = %v, want %s", err, tickets.CodeMoveMapSource)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := ApplyMove(plan); err != nil {
				t.Fatal(err)
			}
			if b, err := os.ReadFile(filepath.Join(root, "other", "issues", "01-b.md")); err != nil || !strings.Contains(string(b), "dst/01") {
				t.Errorf("blocked_by not rewritten: %s, %v", b, err)
			}
			if b, err := os.ReadFile(plan.NewPath); err != nil || !strings.Contains(string(b), "original_address: p:src/09") {
				t.Errorf("original_address lost: %s, %v", b, err)
			}
		})
	}
}

func TestEnsureBacklog_CreatesOneDefaultForCallsAtOnce(t *testing.T) {
	root := t.TempDir()
	// A live and an archived epic each take a name.
	tickettest.WriteFile(t, filepath.Join(root, "backlog", "ticket.md"), "---\nstatus: open\nkind: loop\n---\n\n# backlog\n")
	tickettest.WriteFile(t, filepath.Join(root, ".archive", "backlog-2", "ticket.md"), "---\nstatus: open\nkind: backlog\n---\n\n# backlog-2\n")

	var wg sync.WaitGroup
	var got [4]string
	for i := range got {
		wg.Go(func() {
			name, err := EnsureBacklog(t.TempDir(), root, "")
			if err != nil {
				t.Error(err)
			}
			got[i] = name
		})
	}
	wg.Wait()

	if want := [4]string{"backlog-3", "backlog-3", "backlog-3", "backlog-3"}; got != want {
		t.Errorf("names = %q, want %q", got, want)
	}
	if names, err := tickets.BacklogNames(root); err != nil || !slices.Equal(names, []string{"backlog-3"}) {
		t.Errorf("backlogs = %q, %v; want the one default", names, err)
	}
	if text, err := os.ReadFile(filepath.Join(root, "backlog-3", "ticket.md")); err != nil ||
		!strings.Contains(string(text), "status: open") || !strings.Contains(string(text), defaultBacklogBody) {
		t.Errorf("ticket.md = %s, %v; want it open with its sentence", text, err)
	}
}

func TestEnsureBacklog_AskedForTheOfferedDefaultCreatesIt(t *testing.T) {
	root := t.TempDir()
	offered, err := BacklogChoices(root)
	if err != nil || len(offered) != 1 {
		t.Fatalf("choices = %q, %v", offered, err)
	}
	if got, err := EnsureBacklog(t.TempDir(), root, offered[0]); err != nil || got != offered[0] {
		t.Errorf("EnsureBacklog(%q) = %q, %v; want it created", offered[0], got, err)
	}
	if _, err := EnsureBacklog(t.TempDir(), t.TempDir(), "other"); err == nil {
		t.Error("a name that was not offered must still be refused")
	}
}

func TestEnsureBacklog_AProjectWithABacklogGetsNoNewOne(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"later", "someday"} {
		tickettest.WriteFile(t, filepath.Join(root, name, "ticket.md"), "---\nstatus: open\nkind: backlog\n---\n\n# "+name+"\n")
	}

	for want, name := range map[string]string{"": "later", "someday": "someday"} {
		if got, err := EnsureBacklog(t.TempDir(), root, want); err != nil || got != name {
			t.Errorf("EnsureBacklog(%q) = %q, %v; want %q", want, got, err, name)
		}
	}
	_, err := EnsureBacklog(t.TempDir(), root, "gone")
	var ae *tickets.AddressError
	if !errors.As(err, &ae) || !strings.Contains(err.Error(), "later, someday") {
		t.Errorf("err = %v, want a refusal with the current names", err)
	}
	if names, err := tickets.BacklogNames(root); err != nil || len(names) != 2 {
		t.Errorf("backlogs = %q, %v; want no new one", names, err)
	}
}

func TestPlanMove_IntoBacklog(t *testing.T) {
	root := t.TempDir()
	tickettest.WriteFile(t, filepath.Join(root, "src", "issues", "01-a.md"), "---\nid: \"01\"\nstatus: open\ntype: implement\n---\n\n# 01\n")
	tickettest.WriteFile(t, filepath.Join(root, "backlog", "ticket.md"), "---\nstatus: open\nkind: backlog\n---\n\n# backlog\n")
	plan, err := planFrom(t, root, "src", "backlog", MoveOpts{})
	if err != nil || plan.To.Epic != "backlog" {
		t.Fatalf("plan = %+v, err = %v", plan, err)
	}
}

func TestPlanMove_ClaimedStillRefusedOutOfCharting(t *testing.T) {
	root := t.TempDir()
	tickettest.WriteFile(t, filepath.Join(root, "src", "ticket.md"), "---\nstatus: open\nkind: map\n---\n\n# src\n")
	tickettest.WriteFile(t, filepath.Join(root, "src", "issues", "01-a.md"), "---\nid: \"01\"\nstatus: claimed\ntype: implement\n---\n\n# 01\n")
	tickettest.WriteFile(t, filepath.Join(root, "dst", "ticket.md"), "---\nstatus: open\n---\n\n# dst\n")
	_, err := planFrom(t, root, "src", "dst", MoveOpts{})
	var ae *tickets.AddressError
	if !errors.As(err, &ae) || ae.Code != tickets.CodeMoveStatus {
		t.Fatalf("err = %v, want %s", err, tickets.CodeMoveStatus)
	}
}

func TestRewriteMovedRef(t *testing.T) {
	for _, tc := range []struct{ ref, want string }{
		{"01", "src/01"},
		{"04a", "src/04a"},
		{"dst/02", "02"},
		{"mine:dst/02", "02"},
		{"other/02", "other/02"},
		{"ralph-loop/branch", "ralph-loop/branch"},
		{"main", "main"},
	} {
		if got := rewriteMovedRef(tc.ref, "src", "dst", "mine"); got != tc.want {
			t.Errorf("rewriteMovedRef(%q) = %q, want %q", tc.ref, got, tc.want)
		}
	}
}
