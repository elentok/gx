package tickets

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
)

// promotedFixture adds to the finish fixture's project an archived follow-up
// p:follow-ups/10 that names TestPromoted, and the ready ticket made from it.
func promotedFixture(t *testing.T, readyStatus string) *finishFixture {
	t.Helper()
	f := newFinishFixture(t)
	for _, epic := range []string{"follow-ups-archived", "ready"} {
		testutil.EnsureEpicTicketMD(t, filepath.Join(f.projectDir, epic))
	}
	testutil.WriteFile(t, f.projectDir, "follow-ups-archived/issues/10-promoted.md",
		"---\nid: \"10\"\nstatus: cancelled\ntype: research\noriginal_address: [\"p:follow-ups/10\"]\n---\n\n# 10 — Promoted flake\n\n## Problem\n\nTestPromoted flakes.\n\n## Resolution\n\n- reason: promoted\n")
	testutil.WriteFile(t, f.projectDir, "ready/issues/01-fix.md",
		"---\nid: \"01\"\nstatus: "+readyStatus+"\ntype: implement\noriginal_address: [\"p:follow-ups/10\"]\n---\n\n# Fix the flake\n")
	cmdtest.CommitFile(t, f.wt, "a.txt", "a")
	f.record(t, check.ExitFail, "", "TestPromoted")
	return f
}

func TestExecute_TicketsSet_FinishGuardPromotedFollowUp(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"open", "done"} {
		t.Run("ready ticket "+status, func(t *testing.T) {
			f := promotedFixture(t, status)
			err := f.finish(t)
			if err == nil || !strings.Contains(err.Error(), "known flake: p:ready/01 (TestPromoted)") {
				t.Fatalf("err = %v, want the hint to name p:ready/01", err)
			}
			f.assertUnwritten(t)
			if err := f.finish(t, "--check-failures=p:follow-ups/10"); err != nil {
				t.Fatalf("promoted follow-up address: %v", err)
			}
		})
	}
}
