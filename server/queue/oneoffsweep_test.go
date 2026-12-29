package queue_test

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

const (
	monthAfter = 30 * 24 * time.Hour
	createdAt  = "2026-08-15T02:00:00Z"
	finishedAt = "2026-10-01T02:00:00Z"
)

var finished = time.Date(2026, 10, 1, 2, 0, 0, 0, time.UTC)

func waitForFile(t *testing.T, path string, present bool) {
	t.Helper()
	servertest.WaitFor(t, 5*time.Second, fmt.Sprintf("%s: present = %v", path, present), func() bool {
		_, err := os.Stat(path)
		return (err == nil) == present
	})
}

func startSweep(t *testing.T, store string) *servertest.Harness {
	t.Helper()
	servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, func(c *server.Config) {
		c.PollInterval = 50 * time.Millisecond
	})
	// No rescan, so no sweep, runs until the store watch is armed, which under
	// load can take as long as a test's own wait.
	<-h.Server.StartupDone()
	return h
}

// newSweeper is a sweep with no server, so a test supplies the clock.
func newSweeper(t *testing.T, store string) (*queue.OneOffs, *runs.Registry, *bytes.Buffer) {
	t.Helper()
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	reg, _, err := runs.Open(t.TempDir(), log)
	if err != nil {
		t.Fatal(err)
	}
	return queue.NewOneOffs(queue.OneOffsDeps{
		Queue:       &queue.Queue{},
		Index:       index.New(store, broker.New(16), log),
		Registry:    reg,
		Log:         log,
		TicketStore: store,
	}), reg, logs
}

func issuePath(store, epic, name string) string {
	return filepath.Join(store, "proj", epic, "issues", name)
}

func agedPath(t *testing.T, store, created, epic, name string) string {
	t.Helper()
	at, err := time.Parse(time.RFC3339, created)
	if err != nil {
		t.Fatal(err)
	}
	return tickets.AgedOutPath(filepath.Join(store, "proj"), at, epic, name)
}

