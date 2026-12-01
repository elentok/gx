package ticketsplan_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	ticketscmd "github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/cmd/ticketsflow"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

const spec = `# Demo

## User Stories

1. As a person, I want ` + "`gx tickets publish`" + ` to export, so that I see it.
2. As a person, I want a new ` + "`gx tickets export`" + ` command, so that I can run it.

## Verification

1. Run ` + "`gx tickets export`" + ` and see exit 0.
2. Run ` + "`TestAlpha`" + `.

**Mock states**

- ` + "`$(gx tickets root)/demo/mocks/01.html`" + `, ` + "`calm`" + `, 1100px, the demo scenario, parts: top-bar
`

// plan is a stored plan that passes every check. COMMIT stands for the head.
const plan = `# written by the spec writer
scenario: demo
tickets:
  - slug: alpha
    title: Alpha
    window: 30000
    stories: [1]
    entry_symbols: [runAlpha]
    test_files: [cmd/alpha_test.go]
    mock_states: ["$(gx tickets root)/demo/mocks/01.html, calm, 1100px, parts: top-bar"]
  - slug: beta
    title: Beta
    window: 30000
    blocked_by: [alpha]
    stories: [2]
    entry_symbols: [runExport]
    test_files: [cmd/export_test.go]
    creates: [runExport, cmd/export_test.go, gx tickets export]
verify:
  scenario: demo
  stories:
    - {story: 1, cli_checks: 1, mock_states: [calm]}
    - {story: 2, go_tests: 1}
claims:
  - id: C1
    claim: runAlpha takes no argument and returns nothing.
    file: cmd/sym.go
    func: runAlpha
    commit: COMMIT
    tickets: [alpha, beta]
    status: verified
  - id: C2
    claim: Nothing exports today.
    command: rg -n runExport cmd
    commit: COMMIT
    status: verified
`

type rig struct {
	deps       ticketsflow.Deps
	repo, mapp string
}

func setup(t *testing.T) rig {
	t.Helper()
	env := cmdtest.EnvFor(t)
	repo := testutil.TempRepo(t)
	project := cmdtest.AddProject(t, cmdtest.IsolateTicketStore(t), "mine", repo)
	testutil.WriteFile(t, repo, "cmd/sym.go", "package cmd\n\nfunc runAlpha() {}\n")
	testutil.WriteFile(t, repo, "cmd/alpha_test.go", "package cmd\n\nimport \"testing\"\n\nfunc TestAlpha(t *testing.T) {}\n")
	testutil.WriteFile(t, repo, "testutil/gxfixture/doc.go", "package gxfixture\n")
	testutil.CommitAll(t, repo, "code")
	testutil.WriteFile(t, project, "demo/ticket.md", "---\nkind: map\nstatus: open\ndesign_step: review\n---\n\n# Demo\n\n## Review findings\n\n- [x] No findings\n")
	testutil.WriteFile(t, project, "demo/mocks/01.html", `<section data-mock-state="calm" data-mock-width="1100">`)
	r := rig{repo: repo, mapp: filepath.Join(project, "demo"), deps: ticketsflow.Deps{
		Env:         cmdbase.Env{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, Getwd: func() (string, error) { return repo, nil }, Env: env},
		CommandTree: fakeTree,
	}}
	r.write(t, "docs/specs/demo.md", spec)
	r.writePlan(t, plan)
	return r
}

func fakeTree() *cobra.Command {
	root := &cobra.Command{Use: "gx"}
	tk := &cobra.Command{Use: "tickets"}
	tk.AddCommand(&cobra.Command{Use: "publish"})
	root.AddCommand(tk)
	return root
}

func (r rig) write(t *testing.T, name, content string) {
	t.Helper()
	testutil.WriteFile(t, r.repo, name, content)
}

func (r rig) writePlan(t *testing.T, content string) {
	t.Helper()
	commit, err := git.ShortHead(r.repo)
	if err != nil {
		t.Fatal(err)
	}
	r.write(t, "docs/specs/demo.tickets.yaml", strings.ReplaceAll(content, "COMMIT", commit))
}

func (r rig) read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func (r rig) planText(t *testing.T) string {
	return r.read(t, filepath.Join(r.repo, "docs/specs/demo.tickets.yaml"))
}

