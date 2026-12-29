package fixturetest

import (
	"context"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/statspage"
)

// readTimeout bounds one read, so a hung server fails the poll, not the test.
const readTimeout = 10 * time.Second

// client is the fixture's API client over its socket; the read helpers use it
// instead of spawning gx.
func (r *Running) client() *apiclient.Client {
	return apiclient.New(server.SocketPath(r.StateDir))
}

func readCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), readTimeout)
}

// Snapshot, History, Explain, Detail, Stats and Migrating read the server in process.
func (r *Running) Snapshot(t *testing.T) wire.Snapshot {
	t.Helper()
	snap, err := r.TrySnapshot()
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// TrySnapshot is Snapshot for a poll that runs while the server is down or restarting.
func (r *Running) TrySnapshot() (wire.Snapshot, error) {
	ctx, cancel := readCtx()
	defer cancel()
	return r.client().Snapshot(ctx)
}

// Epics is the epic list the server serves, as `gx server epics` reads it.
func (r *Running) Epics(t *testing.T) wire.EpicList {
	t.Helper()
	ctx, cancel := readCtx()
	defer cancel()
	list, err := r.client().Reads.Epics(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func (r *Running) History(t *testing.T, address string) wire.History {
	t.Helper()
	h, err := r.TryHistory(address)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// TryHistory is History for a poll that runs while the server is down or restarting.
func (r *Running) TryHistory(address string) (wire.History, error) {
	ctx, cancel := readCtx()
	defer cancel()
	return r.client().Reads.History(ctx, address)
}

func (r *Running) Explain(t *testing.T, address string) wire.Explanation {
	t.Helper()
	ctx, cancel := readCtx()
	defer cancel()
	e, err := r.client().Reads.Explain(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// ExplainText is the verdict and reason as one line, the way `gx server
// tickets explain` prints them, for assertions that match on either part.
func (r *Running) ExplainText(t *testing.T, address string) string {
	t.Helper()
	e := r.Explain(t, address)
	if e.Reason == "" {
		return e.Verdict
	}
	return e.Verdict + ": " + e.Reason
}

func (r *Running) Detail(t *testing.T, address string) wire.TicketDetail {
	t.Helper()
	ctx, cancel := readCtx()
	defer cancel()
	d, err := r.client().Reads.Detail(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Stats reads the served stats page data for the last days days (0 is the
// server's default) and one project (empty means all).
func (r *Running) Stats(t *testing.T, days int, project string) statspage.Stats {
	t.Helper()
	ctx, cancel := readCtx()
	defer cancel()
	s, err := r.client().Reads.Stats(ctx, days, project, false)
	if err != nil {
		t.Fatalf("stats days=%d project=%q: %v", days, project, err)
	}
	return s
}

// Migrating is the handshake's view of the start-up migration.
func (r *Running) Migrating(t *testing.T) bool {
	t.Helper()
	ctx, cancel := readCtx()
	defer cancel()
	h, err := r.client().Handshake(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return h.Migrating
}
