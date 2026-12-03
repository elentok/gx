package judges_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

type storeProjects string

func (s storeProjects) Dir(project string) (string, error) {
	return filepath.Join(string(s), project), nil
}

func (s storeProjects) ProjectFile(string) (config.ProjectFile, error) {
	return config.ProjectFile{}, nil
}

func failure(t *testing.T, store, currentJudge string) (string, bool) {
	t.Helper()
	epics, err := tickets.LoadResolved("proj", filepath.Join(store, "proj"))
	if err != nil {
		t.Fatal(err)
	}
	reason, failed, err := judges.New(judges.Deps{Projects: storeProjects(store)}).FollowUps.Failure(currentJudge, epics)
	if err != nil {
		t.Fatal(err)
	}
	return reason, failed
}

func TestFailure_IsReadFromTheCurrentJudge(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		opts   servertest.TicketOpts
		reason string
		failed bool
	}{
		"retries used up": {servertest.TicketOpts{PauseReason: "retry-exhausted"}, "the judge saved no result", true},
		"cancelled":       {servertest.TicketOpts{Status: "cancelled"}, "cancelled", true},
		"another pause":   {servertest.TicketOpts{PauseReason: "blocked-pane"}, "", false},
		"running":         {servertest.TicketOpts{Status: "claimed"}, "", false},
		"done":            {servertest.TicketOpts{Status: "done"}, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			c.opts.Type = "judge"
			write(t, store, tickets.OneOffsEpic, "01", "judge", c.opts)
			path := filepath.Join(store, "proj", tickets.OneOffsEpic, "issues", "01-judge.md")
			if _, err := ticketlog.AppendLog(path, ticketlog.LogEvent{
				Type: ticketlog.EventPauseRepair, By: "gx", Reason: "the judge saved no result",
			}); err != nil {
				t.Fatal(err)
			}

			reason, failed := failure(t, store, judge.String())
			if reason != c.reason || failed != c.failed {
				t.Errorf("failure = %q, %v; want %q, %v", reason, failed, c.reason, c.failed)
			}
		})
	}
}

func TestFailure_ACancelledLiveJudgeStaysFailed(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	dir := t.TempDir()
	hold, record := filepath.Join(dir, "hold"), filepath.Join(dir, "judge.jsonl")
	if err := os.WriteFile(hold, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	h := serveJudging(t, store, agentfake.WorkerConfig{
		Hold: hold, HoldTimeout: "30s",
		Judge: &judgeplay.Config{Scripts: map[string]judgeplay.Script{
			followUp("01").String(): {Hold: true, Record: record},
		}},
	})
	write(t, store, tickets.FollowUpsEpic, "01", "slow-scan", servertest.TicketOpts{})
	judgeAddr := waitJudges(t, h, 1)[0].Address
	servertest.WaitFor(t, 20*time.Second, "the running judge", func() bool {
		played, _ := os.ReadFile(record)
		saved, _ := os.ReadFile(filepath.Join(h.StateDir, "runs.json"))
		return strings.Contains(string(played), `"`+judgeplay.EventHold+`"`) &&
			strings.Contains(string(saved), judgeAddr) && !strings.Contains(string(saved), `"launching"`)
	})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := h.Client.Tickets.Cancel(ctx, judgeAddr, false)
	if err != nil || res.Refused {
		t.Fatalf("cancel = %+v, %v", res, err)
	}

	check := func(when string) {
		h.Server.Rescan()
		got := listJudges(t, h)
		if len(got) != 1 || string(got[0].Status) != string(schema.StatusCancelled) {
			t.Errorf("%s: judges = %+v, want one cancelled", when, got)
		}
		current := currentJudge(t, followUpPath(store, "01", "slow-scan"))
		if current != judgeAddr {
			t.Errorf("%s: current judge = %q, want %q", when, current, judgeAddr)
		}
		if reason, failed := failure(t, store, current); reason != "cancelled" || !failed {
			t.Errorf("%s: failure = %q, %v; want cancelled", when, reason, failed)
		}
	}
	check("after the cancel")
	h.Restart(t)
	check("after a restart")
}

func TestFailure_AnAgedOutCancelledJudgeStaysFailed(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write(t, store, tickets.OneOffsEpic, "01", "judge", servertest.TicketOpts{Type: "judge", Status: "cancelled"})
	live := filepath.Join(store, "proj", tickets.OneOffsEpic, "issues", "01-judge.md")
	aged := tickets.AgedOutPath(filepath.Join(store, "proj"), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), tickets.OneOffsEpic, "01-judge.md")
	if err := os.MkdirAll(filepath.Dir(aged), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(live, aged); err != nil {
		t.Fatal(err)
	}

	if reason, failed := failure(t, store, judge.String()); reason != "cancelled" || !failed {
		t.Errorf("failure = %q, %v; want cancelled", reason, failed)
	}
}

func TestFailure_WithoutACurrentJudgeIsNotFailed(t *testing.T) {
	t.Parallel()
	if reason, failed := failure(t, t.TempDir(), ""); failed || reason != "" {
		t.Errorf("failure = %q, %v; want none", reason, failed)
	}
}
