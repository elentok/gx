package ticketsflow

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

// A fresh fail whose every difference is approved settles the finish; the same
// fail with no approval does not.
func TestFinish_ApprovedFreshFailSettlesTheMockCheck(t *testing.T) {
	f := newHandOverFixture(t)
	// Only the failed part is listed, so no part is left without a result.
	writeTicketFile(t, f.orig, strings.Replace(readFile(t, f.orig), "parts: pill, strip", "parts: pill", 1))
	wt := filepath.Join(t.TempDir(), "wt")
	testutil.GitOutput(t, f.cwd, "worktree", "add", "-b", "ralph-loop/epic-item-02", wt)

	if err := f.finish(t); err != nil && strings.Contains(err.Error(), "mock check is not settled") {
		t.Fatalf("finish with an approved fresh fail = %v, want the mock check settled", err)
	}
}