// storeFiles lists every file of the store, lock files included.
func storeFiles(t *testing.T, store string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(store, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func writeText(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertContent(t *testing.T, path, want string) {
	t.Helper()
	if got := servertest.ReadFile(t, path); got != want {
		t.Errorf("%s = %q, want %q", path, got, want)
	}
}

func assertGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("%s is still there (err %v)", path, err)
	}
}

func writeFinished(t *testing.T, store, epic, id, status string, opts servertest.TicketOpts) {
	t.Helper()
	opts.Type, opts.Status = "prompt", status
	if status == "cancelled" {
		opts.CancelledAt = finishedAt
	} else {
		opts.DoneAt = finishedAt
	}
	if opts.CreatedAt == "" {
		opts.CreatedAt = createdAt
	}
	servertest.WriteTicketWith(t, store, "proj", epic, id, "a", opts)
}

func TestSweep_AgesOutThirtyDaysAfterTheFinishFromBothEpics(t *testing.T) {
	t.Parallel()
	for _, epic := range []string{queue.OneOffsEpic, queue.OneOffsArchivedEpic} {
		for _, status := range []string{"done", "cancelled"} {
			t.Run(epic+" "+status, func(t *testing.T) {
				t.Parallel()
				store := t.TempDir()
				writeFinished(t, store, epic, "01", status, servertest.TicketOpts{})
				src := issuePath(store, epic, "01-a.md")
				writeText(t, ticketlog.LogPath(src), "the log\n")
				ticket := servertest.ReadFile(t, src)
				o, _, _ := newSweeper(t, store)
				before := storeFiles(t, store)

				o.SweepAt(finished.Add(monthAfter - time.Second))
				assertContent(t, src, ticket)
				if after := storeFiles(t, store); !slices.Equal(after, before) {
					t.Errorf("an early sweep changed the store files: %v", after)
				}

				o.SweepAt(finished.Add(monthAfter + time.Second))
				dst := agedPath(t, store, createdAt, epic, "01-a.md")
				assertContent(t, dst, ticket)
				assertContent(t, ticketlog.LogPath(dst), "the log\n")
				assertGone(t, src)
				assertGone(t, ticketlog.LogPath(src))
				if epic == queue.OneOffsEpic {
					assertGone(t, filepath.Join(store, "proj", queue.OneOffsArchivedEpic))
				}
			})
		}
	}
}

func TestSweep_UnfinishedOneOffsStayAtAnyAge(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	for id, status := range map[string]string{"01": "paused", "02": "draft", "03": "open"} {
		servertest.WriteTicketWith(t, store, "proj", queue.OneOffsEpic, id, "a",
			servertest.TicketOpts{Type: "prompt", Status: status, CreatedAt: createdAt, DoneAt: finishedAt})
	}
	o, _, _ := newSweeper(t, store)
	before := storeFiles(t, store)
	o.SweepAt(finished.AddDate(10, 0, 0))
	if after := storeFiles(t, store); !slices.Equal(after, before) {
		t.Errorf("store files = %v, want %v", after, before)
	}
}

func TestSweep_StampsAMissingFinishTimeAndMovesThirtyDaysLater(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 1, 2, 0, 0, 0, time.UTC)
	completed := now.Add(-10 * 24 * time.Hour)
	cases := map[string]struct {
		frontmatter string
		want        time.Time
	}{
		"done":                {"status: done\n", now},
		"done, completed_at":  {"status: done\ncompleted_at: " + completed.Format(time.RFC3339) + "\n", completed},
		"cancelled":           {"status: cancelled\n", now},
		"cancelled, done_at ": {"status: cancelled\ndone_at: " + finishedAt + "\n", now},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			src := issuePath(store, queue.OneOffsEpic, "01-a.md")
			// The fixture makes the project; its ticket is replaced by one with no times.
			servertest.WriteTicket(t, store, "proj", queue.OneOffsEpic, "01", "a", "")
			writeText(t, src, "---\nid: \"01\"\ntype: prompt\n"+c.frontmatter+"---\n\nwork\n")
			o, _, _ := newSweeper(t, store)

			o.SweepAt(now)
			tk, err := schema.ParseTicket(src)
			if err != nil {
				t.Fatalf("the ticket left on first sight: %v", err)
			}
			got := tk.DoneAt
			if tk.Status == schema.StatusCancelled {
				got = tk.CancelledAt
			}
			if !got.Equal(c.want) {
				t.Fatalf("finish time = %v, want %v", got, c.want)
			}
			stamped := servertest.ReadFile(t, src)

			o.SweepAt(c.want.Add(monthAfter - time.Second))
			assertContent(t, src, stamped)
			o.SweepAt(c.want.Add(monthAfter))
			// No created_at: the month is the finish time's.
			assertContent(t, agedPath(t, store, c.want.Format(time.RFC3339), queue.OneOffsEpic, "01-a.md"), stamped)
			assertGone(t, src)
		})
	}
}

func TestSweep_FamilyMovesOnlyAsAWhole(t *testing.T) {
	t.Parallel()
	const childCreated = "2026-09-20T02:00:00Z"
	due := finished.Add(monthAfter)
	cases := map[string]struct {
		child   servertest.TicketOpts
		tracked bool
		moves   bool
	}{
		"all due": {child: servertest.TicketOpts{Status: "done", DoneAt: finishedAt}, moves: true},
		"recent":  {child: servertest.TicketOpts{Status: "done", DoneAt: due.Add(-time.Hour).Format(time.RFC3339)}},
		"open":    {child: servertest.TicketOpts{Status: "open"}},
		"tracked": {child: servertest.TicketOpts{Status: "done", DoneAt: finishedAt}, tracked: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			writeFinished(t, store, queue.OneOffsEpic, "01", "done", servertest.TicketOpts{})
			c.child.Type, c.child.Parent, c.child.CreatedAt = "prompt", "01", childCreated
			servertest.WriteTicketWith(t, store, "proj", queue.OneOffsEpic, "01a", "fork", c.child)
			o, reg, _ := newSweeper(t, store)
			if c.tracked {
				reg.PutRunIn("proj:one-offs/01a", store, store, "pty", false)
			}

			o.SweepAt(due)
			for file, created := range map[string]string{"01-a.md": createdAt, "01a-fork.md": childCreated} {
				stays, moved := issuePath(store, queue.OneOffsEpic, file), agedPath(t, store, created, queue.OneOffsEpic, file)
				if c.moves {
					stays, moved = moved, stays
				}
				if _, err := os.Stat(stays); err != nil {
					t.Errorf("%s: %v", stays, err)
				}
				assertGone(t, moved)
			}
		})
	}
}

