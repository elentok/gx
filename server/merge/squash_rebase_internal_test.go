package merge

import (
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

// squashFixture is a branch "e" with two ticket commits on top of main, plus the
// epic and a lock dir for it.
func squashFixture(t *testing.T) (repo, lockDir string, epics []tickets.Epic) {
	t.Helper()
	repo = testutil.TempRepo(t)
	tip, err := git.RevParse(repo, "refs/heads/main")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"a", "b"} {
		if tip, err = history.CommitTreeOnto(repo, tip, tip, "ticket "+n+"\n\n"+rlmerge.TicketTrailerKey+": "+n); err != nil {
			t.Fatal(err)
		}
	}
	if err := history.UpdateRefs(repo, []history.RefUpdate{{Ref: "refs/heads/e", New: tip}}); err != nil {
		t.Fatal(err)
	}
	epicPath := filepath.Join(t.TempDir(), "proj", "e")
	epics = []tickets.Epic{{Name: "e", Path: epicPath}}
	return repo, filepath.Join(t.TempDir(), "locks"), epics
}

func commitCount(t *testing.T, repo string) string {
	t.Helper()
	revs, err := history.RevList(repo, "refs/heads/e", "^refs/heads/main")
	if err != nil {
		t.Fatal(err)
	}
	return strconv.Itoa(len(revs))
}

func TestSquashEpicAndMergeRefusal_HonourRebaseState(t *testing.T) {
	t.Parallel()
	repo, lockDir, epics := squashFixture(t)
	if err := os.MkdirAll(epics[0].Path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(epics[0].Path, "ticket.md"), []byte("---\nrebase_state: rebasing\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lockDirOf := func(string) (string, error) { return lockDir, nil }
	if err := squashEpic(git.Repo{Root: repo}, epics, "e", "main", lockDirOf); err != nil {
		t.Fatalf("squashEpic under rebase_state: %v", err)
	}
	if got := commitCount(t, repo); got != "2" {
		t.Errorf("commits on e under rebase_state = %s, want 2 (untouched)", got)
	}
	r := epicMergeRefusal(slog.New(slog.DiscardHandler), queue.RootRef{Project: "proj", Epic: "e"}, epics[0], repo)
	if r == nil || !r.Refused || r.Reason != wire.ReasonEpicNotOpen {
		t.Errorf("merge refusal = %+v, want a refusal while rebase_state is set", r)
	}
}

func TestSquashEpic_SkipsWhileTheRebaseMarkerExists(t *testing.T) {
	t.Parallel()
	repo, lockDir, epics := squashFixture(t)
	lockDirOf := func(string) (string, error) { return lockDir, nil }
	if err := rlmerge.WriteRebaseMarker(lockDir, rlmerge.RebaseMarker{Epic: "e"}); err != nil {
		t.Fatal(err)
	}

	if err := squashEpic(git.Repo{Root: repo}, epics, "e", "main", lockDirOf); err != nil {
		t.Fatalf("squashEpic under a rebase: %v", err)
	}
	if got := commitCount(t, repo); got != "2" {
		t.Errorf("commits on e under a rebase = %s, want 2 (untouched)", got)
	}

	if err := rlmerge.ClearRebaseMarker(lockDir); err != nil {
		t.Fatal(err)
	}
	if err := squashEpic(git.Repo{Root: repo}, epics, "e", "main", lockDirOf); err != nil {
		t.Fatalf("squashEpic: %v", err)
	}
	if got := commitCount(t, repo); got != "1" {
		t.Errorf("commits on e after the marker is gone = %s, want 1 (squashed)", got)
	}
}
