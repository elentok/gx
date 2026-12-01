package judges_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/oneofflist"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func followUp(id string) tickets.Address {
	return tickets.Address{Project: "proj", Epic: tickets.FollowUpsEpic, ID: id}
}

func followUpPath(store, id, slug string) string {
	return filepath.Join(store, "proj", tickets.FollowUpsEpic, "issues", id+"-"+slug+".md")
}

func update(t *testing.T, path string, mutate func(*schema.Ticket)) {
	t.Helper()
	if err := schema.UpdateTicket(path, mutate); err != nil {
		t.Fatal(err)
	}
}

func currentJudge(t *testing.T, path string) string {
	t.Helper()
	tk, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatal(err)
	}
	return tk.CurrentJudge
}

// startJudging is a server that scans, whose fake Claude plays the judge of each
// of the follow-ups.
func startJudging(t *testing.T, store string, followUps ...tickets.Address) *servertest.Harness {
	t.Helper()
	scripts := map[string]judgeplay.Script{}
	for _, f := range followUps {
		scripts[f.String()] = judgeplay.Script{Record: filepath.Join(t.TempDir(), f.ID+".jsonl")}
	}
	return serveJudging(t, store, agentfake.WorkerConfig{Judge: &judgeplay.Config{Scripts: scripts}})
}

