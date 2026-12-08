package history

import (
	"errors"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
)

func TestUpdateRefs_StaleOldValueChangesNothing(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	first, err := git.RevParse(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	testutil.MustGitExported(t, dir, "commit", "--allow-empty", "-m", "second")
	second, err := git.RevParse(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	testutil.MustGitExported(t, dir, "branch", "topic", second)

	err = UpdateRefs(dir, []RefUpdate{
		{Ref: "refs/gx/squashed/topic", New: second},
		{Ref: "refs/heads/topic", New: first, Old: first},
	})

	if err == nil {
		t.Error("UpdateRefs succeeded, want an error for the stale old value")
	}
	if got, err := git.RevParse(dir, "refs/heads/topic"); err != nil || got != second {
		t.Errorf("topic = %q, %v; want %s", got, err, second)
	}
	if _, err := git.RevParse(dir, "refs/gx/squashed/topic"); !errors.Is(err, git.ErrRefNotFound) {
		t.Errorf("saved ref lookup = %v, want ErrRefNotFound", err)
	}
}
