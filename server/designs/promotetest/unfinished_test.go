package promotetest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/initiative"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets/promotecopy"
)

func startCreateFail(t *testing.T) promoteFixture {
	t.Helper()
	hooks := t.TempDir()
	armHook(t, hooks, chatdrafts.HookPromoteCreateFail)
	return startPromoteWith(t, "idea", nil, func(c *server.Config) { c.ForkHookDir = hooks })
}

func (f promoteFixture) unfinished(t *testing.T) []initiative.UnfinishedPromote {
	t.Helper()
	snap, err := f.H.Client.Snapshot(f.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	return snap.UnfinishedPromotes
}

func (f promoteFixture) promoteUnfinished(t *testing.T, epic string) {
	t.Helper()
	res, err := f.promote(t, epic, "what we found")
	if err != nil || res.Refused || res.EpicCreated || res.Reason != ops.ReasonPromoteDesignDeleted {
		t.Fatalf("promote = %+v, %v, want an unfinished promote", res, err)
	}
}

func TestUnfinishedPromoteIsReported(t *testing.T) {
	f := startCreateFail(t)
	if err := os.MkdirAll(filepath.Join(f.mapDir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(f.mapDir, "images", "shot.png"), "png")
	branch := strings.TrimSpace(servertest.GitOut(t, f.worktree, "rev-parse", "--abbrev-ref", "HEAD"))
	events := rigs.EventStream(t, f.H)

	f.promoteUnfinished(t, "proj:idea")

	timeout := time.After(10 * time.Second)
	// Earlier events of this address come from the stop and the removal, so
	// each one is checked against the snapshot.
	for seen := false; !seen; {
		select {
		case e := <-events:
			seen = e.Type == wire.EventTicketChanged && e.Address == "proj:idea" && len(f.unfinished(t)) == 1
		case <-timeout:
			t.Fatal("no ticket-changed event for proj:idea with the row in place")
		}
	}

	for _, path := range []string{f.mapDir, f.worktree} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", path, err)
		}
	}
	if out := servertest.GitOut(t, f.Repo, "branch", "--list", branch); out != "" {
		t.Errorf("branch is still there: %s", out)
	}
	rows := f.unfinished(t)
	copyDir := promotecopy.Dir(f.project, "idea")
	if len(rows) != 1 || rows[0].Address != "proj:idea" || rows[0].CopyPath != copyDir || rows[0].Error == "" {
		t.Fatalf("rows = %+v, want one of proj:idea with an error and copy %s", rows, copyDir)
	}
	saved, err := promotecopy.Read(f.project, "idea")
	if err != nil || saved.Findings != "what we found" || len(saved.Images) != 1 {
		t.Errorf("copy = %+v, %v, want the findings and one image", saved, err)
	}
	for _, image := range saved.Images {
		if _, err := os.Stat(image); err != nil || !strings.HasPrefix(image, copyDir) {
			t.Errorf("image %s is not in the copy: %v", image, err)
		}
	}
	if res := f.Open(t, "proj:idea", false); !res.Refused {
		t.Errorf("open = %+v, want a refusal", res)
	}
	// No epic is left at the address, so there is no detail to carry
	// promote_error or to name an Initiative.
	if code, _, body := rigs.GetEpicDetail(t, f.H, f.Base, "proj:idea"); code != 404 {
		t.Errorf("detail = %d %s, want 404", code, body)
	}
}

func TestUnfinishedPromotesAreOrderedByAddress(t *testing.T) {
	f := startCreateFail(t)
	res, err := f.H.Client.Sessions.OpenDesign(f.Ctx, wire.DesignOpenRequest{Epic: "alpha", NewDesign: true, Idea: "alpha", Project: "proj"})
	if err != nil || res.Refused {
		t.Fatalf("open = %+v, %v", res, err)
	}

	f.promoteUnfinished(t, "proj:idea")
	f.promoteUnfinished(t, "proj:alpha")

	rows := f.unfinished(t)
	if len(rows) != 2 || rows[0].Address != "proj:alpha" || rows[1].Address != "proj:idea" {
		t.Errorf("rows = %+v, want proj:alpha then proj:idea", rows)
	}
}

func TestPromoteWithTheHooksOffReportsNothing(t *testing.T) {
	f := startPromote(t)
	if res, err := f.promote(t, "proj:idea", "what we found"); err != nil || !res.EpicCreated {
		t.Fatalf("promote = %+v, %v, want an Initiative", res, err)
	}
	if rows := f.unfinished(t); len(rows) != 0 {
		t.Errorf("rows = %+v, want none", rows)
	}
}
