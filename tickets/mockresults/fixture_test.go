package mockresults

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/testutil"
)

func TestNoFixture(t *testing.T) {
	f := newFixture(t, perStateCheck)
	got, err := NoFixture(f.project)
	if err != nil || got {
		t.Fatalf("repo with the fixture: exempt = %v, err = %v", got, err)
	}

	// Deleted in the worktree and not committed: the trunk tree still has it.
	if err := os.RemoveAll(filepath.Join(f.repo, "testutil")); err != nil {
		t.Fatal(err)
	}
	if got, err = NoFixture(f.project); err != nil || got {
		t.Fatalf("uncommitted delete: exempt = %v, err = %v", got, err)
	}

	testutil.GitOutput(t, f.repo, "add", "-A")
	testutil.GitOutput(t, f.repo, "commit", "-m", "drop fixture")
	if got, err = NoFixture(f.project); err != nil || !got {
		t.Fatalf("committed delete: exempt = %v, err = %v", got, err)
	}
}