// serveJudging is startJudging with the whole config of the fake agent.
func serveJudging(t *testing.T, store string, cfg agentfake.WorkerConfig) *servertest.Harness {
	t.Helper()
	repo := testutil.TempRepo(t)
	if err := os.MkdirAll(filepath.Join(store, "proj"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := servertest.WriteProjectRepo(store, "proj", repo,
		`,"agents":{"claude":{"judge":{"model":"judge-model","effort":"high"}}}`); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, agentfake.WorkerConfigFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
	testutil.CommitAll(t, repo, "script the fake judge")
	return servertest.StartWithStore(t, store, func(c *server.Config) {
		c.JudgeFollowUps = true
		c.ClaudeVersion = func([]string) string { return "2.1.328 (Claude Code)" }
	})
}

func listJudges(t *testing.T, h *servertest.Harness) []oneofflist.OneOffListRow {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := h.Client.Reads.OneOffs(ctx, oneofflist.Query{Types: []string{"judge"}})
	if err != nil {
		t.Fatal(err)
	}
	return res.OneOffs
}

func waitJudges(t *testing.T, h *servertest.Harness, n int) []oneofflist.OneOffListRow {
	t.Helper()
	var got []oneofflist.OneOffListRow
	servertest.WaitState(t, 20*time.Second, "the judges", func() (bool, string) {
		got = listJudges(t, h)
		data, _ := json.Marshal(got)
		return len(got) >= n, string(data) + "\nserver log:\n" + h.LogTail(20)
	})
	return got
}

func TestScan_AFiledFollowUpGetsOneJudge(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	h := startJudging(t, store, followUp("01"))
	write(t, store, tickets.FollowUpsEpic, "01", "slow-scan", servertest.TicketOpts{})

	judge := waitJudges(t, h, 1)[0]
	if judge.Title != "Judge: slow-scan" {
		t.Errorf("title = %q, want %q", judge.Title, "Judge: slow-scan")
	}
	path := followUpPath(store, "01", "slow-scan")
	servertest.WaitState(t, 10*time.Second, "the judge address on the follow-up", func() (bool, string) {
		got := currentJudge(t, path)
		return got == judge.Address, got
	})
	h.Server.Rescan()
	if got := listJudges(t, h); len(got) != 1 {
		t.Errorf("judges after another scan = %+v, want one", got)
	}
}

func TestScan_StartupJudgesTheEligibleOnesOldestFirst(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	// The excluded ones are the oldest, so they are passed over first.
	excluded := map[string]func(*schema.Ticket){
		"01": func(tk *schema.Ticket) { tk.Status = schema.StatusClaimed },
		"02": func(tk *schema.Ticket) { tk.JudgeResult = schema.JudgeResultReady },
		"03": func(tk *schema.Ticket) { tk.CurrentJudge = "proj:one-offs/90" },
	}
	for id, mutate := range excluded {
		write(t, store, tickets.FollowUpsEpic, id, "excluded", servertest.TicketOpts{CreatedAt: "2026-01-" + id + "T00:00:00Z"})
		update(t, followUpPath(store, id, "excluded"), mutate)
	}
	write(t, store, tickets.ArchivedFollowUpsEpic, "04", "archived", servertest.TicketOpts{CreatedAt: "2026-01-04T00:00:00Z"})
	write(t, store, tickets.FollowUpsEpic, "05", "newer", servertest.TicketOpts{CreatedAt: "2026-03-01T00:00:00Z", Status: "draft"})
	write(t, store, tickets.FollowUpsEpic, "06", "older", servertest.TicketOpts{CreatedAt: "2026-02-01T00:00:00Z"})

	h := startJudging(t, store, followUp("05"), followUp("06"))
	waitJudges(t, h, 2)
	h.Server.Rescan()

	got := listJudges(t, h)
	slices.SortFunc(got, func(a, b oneofflist.OneOffListRow) int { return strings.Compare(a.Address, b.Address) })
	var titles []string
	for _, j := range got {
		titles = append(titles, j.Title)
	}
	if want := []string{"Judge: older", "Judge: newer"}; !slices.Equal(titles, want) {
		t.Errorf("judges by number = %q, want %q", titles, want)
	}
}

func TestScan_OffByDefault(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write(t, store, tickets.FollowUpsEpic, "01", "waiting", servertest.TicketOpts{})
	h := servertest.StartWithStore(t, store)
	h.Server.Rescan()
	if got := listJudges(t, h); len(got) != 0 {
		t.Errorf("judges = %+v, want none", got)
	}
}

// fakeSubmit stands in for the one-offs: it runs before, then answers res, err.
type fakeSubmit struct {
	mu    sync.Mutex
	calls int
	res   wire.OneOffResult
	err   error
}

func (f *fakeSubmit) judges(t *testing.T, store string) *judges.Judges {
	t.Helper()
	dir := filepath.Join(store, "proj")
	return judges.New(judges.Deps{
		StateDir: t.TempDir(),
		Log:      slog.New(slog.DiscardHandler),
		Projects: storeProjects(store),
		Loaded: func() map[string][]tickets.Epic {
			epics, err := tickets.LoadResolved("proj", dir)
			if err != nil {
				t.Error(err)
			}
			return map[string][]tickets.Epic{dir: epics}
		},
		Harness: func(string) string { return "claude" },
		Submit: func(_, _, _ string, before func(tickets.Address) error) (wire.OneOffResult, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.calls++
			if err := before(judge); err != nil {
				return wire.OneOffResult{}, err
			}
			return f.res, f.err
		},
	})
}

func TestScan_ParallelScansCreateOneJudge(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write(t, store, tickets.FollowUpsEpic, "01", "waiting", servertest.TicketOpts{})
	f := &fakeSubmit{}
	j := f.judges(t, store)

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(j.Scan)
	}
	wg.Wait()
	j.Scan()

	if f.calls != 1 {
		t.Errorf("submits = %d, want 1", f.calls)
	}
	if got := currentJudge(t, followUpPath(store, "01", "waiting")); got != judge.String() {
		t.Errorf("current_judge = %q, want %q", got, judge)
	}
	if got, err := j.FollowUp(judge); err != nil || got != followUp("01").String() {
		t.Errorf("the record's follow-up = %q, %v; want %s", got, err, followUp("01"))
	}
}

func TestScan_AFailedSubmitClearsTheJudgeAndWaits(t *testing.T) {
	t.Parallel()
	for name, f := range map[string]*fakeSubmit{
		"an error":  {err: errors.New("disk full")},
		"a refusal": {res: wire.OneOffResult{Refused: true, Reason: "nope"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			write(t, store, tickets.FollowUpsEpic, "01", "waiting", servertest.TicketOpts{})
			j := f.judges(t, store)

			j.Scan()
			if got := currentJudge(t, followUpPath(store, "01", "waiting")); f.calls != 1 || got != "" {
				t.Fatalf("submits = %d, current_judge = %q; want 1 and none", f.calls, got)
			}
			j.Scan()
			if f.calls != 1 {
				t.Errorf("submits after a second scan = %d, want 1", f.calls)
			}
		})
	}
}
