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
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/server/workspaces"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/promotecopy"
)

// armHook creates the hook file and returns the disarm. The cleanup disarms too,
// so a failed test does not leave the server waiting.
func armHook(t *testing.T, dir, name string) (disarm func()) {
	t.Helper()
	path := filepath.Join(dir, name)
	writeFile(t, path, "")
	disarm = func() { _ = os.Remove(path) }
	t.Cleanup(disarm)
	return disarm
}

// promoteInBackground returns a channel closed when the promote of proj:idea
// has succeeded or failed the test.
func (f promoteFixture) promoteInBackground(t *testing.T) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		res, err := f.promote(t, "proj:idea", "what we found")
		if err != nil || !res.EpicCreated {
			t.Errorf("promote = %+v, %v, want a created epic", res, err)
		}
	}()
	return done
}

func (f promoteFixture) assertNoDesignFields(t *testing.T) {
	t.Helper()
	if text := f.initiative(); text == "" || strings.Contains(text, "design_") {
		t.Errorf("Initiative = %q, want one with no design_ key", text)
	}
}

// Large: a Design could be replaced mid stats write, which needs the live server and a real race.
func TestPromoteWaitsForARunningStatsWrite(t *testing.T) {
	hooks := t.TempDir()
	f := startPromoteWith(t, "idea", nil, func(c *server.Config) { c.StampDesignStats, c.ForkHookDir = true, hooks })
	f.H.Server.Rescan() // the stats writer skips a map no rescan has seen
	disarm := armHook(t, hooks, chatdrafts.HookStatsHold)
	if err := epicstamp.OverwriteEpicFields(f.mapDir, map[string]any{"design_step": "review"}); err != nil {
		t.Fatal(err)
	}
	f.H.Server.Rescan()
	servertest.WaitFor(t, 10*time.Second, "the stats write to wait", func() bool {
		log, _ := os.ReadFile(server.LogPath(f.H.StateDir))
		return strings.Contains(string(log), "design stats held")
	})

	done := f.promoteInBackground(t)
	servertest.WaitFor(t, 10*time.Second, "the design session to stop", func() bool { return len(f.Live(t)) == 0 })
	// A promote that does not wait for the write finishes well inside this.
	if servertest.Poll(500*time.Millisecond, func() bool { return f.initiative() != "" }) {
		t.Error("the Design was replaced while a stats write was running")
	}
	disarm()
	<-done
	f.assertNoDesignFields(t)
	f.H.Server.Rescan()
	f.assertNoDesignFields(t)
}

func TestPromoteKeepsTheWorkspace(t *testing.T) {
	for _, workspace := range []string{"Other", workspaces.DefaultName} {
		t.Run(workspace, func(t *testing.T) {
			hooks := t.TempDir()
			f := startPromoteWith(t, "idea", nil, func(c *server.Config) { c.ForkHookDir = hooks })
			if workspace != workspaces.DefaultName {
				if _, err := f.H.Client.Admin.CreateWorkspace(f.Ctx, workspace); err != nil {
					t.Fatal(err)
				}
				if err := f.H.Server.Workspaces().SetMember("proj:idea", workspace); err != nil {
					t.Fatal(err)
				}
			}
			assertWorkspace := func(when string) {
				t.Helper()
				if got := f.H.Server.Workspaces().Workspace("proj:idea"); got != workspace {
					t.Errorf("workspace %s = %q, want %q", when, got, workspace)
				}
			}

			disarm := armHook(t, hooks, chatdrafts.HookPromoteHoldRemoved)
			done := f.promoteInBackground(t)
			servertest.WaitFor(t, 10*time.Second, "the map folder to go", func() bool {
				_, err := os.Stat(f.mapDir)
				return os.IsNotExist(err)
			})
			f.H.Server.Rescan()
			assertWorkspace("between the delete and the create")
			disarm()
			<-done
			assertWorkspace("after the promote")
			f.H.Server.Rescan()
			assertWorkspace("after another rescan")
		})
	}
}

// startDesignSession opens the design session of proj:map and waits for it to
// be idle.
func startDesignSession(t *testing.T) (f rigs.DesignsFixture, project, id string) {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "map", "01", "first", "")
	writeFile(t, filepath.Join(store, "proj", "map", "ticket.md"), "---\nkind: map\n---\n")
	f = rigs.StartDesignsIn(t, store, servertest.WithEnv(agentfake.ProgramInputEnv+"=1", "CLAUDE_CONFIG_DIR="+t.TempDir()))
	res := f.Open(t, "proj:map", false)
	if res.Session == nil {
		t.Fatalf("open = %+v", res)
	}
	id = res.Session.ID
	conv, _ := servertest.ReadMeta(t, f.H, id)["conversation_id"].(string)
	servertest.WaitForHolder(t, filepath.Join(f.H.SessionsDir, id))
	servertest.Report(t, conv, agentfake.Control{State: "idle"})
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	return f, filepath.Join(store, "proj"), id
}

