package projects_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/migratefail"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/migrationstate"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

func migrateStore(t *testing.T, projects ...string) string {
	t.Helper()
	store := t.TempDir()
	for _, p := range projects {
		dir := filepath.Join(store, p)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "project.json"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func okStep(name string, ran *[]string) migrations.Step {
	return migrations.Step{Name: name, Run: func(env migrations.Env) ([]tickets.MigrationChange, error) {
		// The harness store also holds the scratch project; leave it out of the count.
		if filepath.Base(env.Root) != projects.ScratchProject {
			*ran = append(*ran, name)
		}
		return nil, nil
	}}
}

func appliedOf(t *testing.T, store, project string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(store, project, migrations.AppliedFile))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

var waitMigrations = servertest.WaitMigrations

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	servertest.WaitFor(t, 15*time.Second, "the condition", ok)
}

// Seam: a start backfills the Epic range of every registered project, each from
// its own repo's reflog, through the default registry.
func TestMigrate_StartBackfillsEveryProjectEpicRange(t *testing.T) {
	t.Parallel()
	store := migrateStore(t, "alpha", "beta")
	want := map[string][2]string{}
	for _, project := range []string{"alpha", "beta"} {
		repo := testutil.TempRepo(t)
		epic := project + "-epic"
		testutil.MustGitExported(t, repo, "checkout", "-b", "b-"+epic, "main")
		testutil.WriteFile(t, repo, epic+".txt", epic)
		testutil.CommitAll(t, repo, "work\n\nRalph-Loop-Ticket: "+epic+"/01")
		testutil.MustGitExported(t, repo, "checkout", "main")
		old := gitRev(t, repo, "main")
		testutil.MustGitExported(t, repo, "merge", "--ff-only", "b-"+epic)
		want[project] = [2]string{old, gitRev(t, repo, "main")}

		if err := servertest.WriteProjectRepo(store, project, repo, `,"trunk":"main"`); err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(store, project, epic)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		md := "---\nkind: loop\nstatus: open\ncreated_at: 2026-01-02T03:04:05Z\nmerged_at: 2026-02-02T03:04:05Z\n---\n# E\n"
		if err := os.WriteFile(filepath.Join(dir, "ticket.md"), []byte(md), 0o644); err != nil {
			t.Fatal(err)
		}
		ev := runlog.Event{Type: string(events.CherryPicked), Ticket: "01"}
		if err := runlog.AppendEvent(filepath.Join(store, project), epic, ev); err != nil {
			t.Fatal(err)
		}
	}

	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.Migrations = migrations.Default })
	waitMigrations(t, h)

	for project, r := range want {
		e := tickets.LoadEpicTicketMD(filepath.Join(store, project, project+"-epic"))
		if e.RangeBase != r[0] || e.RangeTip != r[1] {
			t.Errorf("%s range = %s..%s, want %s..%s", project, e.RangeBase, e.RangeTip, r[0], r[1])
		}
		if !strings.Contains(appliedOf(t, store, project), "epic-range-backfill\n") {
			t.Errorf("%s applied = %q", project, appliedOf(t, store, project))
		}
	}
}

func gitRev(t *testing.T, dir, ref string) string {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", ref)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse %s: %v", ref, err)
	}
	return strings.TrimSpace(string(out))
}

