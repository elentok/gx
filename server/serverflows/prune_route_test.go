package serverflows_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/nativerunner/proctable"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
)

// noProcs runs no process, so every agent directory is dead.
type noProcs struct{}

func (noProcs) Lookup(int) (proctable.Process, bool, error) {
	return proctable.Process{}, false, nil
}

func agentDir(t *testing.T, root, label string, touched time.Time) string {
	t.Helper()
	dir := filepath.Join(root, label)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := nativerunner.WriteMeta(dir, nativerunner.Meta{Runner: "headless", PID: 4242, Label: label}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, nativerunner.OutFile), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{nativerunner.MetaFile, nativerunner.OutFile} {
		if err := os.Chtimes(filepath.Join(dir, f), touched, touched); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestPrune_HeadlessDirsArePrunedUnderAPtyConfig(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	ticket := filepath.Join(store, "proj", "epic-a", "issues", "01-first.md")
	if err := ticketops.Claim(ticket); err != nil {
		t.Fatal(err)
	}
	if err := ticketops.Pause(filepath.Join(store, "proj"), "epic-a", "01", ticket, events.IterationError, "stuck", runlog.Event{}, ticketops.PauseOpts{}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	retention := 36 * time.Hour
	expired := time.Now().Add(-retention - time.Hour)
	old := agentDir(t, root, "old", expired)
	paused := agentDir(t, root, "epic-a-iter-01", expired)
	fresh := agentDir(t, root, "fresh", time.Now())

	configured := servertest.NewRenamedFake("pty", nativerunner.VerdictLive)
	servertest.StartWithStore(t, store, servertest.WithRunnerFor(configured, func(name, project string) agentrunner.Runner {
		if name == "headless" && project == "proj" {
			return &nativerunner.Headless{Root: root, Procs: noProcs{}}
		}
		if name == configured.Name() {
			return configured
		}
		return nil
	}), func(c *server.Config) {
		c.LogRetention = retention
	})

	servertest.WaitFor(t, 10*time.Second, "the expired headless dir to be pruned", func() bool {
		_, err := os.Stat(filepath.Join(old, nativerunner.OutFile))
		return errors.Is(err, os.ErrNotExist)
	})
	for _, kept := range []string{paused, fresh} {
		if _, err := os.Stat(filepath.Join(kept, nativerunner.OutFile)); err != nil {
			t.Errorf("%s was pruned: %v", filepath.Base(kept), err)
		}
	}
}
