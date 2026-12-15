package projects_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/tickets/ticketmove"
)

// pastCLINotice is longer than the 1 s after which the CLI prints "waiting for
// the migration of <project>": a write has no time limit of its own.
const pastCLINotice = 1500 * time.Millisecond

type writeResult struct {
	res wire.QueueResult
	err error
}

// assertWaitsForMigration starts write while the migration is held, checks it
// stays pending past the CLI notice, releases the migration and returns what
// the write answered.
func assertWaitsForMigration[T any](t *testing.T, release func(), write func() T) T {
	t.Helper()
	done := make(chan T, 1)
	go func() { done <- write() }()
	select {
	case <-done:
		t.Fatal("write returned while its project migrated")
	case <-time.After(pastCLINotice):
	}
	release()
	select {
	case got := <-done:
		return got
	case <-time.After(10 * time.Second):
		t.Fatal("write still waiting after the migration ended")
	}
	panic("unreachable")
}

// Story 35: a write on the agent-output path (a permission answer logged on the
// ticket) waits while its project migrates, with no time limit, and lands after.
// Large: a write could land before the migration, which needs a real migration racing a write.
func TestMigrate_AgentOutputWriteWaitsForTheMigrationThenLands(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", t.TempDir())
	fake := runnerfake.NewRunner()
	const label = "epic-a-iter-01"
	if _, err := fake.Start(agentrunner.StartOptions{Label: label, Epic: "epic-a", Cwd: t.TempDir(), Kind: "claude"}); err != nil {
		t.Fatal(err)
	}
	fake.SetState(label, agentrunner.StateBlocked, "permission to use Bash")
	opt, entered, release := servertest.HeldMigration(t)
	h := servertest.StartWithStore(t, store, servertest.WithRunner(fake), opt)
	<-entered
	ticket := filepath.Join(store, "proj", "epic-a", "issues", "01-first.md")

	got := assertWaitsForMigration(t, release, func() writeResult {
		res, err := h.Client.Tickets.AgentAnswer(context.Background(), "proj:epic-a/01", "allow", "")
		return writeResult{res, err}
	})
	if got.err != nil || got.res.Refused {
		t.Fatalf("answer = %+v, %v", got.res, got.err)
	}
	events, err := ticketlog.ReadLog(ticket)
	if err != nil {
		t.Fatal(err)
	}
	var logged bool
	for _, ev := range events {
		logged = logged || ev.Type == ticketlog.EventPausePermission
	}
	if !logged {
		t.Errorf("permission answer not in the ticket log after the migration: %+v", events)
	}
}

// Replaces flow 171: each write verb a person or agent runs waits while its
// project migrates and ends once the migration does. The verbs that go through
// the server (answer, ask) and the ones that write the store under the project
// lock (epic set, move, epic add) all share that gate.
func TestMigrate_EveryWriteVerbWaitsForTheMigration(t *testing.T) {
	t.Parallel()
	unconfirmed := true

	verbs := []struct {
		name string
		// write runs the verb and returns its error; mustPass says the verb
		// has to succeed once the migration ends.
		write    func(h *servertest.Harness, store string) error
		mustPass bool
	}{
		{"answer", func(h *servertest.Harness, _ string) error {
			_, err := h.Client.Tickets.Answer(context.Background(), wire.QueueRequest{Address: "proj:epic-a/01", Text: "yes"})
			return err
		}, false},
		{"ask", func(h *servertest.Harness, _ string) error {
			_, err := h.Client.Tickets.Ask(context.Background(), "proj:epic-a/01", "## Question\nq\n\n## Handoff\nh\n")
			return err
		}, false},
		{"epic set", func(_ *servertest.Harness, store string) error {
			return epicwrite.UpdateEpicFields(filepath.Join(store, "proj", "epic-a", "ticket.md"), epicwrite.EpicUpdate{DestinationUnconfirmed: &unconfirmed})
		}, true},
		{"move", func(_ *servertest.Harness, store string) error {
			// Only the wait is asserted: the plan is empty, so the move itself may refuse.
			return ticketmove.ApplyMove(ticketmove.MovePlan{OldPath: filepath.Join(store, "proj", "epic-a", "issues", "01-first.md")})
		}, false},
		{"epic add", func(_ *servertest.Harness, store string) error {
			_, err := epicwrite.CreateEpic(t.TempDir(), filepath.Join(store, "proj"), "new-epic", epicwrite.EpicFields{Kind: "loop"}, "")
			return err
		}, true},
	}
	for _, v := range verbs {
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()
			// A held migration runs once per store, so each verb gets its own.
			store := t.TempDir()
			servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
			servertest.SetProjectRepo(t, store, "proj", t.TempDir())
			opt, entered, release := servertest.HeldMigration(t)
			h := servertest.StartWithStore(t, store, opt)
			<-entered
			err := assertWaitsForMigration(t, release, func() error { return v.write(h, store) })
			if v.mustPass && err != nil {
				t.Errorf("%s after the migration: %v", v.name, err)
			}
		})
	}
}

// Story 35: a write on the land path (the merge stamp on the epic) waits while
// its project migrates, with no time limit, and lands after.
// Large: a land could run before the migration, which needs a real migration racing a land.
func TestMigrate_LandWriteWaitsForTheMigrationThenLands(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", "research", "01", "t", servertest.TicketOpts{Status: "done", Type: "research"})
	servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
	opt, entered, release := servertest.HeldMigration(t)
	h := servertest.StartWithStore(t, store, opt)
	<-entered

	got := assertWaitsForMigration(t, release, func() writeResult {
		res, err := h.Client.Tickets.EpicMerge(context.Background(), "proj:research")
		return writeResult{res, err}
	})
	if got.err != nil || got.res.Refused || !got.res.Merged {
		t.Fatalf("merge = %+v, %v, want merged", got.res, got.err)
	}
	if md := tickets.LoadEpicTicketMD(filepath.Join(store, "proj", "research")); md.MergedAt.IsZero() {
		t.Error("epic has no merged_at after the migration")
	}
}
