package migrations

import (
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

func TestDefault_LastStepsAndBacklogEpicKindRewritesAreaKind(t *testing.T) {
	names := Default.Names()
	// The epic step sums what the session step lowered, and the reprice runs on
	// the recomputed totals, so the order matters.
	last := names[len(names)-29:]
	if want := []string{"design-writer-stats", "backfill-design-stats", "login-held-event", "judge-skip-pace-field", "follow-up-urgent-mark", "slice-list", "slice-entry-fields", "slice-entry-needs", "impl-step-stats", "design-grilling-stats", "ticket-model-costs", "impl-step-models", "design-step-models", "removable-blockers", "codex-cwd-project", "claude-root-fill", "epic-rebase-fields", "mock-review", "mock-measurements", "mock-repair-record", "mock-review-told", "mock-review-finished", "mock-review-each", "mock-review-fix-verifies", "mock-review-told-repairs", "mock-review-fix-tickets", "mock-review-screen-reason", "mock-repair-boxes", "mock-review-screen-note"}; !slices.Equal(last, want) {
		t.Fatalf("last steps = %q, want %q", last, want)
	}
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
