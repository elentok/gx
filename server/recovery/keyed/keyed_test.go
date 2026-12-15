package keyed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/recovery"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
)

func spec(key string) ticketwrite.FollowUp {
	return ticketwrite.FollowUp{Slug: strings.ReplaceAll(key, "/", "-"), Title: "Red " + key, Source: "S.", Problem: "P.", SuggestedFix: "F.", Key: key}
}

func issues(t *testing.T, epic string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(epic, "issues", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func body(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return schema.ParseBody(string(raw))
}

func file(t *testing.T, epic, key, note string) string {
	t.Helper()
	path, err := recovery.FileKeyed(epic, spec(key), note)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func write(t *testing.T, path string, tk schema.Ticket, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := schema.MarshalTicket(tk, text)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFileKeyed_MissingEpicIsCreatedAsDraftWithTheDedupeLine(t *testing.T) {
	t.Parallel()
	epic := filepath.Join(t.TempDir(), "proj", "test-health")

	path := file(t, epic, "red/a", "note")

	tk, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatal(err)
	}
	if tk.Status != schema.StatusDraft || tk.Type != schema.TypeResearch || tk.Category != schema.CategoryBug {
		t.Errorf("ticket = %+v, want a draft research bug", tk)
	}
	if !strings.Contains(body(t, path), "Dedupe key: red/a") {
		t.Errorf("no dedupe line:\n%s", body(t, path))
	}
	if raw, err := os.ReadFile(filepath.Join(epic, "ticket.md")); err != nil || !strings.Contains(string(raw), "draft") {
		t.Errorf("epic ticket.md = %q, %v; want a draft epic", raw, err)
	}
}

func TestFileKeyed_RepeatOnOpenDraftAddsTheCallersNote(t *testing.T) {
	t.Parallel()
	epic := filepath.Join(t.TempDir(), "proj", "test-health")
	first := file(t, epic, "red/a", "")

	again := file(t, epic, "red/a", "Seen again; merged since: alpha, beta.")

	if again != first || len(issues(t, epic)) != 1 {
		t.Fatalf("noted %s, want %s and one ticket; have %v", again, first, issues(t, epic))
	}
	if !strings.Contains(body(t, first), "Seen again; merged since: alpha, beta.") {
		t.Errorf("note missing:\n%s", body(t, first))
	}
}

func TestFileKeyed_DifferentKeyFilesASecondTicket(t *testing.T) {
	t.Parallel()
	epic := filepath.Join(t.TempDir(), "proj", "test-health")
	a := file(t, epic, "red/a", "n")
	b := file(t, epic, "red/b", "n")

	if a == b || len(issues(t, epic)) != 2 {
		t.Errorf("tickets %v, want two", issues(t, epic))
	}
}

func TestFileKeyed_RepeatOnAnUnbuiltTicketNotesIt(t *testing.T) {
	t.Parallel()
	project := filepath.Join(t.TempDir(), "proj")
	epic := filepath.Join(project, "test-health")
	first := file(t, epic, "red/a", "")
	// Only a closed follow-up in the follow-ups archive is found as a source.
	addr := "proj:follow-ups/01"
	closed := filepath.Join(project, "follow-ups-archived", "issues", "01-red.md")
	write(t, closed, schema.Ticket{ID: "01", Status: schema.StatusCancelled, Type: schema.TypeResearch, OriginalAddress: schema.OriginalAddresses{addr}},
		"\n# 01 — Red\n\n## Problem\n\nP.\n\n## Evidence\n\nDedupe key: red/a\n\n## Resolution\n\n- reason: promoted\n")
	if err := os.WriteFile(filepath.Join(project, "follow-ups-archived", "ticket.md"), []byte("---\nstatus: open\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	ready := filepath.Join(project, "ready", "issues", "01-fix.md")
	write(t, ready, schema.Ticket{ID: "01", Status: schema.StatusOpen, Type: schema.TypeImplement, OriginalAddress: schema.OriginalAddresses{addr}},
		readyepic.Render("Fix", "## What to build\n\nBuild it.\n", readyepic.FollowUp{Address: addr, Evidence: "evidence"}))
	if err := os.WriteFile(filepath.Join(project, "ready", "ticket.md"), []byte("---\nstatus: open\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := file(t, epic, "red/a", "Seen again on the unbuilt one.")

	if got != ready || !strings.Contains(body(t, ready), "Seen again on the unbuilt one.") {
		t.Errorf("noted %s, want %s with the note:\n%s", got, ready, body(t, ready))
	}
	if n := len(issues(t, epic)); n != 0 {
		t.Errorf("%d tickets filed, want none", n)
	}
}
