package harness_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/runnerfake"
)

// pathRig is a project whose launch PATH comes from a PATH row of the global
// list or of the project's own list.
type pathRig struct {
	h     *servertest.Harness
	pty   *runnerfake.Runner
	store string
}

func newPathRig(t *testing.T, scope, pathRow string) pathRig {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "01", "one", servertest.TicketOpts{})
	row, _ := json.Marshal([]string{"PATH=" + pathRow})
	extra := `,"auto-ff-merge":true`
	global := map[string]any{}
	if scope == "project" {
		extra += `,"agents":{"env":` + string(row) + `}`
	} else {
		global["agents"] = map[string]any{"env": []string{"PATH=" + pathRow}}
	}
	if err := servertest.WriteProjectRepo(store, "proj", repo, extra); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	servertest.WriteConfig(t, cfgPath, store, global)
	pty := runnerfake.NewRunner()
	h := servertest.StartWithStore(t, store, servertest.WithRunner(rigs.NewNamedFake(pty, "pty")), servertest.WithConfigFile(cfgPath), servertest.WithTestHolder())
	servertest.Reload(t, h)
	return pathRig{h: h, pty: pty, store: store}
}

func programDir(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// A program only the launch PATH holds is found, and one that PATH hides is
// missing, for the global list and the project's list alike.
func TestHarnessMissing_ReadsTheLaunchPath(t *testing.T) {
	t.Parallel()
	for _, scope := range []string{"global", "project"} {
		t.Run(scope+" row finds the program", func(t *testing.T) {
			t.Parallel()
			r := newPathRig(t, scope, programDir(t, "codex"))
			r.h.Programs.Missing("codex")
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if res, err := r.h.Client.Queue.Add(ctx, "proj:epic-a/01", "codex"); err != nil || res.Refused {
				t.Fatalf("add: %+v, %v", res, err)
			}
			servertest.WaitFor(t, 10*time.Second, "ticket launches", func() bool {
				return len(r.pty.Prompts("epic-a-iter-01")) > 0
			})
			res, err := r.h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Worktree: "feature", Harness: "codex"})
			if err != nil || res.Reason == wire.ReasonSessionHarnessMissing {
				t.Fatalf("create = %+v, %v; want no harness-missing refusal", res, err)
			}
		})
		t.Run(scope+" row hides the program", func(t *testing.T) {
			t.Parallel()
			r := newPathRig(t, scope, t.TempDir())
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if res, err := r.h.Client.Queue.Add(ctx, "proj:epic-a/01", "codex"); err != nil || res.Refused {
				t.Fatalf("add: %+v, %v", res, err)
			}
			servertest.WaitFor(t, 10*time.Second, "ticket held", func() bool {
				ex, err := r.h.Client.Reads.Explain(ctx, "proj:epic-a/01")
				return err == nil && ex.Verdict == wire.VerdictHarnessMissing && strings.Contains(ex.Reason, "codex is not on PATH")
			})
			if got := r.pty.Prompts("epic-a-iter-01"); len(got) != 0 {
				t.Errorf("held ticket launched: %v", got)
			}
			res, err := r.h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Worktree: "feature", Harness: "codex"})
			if err != nil || !res.Refused || res.Reason != wire.ReasonSessionHarnessMissing {
				t.Fatalf("create = %+v, %v; want a harness-missing refusal", res, err)
			}
		})
	}
}

// Saving the Default harness reads the scope's own launch PATH.
func TestDefaultHarness_SaveReadsTheScopesPath(t *testing.T) {
	t.Parallel()
	for _, scope := range []string{"global", "project"} {
		t.Run(scope, func(t *testing.T) {
			t.Parallel()
			r := newPathRig(t, scope, programDir(t, "codex"))
			r.h.Programs.Missing("codex")
			req := ops.SetDefaultHarnessRequest{Scope: scope, Harness: "codex"}
			if scope == "project" {
				req.Project = "proj"
			}
			if res := rigs.SetHarness(t, r.h, req); res.Refused {
				t.Fatalf("save = %+v, want accepted", res)
			}
		})
	}
}