// draft drafts the stored plan.
func (r rig) draft(t *testing.T) string {
	t.Helper()
	return r.must(t, "draft", "mine:demo-impl", "--plan", filepath.Join(r.repo, "docs/specs/demo.tickets.yaml"), "--no-gopls")
}

// run runs `gx tickets <args>` and returns its output and error.
func (r rig) run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	d := r.deps
	d.Env.Stdout = &out
	err := cmdtest.Run(t, d.Env, append([]string{"tickets"}, args...), ticketscmd.New(ticketscmd.Deps{Env: d.Env}, ticketsflow.Commands(d)...))
	return out.String(), err
}

func (r rig) must(t *testing.T, args ...string) string {
	t.Helper()
	out, err := r.run(t, args...)
	if err != nil {
		t.Fatalf("%v: %v\n%s", args, err, out)
	}
	return out
}

func contains(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func TestCheckPlan_CleanPlanPassesAndDrafts(t *testing.T) {
	r := setup(t)
	out := r.must(t, "check-plan", "mine:demo")
	contains(t, out, "## Misses (0)\n\nnone")
	contains(t, r.read(t, filepath.Join(r.mapp, "drafts", "plan-check.md")), "## Misses (0)")

	// A checked plan drafts with nothing left to fix.
	out = r.draft(t)
	contains(t, out, "left out of the writers' facts: C1")
	if strings.Contains(out, "miss:") {
		t.Errorf("draft reports misses:\n%s", out)
	}
}

func TestCheckPlan_ReportsEveryKindOfMiss(t *testing.T) {
	r := setup(t)
	r.write(t, "docs/specs/demo.md", strings.Replace(spec, "## Verification",
		"3. As a person, I want `gx tickets nosuch`, flow 99 and `TestNoSuch`, so that checks fail.\n\n## Verification", 1))
	testutil.WriteFile(t, r.mapp, "mocks/01.html", `<section data-mock-state="calm"><section data-mock-state="busy">`)
	r.write(t, "webui/e2e/CATALOG.md", "**1. One**\n")
	broken := strings.NewReplacer(
		"entry_symbols: [runAlpha]", "entry_symbols: [runNothing]",
		"blocked_by: [alpha]", "blocked_by: []",
		"test_files: [cmd/export_test.go]", "test_files: [cmd/alpha_test.go]",
		"window: 30000\n    stories: [1]", "window: 90000\n    stories: [1]",
		"func: runAlpha", "func: runGone",
		"command: rg -n runExport cmd\n    commit: COMMIT", "command: rg -n runExport cmd\n    commit: deadbeef00",
	).Replace(plan)
	r.writePlan(t, broken)

	out, err := r.run(t, "check-plan", "mine:demo")
	if err == nil {
		t.Fatalf("check-plan passed:\n%s", out)
	}
	contains(t, out,
		"stories: story 3 is in no ticket",
		"verification: story 3 has no entry",
		`gx tickets nosuch: no such command`,
		"flow 99: flow 99 is not in the catalog",
		"`TestNoSuch`: no such test",
		"alpha: `runNothing`: no such symbol",
		"size: alpha: window 90000",
		"claim C1: cmd/sym.go does not name runGone",
		"claim C2: no commit deadbeef00",
		"mocks: 01.html state `busy` has no line",
		"mocks: 01.html state `busy` is in no ticket's mock_states",
		"overlap: alpha and beta both name",
	)
}

func TestClaims_PassFixAndAccept(t *testing.T) {
	r := setup(t)
	pending := r.must(t, "claims", "pending", "mine:demo")
	contains(t, pending, "# pass 1: 2 pending claim(s)", "id: C1", "func: runAlpha", "command: rg -n runExport cmd")
	if strings.Contains(pending, "status") {
		t.Errorf("the checker sees the writer's verdict:\n%s", pending)
	}

	r.write(t, "partial.yaml", "- {id: C1, status: verified, proof: read it}\n")
	if _, err := r.run(t, "claims", "record", "mine:demo", "partial.yaml"); err == nil || !strings.Contains(err.Error(), "C2: no result") {
		t.Fatalf("a partial pass: %v", err)
	}

	r.write(t, "results.yaml", "- {id: C1, status: verified, proof: cmd/sym.go declares it}\n- {id: C2, status: wrong, proof: rg finds one}\n")
	out := r.must(t, "claims", "record", "mine:demo", "results.yaml")
	contains(t, out, "pass 1 recorded: 1 verified, 1 wrong, 0 not verified",
		"C2: still reads as it did when found wrong", "C2: wrong claim with no `fix` recorded")
	contains(t, r.planText(t), "# written by the spec writer", "wrong_claims:", "claim_passes: 1")
	contains(t, r.read(t, filepath.Join(r.mapp, "ticket.md")),
		"## Review findings", "## Claim list", "- [ ] C2: Nothing exports today.", "Checker found (pass 1): rg finds one", "Applied fix: none yet")

	// Only a verified claim reaches the writers.
	r.draft(t)
	contains(t, r.read(t, filepath.Join(r.mapp, "drafts", "draft-body-alpha.md")),
		"- Verified facts (checked against the code):\n  - runAlpha takes no argument and returns nothing. (cmd/sym.go runAlpha, at ")

	if _, err := r.run(t, "claims", "accept", "mine:demo", "C2"); err == nil || !strings.Contains(err.Error(), "has no fix") {
		t.Fatalf("accepting without a fix: %v", err)
	}
	fixed := strings.Replace(r.planText(t), "claim: Nothing exports today.", "claim: One helper exports today.", 1)
	fixed = strings.Replace(fixed, "found: rg finds one", "found: rg finds one\n    fix: The spec now reuses the helper.", 1)
	r.write(t, "docs/specs/demo.tickets.yaml", fixed)

	out = r.must(t, "claims", "report", "mine:demo")
	contains(t, out, "checker pass: 1 claim(s) are new or changed since their last check (C2)", "C2: fix to accept in the next round")
	out = r.must(t, "claims", "accept", "mine:demo", "C2")
	if strings.Contains(out, "fix to accept") {
		t.Errorf("accepted fix still to do:\n%s", out)
	}
	contains(t, r.read(t, filepath.Join(r.mapp, "ticket.md")), "- [x] C2: Nothing exports today.", "Applied fix: The spec now reuses the helper.")
	contains(t, r.read(t, filepath.Join(r.mapp, "drafts", "claim-report.md")), "- [x] C2")

	// The second pass sees only the changed claim.
	pending = r.must(t, "claims", "pending", "mine:demo")
	contains(t, pending, "# pass 2: 1 pending claim(s)", "id: C2")
	if strings.Contains(pending, "id: C1") {
		t.Errorf("an unchanged claim is checked again:\n%s", pending)
	}
}

func TestClaims_ProbeTickets(t *testing.T) {
	r := setup(t)
	needsRun := plan + `  - id: C3
    claim: Codex keeps the file open.
    commit: COMMIT
    status: not-verified
    needs_run: true
`
	r.writePlan(t, needsRun)
	contains(t, r.must(t, "claims", "report", "mine:demo"), "C3: needs a real run: file a probe map ticket")
	r.writePlan(t, needsRun+"    probe: mine:demo/01\n")
	contains(t, r.must(t, "claims", "report", "mine:demo"), "C3: probe mine:demo/01 is no ticket")
	testutil.WriteFile(t, r.mapp, "issues/01-probe.md", "---\nid: \"01\"\nstatus: done\ntype: research\n---\n\n# Probe\n")
	contains(t, r.must(t, "claims", "report", "mine:demo"), "C3: probe mine:demo/01 is closed: apply its answer")
	if pending := r.must(t, "claims", "pending", "mine:demo"); strings.Contains(pending, "id: C3") {
		t.Errorf("a claim waiting for a run is checked:\n%s", pending)
	}
}

func TestVerifyPlan_ReadsTheStoredPlan(t *testing.T) {
	r := setup(t)
	manifest := filepath.Join(r.mapp, "drafts", "manifest.yaml")
	testutil.WriteFile(t, r.mapp, "drafts/manifest.yaml", "")
	out := r.must(t, "verify-plan", "mine:demo-impl", "--plan", filepath.Join(r.repo, "docs/specs/demo.tickets.yaml"), "--manifest", manifest)
	contains(t, out, "verify: window=")
	contains(t, r.read(t, manifest), "slug: verify")
}
