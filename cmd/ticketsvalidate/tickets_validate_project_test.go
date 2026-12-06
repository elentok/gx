package ticketsvalidate

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
)

func TestExecute_TicketsValidate_ReportsErrorInSiblingEpic(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := cmdtest.WriteEpicTicket(t, dir, "a", "01-first.md", cmdtest.TicketFrontmatter("01", ""))
	cmdtest.WriteEpicTicket(t, dir, "b", "01-broken.md", cmdtest.TicketFrontmatter("01", "blocked_by:\n  - \"09\"\n"))

	d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)
	err := execute(t, []string{"tickets", "validate", path}, d)
	if err == nil {
		t.Fatal("expected the sibling epic's dangling blocked_by to fail validate, got nil")
	}
	if want := `blocked_by "09" names no ticket in this epic`; !strings.Contains(err.Error(), want) {
		t.Errorf("error = %q, want it to contain %q", err, want)
	}
}

func TestExecute_TicketsValidate_FileOverlap(t *testing.T) {
	t.Parallel()
	const where = "## Where to look\n\n`docs/shared.md`\n"
	dir := t.TempDir()
	first := cmdtest.WriteEpicTicket(t, dir, "e", "01-first.md", cmdtest.TicketFrontmatter("01", "")+where)
	cmdtest.WriteEpicTicket(t, dir, "e", "02-second.md", cmdtest.TicketFrontmatter("02", "")+where)
	apart := cmdtest.WriteEpicTicket(t, dir, "e", "03-apart.md", cmdtest.TicketFrontmatter("03", ""))
	validate := func(args ...string) error {
		d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)
		return execute(t, append([]string{"tickets", "validate"}, args...), d)
	}

	if err := validate(first); err == nil || !strings.Contains(err.Error(), "01 and 02 both name docs/shared.md") {
		t.Errorf("colliding ticket: err = %v", err)
	}
	if err := validate(first, "--allow-file-overlap"); err != nil {
		t.Errorf("override: %v", err)
	}
	if err := validate(apart); err != nil {
		t.Errorf("a ticket outside the collision: %v", err)
	}
}

func TestExecute_TicketsValidate_EpicWithoutTicketsValidatesAsEpic(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	epicFile := cmdtest.WriteEpicTicket(t, dir, "m", "01-x.md", cmdtest.TicketFrontmatter("01", ""))
	// Drop the only ticket so the epic is just its own ticket.md.
	if err := os.Remove(epicFile); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "m", "ticket.md")
	cmdtest.WriteTicketFile(t, path, "---\nkind: map\nstatus: open\n---\n# Map\n")

	d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)
	if err := execute(t, []string{"tickets", "validate", path}, d); err != nil {
		t.Fatalf("a map epic with no tickets should validate: %v", err)
	}

	cmdtest.WriteTicketFile(t, path, "---\nkind: map\nstatus: open\ndesign_step: nonsense\n---\n# Map\n")
	if err := execute(t, []string{"tickets", "validate", path}, d); err == nil {
		t.Fatal("expected a bad epic design_step to fail validate, got nil")
	}
}

func TestExecute_TicketsValidate_BacklogEpicValidatesClean(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "a", "ticket.md")
	cmdtest.WriteEpicTicket(t, dir, "a", "01-first.md", cmdtest.TicketFrontmatter("01", ""))
	cmdtest.WriteTicketFile(t, path, "---\nkind: backlog\nstatus: open\n---\n# Backlog\n")

	d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)
	if err := execute(t, []string{"tickets", "validate", path}, d); err != nil {
		t.Fatalf("a project holding a backlog should validate: %v", err)
	}
}

func TestExecute_TicketsValidate_DoneTicketSkipsGraphChecks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := cmdtest.WriteEpicTicket(t, dir, "e", "01-old.md",
		"---\nid: \"01\"\nstatus: done\ntype: implement\nblocked_by:\n  - \"09\"\n---\nBody.\n")

	d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)
	if err := execute(t, []string{"tickets", "validate", path}, d); err != nil {
		t.Fatalf("a done ticket with a dangling blocker should pass: %v", err)
	}
}

func TestExecute_TicketsValidate_DoneTicketStillFailsPerFileChecks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := cmdtest.WriteEpicTicket(t, dir, "e", "01-old.md", "---\nid: \"01\"\nstatus: done\ntype: nonsense\n---\nBody.\n")

	d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)
	if err := execute(t, []string{"tickets", "validate", path}, d); err == nil {
		t.Fatal("expected a per-file error for a done ticket with a bad type, got nil")
	}
}

func TestExecute_TicketsValidate_FailsOnMissingMock(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := cmdtest.WriteEpicTicket(t, dir, "m-impl", "01-a.md",
		cmdtest.TicketFrontmatter("01", "")+"\n## Mock check\n\n- $(gx tickets root)/mocks/01.html, calm\n")
	if err := os.MkdirAll(filepath.Join(dir, "m"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmdtest.WriteTicketFile(t, filepath.Join(dir, "m", "ticket.md"),
		"---\nkind: map\nstatus: open\nslices:\n  - {epic: m-impl, branch: m-impl}\n---\n\n# m\n")

	d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)
	err := execute(t, []string{"tickets", "validate", path}, d)
	if err == nil {
		t.Fatal("expected a missing mock to fail validate, got nil")
	}
	if want := "expected " + filepath.Join(dir, "m", "mocks", "01.html"); !strings.Contains(err.Error(), want) {
		t.Errorf("error = %q, want it to contain %q", err, want)
	}
}

func TestExecute_TicketsValidate_FailsOnMissingSliceEpic(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "m", "ticket.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	cmdtest.WriteTicketFile(t, path,
		"---\nkind: map\nstatus: open\nslices:\n  - {epic: gone-impl, branch: gone-impl}\n---\n\n# m\n")

	d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)
	err := execute(t, []string{"tickets", "validate", path}, d)
	if err == nil {
		t.Fatal("expected a missing listed epic to fail validate, got nil")
	}
	if want := `"gone-impl"`; !strings.Contains(err.Error(), want) {
		t.Errorf("error = %q, want it to contain %q", err, want)
	}
}

func TestExecute_TicketsValidate_AllReportsErrorsAcrossProjects(t *testing.T) {
	store := cmdtest.IsolateTicketStore(t)
	good := cmdtest.AddProject(t, store, "good", "/repo/good")
	bad := cmdtest.AddProject(t, store, "bad", "/repo/bad")
	cmdtest.WriteEpicTicket(t, good, "e", "01-first.md", cmdtest.TicketFrontmatter("01", ""))
	cmdtest.WriteEpicTicket(t, bad, "e", "01-broken.md", cmdtest.TicketFrontmatter("01", "blocked_by:\n  - \"09\"\n"))

	_, err := runIn(t, t.TempDir(), "tickets", "validate", "--all")
	if err == nil {
		t.Fatal("expected --all to report the bad project's error, got nil")
	}
	if want := `blocked_by "09" names no ticket in this epic`; !strings.Contains(err.Error(), want) {
		t.Errorf("error = %q, want it to contain %q", err, want)
	}
}

func TestExecute_TicketsValidate_AllPassesCleanStore(t *testing.T) {
	store := cmdtest.IsolateTicketStore(t)
	good := cmdtest.AddProject(t, store, "good", "/repo/good")
	cmdtest.WriteEpicTicket(t, good, "e", "01-first.md", cmdtest.TicketFrontmatter("01", ""))

	if _, err := runIn(t, t.TempDir(), "tickets", "validate", "--all"); err != nil {
		t.Fatalf("validate --all: %v", err)
	}
}