// Seam: a start migrates, records, keeps going past a failure, clears a stale
// record on a pass, and a second start runs nothing.
func TestMigrate_StartRunsPendingStepsAndRecords(t *testing.T) {
	t.Parallel()
	store := migrateStore(t, "bad", "good")
	var ran []string
	reg := &migrations.Registry{}
	reg.Register(okStep("one", &ran))
	reg.Register(migrations.Step{Name: "boom", Run: func(env migrations.Env) ([]tickets.MigrationChange, error) {
		if filepath.Base(env.Root) == "bad" {
			return nil, errors.New("exploded")
		}
		return nil, nil
	}})
	reg.Register(okStep("three", &ran))
	// A stale record for the passing project is cleared.
	h := servertest.StartWithStore(t, store, func(c *server.Config) {
		c.Migrations = reg
		if err := migratefail.Record(c.StateDir, "good", "old"); err != nil {
			t.Fatal(err)
		}
	})
	waitMigrations(t, h)

	if got := appliedOf(t, store, "good"); got != "one\nboom\nthree\n" {
		t.Errorf("good applied = %q", got)
	}
	if got := appliedOf(t, store, "bad"); got != "one\n" {
		t.Errorf("bad applied = %q", got)
	}
	fails, err := migratefail.Read(h.StateDir, []string{"bad", "good"})
	if err != nil {
		t.Fatal(err)
	}
	if len(fails) != 1 || fails[0].Project != "bad" || !strings.Contains(fails[0].Error, "exploded") {
		t.Errorf("failures = %v", fails)
	}
	if len(ran) != 3 {
		t.Errorf("ran = %v, want one (bad), then one and three (good); nothing after the failure", ran)
	}

	// Second start over the same store: only the failed step is pending.
	ran = nil
	h2 := servertest.StartWithStore(t, store, func(c *server.Config) { c.Migrations = reg })
	waitMigrations(t, h2)
	if len(ran) != 0 {
		t.Errorf("second start ran %v", ran)
	}
}

// startWith starts a server over store with the steps and waits for its migration.
func startWith(t *testing.T, store string, steps ...migrations.Step) *servertest.Harness {
	t.Helper()
	reg := &migrations.Registry{}
	for _, s := range steps {
		reg.Register(s)
	}
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.Migrations = reg })
	waitMigrations(t, h)
	return h
}

// Replaces flow 161: a second start runs no step and leaves each list alone.
func TestMigrate_SecondStartRunsNoStepAndKeepsTheList(t *testing.T) {
	t.Parallel()
	store := migrateStore(t, "a", "b")
	var ran []string
	startWith(t, store, okStep("one", &ran), okStep("two", &ran))
	ran = nil
	startWith(t, store, okStep("one", &ran), okStep("two", &ran))
	if len(ran) != 0 {
		t.Errorf("second start ran %v", ran)
	}
	for _, p := range []string{"a", "b"} {
		if got := appliedOf(t, store, p); got != "one\ntwo\n" {
			t.Errorf("%s applied = %q", p, got)
		}
	}
}

// Replaces flow 161: a step added after the first start runs on every project, alone.
func TestMigrate_AddedStepRunsOnEveryProjectAlone(t *testing.T) {
	t.Parallel()
	store := migrateStore(t, "a", "b")
	var ran []string
	startWith(t, store, okStep("one", &ran))
	ran = nil
	startWith(t, store, okStep("one", &ran), okStep("added", &ran))
	if len(ran) != 2 || ran[0] != "added" || ran[1] != "added" {
		t.Errorf("ran = %v, want the added step once per project", ran)
	}
	for _, p := range []string{"a", "b"} {
		if got := appliedOf(t, store, p); got != "one\nadded\n" {
			t.Errorf("%s applied = %q", p, got)
		}
	}
}

// Replaces flow 161: a project with no list runs every step; the others run none.
func TestMigrate_NewProjectWithNoListRunsItsStepsAlone(t *testing.T) {
	t.Parallel()
	store := migrateStore(t, "old")
	var ran []string
	startWith(t, store, okStep("one", &ran), okStep("two", &ran))
	ran = nil
	fresh := migrateStore(t, "new")
	if err := os.Rename(filepath.Join(fresh, "new"), filepath.Join(store, "new")); err != nil {
		t.Fatal(err)
	}
	startWith(t, store, okStep("one", &ran), okStep("two", &ran))
	if len(ran) != 2 {
		t.Errorf("ran = %v, want both steps once, for the new project only", ran)
	}
	if got := appliedOf(t, store, "new"); got != "one\ntwo\n" {
		t.Errorf("new applied = %q", got)
	}
	if got := appliedOf(t, store, "old"); got != "one\ntwo\n" {
		t.Errorf("old applied = %q", got)
	}
}