func TestSweep_ResumesAnInterruptedMove(t *testing.T) {
	t.Parallel()
	for name, logMoved := range map[string]bool{"copy written": false, "log moved too": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			writeFinished(t, store, queue.OneOffsEpic, "01", "done", servertest.TicketOpts{})
			src := issuePath(store, queue.OneOffsEpic, "01-a.md")
			dst := agedPath(t, store, createdAt, queue.OneOffsEpic, "01-a.md")
			ticket := servertest.ReadFile(t, src)
			writeText(t, dst, ticket)
			logAt := src
			if logMoved {
				logAt = dst
			}
			writeText(t, ticketlog.LogPath(logAt), "the log\n")
			o, _, _ := newSweeper(t, store)

			o.SweepAt(finished.Add(monthAfter))
			assertGone(t, src)
			assertGone(t, ticketlog.LogPath(src))
			assertContent(t, dst, ticket)
			assertContent(t, ticketlog.LogPath(dst), "the log\n")
		})
	}
}

func TestSweep_LogClashChangesNothing(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	writeFinished(t, store, queue.OneOffsEpic, "01", "done", servertest.TicketOpts{})
	src := issuePath(store, queue.OneOffsEpic, "01-a.md")
	dst := agedPath(t, store, createdAt, queue.OneOffsEpic, "01-a.md")
	ticket := servertest.ReadFile(t, src)
	writeText(t, ticketlog.LogPath(src), "the log\n")
	writeText(t, ticketlog.LogPath(dst), "another log\n")
	o, _, _ := newSweeper(t, store)

	o.SweepAt(finished.Add(monthAfter))
	assertContent(t, src, ticket)
	assertContent(t, ticketlog.LogPath(src), "the log\n")
	assertContent(t, ticketlog.LogPath(dst), "another log\n")
	assertGone(t, dst)
}

func TestSweep_StuckOneOffBacksOffToTheCapAndWarnsOncePerTicket(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	writeFinished(t, store, queue.OneOffsEpic, "01", "done", servertest.TicketOpts{})
	src := issuePath(store, queue.OneOffsEpic, "01-a.md")
	dst := agedPath(t, store, createdAt, queue.OneOffsEpic, "01-a.md")
	ticket := servertest.ReadFile(t, src)
	writeText(t, dst, "another ticket\n")
	o, _, logs := newSweeper(t, store)
	retries := func() int { return strings.Count(logs.String(), "retry failed") }

	clock := finished.Add(monthAfter)
	o.SweepAt(clock)
	if n := strings.Count(logs.String(), "level=WARN"); n != 1 || retries() != 0 {
		t.Fatalf("first sweep: warns = %d, retries = %d:\n%s", n, retries(), logs)
	}
	// 1m, 2m, 4m ... 64m: the last step is clamped to the 1 hour cap.
	for k := range 8 {
		delay := min(time.Minute<<k, time.Hour)
		o.SweepAt(clock.Add(delay - time.Second))
		if retries() != k {
			t.Fatalf("retried before the %v back-off", delay)
		}
		clock = clock.Add(delay)
		o.SweepAt(clock)
		if retries() != k+1 {
			t.Fatalf("retries after the %v back-off = %d, want %d", delay, retries(), k+1)
		}
	}
	if n := strings.Count(logs.String(), "level=WARN"); n != 1 {
		t.Errorf("warn lines = %d, want exactly 1:\n%s", n, logs)
	}
	assertContent(t, src, ticket)
	assertContent(t, dst, "another ticket\n")

	if err := os.Remove(dst); err != nil {
		t.Fatal(err)
	}
	o.SweepAt(clock.Add(time.Hour))
	assertGone(t, src)

	// The back-off is cleared: a fresh failure for the same address retries after 1 minute.
	writeText(t, src, ticket)
	writeText(t, dst, "another ticket\n")
	later := clock.Add(2 * time.Hour)
	o.SweepAt(later)
	before := retries()
	o.SweepAt(later.Add(time.Minute))
	if retries() != before+1 {
		t.Errorf("a cleared back-off did not retry after 1 minute")
	}
}

func TestSweep_RunsAtServerStart(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	writeFinished(t, store, queue.OneOffsEpic, "01", "done", servertest.TicketOpts{})
	startSweep(t, store)

	waitForFile(t, issuePath(store, queue.OneOffsEpic, "01-a.md"), false)
	waitForFile(t, agedPath(t, store, createdAt, queue.OneOffsEpic, "01-a.md"), true)
}

