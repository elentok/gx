package spendcollect_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/spendstore"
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

func checkoutOf(folder, project string) func(string) string {
	return func(cwd string) string {
		if cwd == folder {
			return project
		}
		return ""
	}
}

func TestFillCodexProjectOrderAndCwd(t *testing.T) {
	// Evidence wins over the checkout.
	f := newFixture(t)
	writeFamily(f)
	f.fillProjects(nil, spendcollect.ProjectEvidence{Roots: map[string]string{"r": "gx"}, Checkout: checkoutOf("/work", "other")})
	for _, id := range []string{"r#1100", "c#550"} {
		if r := f.get(id); r.Project != "gx" || r.Cwd != "/work" {
			t.Errorf("%s project=%q cwd=%q, want gx and /work (child takes the root's)", id, r.Project, r.Cwd)
		}
	}

	// No evidence: the checkout holding the folder.
	g := newFixture(t)
	writeFamily(g)
	g.fillProjects(nil, spendcollect.ProjectEvidence{Checkout: checkoutOf("/work", "gx")})
	if r := g.get("o#11"); r.Project != "gx" || r.Cwd != "/work" {
		t.Errorf("checkout project=%q cwd=%q, want gx and /work", r.Project, r.Cwd)
	}

	// Neither: "", never the folder's base name.
	h := newFixture(t)
	writeFamily(h)
	h.fillProjects(nil, spendcollect.ProjectEvidence{Checkout: checkoutOf("/elsewhere", "gx")})
	if r := h.get("o#11"); r.Project != "" || r.Cwd != "/work" {
		t.Errorf("unassigned project=%q cwd=%q, want empty and /work", r.Project, r.Cwd)
	}
}

func TestFillCodexReReadKeepsProjectAndCwd(t *testing.T) {
	f := newFixture(t)
	f.write("sessions/r.jsonl", metaLine("r", "", false), turn("gpt-5.5"), tc(time.Second, 1000, 100, 1000, 100))
	f.fillProjects(nil, spendcollect.ProjectEvidence{Checkout: checkoutOf("/work", "guess")})

	f.write("sessions/r.jsonl", metaLine("r", "", false), turn("gpt-5.5"),
		tc(time.Second, 1000, 100, 1000, 100), tc(2*time.Second, 2000, 200, 1000, 100))
	f.fillProjects(nil, spendcollect.ProjectEvidence{Roots: map[string]string{"r": "gx"}})
	for _, id := range []string{"r#1100", "r#2200"} {
		if r := f.get(id); r.Project != "guess" || r.Cwd != "/work" {
			t.Errorf("%s project=%q cwd=%q, want guess and /work until the rewrite pass", id, r.Project, r.Cwd)
		}
	}
}

