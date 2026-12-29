package rebase_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/merge/rebase"

	"github.com/elentok/gx/ralphloop/runlog"
)

func TestRebaseEvents_EachHelperAppendsOneEventOfItsType(t *testing.T) {
	pdir := t.TempDir()
	if err := os.Mkdir(filepath.Join(pdir, "e"), 0o755); err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		typ, ticket, reason, outcome string
		write                        func() error
	}{
		{"rebase-started", "", "", "", func() error { return rebase.Started(pdir, "e") }},
		{"rebase-step", "", "fetch", "", func() error { return rebase.Step(pdir, "e", "fetch") }},
		{"rebase-conflict", "", "s1: a.go, b.go", "", func() error { return rebase.ConflictStarted(pdir, "e", "s1", "a.go, b.go") }},
		{"rebase-conflict", "", "s1: a.go, b.go", "resolved", func() error { return rebase.ConflictEnded(pdir, "e", "s1", "a.go, b.go", "resolved") }},
		{"rebase-ticket-old-base", "03", "boom", "", func() error { return rebase.TicketOldBase(pdir, "e", "03", "boom") }},
		{"rebase-finished", "", "", "", func() error { return rebase.Finished(pdir, "e") }},
		{"rebase-failed", "", "s2: boom", "", func() error { return rebase.Failed(pdir, "e", "s2", "boom") }},
		{"rebase-push-refused", "", "non-fast-forward", "", func() error { return rebase.PushRefused(pdir, "e", "non-fast-forward") }},
		{"rebase-abandoned", "", "", "", func() error { return rebase.Abandoned(pdir, "e") }},
	}
	for _, s := range steps {
		if err := s.write(); err != nil {
			t.Fatalf("%s: %v", s.typ, err)
		}
	}
	log, _, err := runlog.ReadEvents(pdir, "e")
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != len(steps) {
		t.Fatalf("got %d events, want %d", len(log), len(steps))
	}
	for i, s := range steps {
		ev := log[i]
		if ev.Type != s.typ || ev.Ticket != s.ticket || ev.Reason != s.reason || ev.Outcome != s.outcome {
			t.Errorf("event %d = {%s %q %q %q}, want {%s %q %q %q}", i, ev.Type, ev.Ticket, ev.Reason, ev.Outcome, s.typ, s.ticket, s.reason, s.outcome)
		}
	}
}