func oneOffsQueued(t *testing.T, h *servertest.Harness) bool {
	t.Helper()
	q, err := h.Client.Queue.Items(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range q {
		if strings.HasPrefix(it.Address, "proj:"+queue.OneOffsEpic+"/") {
			return true
		}
	}
	return false
}

func waitOneOffsQueued(t *testing.T, h *servertest.Harness, want bool) {
	t.Helper()
	servertest.WaitFor(t, 5*time.Second, fmt.Sprintf("one-offs queued = %v", want), func() bool { return oneOffsQueued(t, h) == want })
}

func TestSweep_LastCancelKeepsTheTicketDequeuesTheRootAndASubmitRestoresIt(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "root", "")
	h := startSweep(t, store)
	ctx := context.Background()
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}

	res, err := h.Client.Queue.OneOff(ctx, wire.OneOffRequest{Prompt: "first", Project: "proj"})
	if err != nil || res.Refused {
		t.Fatalf("submit: %+v, %v", res, err)
	}
	waitOneOffsQueued(t, h, true)
	if cres, err := h.Client.Tickets.Cancel(ctx, res.Address, false); err != nil || cres.Refused {
		t.Fatalf("cancel: %+v, %v", cres, err)
	}
	// The dequeue is the sweep's last step, so a sweep has seen the cancel by now.
	waitOneOffsQueued(t, h, false)
	files, err := filepath.Glob(issuePath(store, queue.OneOffsEpic, "*.md"))
	if err != nil || len(files) != 1 {
		t.Fatalf("one-offs holds %v (err %v), want the cancelled ticket", files, err)
	}
	if got := servertest.ReadFile(t, files[0]); !strings.Contains(got, "status: cancelled") {
		t.Errorf("cancelled one-off:\n%s", got)
	}

	res, err = h.Client.Queue.OneOff(ctx, wire.OneOffRequest{Prompt: "second", Project: "proj"})
	if err != nil || res.Refused {
		t.Fatalf("second submit: %+v, %v", res, err)
	}
	if !oneOffsQueued(t, h) {
		t.Fatal("second submit did not restore the one-offs root")
	}
}

func TestSweep_BrokenOneOffsKeepTheRootQueued(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"paused", "failed"} {
		t.Run(status, func(t *testing.T) {
			store := t.TempDir()
			servertest.WriteTicketWith(t, store, "proj", queue.OneOffsEpic, "01", "a", servertest.TicketOpts{Type: "prompt", Status: status})
			h := startSweep(t, store)
			ctx := context.Background()
			if _, err := h.Client.Queue.Pause(ctx); err != nil {
				t.Fatal(err)
			}
			var res wire.QueueResult
			var err error
			if !servertest.Poll(5*time.Second, func() bool {
				res, err = h.Client.Queue.Add(ctx, "proj:one-offs/01", "")
				return err == nil && !res.Refused
			}) {
				t.Fatalf("queue add: %+v, %v", res, err)
			}
			time.Sleep(200 * time.Millisecond) // negative wait: several 50ms rescans pass; none may drop the root
			if !oneOffsQueued(t, h) {
				t.Fatalf("%s one-off lost the queue entry", status)
			}
		})
	}
}

// Large: the sweep could drop the live one-off's queue entry between submits and cancels; only the real rescan loop beside them shows it.
func TestSweep_RacingSubmitsNeverLoseTheQueueItem(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "root", "")
	h := startSweep(t, store)
	ctx := context.Background()
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		res, err := h.Client.Queue.OneOff(ctx, wire.OneOffRequest{Prompt: "p" + string(rune('a'+i)), Project: "proj"})
		if err != nil || res.Refused {
			t.Fatalf("submit %d: %+v, %v", i, res, err)
		}
		if cres, err := h.Client.Tickets.Cancel(ctx, res.Address, false); err != nil || cres.Refused {
			t.Fatalf("cancel %d: %+v, %v", i, cres, err)
		}
	}
	last, err := h.Client.Queue.OneOff(ctx, wire.OneOffRequest{Prompt: "last", Project: "proj"})
	if err != nil || last.Refused {
		t.Fatalf("last submit: %+v, %v", last, err)
	}
	time.Sleep(200 * time.Millisecond) // negative wait: several 50ms rescans pass; none may drop the root
	if !oneOffsQueued(t, h) {
		t.Fatal("the live one-off lost its queue entry")
	}
}