func TestRewriteCodexProjects(t *testing.T) {
	f := newFixture(t)
	writeFamily(f)
	f.fillProjects(nil, spendcollect.ProjectEvidence{Checkout: checkoutOf("/work", "guess")})
	claudeRec := spendstore.Record{ID: "cl", Harness: spendstore.HarnessClaude, Day: "2026-03-06", Root: "r", Project: "keep", Group: "Queue"}
	if err := f.st.Upsert(claudeRec); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := spendcollect.RewriteCodexProjects(f.st, spendcollect.ProjectEvidence{Roots: map[string]string{"r": "gx"}}); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"r#1100", "c#550"} {
			if p := f.get(id).Project; p != "gx" {
				t.Errorf("%s project = %q, want gx (second run must change nothing)", id, p)
			}
		}
		if p := f.get("o#11").Project; p != "guess" {
			t.Errorf("unrelated rollout project = %q, want guess", p)
		}
		if p := f.get("cl").Project; p != "keep" {
			t.Errorf("claude project = %q, want keep", p)
		}
	}

	// A guess or less evidence never replaces evidence.
	if err := spendcollect.RewriteCodexProjects(f.st, spendcollect.ProjectEvidence{Roots: map[string]string{"r": ""}, Checkout: checkoutOf("/work", "guess")}); err != nil {
		t.Fatal(err)
	}
	if p := f.get("r#1100").Project; p != "gx" {
		t.Errorf("project = %q, want gx kept", p)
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

func TestFillCodexStepFromEvidenceAndChildTakesRoot(t *testing.T) {
	f := newFixture(t)
	writeFamily(f)
	f.fillProjects(map[string]string{"r": "Queue"}, spendcollect.ProjectEvidence{Steps: map[string]string{"r": "implementation"}})
	for _, id := range []string{"r#1100", "c#550"} {
		if s := f.get(id).Step; s != "implementation" {
			t.Errorf("%s step = %q, want implementation (child takes the root's)", id, s)
		}
	}
	if s := f.get("o#11").Step; s != spendstore.StepNone {
		t.Errorf("rollout without evidence step = %q, want none", s)
	}
}

func TestFillCodexDesignStepFromReport(t *testing.T) {
	f := newFixture(t)
	if err := f.st.AddStepReport(spendstore.StepReport{Session: "r", At: t0, Step: "spec"}); err != nil {
		t.Fatal(err)
	}
	writeFamily(f)
	f.fillWith(map[string]string{"r": "Design"})
	if s := f.get("r#1100").Step; s != "spec" {
		t.Errorf("Design step = %q, want spec", s)
	}
}

func TestFillCodexClaimCheckChildStep(t *testing.T) {
	f := newFixture(t)
	f.write("sessions/r.jsonl", metaLine("r", "", false), turn("gpt-5.5"), tc(time.Second, 1000, 100, 1000, 100))
	claim := `{"timestamp":"` + stamp(0) + `","type":"session_meta","payload":{"id":"c","cwd":"/work","agent_path":"/root/claim_check_1","source":{"subagent":{"thread_spawn":{"parent_thread_id":"r"}}}}}`
	f.write("sessions/c.jsonl", claim, turn("gpt-5.5"), tc(2*time.Second, 500, 50, 500, 50))
	f.fillWith(map[string]string{"r": "Design"})
	if s := f.get("c#550").Step; s != "claim_check" {
		t.Errorf("claim child step = %q, want claim_check", s)
	}
	if s := f.get("r#1100").Step; s == "claim_check" {
		t.Errorf("root step = %q, must not be claim_check", s)
	}
}

// childLine is a subagent rollout's first line under parent r.
func childLine(id, agentPath string) string {
	return `{"timestamp":"` + stamp(0) + `","type":"session_meta","payload":{"id":"` + id + `","cwd":"/work","agent_path":"` + agentPath + `","source":{"subagent":{"thread_spawn":{"parent_thread_id":"r"}}}}}`
}

func TestFillCodexDoneDesignIsNotRescanned(t *testing.T) {
	for _, tc2 := range []struct {
		name, spec string
		want       string
	}{
		{"claim check only", "", spendstore.StepNone},
		{"spec writer grew", "/root/spec_writer", "claim_check"},
	} {
		t.Run(tc2.name, func(t *testing.T) {
			f := newFixture(t)
			if err := f.st.AddStepReport(spendstore.StepReport{Session: "r", At: t0, Step: "done"}); err != nil {
				t.Fatal(err)
			}
			f.write("sessions/r.jsonl", metaLine("r", "", false), turn("gpt-5.5"), tc(time.Second, 1000, 100, 1000, 100))
			f.fillWith(map[string]string{"r": "Design"})
			f.write("sessions/c.jsonl", childLine("c", "/root/claim_check_1"), turn("gpt-5.5"), tc(2*time.Second, 500, 50, 500, 50))
			if tc2.spec != "" {
				f.write("sessions/s.jsonl", childLine("s", tc2.spec), turn("gpt-5.5"), tc(3*time.Second, 500, 50, 500, 50))
			}
			f.fillWith(map[string]string{"r": "Design"})
			if s := f.get("c#550").Step; s != tc2.want {
				t.Errorf("claim child step = %q, want %q", s, tc2.want)
			}
		})
	}
}

func TestRewriteCodexSteps(t *testing.T) {
	f := newFixture(t)
	writeFamily(f)
	f.fill()
	if _, err := f.st.SetStep("c#550", "retro"); err != nil {
		t.Fatal(err)
	}
	steps := spendcollect.ProjectEvidence{Steps: map[string]string{"r": "implementation"}}
	for range 2 {
		if err := spendcollect.RewriteCodexSteps(f.st, steps); err != nil {
			t.Fatal(err)
		}
		if s := f.get("r#1100").Step; s != "implementation" {
			t.Errorf("root step = %q, want implementation", s)
		}
		if s := f.get("c#550").Step; s != "retro" {
			t.Errorf("already stepped child = %q, want retro kept", s)
		}
		if s := f.get("o#11").Step; s != spendstore.StepNone {
			t.Errorf("unrelated step = %q, want none", s)
		}
	}
}
