package serverapi

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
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
	// A done epic that has not landed and has been quiet for long is an Unclear
	// row, which is work for the cleanup agent.
	servertest.WriteCompleteEpic(t, store, "pending")
	tickets, err := filepath.Glob(filepath.Join(store, "proj", "pending", "issues", "*.md"))
	if err != nil || len(tickets) == 0 {
		t.Fatalf("tickets = %v, err = %v", tickets, err)
	}
	old := time.Now().Add(-30 * 24 * time.Hour)
	for _, path := range tickets {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	fake := claudefake.New(t)
	fake.Update(func(s *claudefake.State) { s.LoggedIn, s.API = false, claudefake.APILoggedOut })
	f := rigs.StartDesignsIn(t, store, servertest.WithClaudeLogin(fake), servertest.WithDefaultHarness("claude"))
	servertest.WaitState(t, 10*time.Second, "claude logged out", func() (bool, string) {
		s := f.H.Server.ClaudeLogin().Status()
		return s.Known && s.State == claudeauth.StateLoggedOut, string(s.State)
	})

	_, err = runServer(t, f.H, "cleanup-agent", "--project", "proj")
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

func TestServerCleanup_NoProjectPrintsTheRowsOfAllProjects(t *testing.T) {
	store := t.TempDir()
	for _, p := range []string{"proj", "other", "broken"} {
		if err := servertest.WriteEpic(store, p, ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"proj", "other"} {
		repo, wt := testutil.TempRepoWithLinkedWorktree(t, p+"-work")
		testutil.AmendAged(t, wt)
		if err := testutil.AgeRepo(repo); err != nil {
			t.Fatal(err)
		}
		servertest.SetProjectRepo(t, store, p, repo)
	}
	servertest.SetProjectRepo(t, store, "broken", t.TempDir())
	h := servertest.StartWithStore(t, store)

	// The list never waits for a scan, so poll until every project is scanned.
	var out string
	servertest.WaitState(t, 10*time.Second, "every project scanned", func() (bool, string) {
		var err error
		out, err = runServer(t, h, "cleanup")
		if err != nil {
			t.Fatal(err)
		}
		list, err := h.Client.Reads.CleanupAll(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		scanning := slices.ContainsFunc(list.Projects, func(p ops.CleanupProject) bool { return p.State == ops.CleanupStateScanning })
		if !scanning {
			out, err = runServer(t, h, "cleanup")
			if err != nil {
				t.Fatal(err)
			}
		}
		return !scanning, out
	})
	for _, want := range []string{"proj proj-work", "other other-work", "broken: "} {
		if !strings.Contains(out, want) {
			t.Errorf("out = %q, want %q", out, want)
		}
	}

	out, err := runServer(t, h, "cleanup", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var list ops.CleanupList
	if err := json.Unmarshal([]byte(out), &list); err != nil || len(list.Rows) != 2 || len(list.Projects) != 4 {
		t.Errorf("--json = %s, err = %v, want 2 rows of 3 projects and scratch", out, err)
	}
}

func TestServerCleanupAdvise_RecordsAndRefusesAnOldToken(t *testing.T) {
	store := t.TempDir()
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "work")
	testutil.AmendAged(t, wt)
	// An uncommitted file makes the row Unclear.
	dirt := filepath.Join(wt, "dirt.txt")
	if err := os.WriteFile(dirt, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := testutil.AgeRepo(repo, dirt); err != nil {
		t.Fatal(err)
	}
	if err := servertest.WriteEpic(store, "proj", ""); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store)
	rep, err := h.Client.Reads.Cleanup(context.Background(), "proj")
	if err != nil || len(rep.Rows) != 1 {
		t.Fatalf("rows = %+v, err = %v", rep.Rows, err)
	}
	args := func(token string) []string {
		return []string{"cleanup-advise", "--project", "proj", "--item", rep.Rows[0].ID, "--state", token, "--verdict", "safe", "--reason", "old try"}
	}

	if _, err := runServer(t, h, args(rep.Rows[0].Token)...); err != nil {
		t.Errorf("advise with the report's token: %v", err)
	}
	if out, err := runServer(t, h, append(args("old"), "--json")...); err == nil || !strings.Contains(out, ops.ReasonCleanupChanged) {
		t.Errorf("advise with an old token: err = %v, out = %s", err, out)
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
