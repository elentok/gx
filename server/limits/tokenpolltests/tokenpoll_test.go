package tokenpolltests

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tokenledger"
)

var pollDay1 = time.Date(2026, 10, 6, 12, 0, 0, 0, time.Local)

// tokenFixture runs one live iteration whose cumulative total the test sets.
type tokenFixture struct {
	h       *servertest.Harness
	fake    *runnerfake.Runner
	address string
	epic    string
	store   string

	mu     sync.Mutex
	tokens int64
	cost   float64
	reads  int
}

func newTokenFixture(t *testing.T, epic string, opts ...func(*server.Config)) *tokenFixture {
	t.Helper()
	return newTypedTokenFixture(t, epic, "", opts...)
}

// newTypedTokenFixture is newTokenFixture with the ticket's type set; "" keeps implement.
func newTypedTokenFixture(t *testing.T, epic, typ string, opts ...func(*server.Config)) *tokenFixture {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", epic, "01", "first", servertest.TicketOpts{Type: typ})
	servertest.SetProjectRepo(t, store, "proj", t.TempDir())
	fake := runnerfake.NewRunner()
	all := append([]func(*server.Config){
		servertest.WithRunner(fake),
		func(c *server.Config) { c.TokenPollInterval = time.Hour },
	}, opts...)
	h := servertest.StartWithStore(t, store, all...)
	f := &tokenFixture{h: h, fake: fake, address: "proj:" + epic + "/01", epic: epic, store: store}
	f.live(t)
	return f
}

// live makes the ticket a live, metered iteration of the current server: a
// nudged pane of a paused ticket.
func (f *tokenFixture) live(t *testing.T) {
	t.Helper()
	f.h.Server.Limits().SetTokensOf(func(metrics.SessionRef) (int64, float64, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.reads++
		return f.tokens, f.cost, nil
	})
	if err := f.h.Server.PauseAs(f.address, events.IterationError, "setup"); err != nil {
		t.Fatal(err)
	}
	label, _, _ := worktree.IterationIdentity(f.epic, "01", "")
	if _, ok, _ := f.fake.Find(label); !ok {
		if _, err := f.fake.Start(agentrunner.StartOptions{Label: label, Epic: f.epic, Cwd: t.TempDir(), Kind: "claude"}); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if res, err := f.h.Client.Tickets.Nudge(ctx, f.address, "go"); err != nil || res.Refused {
		t.Fatalf("nudge = %+v, %v", res, err)
	}
}

// grow sets the total and appends to the transcript, as a running agent does.
func (f *tokenFixture) grow(t *testing.T, tokens int64, cost float64) {
	t.Helper()
	f.mu.Lock()
	f.tokens, f.cost = tokens, cost
	f.mu.Unlock()
	path, ok := f.h.Server.Limits().TokenTranscriptPath(f.address)
	if !ok {
		t.Fatal("no live session")
	}
	appendLine(t, path)
}

func appendLine(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	fh, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	if _, err := fh.WriteString("{}\n"); err != nil {
		t.Fatal(err)
	}
}

func (f *tokenFixture) readCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads
}

