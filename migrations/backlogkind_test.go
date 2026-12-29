package migrations

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/testutil"
)

func TestDefault_RunFillsSliceListOnce(t *testing.T) {
	root := t.TempDir()
	for name, fm := range map[string]string{"m": "kind: map", "m-impl": "kind: loop"} {
		testutil.WriteFile(t, root, name+"/ticket.md", "---\n"+fm+"\nstatus: open\ncreated_at: 2026-01-02T03:04:05Z\n---\n# E\n")
	}
	env := Env{Dirs: config.DirsFrom([]string{"HOME=" + t.TempDir()}), Root: root, LookupRoot: root, AppliedPath: filepath.Join(t.TempDir(), AppliedFile), SkipApplied: true}
	for range 2 {
		if _, _, err := Default.Run(env); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := os.ReadFile(filepath.Join(root, "m", "ticket.md"))
	if n := strings.Count(string(got), "epic: m-impl"); n != 1 || !strings.Contains(string(got), "branch: m-impl") {
		t.Errorf("m/ticket.md slices list wrong after two runs:\n%s", got)
	}
}

// releasedSteps is frozen: a new step is not added here. Its names are recorded
// as applied on users' machines, so none may be renamed, removed or reordered.
var releasedSteps = []string{"design-writer-stats", "backfill-design-stats", "login-held-event", "judge-skip-pace-field", "follow-up-urgent-mark", "slice-list", "slice-entry-fields", "slice-entry-needs", "impl-step-stats", "design-grilling-stats", "ticket-model-costs", "impl-step-models", "design-step-models", "removable-blockers", "codex-cwd-project", "claude-root-fill", "epic-rebase-fields", "mock-review", "mock-measurements", "mock-repair-record", "mock-review-told", "mock-review-finished", "mock-review-each", "mock-review-fix-verifies", "mock-review-told-repairs", "mock-review-fix-tickets", "mock-review-screen-reason", "mock-repair-boxes", "mock-review-screen-note"}

// totalsSteps depend on each other: the epic totals step sums what the session
// totals step lowered, and the reprice runs on the recomputed totals.
var totalsSteps = []string{"recompute-session-totals", "recompute-epic-totals", "reprice-claude-costs"}

// checkReleasedSteps returns an error naming the first step of either list that
// names lacks or holds out of order.
func checkReleasedSteps(names []string) error {
	for _, list := range [][]string{releasedSteps, totalsSteps} {
		prev := -1
		for i, step := range list {
			at := slices.Index(names, step)
			switch {
			case at < 0:
				return fmt.Errorf("released step %q is not registered", step)
			case at < prev:
				return fmt.Errorf("released step %q must run before %q", list[i-1], step)
			}
			prev = at
		}
	}
	return nil
}

func TestDefault_ReleasedStepsKeepTheirOrder(t *testing.T) {
	names := Default.Names()
	replaced := func(name, with string) []string {
		out := slices.Clone(names)
		out[slices.Index(out, name)] = with
		return out
	}
	swapped := func(a, b string) []string {
		out := slices.Clone(names)
		i, j := slices.Index(out, a), slices.Index(out, b)
		out[i], out[j] = out[j], out[i]
		return out
	}
	without := func(name string) []string {
		return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == name })
	}
	for _, tc := range []struct {
		name  string
		steps []string
		want  string // a step the error names; "" for no error
	}{
		{"registry", names, ""},
		{"appended step", append(slices.Clone(names), "a-new-step"), ""},
		{"renamed", replaced("slice-list", "slice-lists"), "slice-list"},
		{"removed", without("mock-review"), "mock-review"},
		{"removed totals step", without("reprice-claude-costs"), "reprice-claude-costs"},
		{"swapped", swapped("slice-list", "mock-review"), "slice-list"},
		{"swapped totals steps", swapped("recompute-session-totals", "recompute-epic-totals"), "recompute-epic-totals"},
	} {
		err := checkReleasedSteps(tc.steps)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), `"`+tc.want+`"`)):
			t.Errorf("%s: error = %v, want one naming %q", tc.name, err, tc.want)
		}
	}
}

func TestDefault_BacklogEpicKindRewritesAreaKind(t *testing.T) {
	root := t.TempDir()
	epic := filepath.Join(root, "e", "ticket.md")
	if err := os.MkdirAll(filepath.Dir(epic), 0o755); err != nil {
		t.Fatal(err)
	}
	const body = "---\nkind: area\nstatus: open\ncreated_at: 2026-01-02T03:04:05Z\n---\n# E\n"
	if err := os.WriteFile(epic, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	applied := filepath.Join(t.TempDir(), AppliedFile)
	env := Env{Dirs: config.DirsFrom([]string{"HOME=" + t.TempDir()}), Root: root, LookupRoot: root, AppliedPath: applied, SkipApplied: true}

	if _, _, err := Default.Run(env); err != nil {
		t.Fatal(err)
	}
	first := readLines(t, applied)
	if n := len(slices.DeleteFunc(slices.Clone(first), func(l string) bool { return l != "backlog-epic-kind" })); n != 1 {
		t.Errorf("step recorded %d times in %v, want once", n, first)
	}
	if n := len(slices.DeleteFunc(slices.Clone(first), func(l string) bool { return l != "initiative-epic-kind" })); n != 1 {
		t.Errorf("initiative step recorded %d times in %v, want once", n, first)
	}
	got, _ := os.ReadFile(epic)
	if !strings.Contains(string(got), "kind: backlog") || strings.Contains(string(got), "kind: area") {
		t.Errorf("ticket.md kind not rewritten:\n%s", got)
	}
	if _, _, err := Default.Run(env); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(readLines(t, applied), first) {
		t.Errorf("second run changed the list: %v", readLines(t, applied))
	}
}
