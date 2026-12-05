package startinitiative_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/workspaces"
	"github.com/elentok/gx/testutil/agentfake"
)

const initiative = "proj:finisher"

// start starts a server on the seeded Initiatives and returns the store too.
func start(t *testing.T, opts ...func(*server.Config)) (rigs.DesignsFixture, string) {
	t.Helper()
	store := t.TempDir()
	rigs.SeedInitiatives(t, store)
	return rigs.StartDesignsIn(t, store, opts...), store
}

func startSession(t *testing.T, f rigs.DesignsFixture) string {
	t.Helper()
	res := server.InitiativeStarter(f.H.Server).Start("proj", "finisher")
	if res.Refused || res.Session == nil {
		t.Fatalf("Start = %+v", res)
	}
	return res.Session.ID
}

func TestStart_PlainStrongestSessionInTrunkNamingTheInitiative(t *testing.T) {
	t.Parallel()
	f, _ := start(t)
	id := startSession(t, f)

	meta := servertest.ReadMeta(t, f.H, id)
	for key, want := range map[string]any{
		"tier": "strongest", "dir": f.Repo, "harness": string(agentfake.HarnessKind),
		"flow": nil, "ticket": nil, "initiative": initiative,
	} {
		if meta[key] != want {
			t.Errorf("meta[%s] = %v, want %v", key, meta[key], want)
		}
	}
	if got := f.H.Server.Workspaces().Workspace(id); got != workspaces.DefaultName {
		t.Errorf("workspace = %q, want %q", got, workspaces.DefaultName)
	}

	if err := f.H.Stop(); err != nil {
		t.Fatal(err)
	}
	f.H.Restart(t)
	if got := servertest.ReadMeta(t, f.H, id)["initiative"]; got != initiative {
		t.Errorf("initiative after restart = %v, want %q", got, initiative)
	}
}

func TestStart_JoinsTheInitiativesWorkspace(t *testing.T) {
	t.Parallel()
	f, _ := start(t)
	ws := f.H.Server.Workspaces()
	if err := ws.Create("side"); err != nil {
		t.Fatal(err)
	}
	if err := ws.SetMember(initiative, "side"); err != nil {
		t.Fatal(err)
	}
	if got := ws.Workspace(startSession(t, f)); got != "side" {
		t.Errorf("workspace = %q, want side", got)
	}
}

func TestStart_FailuresAreRefusalsThatLeaveTheInitiative(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		opts   []func(*server.Config)
		break_ func(t *testing.T, f rigs.DesignsFixture, store string)
		reason string
	}{
		"unknown harness": {
			opts:   []func(*server.Config){servertest.WithChatHarness("no-such-harness"), servertest.WithDefaultHarness("no-such-harness")},
			reason: wire.ReasonSessionUnknownHarness,
		},
		"missing program": {
			opts:   []func(*server.Config){servertest.WithDefaultHarness("codex")},
			break_: func(_ *testing.T, f rigs.DesignsFixture, _ string) { f.H.Programs.Missing("codex") },
			reason: wire.ReasonSessionHarnessMissing,
		},
		"no trunk checkout": {
			break_: func(t *testing.T, _ rigs.DesignsFixture, store string) {
				// No "repo" key at all: an empty one resolves the current folder.
				if err := os.WriteFile(filepath.Join(store, "proj", "project.json"), []byte(`{"name":"proj"}`), 0o644); err != nil {
					t.Fatal(err)
				}
			},
			reason: wire.ReasonSessionBadRequest,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, store := start(t, tc.opts...)
			if tc.break_ != nil {
				tc.break_(t, f, store)
			}
			epic := filepath.Join(store, "proj", "finisher", "ticket.md")
			before, err := os.ReadFile(epic)
			if err != nil {
				t.Fatal(err)
			}

			res := server.InitiativeStarter(f.H.Server).Start("proj", "finisher")
			if !res.Refused || res.Reason != tc.reason || res.Message == "" {
				t.Errorf("Start = %+v, want refusal %s with a message", res, tc.reason)
			}
			after, err := os.ReadFile(epic)
			if err != nil || string(after) != string(before) {
				t.Errorf("Initiative = %q (err %v), want unchanged", after, err)
			}
			if live := f.Live(t); len(live) != 0 {
				t.Errorf("live sessions = %+v, want none", live)
			}
		})
	}
}
