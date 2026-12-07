package ticketsdraft

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// resumePlan has the four tickets from which writers are used.
const resumePlan = `scenario: demo
tickets:
  - {slug: alpha, title: Alpha, window: 40000, writer: 1, entry_symbols: [runAlpha], test_files: [cmd/alpha_test.go]}
  - {slug: beta, title: Beta, window: 40000, writer: 1, entry_symbols: [runBeta], test_files: [cmd/beta_test.go]}
  - {slug: gamma, title: Gamma, window: 40000, writer: 2, entry_symbols: [runGamma], test_files: [cmd/gamma_test.go]}
  - {slug: delta, title: Delta, window: 40000, writer: 2, entry_symbols: [runAlpha], test_files: [cmd/alpha_test.go]}
`

// draftVerb runs `gx tickets draft <verb> mine:demo-impl [slugs]`.
func draftVerb(t *testing.T, d Deps, manifest, verb string, slugs ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	d.Env.Stdout, d.Env.Stderr = &out, &out
	args := append([]string{"tickets", "draft", verb, "mine:demo-impl"}, slugs...)
	err := execute(t, append(args, "--manifest", manifest), d)
	return out.String(), err
}

// planLines returns "<who>: <slug>" for each ticket line of a resume plan.
func planLines(t *testing.T, d Deps, manifest string) []string {
	t.Helper()
	out, err := draftVerb(t, d, manifest, "resume")
	if err != nil {
		t.Fatalf("resume: %v\n%s", err, out)
	}
	var lines []string
	for line := range strings.Lines(out) {
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.HasSuffix(strings.TrimSpace(line), ".md") {
			continue
		}
		slug := fields[len(fields)-2]
		who := strings.TrimSuffix(strings.Join(fields[:len(fields)-2], " "), ":")
		if want := filepath.Join(filepath.Dir(manifest), "draft-body-"+slug+".md"); fields[len(fields)-1] != want {
			t.Errorf("%s body path = %s, want %s", slug, fields[len(fields)-1], want)
		}
		lines = append(lines, who+": "+slug)
	}
	return lines
}

func requirePlan(t *testing.T, d Deps, manifest string, want ...string) {
	t.Helper()
	if got := planLines(t, d, manifest); strings.Join(got, ", ") != strings.Join(want, ", ") {
		t.Errorf("plan = %q, want %q", got, want)
	}
}

func requireTries(t *testing.T, manifest, slug string, writer float64, tries string) {
	t.Helper()
	row := progressRow(t, manifest, slug)
	if row["writer"] != writer || fmt.Sprint(row["tries"]) != tries {
		t.Errorf("%s writer = %v tries = %v, want %v %s", slug, row["writer"], row["tries"], writer, tries)
	}
}

// draftFiles returns the bytes of every file beside the manifest.
func draftFiles(t *testing.T, manifest string) string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(filepath.Dir(manifest), "*"))
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, p := range paths {
		fmt.Fprintf(&all, "%s\n%s", p, readFile(t, p))
	}
	return all.String()
}

func TestTicketsDraftResume_SplitCard(t *testing.T) {
	plan := sizedPlan(3, "") + slicesOf(2, 3)
	d, planPath, drafts := splitSetup(t, plan, splitSpec)
	draftText(t, d, planPath, plan)
	resume := func(want string) string {
		t.Helper()
		out, err := draftCmd(t, d, "resume", "mine:demo-impl")
		if err != nil || cardLine(out) != want {
			t.Errorf("resume: split card %q, want %q: %v\n%s", cardLine(out), want, err, out)
		}
		return out
	}
	resume("needed")
	confirmSplit(t, d)
	resume("not needed")

	manifest := filepath.Join(drafts, "manifest.yaml")
	for _, slug := range []string{"t0", "t1", "t2"} {
		fillBody(t, manifest, slug)
		if out, err := draftCmd(t, d, "submit", "mine:demo-impl", slug); err != nil {
			t.Fatalf("submit %s: %v\n%s", slug, err, out)
		}
	}
	if out := resume("not needed"); !strings.Contains(out, "every ticket is handed in") {
		t.Errorf("resume:\n%s", out)
	}
}

