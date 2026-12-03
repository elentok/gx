package ticketmove

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/tickets/tickettest"
)

const movedTicket = "---\nid: \"01\"\nstatus: open\ntype: implement\n---\n\n# 01 — One\n"

func TestApplyMove_CarriesLogAndToleratesNone(t *testing.T) {
	for _, withLog := range []bool{true, false} {
		root := t.TempDir()
		oldPath := filepath.Join(root, "src", "issues", "01-one.md")
		tickettest.WriteFile(t, oldPath, movedTicket)
		const log = "{\"a\":1}\n{\"b\":2}\n"
		if withLog {
			tickettest.WriteFile(t, ticketlog.LogPath(oldPath), log)
		}
		src := tickets.Ticket{Identifier: "01", Path: oldPath}
		tickettest.WriteFile(t, filepath.Join(root, "dst", "issues", ".keep"), "")

		a := tickets.Address{Project: "p", Epic: "src", ID: "01"}
		p, err := PlanMove(root, a, src, "dst", "", MoveOpts{})
		if err != nil {
			t.Fatalf("plan: %v", err)
		}
		if err := ApplyMove(p); err != nil {
			t.Fatalf("apply (log=%v): %v", withLog, err)
		}
		got, err := os.ReadFile(ticketlog.LogPath(p.NewPath))
		if withLog && (err != nil || string(got) != log) {
			t.Errorf("moved log = %q, %v; want %q", got, err, log)
		}
		if !withLog && !os.IsNotExist(err) {
			t.Errorf("a log appeared from nowhere: %v", err)
		}
		if _, err := os.Stat(ticketlog.LogPath(oldPath)); !os.IsNotExist(err) {
			t.Errorf("old log still there: %v", err)
		}
	}
}

func TestApplyMove_WaitsForProjectMigration(t *testing.T) {
	tickettest.RequireWaitsForProjectMigration(t, func(t *testing.T, root string) (string, func() error) {
		project := filepath.Join(root, "proj")
		oldPath := filepath.Join(project, "src", "issues", "01-one.md")
		tickettest.WriteFile(t, filepath.Join(project, "project.json"), "{}")
		tickettest.WriteFile(t, oldPath, movedTicket)
		tickettest.WriteFile(t, filepath.Join(project, "dst", "issues", ".keep"), "")
		return project, func() error {
			p, err := PlanMove(project, tickets.Address{Project: "p", Epic: "src", ID: "01"}, tickets.Ticket{Identifier: "01", Path: oldPath}, "dst", "", MoveOpts{})
			if err != nil {
				return err
			}
			return ApplyMove(p)
		}
	})
}

func TestRewriteRefsInFile_WaitsForProjectMigration(t *testing.T) {
	tickettest.RequireWaitsForProjectMigration(t, func(t *testing.T, root string) (string, func() error) {
		project := filepath.Join(root, "proj")
		path := filepath.Join(project, "epic", "issues", "02-two.md")
		tickettest.WriteFile(t, filepath.Join(project, "project.json"), "{}")
		tickettest.WriteFile(t, path, "---\nid: \"02\"\nstatus: open\ntype: implement\nblocked_by:\n  - \"01\"\n---\n\n# 02\n")
		return project, func() error {
			changed, err := RewriteRefsInFile(path, func(ref string) string { return "epic/" + ref })
			if err == nil && !changed {
				err = os.ErrInvalid
			}
			return err
		}
	})
}

func TestApplyMove_AFailedRefRewriteUndoesTheMove(t *testing.T) {
	root := t.TempDir()
	oldPath := filepath.Join(root, "src", "issues", "01-one.md")
	// A finished ticket keeps a cross-epic ref unchecked, so the plan passes.
	const holder = "---\nid: \"02\"\nstatus: done\ntype: implement\nblocked_by: [src/01]\n---\n\n# 02\n"
	earlier := filepath.Join(root, "aaa", "issues", "02-two.md")
	locked := filepath.Join(root, "zzz", "issues", "02-two.md")
	files := map[string]string{oldPath: movedTicket, ticketlog.LogPath(oldPath): "log\n", earlier: holder, locked: holder}
	for path, content := range files {
		tickettest.WriteFile(t, path, content)
	}
	tickettest.WriteFile(t, filepath.Join(root, "dst", "issues", ".keep"), "")
	a := tickets.Address{Project: "p", Epic: "src", ID: "01"}
	p, err := PlanMove(root, a, tickets.Ticket{Identifier: "01", Path: oldPath}, "dst", "", MoveOpts{})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if err := os.Chmod(filepath.Dir(locked), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Dir(locked), 0o755) })

	err = ApplyMove(p)

	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("apply err = %v, want the ref rewrite's permission error", err)
	}
	if _, err := os.Stat(p.NewPath); !os.IsNotExist(err) {
		t.Errorf("the new ticket stayed: %v", err)
	}
	for path, want := range files {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", path, got, err, want)
		}
	}
}

// A ticket's blocker in another epic, archived or not, is refused: the moved
// ticket holds a cross-epic ref, so the plan breaks the project.
func TestPlanMove_CrossEpicBlockerIsRefused(t *testing.T) {
	root := t.TempDir()
	oldPath := filepath.Join(root, "src", "issues", "01-one.md")
	tickettest.WriteFile(t, oldPath, "---\nid: \"01\"\nstatus: open\ntype: implement\nblocked_by:\n  - gone/01\n---\n\n# 01 — One\n")
	tickettest.WriteFile(t, filepath.Join(root, "dst", "issues", ".keep"), "")
	tickettest.WriteFile(t, filepath.Join(root, ".archive", "gone", "issues", ".keep"), "")

	a := tickets.Address{Project: "p", Epic: "src", ID: "01"}
	_, err := PlanMove(root, a, tickets.Ticket{Identifier: "01", Path: oldPath}, "dst", "", MoveOpts{})
	var ae *tickets.AddressError
	if !errors.As(err, &ae) || ae.Code != tickets.CodeMoveBrokenProj || !strings.Contains(err.Error(), "a ticket may only be blocked by tickets in its own epic") {
		t.Fatalf("plan err = %v, want %s with the cross-epic refusal", err, tickets.CodeMoveBrokenProj)
	}
}

// Two logs are two histories: a move may not replace one.
func TestMove_NeverOverwritesALogAtTheDestination(t *testing.T) {
	root := t.TempDir()
	oldPath := filepath.Join(root, "src", "issues", "01-one.md")
	newPath := filepath.Join(root, "dst", "issues", "01-one.md")
	tickettest.WriteFile(t, oldPath, movedTicket)
	tickettest.WriteFile(t, ticketlog.LogPath(oldPath), "old\n")
	tickettest.WriteFile(t, ticketlog.LogPath(newPath), "new\n")
	tickettest.WriteFile(t, filepath.Join(root, "dst", "issues", ".keep"), "")
	from := tickets.Address{Project: "p", Epic: "src", ID: "01"}

	p, err := PlanMove(root, from, tickets.Ticket{Identifier: "01", Path: oldPath}, "dst", "", MoveOpts{})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if err := ApplyMove(p); err == nil {
		t.Error("apply succeeded over an existing log")
	}
	for path, want := range map[string]string{ticketlog.LogPath(oldPath): "old\n", ticketlog.LogPath(newPath): "new\n", oldPath: movedTicket} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", path, got, err, want)
		}
	}
	if _, err := os.Stat(newPath); !os.IsNotExist(err) {
		t.Errorf("a refused apply wrote the new ticket: %v", err)
	}
}