func (f *tokenFixture) day(t *testing.T, now time.Time) []tokenledger.Row {
	t.Helper()
	l, err := tokenledger.Open(f.h.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := l.Day(now.Format(tokenledger.DayLayout))
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func wantRow(t *testing.T, rows []tokenledger.Row, group, harness string, tokens int64, dollars float64) {
	t.Helper()
	if len(rows) != 1 {
		t.Fatalf("rows = %+v, want one", rows)
	}
	r := rows[0]
	if r.Project != "proj" || r.Group != group || r.Harness != harness || r.Tokens != tokens || r.Dollars != dollars {
		t.Fatalf("row = %+v, want proj/%s/%s tokens %d dollars %v", r, group, harness, tokens, dollars)
	}
}

// Large: a poll could write a row for a session's first-seen total, or book a delta to the wrong day, which only the live
// server's sessions and its ledger on disk show.
func TestTokenPoll_DeltaGoesToTheDayOfThePoll(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	f.grow(t, 100, 1)
	f.h.Server.Limits().PollTokensAt(pollDay1)
	f.grow(t, 130, 1.25)
	f.h.Server.Limits().PollTokensAt(pollDay1)
	day2 := pollDay1.AddDate(0, 0, 1)
	f.grow(t, 200, 2)
	f.h.Server.Limits().PollTokensAt(day2)
	wantRow(t, f.day(t, pollDay1), tokenledger.GroupQueue, "claude", 30, 0.25)
	wantRow(t, f.day(t, day2), tokenledger.GroupQueue, "claude", 70, 0.75)
}

func TestTokenPoll_OneOffGroup(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "one-offs")
	f.grow(t, 10, 0)
	f.h.Server.Limits().PollTokensAt(pollDay1)
	f.grow(t, 25, 0.5)
	f.h.Server.Limits().PollTokensAt(pollDay1)
	wantRow(t, f.day(t, pollDay1), tokenledger.GroupOneOff, "claude", 15, 0.5)
}

func TestTokenPoll_JudgeGroup(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, epic, typ, group string }{
		{"judge", "one-offs", "judge", tokenledger.GroupJudge},
		{"other one-off", "one-offs", "", tokenledger.GroupOneOff},
		{"build ticket", "epic-a", "", tokenledger.GroupQueue},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newTypedTokenFixture(t, tc.epic, tc.typ)
			f.grow(t, 10, 0)
			f.h.Server.Limits().PollTokensAt(pollDay1)
			f.grow(t, 25, 0.5)
			f.h.Server.Limits().PollTokensAt(pollDay1)
			wantRow(t, f.day(t, pollDay1), tc.group, "claude", 15, 0.5)
		})
	}
}

// Large: a restart could re-read the same total and double count, which needs a real server restart.
func TestTokenPoll_RestartDoesNotDoubleCount(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	f.grow(t, 100, 1)
	f.h.Server.Limits().PollTokensAt(pollDay1)
	f.grow(t, 150, 2)
	f.h.Server.Limits().PollTokensAt(pollDay1)

	f.h.Restart(t)
	f.live(t)
	f.h.Server.Limits().PollTokensAt(pollDay1) // the same total again
	wantRow(t, f.day(t, pollDay1), tokenledger.GroupQueue, "claude", 50, 1)
	f.grow(t, 170, 2)
	f.h.Server.Limits().PollTokensAt(pollDay1)
	wantRow(t, f.day(t, pollDay1), tokenledger.GroupQueue, "claude", 70, 1)
}

// Large: a stopped session could drop its tokens, which needs the live server and a real stop.
func TestTokenPoll_StoppedTicketKeepsItsTokens(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	f.grow(t, 100, 1)
	f.h.Server.Limits().PollTokensAt(pollDay1)
	f.grow(t, 180, 1)
	f.h.Server.Limits().PollTokensAt(pollDay1)

	label, _, _ := worktree.IterationIdentity(f.epic, "01", "")
	sess, _, _ := f.fake.Find(label)
	if err := f.fake.Stop(sess); err != nil {
		t.Fatal(err)
	}
	f.h.Server.Limits().PollTokensAt(pollDay1)
	wantRow(t, f.day(t, pollDay1), tokenledger.GroupQueue, "claude", 80, 0)
}

// Large: a cancelled ticket could drop its tokens, which needs the live server.
func TestTokenPoll_CancelledTicketKeepsItsTokens(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	f.grow(t, 100, 1)
	f.h.Server.Limits().PollTokensAt(pollDay1)
	f.grow(t, 180, 1)
	f.h.Server.Limits().PollTokensAt(pollDay1)

	servertest.WriteTicketWith(t, f.store, "proj", f.epic, "01", "first", servertest.TicketOpts{Status: "cancelled", CancelledAt: "2026-10-06T13:00:00Z"})
	f.h.Server.Limits().PollTokensAt(pollDay1)
	wantRow(t, f.day(t, pollDay1), tokenledger.GroupQueue, "claude", 80, 0)
}

func storeFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if err == nil && !d.IsDir() {
			files = append(files, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestTokenPoll_LedgerLivesInStateDirNotTicketStore(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	before := storeFiles(t, f.store)
	f.grow(t, 100, 1)
	f.h.Server.Limits().PollTokensAt(pollDay1)
	f.grow(t, 160, 1.5)
	f.h.Server.Limits().PollTokensAt(pollDay1)
	wantRow(t, f.day(t, pollDay1), tokenledger.GroupQueue, "claude", 60, 0.5)
	if after := storeFiles(t, f.store); !slices.Equal(before, after) {
		t.Errorf("ticket store files = %v, want %v", after, before)
	}
}

// Large: idle polls could re-read transcripts, which needs the live poll loop.
func TestTokenPoll_IdlePollReadsNothing(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	f.grow(t, 100, 1)
	f.h.Server.Limits().PollTokensAt(pollDay1)
	reads := f.readCount()
	if reads == 0 {
		t.Fatal("the first poll did not read")
	}
	for range 3 {
		f.h.Server.Limits().PollTokensAt(pollDay1)
	}
	if got := f.readCount(); got != reads {
		t.Fatalf("idle polls read %d times", got-reads)
	}
	f.grow(t, 120, 1)
	f.h.Server.Limits().PollTokensAt(pollDay1)
	if f.readCount() == reads {
		t.Fatal("a grown transcript was not read")
	}
}

func TestTokenPoll_WaitsForTheMigrationsToEnd(t *testing.T) {
	t.Parallel()
	hold, entered, release := servertest.HeldMigration(t)
	// Projects migrate in name order, so the held step owns the lock of "aaa"
	// and not of the project that the fixture writes to.
	earlier := func(c *server.Config) {
		if err := os.Mkdir(filepath.Join(c.TicketStore, "aaa"), 0o755); err != nil {
			t.Fatal(err)
		}
		servertest.SetProjectRepo(t, c.TicketStore, "aaa", t.TempDir())
	}
	f := newTokenFixture(t, "epic-a", hold, earlier, func(c *server.Config) { c.TokenPollInterval = 10 * time.Millisecond })
	<-entered
	f.grow(t, 100, 1)
	time.Sleep(200 * time.Millisecond)
	if got := f.readCount(); got != 0 {
		t.Fatalf("polled %d times while migrations were running", got)
	}
	release()
	servertest.WaitFor(t, 5*time.Second, "polling to start after the migrations end", func() bool { return f.readCount() > 0 })
}

// codexPollFixture is a token fixture whose ticket runs Codex, with the path of
// its rollout, which is not written yet.
func codexPollFixture(t *testing.T) (*tokenFixture, string) {
	t.Helper()
	f := newTokenFixture(t, "epic-a")
	label, _, _ := worktree.IterationIdentity(f.epic, "01", "")
	dir := filepath.Join(nativerunner.AgentsRoot(f.h.StateDir, "proj"), label)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := nativerunner.WriteMeta(dir, nativerunner.Meta{Runner: "pty", Harness: harness.Codex, Label: label, Epic: f.epic}); err != nil {
		t.Fatal(err)
	}
	const id = "codex-conv-1"
	if err := os.WriteFile(filepath.Join(dir, harness.CodexSessionFile), []byte(`{"session_id":"`+id+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return f, filepath.Join(f.h.Env("HOME"), ".codex", "sessions", "2026", "10", "06", "rollout-2026-10-06T00-00-00-"+id+".jsonl")
}

// pollRollout sets what the reader returns, grows the rollout and polls.
func (f *tokenFixture) pollRollout(t *testing.T, rollout string, tokens int64, cost float64) {
	t.Helper()
	f.mu.Lock()
	f.tokens, f.cost = tokens, cost
	f.mu.Unlock()
	appendLine(t, rollout)
	f.h.Server.Limits().PollTokensAt(pollDay1)
}

func TestTokenPoll_CodexAddsTokensAndDollars(t *testing.T) {
	t.Parallel()
	f, rollout := codexPollFixture(t)
	// Not polled until the rollout exists.
	f.h.Server.Limits().PollTokensAt(pollDay1)
	if f.readCount() != 0 {
		t.Fatal("polled a Codex session without a rollout")
	}
	f.pollRollout(t, rollout, 500, 1) // first seen
	f.pollRollout(t, rollout, 800, 1.5)
	wantRow(t, f.day(t, pollDay1), tokenledger.GroupQueue, "codex", 300, 0.5)
}

// A session seen before Codex had prices has tokens and no dollars stored. Its
// first priced poll must not add its whole past cost to the day.
func TestTokenPoll_CodexSeenWithoutDollarsAddsNoneOnFirstPricedPoll(t *testing.T) {
	t.Parallel()
	f, rollout := codexPollFixture(t)
	f.pollRollout(t, rollout, 500, 0)
	f.pollRollout(t, rollout, 800, 4)
	wantRow(t, f.day(t, pollDay1), tokenledger.GroupQueue, "codex", 300, 0)
	f.pollRollout(t, rollout, 900, 4.5)
	wantRow(t, f.day(t, pollDay1), tokenledger.GroupQueue, "codex", 400, 0.5)
}

// Seam: nothing is polled before the migrations end, and polling starts after.
// Large: a poll could run while a migration is held, which needs the live server startup.
func TestTokenPoll_WaitsForMigrations(t *testing.T) {
	t.Parallel()
	// The live iteration is set up first: a held migration holds the project
	// lock, which PauseAs needs. The held step joins the registry for the restart.
	reg := &migrations.Registry{}
	f := newTokenFixture(t, "epic-a",
		func(c *server.Config) { c.Migrations = reg },
		func(c *server.Config) { c.TokenPollInterval = 20 * time.Millisecond })
	entered := make(chan struct{})
	gate := make(chan struct{})
	var once, relOnce sync.Once
	release := func() { relOnce.Do(func() { close(gate) }) }
	t.Cleanup(release)
	reg.Register(migrations.Step{Name: "hold", Run: func(migrations.Env) ([]tickets.MigrationChange, error) {
		once.Do(func() { close(entered) })
		<-gate
		return nil, nil
	}})
	f.h.Restart(t)
	f.h.Server.Limits().SetTokensOf(func(metrics.SessionRef) (int64, float64, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.reads++
		return f.tokens, f.cost, nil
	})
	<-entered
	// The ticket is still paused on disk, so the nudge makes it live again.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if res, err := f.h.Client.Tickets.Nudge(ctx, f.address, "go"); err != nil || res.Refused {
		t.Fatalf("nudge = %+v, %v", res, err)
	}
	f.grow(t, 100, 1)
	time.Sleep(200 * time.Millisecond)
	if n := f.readCount(); n != 0 {
		t.Fatalf("polled %d times while a migration was held", n)
	}
	release()
	servertest.WaitMigrations(t, f.h)
	deadline := time.Now().Add(10 * time.Second)
	for f.readCount() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no poll after the migrations ended")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// rollout builds a Codex rollout whose requests grow the input total by each of sizes.
func rollout(id, parent string, sizes ...int64) []string {
	const stamp = "2026-10-06T12:00:00Z"
	extra := ""
	if parent != "" {
		extra = `,"parent_thread_id":"` + parent + `"`
	}
	lines := []string{
		fmt.Sprintf(`{"timestamp":%q,"type":"session_meta","payload":{"id":%q,"cwd":"/work"%s}}`, stamp, id, extra),
		fmt.Sprintf(`{"timestamp":%q,"type":"turn_context","payload":{"model":"gpt-5.5"}}`, stamp),
	}
	var total int64
	for _, n := range sizes {
		total += n
		lines = append(lines, fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"token_count","info":{`+
			`"total_token_usage":{"input_tokens":%d,"total_tokens":%d},"last_token_usage":{"input_tokens":%d,"total_tokens":%d}}}}`,
			stamp, total, total, n, n))
	}
	return lines
}

func writeRollout(t *testing.T, path string, lines []string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := []byte(strings.Join(lines, "\n") + "\n")
	if strings.HasSuffix(path, ".zst") {
		enc, err := zstd.NewWriter(nil)
		if err != nil {
			t.Fatal(err)
		}
		body = enc.EncodeAll(body, nil)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
}

func spendStore(t *testing.T, stateDir string) *spendstore.Store {
	t.Helper()
	st, err := spendstore.Open(filepath.Join(stateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// Large: the server's poll could miss a rollout no gx session owns, group it as gx work or count it again on a later poll;
// only the live poll over files under HOME shows it.
func TestTokenPoll_CodexRolloutOutsideGxIsOtherAndCountedOnce(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	path := filepath.Join(f.h.Env("HOME"), ".codex", "sessions", "2026", "10", "06", "rollout-x.jsonl")
	writeRollout(t, path, rollout("x", "", 100))
	f.h.Server.Limits().PollTokensAt(pollDay1)
	st := spendStore(t, f.h.StateDir)
	if r, ok, _ := st.Get("x#100"); !ok || r.Group != "Other" {
		t.Fatalf("record = %+v (found %v), want group Other", r, ok)
	}
	f.h.Server.Limits().PollTokensAt(pollDay1) // idle
	// Grown without a poll in between: the next poll catches up, once.
	writeRollout(t, path, rollout("x", "", 100, 50, 40))
	f.h.Server.Limits().PollTokensAt(pollDay1)
	f.h.Server.Limits().PollTokensAt(pollDay1)
	if n, _ := st.Count(); n != 3 {
		t.Fatalf("records = %d, want 3", n)
	}
}

func TestTokenPoll_CodexSubagentOfQueueSessionIsQueue(t *testing.T) {
	t.Parallel()
	f, parent := codexPollFixture(t)
	writeRollout(t, parent, rollout("codex-conv-1", "", 100))
	writeRollout(t, filepath.Join(filepath.Dir(parent), "rollout-child.jsonl"), rollout("child-1", "codex-conv-1", 40))
	f.h.Server.Limits().PollTokensAt(pollDay1)
	st := spendStore(t, f.h.StateDir)
	for _, id := range []string{"codex-conv-1#100", "child-1#40"} {
		if r, ok, _ := st.Get(id); !ok || r.Group != "Queue" {
			t.Errorf("%s = %+v (found %v), want group Queue", id, r, ok)
		}
	}
}

func TestTokenPoll_CodexRolloutMovedToZstAddsNothing(t *testing.T) {
	t.Parallel()
	f := newTokenFixture(t, "epic-a")
	home := filepath.Join(f.h.Env("HOME"), ".codex")
	plain := filepath.Join(home, "sessions", "2026", "10", "06", "rollout-z.jsonl")
	writeRollout(t, plain, rollout("z", "", 100, 60))
	f.h.Server.Limits().PollTokensAt(pollDay1)
	if err := os.Remove(plain); err != nil {
		t.Fatal(err)
	}
	// The same thread id in both trees counts once too.
	writeRollout(t, filepath.Join(home, "archived_sessions", "rollout-z.jsonl.zst"), rollout("z", "", 100, 60))
	writeRollout(t, filepath.Join(home, "archived_sessions", "rollout-z2.jsonl"), rollout("z", "", 100, 60))
	f.h.Server.Limits().PollTokensAt(pollDay1)
	if n, _ := spendStore(t, f.h.StateDir).Count(); n != 2 {
		t.Fatalf("records = %d, want 2", n)
	}
}