func TestTicketsDraftResume(t *testing.T) {
	d, plan, manifest := draftSetup(t, resumePlan)
	d.CommandTree = func() *cobra.Command { return &cobra.Command{Use: "gx"} }

	out, err := draftVerb(t, d, manifest, "resume")
	if err != nil || !strings.Contains(out, "plan from the start") {
		t.Errorf("resume with no manifest: err = %v, output %q", err, out)
	}
	if _, err := os.Stat(manifest); err == nil {
		t.Error("resume wrote a manifest")
	}

	runDraftCmd(t, d, plan, manifest)
	requireTries(t, manifest, "alpha", 1, "[1]")
	if out, _ := draftVerb(t, d, manifest, "resume"); strings.Contains(out, "split card:") || strings.Contains(out, "\nplan: ") {
		t.Errorf("resume of an epic with no Design:\n%s", out)
	}

	// alpha is handed in, beta is refused.
	fillBody(t, manifest, "alpha")
	if out, _, err := submitOut(t, d, manifest, "alpha"); err != nil {
		t.Fatalf("submit alpha: %v\n%s", err, out)
	}
	out, _, err = submitOut(t, d, manifest, "beta")
	requireExit1(t, err, out)

	before := draftFiles(t, manifest)
	requirePlan(t, d, manifest, "writer 1: beta", "writer 2: gamma", "writer 2: delta")
	requirePlan(t, d, manifest, "writer 1: beta", "writer 2: gamma", "writer 2: delta")
	if draftFiles(t, manifest) != before {
		t.Error("resume changed a draft file")
	}

	if _, err := draftVerb(t, d, manifest, "takeover", "beta"); err == nil {
		t.Error("takeover before a retry: want an error")
	}
	if _, err := draftVerb(t, d, manifest, "retry", "gamma", "alpha"); err == nil {
		t.Error("retry of a handed-in ticket: want an error")
	}
	requireTries(t, manifest, "gamma", 2, "[2]")

	if out, err := draftVerb(t, d, manifest, "retry", "beta"); err != nil {
		t.Fatalf("retry beta: %v\n%s", err, out)
	}
	requireTries(t, manifest, "beta", 1, "[1 1]")
	if _, err := draftVerb(t, d, manifest, "retry", "beta"); err == nil {
		t.Error("second retry: want an error")
	}
	for range 2 {
		requirePlan(t, d, manifest, "Main agent: beta", "writer 2: gamma", "writer 2: delta")
	}
	if out, _ := draftVerb(t, d, manifest, "resume"); !strings.Contains(out, "gx tickets draft takeover mine:demo-impl beta") {
		t.Errorf("resume does not ask to record the move:\n%s", out)
	}

	if out, err := draftVerb(t, d, manifest, "takeover", "beta"); err != nil {
		t.Fatalf("takeover beta: %v\n%s", err, out)
	}
	requireTries(t, manifest, "beta", 0, "[1 1]")
	if out, _ := draftVerb(t, d, manifest, "resume"); strings.Contains(out, "draft takeover") {
		t.Errorf("resume still asks to record a recorded move:\n%s", out)
	}
	fillBody(t, manifest, "beta")
	if out, _, err := submitOut(t, d, manifest, "beta"); err != nil {
		t.Fatalf("submit beta: %v\n%s", err, out)
	}
	requireTries(t, manifest, "beta", 0, "[1 1]")
	runDraftCmd(t, d, plan, manifest)
	requireTries(t, manifest, "beta", 0, "[1 1]")
	requirePlan(t, d, manifest, "writer 2: gamma", "writer 2: delta")
}
