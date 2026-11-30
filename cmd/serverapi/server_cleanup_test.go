package serverapi

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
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