func saveCopy(t *testing.T, project, name string) {
	t.Helper()
	if err := promotecopy.Save(project, promotecopy.Copy{Name: name}, nil); err != nil {
		t.Fatal(err)
	}
}

func assertRefusedOnBothRoutes(t *testing.T, f rigs.DesignsFixture, route, body string, res wire.SessionResult, err error) {
	t.Helper()
	if err != nil || !res.Refused || res.Reason != ops.ReasonPromoteUnfinished {
		t.Errorf("CLI %s = %+v, %v, want refusal %s", route, res, err, ops.ReasonPromoteUnfinished)
	}
	// A current token: a stale one is refused as stale before the guard runs.
	status, out := servertest.WebPostJSON(t, f.Base+"/v1/sessions/"+route, body, f.Ck, "", servertest.JSONPost(f.Base))
	if status != 200 || servertest.ReasonOf(t, out) != ops.ReasonPromoteUnfinished {
		t.Errorf("web %s = %d %s, want refusal %s", route, status, out, ops.ReasonPromoteUnfinished)
	}
}

func TestResumeIsRefusedDuringAnUnfinishedPromote(t *testing.T) {
	f, project, id := startDesignSession(t)
	if res, err := f.H.Client.Sessions.Stop(f.Ctx, id); err != nil || res.Refused {
		t.Fatalf("stop = %+v, %v", res, err)
	}
	servertest.WaitFor(t, 10*time.Second, "the session to exit", func() bool { return len(f.Live(t)) == 0 })

	saveCopy(t, project, "map")
	res, err := f.H.Client.Sessions.Resume(f.Ctx, id)
	token := rigs.SessionToken(f.Ctx, t, f.H, id)
	assertRefusedOnBothRoutes(t, f, "resume", `{"id":"`+id+`","state":"`+token+`"}`, res, err)
	// The method itself refuses, whatever route calls it.
	res, err = server.ResumerOf(f.H.Server).ResumeSession(wire.SessionResumeRequest{ID: id})
	if err != nil || !res.Refused || res.Reason != ops.ReasonPromoteUnfinished {
		t.Errorf("ResumeSession = %+v, %v, want refusal %s", res, err, ops.ReasonPromoteUnfinished)
	}
	if live := f.Live(t); len(live) != 0 {
		t.Errorf("live sessions = %+v, want none", live)
	}

	if err := promotecopy.Remove(project, "map"); err != nil {
		t.Fatal(err)
	}
	saveCopy(t, project, "other")
	if res, err := f.H.Client.Sessions.Resume(f.Ctx, id); err != nil || res.Refused {
		t.Errorf("resume with no copy of the map = %+v, %v", res, err)
	}
}

func TestSwitchIsRefusedDuringAnUnfinishedPromote(t *testing.T) {
	f, project, id := startDesignSession(t)
	saveCopy(t, project, "map")
	model := servertest.ReadMeta(t, f.H, id)["model"]

	res, err := f.H.Client.Sessions.Switch(f.Ctx, wire.SessionSwitchRequest{ID: id, Model: "opus"})
	token := rigs.SessionToken(f.Ctx, t, f.H, id)
	assertRefusedOnBothRoutes(t, f, "switch", `{"id":"`+id+`","model":"opus","state":"`+token+`"}`, res, err)
	res, err = server.ResumerOf(f.H.Server).SwitchSession(wire.SessionSwitchRequest{ID: id, Model: "opus"})
	if err != nil || !res.Refused || res.Reason != ops.ReasonPromoteUnfinished {
		t.Errorf("SwitchSession = %+v, %v, want refusal %s", res, err, ops.ReasonPromoteUnfinished)
	}
	if got := servertest.ReadMeta(t, f.H, id)["model"]; got != model {
		t.Errorf("model = %v, want %v", got, model)
	}
	if live := f.Live(t); len(live) != 1 {
		t.Errorf("live sessions = %+v, want the one", live)
	}

	if err := promotecopy.Remove(project, "map"); err != nil {
		t.Fatal(err)
	}
	if res, err := f.H.Client.Sessions.Switch(f.Ctx, wire.SessionSwitchRequest{ID: id, Model: "opus"}); err != nil || res.Refused {
		t.Errorf("switch with no copy = %+v, %v", res, err)
	}
}
