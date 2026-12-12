package spendcollect_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/spendcollect"
)

// writeFamily writes a root rollout "r" and a child "c" of it, plus an
// unrelated rollout "o" whose cwd is the same as the root's.
func writeFamily(f *fixture) {
	f.write("sessions/r.jsonl", metaLine("r", "", false), turn("gpt-5.5"), tc(time.Second, 1000, 100, 1000, 100))
	f.write("sessions/c.jsonl", metaLine("c", "r", false), turn("gpt-5.5"), tc(2*time.Second, 500, 50, 500, 50))
	f.write("sessions/o.jsonl", metaLine("o", "", false), turn("gpt-5.5"), tc(time.Second, 10, 1, 10, 1))
}

func TestFillCodexGroupFromEvidence(t *testing.T) {
	f := newFixture(t)
	writeFamily(f)
	f.fillWith(map[string]string{"r": "Queue"})
	if g := f.get("r#1100").Group; g != "Queue" {
		t.Errorf("root group = %q, want Queue", g)
	}
	if g := f.get("o#11").Group; g != "Other" {
		t.Errorf("unnamed rollout (same cwd as the root) group = %q, want Other", g)
	}
}

func TestFillCodexChildTakesRootGroup(t *testing.T) {
	f := newFixture(t)
	writeFamily(f)
	f.fillWith(map[string]string{"r": "Design"})
	if g := f.get("c#550").Group; g != "Design" {
		t.Errorf("child group = %q, want Design", g)
	}

	g := newFixture(t)
	writeFamily(g)
	g.fill()
	if got := g.get("c#550").Group; got != "Other" {
		t.Errorf("child of an Other root = %q, want Other", got)
	}
}

func TestRewriteCodexGroups(t *testing.T) {
	f := newFixture(t)
	writeFamily(f)
	f.fill() // live scan saw the rollouts before gx's record existed

	groups := map[string]string{"r": "Chat"}
	for range 2 {
		if err := spendcollect.RewriteCodexGroups(f.st, groups); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"r#1100", "c#550"} {
			if g := f.get(id).Group; g != "Chat" {
				t.Errorf("%s group = %q, want Chat (second run must change nothing)", id, g)
			}
		}
		if g := f.get("o#11").Group; g != "Other" {
			t.Errorf("unrelated rollout group = %q, want Other", g)
		}
	}

	// Less evidence never moves a group that already came from evidence.
	if err := spendcollect.RewriteCodexGroups(f.st, map[string]string{"r": "Other"}); err != nil {
		t.Fatal(err)
	}
	if err := spendcollect.RewriteCodexGroups(f.st, map[string]string{"r": "Judge"}); err != nil {
		t.Fatal(err)
	}
	if g := f.get("r#1100").Group; g != "Chat" {
		t.Errorf("group = %q, want Chat kept", g)
	}
}
