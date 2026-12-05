package epics_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/initiative"
)

const unshaped = "proj:finisher"

func startInitiativeSessions(t *testing.T, opts ...func(*server.Config)) (rigs.DesignsFixture, string) {
	t.Helper()
	store := t.TempDir()
	rigs.SeedInitiatives(t, store)
	return rigs.StartDesignsIn(t, store, opts...), store
}

func pageOf(t *testing.T, f rigs.DesignsFixture, address string) initiative.InitiativePage {
	t.Helper()
	code, p := getInitiative(t, f.H, f.Base, address)
	if code != http.StatusOK {
		t.Fatalf("%s: status %d", address, code)
	}
	return p
}

func startShaping(t *testing.T, f rigs.DesignsFixture) wire.SessionResult {
	t.Helper()
	res, err := f.H.Client.Sessions.StartInitiative(f.Ctx, initiative.StartSessionRequest{Address: unshaped})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// breakTrunk makes every start fail: the project file loses its repo.
func breakTrunk(t *testing.T, store string) {
	t.Helper()
	// No "repo" key at all: an empty one resolves the current folder.
	if err := os.WriteFile(filepath.Join(store, "proj", "project.json"), []byte(`{"name":"proj"}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInitiativePage_SaysUnshapedUntilAMilestoneHasADesign(t *testing.T) {
	t.Parallel()
	f, _ := startInitiativeSessions(t)
	p := pageOf(t, f, unshaped)
	if !p.Unshaped || p.SessionID != "" || p.StartError != "" {
		t.Errorf("unshaped page = %v %q %q, want unshaped only", p.Unshaped, p.SessionID, p.StartError)
	}
	if pageOf(t, f, "proj:alpha").Unshaped {
		t.Error("proj:alpha has a Design, yet says unshaped")
	}
}

func TestInitiativePage_NamesTheStartedSessionUntilItExits(t *testing.T) {
	t.Parallel()
	f, _ := startInitiativeSessions(t)
	res := startShaping(t, f)
	if res.Session == nil {
		t.Fatalf("start = %+v", res)
	}
	if got := pageOf(t, f, unshaped).SessionID; got != res.Session.ID {
		t.Errorf("session = %q, want %q", got, res.Session.ID)
	}
	if stop, err := f.H.Client.Sessions.Stop(f.Ctx, res.Session.ID); err != nil || stop.Refused {
		t.Fatalf("stop = %+v, %v", stop, err)
	}
	if got := pageOf(t, f, unshaped).SessionID; got != "" {
		t.Errorf("session after stop = %q, want none", got)
	}
}

func TestInitiativePage_CarriesTheStartErrorUntilAStartSucceeds(t *testing.T) {
	t.Parallel()
	f, store := startInitiativeSessions(t)
	snap, err := f.H.Client.Snapshot(f.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Only events from here on: the start-up scan also names the Initiative.
	evs, err := f.H.Client.Events(f.Ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}

	breakTrunk(t, store)
	res := startShaping(t, f)
	if !res.Refused || res.Message == "" {
		t.Fatalf("start = %+v, want a refusal", res)
	}
	servertest.WaitForEvent(f.Ctx, t, evs, wire.EventTicketChanged, unshaped)
	if got := pageOf(t, f, unshaped).StartError; got != res.Message {
		t.Errorf("start error = %q, want %q", got, res.Message)
	}

	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", f.Repo)
	if ok := startShaping(t, f); ok.Session == nil {
		t.Fatalf("start = %+v", ok)
	}
	servertest.WaitForEvent(f.Ctx, t, evs, wire.EventTicketChanged, unshaped)
	if got := pageOf(t, f, unshaped).StartError; got != "" {
		t.Errorf("start error after a success = %q, want none", got)
	}
}

func TestInitiativePage_DropsTheStartErrorOnRestart(t *testing.T) {
	t.Parallel()
	f, _ := startInitiativeSessions(t, servertest.WithDefaultHarness("no-such-harness"))
	res := startShaping(t, f)
	if got := pageOf(t, f, unshaped).StartError; got == "" || got != res.Message {
		t.Fatalf("start error = %q, want %q", got, res.Message)
	}
	if err := f.H.Stop(); err != nil {
		t.Fatal(err)
	}
	f.H.Restart(t)
	// The client, not the web: a second web login is refused after a restart.
	p, err := f.H.Client.Reads.InitiativeDetail(f.Ctx, unshaped)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Unshaped || p.StartError != "" {
		t.Errorf("page after restart = %v %q, want unshaped with no error", p.Unshaped, p.StartError)
	}
}
