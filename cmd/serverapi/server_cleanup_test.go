package serverapi

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/tickets"
)

func TestServerCleanupWrite_JSONPrintsAndARefusalExitsNonZero(t *testing.T) {
	store := t.TempDir()
	repo := testutil.TempRepo(t)
	if err := servertest.WriteEpic(store, "proj", ""); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store)
	call := (*apiclient.Reads).DeleteCleanupBranch

	var out bytes.Buffer
	err := runServerCleanupWrite(context.Background(), h.Client, &out, call, ops.CleanupWriteRequest{Project: "proj", Branch: "nope"}, true)
	if err == nil || !strings.Contains(out.String(), ops.ReasonCleanupUnknown) {
		t.Errorf("err = %v, out = %s", err, out.String())
	}
}

// Large: cleanup-agent could lose the server's refusal title and print a bare error, which needs a running server.
func TestClaudeStartRefusal_CleanupAgentPrintsTheTitle(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	// A done epic that has not landed on trunk is work for the cleanup agent.
	servertest.WriteCompleteEpic(t, store, "pending")
	fake := claudefake.New(t)
	fake.Update(func(s *claudefake.State) { s.LoggedIn, s.API = false, claudefake.APILoggedOut })
	f := rigs.StartDesignsIn(t, store, servertest.WithClaudeLogin(fake), servertest.WithDefaultHarness("claude"))
	servertest.WaitState(t, 10*time.Second, "claude logged out", func() (bool, string) {
		s := f.H.Server.ClaudeLogin().Status()
		return s.Known && s.State == claudeauth.StateLoggedOut, string(s.State)
	})

	_, err := runServer(t, f.H, "cleanup-agent", "--project", "proj")
	want := "refused (" + loginwire.ReasonClaudeLoggedOut + "): Claude is logged out"
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

func TestServerCleanupWrite_CleanupArchiveAliasTakesYes(t *testing.T) {
	store := t.TempDir()
	servertest.WriteCompleteEpic(t, store, "one")
	f := rigs.StartDesignsIn(t, store)
	res, err := f.H.Client.Sessions.Create(f.Ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Ticket: "proj:one/01", FixOf: "proj:one/01"})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	if _, err := runServer(t, f.H, "cleanup-archive", "--project", "proj", "--epic", "one"); err == nil {
		t.Fatal("alias without --yes archived an epic with a live session")
	}
	if _, err := runServer(t, f.H, "cleanup-archive", "--project", "proj", "--epic", "one", "--yes"); err != nil {
		t.Fatal(err)
	}
	archived, err := tickets.ArchivedEpicNames(filepath.Join(store, "proj"))
	if err != nil {
		t.Fatal(err)
	}
	if !archived["one"] {
		t.Error("alias did not archive the epic")
	}
}

func TestServerCleanup_JSONPrintsTheScan(t *testing.T) {
	store := t.TempDir()
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "feature-x")
	if err := servertest.WriteEpic(store, "proj", ""); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store)

	var out bytes.Buffer
	if err := runServerCleanup(context.Background(), h.Client, &out, "proj", true); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Project   string `json:"project"`
		Worktrees []struct {
			Path string `json:"path"`
		} `json:"worktrees"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range got.Worktrees {
		found = found || w.Path == wt
	}
	if got.Project != "proj" || !found {
		t.Errorf("--json = %s", out.String())
	}
}
