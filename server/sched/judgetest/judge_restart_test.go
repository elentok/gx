package judgetest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// lostJudge is a runner that answers a reattach with err, and whose agent is
// really gone when the verdict says it died.
type lostJudge struct {
	*servertest.HeadlessFake
	err error
}

func (l lostJudge) Reattach(label string) (agentrunner.Session, nativerunner.Verdict, error) {
	s, verdict, _ := l.HeadlessFake.Reattach(label)
	if verdict == nativerunner.VerdictDied {
		// A second reattach finds it gone already.
		_ = l.Runner.Stop(s)
	}
	return s, verdict, l.err
}

func losingJudge(verdict nativerunner.Verdict, err error) func(*runnerfake.Runner, *server.Config) {
	return func(f *runnerfake.Runner, c *server.Config) {
		lost := servertest.NewHeadlessFake(verdict)
		lost.Runner = f
		servertest.WithRunner(lostJudge{lost, err})(c)
	}
}

func judgePath(store string) string {
	return filepath.Join(store, "proj", "epic-a", "issues", "01-judge.md")
}

func writeFollowUp(t *testing.T, store string) {
	t.Helper()
	servertest.WriteTicketWith(t, store, "proj", "follow-ups", "07", "big", servertest.TicketOpts{})
}

// markJudgeLaunching rewrites the stopped server's handle as a launch it died in.
func markJudgeLaunching(t *testing.T, h *servertest.Harness) {
	t.Helper()
	path := filepath.Join(h.StateDir, "runs.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved []map[string]any
	if err := json.Unmarshal(data, &saved); err != nil || len(saved) != 1 {
		t.Fatalf("runs.json = %s, %v; want the judge's handle", data, err)
	}
	saved[0]["state"] = "launching"
	if data, err = json.Marshal(saved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func updateTicket(t *testing.T, path string, edit func(*schema.Ticket)) {
	t.Helper()
	if err := schema.UpdateTicket(path, edit); err != nil {
		t.Fatal(err)
	}
}

// Large: a restart could start a second judge or drop the held judge's result, which needs a real judge agent process that survives a server restart.
func TestJudgeRestart_HeldJudgeStaysTheOnlyOneAndSavesItsResult(t *testing.T) {
	t.Parallel()
	hold := filepath.Join(t.TempDir(), "hold")
	appendFile(t, hold, "")
	s := playJudge(t, judgeplay.Script{Hold: true, Results: []json.RawMessage{json.RawMessage(fixedResult)}},
		agentfake.WorkerConfig{Hold: hold, HoldTimeout: "30s"}, isCurrent)
	s.waitEvent(t, judgeplay.EventHold)
	// A stop closes the agent of a launch that has not returned, and the next
	// server starts another one: this test is about a judge that is running.
	waitFor(t, func() bool {
		data, _ := os.ReadFile(filepath.Join(s.h.StateDir, "runs.json"))
		return bytes.Contains(data, []byte(`"proj:epic-a/01"`)) && !bytes.Contains(data, []byte(`"launching"`))
	})

	s.h.Restart(t)
	if err := os.Remove(hold); err != nil {
		t.Fatal(err)
	}
	events := s.waitEvent(t, judgeplay.EventEnd)

	wantSubmits(t, events, submit{fixedResult, ""})
	s.h.WaitDoneAndStopped(t, servertest.Target{Project: "proj", Epic: "epic-a"}, judgePath(s.store))
	followUp, err := schema.ParseTicket(followUpPath(s.store))
	if err != nil {
		t.Fatal(err)
	}
	if followUp.JudgeResult != schema.JudgeResultClosedFixed {
		t.Errorf("follow-up result = %q, want the held judge's", followUp.JudgeResult)
	}
	data, err := os.ReadFile(s.record)
	if err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(data, []byte(`"initialize"`)); n != 1 {
		t.Errorf("%d judge agents started, want 1:\n%s", n, data)
	}
	if read, err := s.records.Records.AllRead(s.judge); err != nil || !read {
		t.Errorf("AllRead = %v, %v; want the live agent's reads kept", read, err)
	}
}

func TestJudgeRestart_LostAgentIsRelaunchedWithoutAPause(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		verdict   nativerunner.Verdict
		err       error
		launching bool
	}{
		"died":                   {verdict: nativerunner.VerdictDied},
		"never started":          {verdict: nativerunner.VerdictDied, err: agentrunner.ErrNotFound},
		"died while launching":   {verdict: nativerunner.VerdictDied, launching: true},
		"unprompted when killed": {verdict: nativerunner.VerdictFinished, launching: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, fake, store := queueJudge(t, "claude", "2.1.328", losingJudge(tc.verdict, tc.err))
			awaitJudgeRun(t, h, fake, 1)
			writeFollowUp(t, store)
			judge := tickets.Address{Project: "proj", Epic: "epic-a", ID: "01"}
			records := judges.New(judges.Deps{StateDir: h.StateDir})
			part, err := h.Client.Judges.Assignment(context.Background(), wirejudges.AssignmentRequest{Judge: judge.String(), Part: 1})
			if err != nil || part.Refused || part.Parts != 1 {
				t.Fatalf("read the assignment: %+v, %v", part, err)
			}

			if err := h.Stop(); err != nil {
				t.Fatal(err)
			}
			if tc.launching {
				markJudgeLaunching(t, h)
			}
			h.Restart(t)

			awaitJudgeRun(t, h, fake, 2)
			ticket, err := schema.ParseTicket(judgePath(store))
			if err != nil {
				t.Fatal(err)
			}
			if ticket.Status != schema.StatusClaimed || ticket.PausedClass() != "" {
				t.Errorf("judge status = %q, paused %q; want claimed again", ticket.Status, ticket.PausedClass())
			}
			if read, err := records.Records.AllRead(judge); err != nil || read {
				t.Errorf("AllRead = %v, %v; want the lost agent's reads forgotten", read, err)
			}
			// End the agent's turn so its run settles before the harness tears down.
			markJudgeReady(t, h)
			fake.Finish(judgeLabel)
		})
	}
}

// Large: a restart could lose the Judge of an epic removed from the queue, which needs a real restart and the owed relaunch when no runner can reattach.
func TestJudgeRestart_RemovedEpicJudgeOfAnUnreachableRunnerIsRelaunched(t *testing.T) {
	t.Parallel()
	h, fake, _ := queueJudge(t, "claude", "2.1.328", losingJudge(nativerunner.VerdictDied, errors.New("runner unreachable")))
	awaitJudgeRun(t, h, fake, 1)
	if res, err := h.Client.Queue.Remove(context.Background(), "proj:epic-a"); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	h.Restart(t)

	awaitJudgeRun(t, h, fake, 2)
	markJudgeReady(t, h)
	fake.Finish(judgeLabel)
}

func TestJudgeRestart_JudgeWithASavedResultIsNotRelaunched(t *testing.T) {
	t.Parallel()
	for name, reported := range map[string]bool{"reported finished": true, "stopped before the report": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// The session stays in the fake: removing it would wake the waiter the
			// stopped server leaves in this process, which then pauses the ticket.
			h, fake, store := queueJudge(t, "claude", "2.1.328", func(f *runnerfake.Runner, c *server.Config) {
				died := servertest.NewHeadlessFake(nativerunner.VerdictDied)
				died.Runner = f
				servertest.WithRunner(died)(c)
			})
			awaitJudgeRun(t, h, fake, 1)
			// A Judge that submitted a result had passed gx_ready.
			markJudgeReady(t, h)
			if err := h.Stop(); err != nil {
				t.Fatal(err)
			}
			writeFollowUp(t, store)
			updateTicket(t, filepath.Join(store, "proj", "follow-ups", "issues", "07-big.md"), func(tk *schema.Ticket) {
				tk.CurrentJudge = "proj:epic-a/01"
				tk.JudgeState, tk.JudgeResult = schema.JudgeStateResult, schema.JudgeResultClosedFixed
			})
			if reported {
				updateTicket(t, judgePath(store), func(tk *schema.Ticket) {
					tk.IterationStatus, tk.IterationFinishedAt = schema.IterationStatusFinished, time.Now().UTC()
				})
			}

			h.Restart(t)

			servertest.WaitStatus(t, judgePath(store), schema.StatusDone)
			if n := len(fake.StartOptions(judgeLabel)); n != 1 {
				t.Errorf("%d starts, want 1", n)
			}
		})
	}
}