// Replaces flow 161: a failing step is left out of the list, the steps before it stay in.
func TestMigrate_FailingStepIsLeftOutOfTheList(t *testing.T) {
	t.Parallel()
	store := migrateStore(t, "p")
	var ran []string
	boom := migrations.Step{Name: "boom", Run: func(migrations.Env) ([]tickets.MigrationChange, error) {
		return nil, errors.New("exploded")
	}}
	startWith(t, store, okStep("before", &ran), boom)
	if got := appliedOf(t, store, "p"); got != "before\n" {
		t.Errorf("applied = %q, want only the step before the failure", got)
	}
}

// Replaces flow 161: a step's skip notes reach the server log.
func TestMigrate_SkipNotesReachTheServerLog(t *testing.T) {
	t.Parallel()
	store := migrateStore(t, "p")
	noted := migrations.Step{Name: "noted", Run: func(migrations.Env) ([]tickets.MigrationChange, error) {
		return []tickets.MigrationChange{{Path: "x", Notes: []string{"e2e skip note"}}}, nil
	}}
	h := startWith(t, store, noted)
	data, err := os.ReadFile(server.LogPath(h.StateDir))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "e2e skip note") {
		t.Errorf("log lacks the skip note:\n%s", data)
	}
}

// Seam: the handshake answers while a step is held open.
func TestMigrate_HandshakeAnswersWhileStepHeld(t *testing.T) {
	t.Parallel()
	store := migrateStore(t, "proj")
	entered := make(chan struct{})
	release := make(chan struct{})
	reg := &migrations.Registry{}
	var enteredOnce sync.Once
	reg.Register(migrations.Step{Name: "hold", Run: func(migrations.Env) ([]tickets.MigrationChange, error) {
		// The harness store also holds the scratch project, so this runs per project.
		enteredOnce.Do(func() { close(entered) })
		<-release
		return nil, nil
	}})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.Migrations = reg })
	<-entered
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := h.Client.Handshake(ctx); err != nil {
		t.Fatalf("handshake while held: %v", err)
	}
	select {
	case <-h.Server.MigrationsDone():
		t.Fatal("done before release")
	default:
	}
	close(release)
	waitMigrations(t, h)
	if got := appliedOf(t, store, "proj"); got != "hold\n" {
		t.Errorf("applied = %q", got)
	}
}

// startupSteps counts the start-up step log lines by step name.
func startupSteps(t *testing.T, stateDir string) map[string]int {
	t.Helper()
	data, err := os.ReadFile(server.LogPath(stateDir))
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, step := range []string{"first-rescan", "recover-merges", "reclaim-runs"} {
		counts[step] = strings.Count(string(data), `"step":"`+step+`"`)
	}
	return counts
}

// Seam: a store the strict scan rejects still starts; while a migration is held
// none of the start-up steps ran; after release each ran once and the ticket shows.
func TestMigrate_StartupStepsWaitForMigrations(t *testing.T) {
	t.Parallel()
	store := migrateStore(t, "proj")
	dir := filepath.Join(store, "proj")
	if err := os.MkdirAll(filepath.Join(dir, "epic", "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	ticket := "---\nid: \"01\"\nstatus: open\ntype: implement\n---\nBody.\n"
	if err := os.WriteFile(filepath.Join(dir, "epic", "issues", "01-old.md"), []byte(ticket), 0o644); err != nil {
		t.Fatal(err)
	}
	// Stands in for an old-shape ticket the strict scan rejects.
	stray := filepath.Join(dir, ".archive")
	if err := os.WriteFile(stray, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	reg := &migrations.Registry{}
	reg.Register(migrations.Step{Name: "fix", Run: func(env migrations.Env) ([]tickets.MigrationChange, error) {
		enteredOnce.Do(func() { close(entered) })
		<-release
		if filepath.Base(env.Root) == "proj" {
			return nil, os.Remove(stray)
		}
		return nil, nil
	}})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.Migrations = reg })
	<-entered
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatalf("snapshot while held: %v", err)
	}
	if len(snap.Tickets) != 0 {
		t.Errorf("tickets while held = %v", snap.Tickets)
	}
	time.Sleep(300 * time.Millisecond) // a step that ignored the gate would have run by now
	for step, n := range startupSteps(t, h.StateDir) {
		if n != 0 {
			t.Errorf("%s ran %d times while held", step, n)
		}
	}
	close(release)
	waitMigrations(t, h)
	waitFor(t, func() bool {
		snap, err = h.Client.Snapshot(ctx)
		return err == nil && len(snap.Tickets) > 0 && startupSteps(t, h.StateDir)["reclaim-runs"] > 0
	})
	for step, n := range startupSteps(t, h.StateDir) {
		if n != 1 {
			t.Errorf("%s ran %d times, want 1", step, n)
		}
	}
}

