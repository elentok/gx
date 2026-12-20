package rebasenote_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/sched/rebasenote"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

var rebasedLaunch = rebasenote.Launch{
	Note:      &rebasenote.Note{NewBase: "abc123", Files: []string{"a.go", "b/c.go"}},
	WipUndone: true,
}

func TestResumePrompt_HoldsEveryAnchor(t *testing.T) {
	t.Parallel()
	got := rebasenote.ResumePrompt(rebasedLaunch)
	for _, want := range []string{"rebased onto the new main", "abc123", "WIP commit was undone", "- a.go", "- b/c.go", "Re-read", "git add -A"} {
		if !strings.Contains(got, want) {
			t.Errorf("resume prompt lacks %q:\n%s", want, got)
		}
	}
}

func TestFreshRebaseNote_ColdStartFacts(t *testing.T) {
	t.Parallel()
	got := rebasenote.FreshNote(rebasedLaunch, tickets.Ticket{Type: "implement"})
	for _, want := range []string{"rebased onto the new main", "- a.go", "Earlier uncommitted edits are in the worktree"} {
		if !strings.Contains(got, want) {
			t.Errorf("fresh note lacks %q:\n%s", want, got)
		}
	}
	if got := rebasenote.FreshNote(rebasenote.Launch{}, tickets.Ticket{Type: "implement"}); got != "" {
		t.Errorf("unrebased note = %q, want empty", got)
	}
	ci := rebasenote.FreshNote(rebasenote.Launch{}, tickets.Ticket{Type: string(schema.TypeCIFix)})
	if !strings.Contains(ci, "are your own") {
		t.Errorf("ci-fix note = %q, want the own-edits line", ci)
	}
}

func TestFreshNote_WipUndoneWithoutRebaseNoteSaysEditsAreYours(t *testing.T) {
	t.Parallel()
	got := rebasenote.FreshNote(rebasenote.Launch{WipUndone: true}, tickets.Ticket{Type: "implement"})
	for _, want := range []string{"are your own", "git add -A"} {
		if !strings.Contains(got, want) {
			t.Errorf("fresh note lacks %q:\n%s", want, got)
		}
	}
}

func TestStoppedSession_LastRecordedIDOnlyWhenStopped(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	a := tickets.Address{Project: "proj", Epic: "e", ID: "03"}
	path := filepath.Join(store, "e", "issues", "03-x.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nid: 03\nstatus: open\ntype: implement\nsession_ids: [\"old\", \"stop\"]\n---\n\n# T\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	tk := tickets.Ticket{Path: path, Type: "implement"}
	if got := rebasenote.Session(store, a, tk); got != "" {
		t.Fatalf("unrebased session = %q, want cold", got)
	}
	if err := rebasenote.WriteStopped(store, a); err != nil {
		t.Fatal(err)
	}
	if got := rebasenote.Session(store, a, tk); got != "stop" {
		t.Fatalf("stopped session = %q, want the last recorded id", got)
	}
	tk.Type = string(schema.TypeCIFix)
	if got := rebasenote.Session(store, a, tk); got != "" {
		t.Fatalf("ci-fix session = %q, want cold", got)
	}
}
