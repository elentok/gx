package devbuild_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/devvite/vitetest"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
)

// guardRig is a server whose restart binary is a fake that is also the install
// target, so a build and a restart can both be claimed.
type guardRig struct {
	h    *servertest.Harness
	make fakeMake
	// restart logs each of its runs in $ctl/calls.
	restart    fakeTool
	spawns     atomic.Int32
	spawnFails atomic.Bool
}

type guardSetup struct {
	// makeBody and checkBody are the bodies of `make` and of the restart check.
	makeBody, checkBody string
	// goBody runs before `go` prints the target.
	goBody     string
	noCheckout bool
}

func startGuardRig(t *testing.T, s guardSetup) *guardRig {
	t.Helper()
	r := &guardRig{make: newFakeMake(t, s.makeBody), restart: fakeTool{bin: t.TempDir(), ctl: t.TempDir()}}
	bin := filepath.Join(r.restart.bin, "gx")
	script := "#!/bin/sh\n" +
		"ctl='" + r.restart.ctl + "'\n" +
		"PATH=$PATH:/usr/bin:/bin\n" +
		`echo "$1" >> "$ctl/calls"` + "\n" +
		s.checkBody + "\n" +
		`echo '{"version":"new-2","config":{"ok":true},"projects":[]}'` + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	r.make.goTool = newFakeGo(t, s.goBody+"\n"+printTarget(bin))
	checkout := ""
	if !s.noCheckout {
		checkout = vitetest.WriteDevCheckout(t, true)
	}
	r.h = startServer(t, r.make, checkout, restartsAt(bin), func(c *server.Config) {
		c.SpawnRestart = func(string) (<-chan struct{}, error) {
			if r.spawnFails.Load() {
				return nil, errors.New("no spawn")
			}
			r.spawns.Add(1)
			return nil, nil
		}
	})
	return r
}

// confirmed matches what the fake restart check shows.
var confirmed = ops.RestartRequest{NewVersion: "new-2", ConfigOK: true, FailingProjects: []string{}}

func (r *guardRig) postRestart(t *testing.T, req ops.RestartRequest) ops.RestartResult {
	t.Helper()
	res, err := r.h.Client.Admin.Restart(context.Background(), req)
	if err != nil {
		t.Errorf("Restart: %v", err)
	}
	return res
}

func (r *guardRig) mustRestart(t *testing.T) {
	t.Helper()
	if res := r.postRestart(t, confirmed); !res.Started {
		t.Fatalf("restart = %+v, want started", res)
	}
}

func awaitRun(t *testing.T, tool fakeTool, name string) {
	t.Helper()
	servertest.WaitFor(t, waitLimit, "the fake to run", func() bool {
		_, err := os.Stat(filepath.Join(tool.ctl, name))
		return err == nil
	})
}

func assertRefused(t *testing.T, res ops.DevBuildStartResult, reason string) {
	t.Helper()
	if !res.Refused || res.Reason != reason || res.Message == "" {
		t.Errorf("start = %+v, want refused %s with a message", res, reason)
	}
}

func TestGuard_ARestartDuringABuildIsRefusedBeforeTheCheck(t *testing.T) {
	t.Parallel()
	r := startGuardRig(t, guardSetup{makeBody: holdUntilReleased})
	if res := startBuild(t, r.h); res.Refused {
		t.Fatalf("start = %+v", res)
	}

	res := r.postRestart(t, confirmed)

	if !res.Refused || res.Reason != ops.ReasonDevBuildRunning || res.Restarting || res.Started ||
		!strings.Contains(res.Message, "Dev build is running") {
		t.Errorf("restart = %+v, want refused build-running and not restarting", res)
	}
	if _, err := os.Stat(filepath.Join(r.restart.ctl, "calls")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("restart binary ran (%v), want no restart check", err)
	}
	if n := r.spawns.Load(); n != 0 {
		t.Errorf("spawns = %d, want none", n)
	}

	r.make.release(t)
	awaitEnd(t, r.h)
	r.mustRestart(t)
}

func TestGuard_AStartDuringARestartCheckIsInProgress(t *testing.T) {
	t.Parallel()
	r := startGuardRig(t, guardSetup{makeBody: "exit 0", checkBody: holdUntilReleased})
	restarted := make(chan ops.RestartResult, 1)
	go func() { restarted <- r.postRestart(t, confirmed) }()
	awaitRun(t, r.restart, "calls")

	assertRefused(t, startBuild(t, r.h), ops.ReasonRestartInProgress)

	r.restart.release(t)
	if res := <-restarted; !res.Started {
		t.Errorf("restart = %+v, want started", res)
	}
}

func TestGuard_ARestartClaimedDuringTheTargetCheckWins(t *testing.T) {
	t.Parallel()
	r := startGuardRig(t, guardSetup{makeBody: "exit 0", goBody: holdUntilReleased})
	started := make(chan ops.DevBuildStartResult, 1)
	go func() {
		res, err := r.h.Client.Admin.StartDevBuild(context.Background())
		if err != nil {
			t.Errorf("StartDevBuild: %v", err)
		}
		started <- res
	}()
	awaitRun(t, r.make.goTool.fakeTool, "runs")

	r.mustRestart(t)
	r.make.goTool.release(t)

	assertRefused(t, <-started, ops.ReasonRestartInProgress)
}

func TestGuard_ARestartThatDidNotStartFreesTheBuild(t *testing.T) {
	t.Parallel()
	for name, refuse := range map[string]func(*guardRig) ops.RestartRequest{
		"refused":      func(*guardRig) ops.RestartRequest { return ops.RestartRequest{} },
		"failed spawn": func(r *guardRig) ops.RestartRequest { r.spawnFails.Store(true); return confirmed },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startGuardRig(t, guardSetup{makeBody: "exit 0"})
			if res := r.postRestart(t, refuse(r)); !res.Refused {
				t.Fatalf("restart = %+v, want refused", res)
			}

			if res := startBuild(t, r.h); res.Refused {
				t.Fatalf("start = %+v, want accepted", res)
			}
			awaitEnd(t, r.h)
		})
	}
}

func TestGuard_RefusalOrder(t *testing.T) {
	t.Parallel()
	t.Run("no-checkout over in_progress", func(t *testing.T) {
		t.Parallel()
		r := startGuardRig(t, guardSetup{makeBody: "exit 0", noCheckout: true})
		r.mustRestart(t)

		assertRefused(t, startBuild(t, r.h), ops.ReasonDevBuildNoCheckout)
	})
	t.Run("in_progress over a broken go", func(t *testing.T) {
		t.Parallel()
		r := startGuardRig(t, guardSetup{makeBody: "exit 0", goBody: "exit 1"})
		r.mustRestart(t)

		assertRefused(t, startBuild(t, r.h), ops.ReasonRestartInProgress)
	})
	t.Run("build-running over a broken go", func(t *testing.T) {
		t.Parallel()
		r := startGuardRig(t, guardSetup{makeBody: holdUntilReleased, goBody: `[ -e "$ctl/broken" ] && exit 1`})
		if res := startBuild(t, r.h); res.Refused {
			t.Fatalf("start = %+v", res)
		}
		if err := os.WriteFile(filepath.Join(r.make.goTool.ctl, "broken"), nil, 0o644); err != nil {
			t.Fatal(err)
		}

		assertRefused(t, startBuild(t, r.h), ops.ReasonDevBuildRunning)
		r.make.release(t)
		awaitEnd(t, r.h)
	})
}