// Seam: the handshake and the snapshot say migrating while a step is held, and
// stop saying it once the run ends, even when a project failed.
func TestMigrate_HandshakeAndSnapshotReportMigratingUntilTheRunEnds(t *testing.T) {
	t.Parallel()
	store := migrateStore(t, "proj")
	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	reg := &migrations.Registry{}
	reg.Register(migrations.Step{Name: "hold", Run: func(env migrations.Env) ([]tickets.MigrationChange, error) {
		enteredOnce.Do(func() { close(entered) })
		<-release
		if filepath.Base(env.Root) == "proj" {
			return nil, errors.New("exploded")
		}
		return nil, nil
	}})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.Migrations = reg })
	<-entered
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	hs, err := h.Client.Handshake(ctx)
	if err != nil || !hs.Migrating {
		t.Fatalf("handshake while held = %+v, %v; want migrating", hs, err)
	}
	snap, err := h.Client.Snapshot(ctx)
	if err != nil || !snap.Migrating {
		t.Fatalf("snapshot while held: migrating=%v err=%v", snap.Migrating, err)
	}
	close(release)
	waitMigrations(t, h)
	if hs, err = h.Client.Handshake(ctx); err != nil || hs.Migrating {
		t.Errorf("handshake after the run = %+v, %v; want not migrating", hs, err)
	}
	if snap, err = h.Client.Snapshot(ctx); err != nil || snap.Migrating {
		t.Errorf("snapshot after the run: migrating=%v err=%v", snap.Migrating, err)
	}
}

// Seam: the snapshot names the running project, its place and the step, the step
// number grows, and the progress is gone after the run.
func TestMigrate_SnapshotReportsProgress(t *testing.T) {
	t.Parallel()
	store := migrateStore(t, "proj")
	// The harness adds the scratch project, so the run has two projects.
	release := make(chan struct{})
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	reg := &migrations.Registry{}
	for _, name := range []string{"one", "two"} {
		reg.Register(migrations.Step{Name: name, Run: func(env migrations.Env) ([]tickets.MigrationChange, error) {
			if filepath.Base(env.Root) == "proj" {
				select {
				case <-release:
				case <-done:
				}
			}
			return nil, nil
		}})
	}
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.Migrations = reg })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	progressAt := func(step int) {
		t.Helper()
		want := migrationstate.MigrationProgress{Project: "proj", Place: 1, Projects: 2, Step: step, Steps: 2}
		servertest.WaitState(t, 5*time.Second, "the migration progress", func() (bool, string) {
			snap, err := h.Client.Snapshot(ctx)
			if err != nil || snap.MigrationProgress == nil {
				return false, fmt.Sprintf("no progress, err=%v", err)
			}
			return *snap.MigrationProgress == want, fmt.Sprintf("%+v", *snap.MigrationProgress)
		})
	}
	progressAt(1)
	release <- struct{}{}
	progressAt(2)
	release <- struct{}{}
	waitMigrations(t, h)
	snap, err := h.Client.Snapshot(ctx)
	if err != nil || snap.MigrationProgress != nil {
		t.Errorf("progress after the run = %+v, %v; want none", snap.MigrationProgress, err)
	}
}

// Seam: unknown names in lists give one warning for the whole set.
func TestMigrate_UnknownAppliedNamesWarnOnce(t *testing.T) {
	t.Parallel()
	store := migrateStore(t, "a", "b")
	for _, p := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(store, p, migrations.AppliedFile), []byte("from-the-future\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.Migrations = &migrations.Registry{} })
	waitMigrations(t, h)
	data, err := os.ReadFile(server.LogPath(h.StateDir))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "from-the-future"); n != 1 {
		t.Errorf("warning count = %d, want 1\n%s", n, data)
	}
}
