package playwrightguard

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// maxFlows caps the number of Playwright flows. Every flow starts its own
// fixture server and Chromium, so the suite's run time grows with this number.
// It equals the exact count of `^\s*test\(` matches in webui/e2e/*.e2e.ts, so a
// later raise is a visible edit. Lower it whenever flows are removed
// (docs/plans/slim-e2e-suite.md and docs/specs/e2e-cleanup.md). Raise it only
// with a reason in the commit, after trying vitest or a Go test (gx-only-e2es
// skill, "Write an e2e only when...").
const maxFlows = 137

var flowStart = regexp.MustCompile(`(?m)^\s*test\(`)

func TestFlowBudget(t *testing.T) {
	files, err := filepath.Glob("../webui/e2e/*.e2e.ts")
	if err != nil || len(files) == 0 {
		t.Fatalf("no flow files found: %v", err)
	}
	total := 0
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		total += len(flowStart.FindAll(src, -1))
	}
	if total > maxFlows {
		t.Fatalf("%d e2e flows, budget is %d. Cover the new check with a vitest or Go test, or add it as a step in an existing flow. Load the gx-only-e2es skill (.claude/skills/gx-only-e2es/SKILL.md).", total, maxFlows)
	}
	switch verdict, msg := checkCapRaise(".."); verdict {
	case guardSkip:
		t.Log("cap raise check skipped:", msg)
	case guardFail:
		t.Fatal(msg)
	}
}
