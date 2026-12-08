package repair

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/ralphloop/verify"
	"github.com/elentok/gx/testutil"
)

func TestVerify_PassesEveryEpicNameToTheTrailerLookup(t *testing.T) {
	store := t.TempDir()
	testutil.WriteFile(t, store, "proj/folder/ticket.md", "---\nbranch_name: renamed\n---\n# E\n")
	testutil.WriteFile(t, store, "proj/folder/issues/01-x.md", "---\nid: \"01\"\nstatus: open\ntype: implement\n---\n# X\n")
	var got []string
	missing := errors.New("unknown")

	_, err := Verify(VerifyRun{
		EpicPath:          filepath.Join(store, "proj", "folder"),
		MergeLockStateDir: t.TempDir(),
		Deps: verify.VerifyDeps{
			RevParse:       func(string, string) (string, error) { return "", missing },
			MergeBase:      func(string, string, string) (string, error) { return "", missing },
			WorktreeExists: func(string) (bool, error) { return false, nil },
			MergedTickets: func(dir, branch string, otherNames ...string) (map[string]bool, error) {
				got = append([]string{branch}, otherNames...)
				return nil, nil
			},
		},
	})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if !slices.Contains(got, "folder") || !slices.Contains(got, "renamed") {
		t.Errorf("trailer lookup names = %v, want folder and renamed", got)
	}
}
