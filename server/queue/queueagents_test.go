package queue_test

import (
	"context"
	"github.com/elentok/gx/server/servertest/rigs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
)

func TestQueueAgentRows_PtyRunListsAWorkingRowWithoutUnreadOrActionable(t *testing.T) {
	t.Parallel()
	h, fake := rigs.StartQueueRows(t, "pty")
	fake.SetState(rigs.ResumeLabel, agentrunner.StateWorking, "")

	servertest.WaitFor(t, 10*time.Second, "a working row", func() bool {
		rows := rigs.QueueRows(t, h)
		return len(rows) == 1 && rows[0].Status.State == wire.SessionWorking
	})
	row := rigs.QueueRows(t, h)[0]
	if row.Ticket != rigs.QueueRowTicket || row.Holder == "" || row.Unread != (wire.SessionUnread{}) || row.Actionable.Reason != "" {
		t.Errorf("row = %+v, want the ticket, a holder dir and no Unread or Actionable", row)
	}
	snap, err := h.Client.Snapshot(context.Background())
	if err != nil || len(snap.Sessions) == 0 {
		t.Errorf("snapshot sessions = %+v, %v; want the Queue row too", snap.Sessions, err)
	}
}

func TestQueueAgentRows_ShowDiffDirMarksAnIterationWorktreeOfTheProjectRepo(t *testing.T) {
	t.Parallel()
	h, fake := rigs.StartQueueRows(t, "pty")
	fake.SetState(rigs.ResumeLabel, agentrunner.StateWorking, "")

	servertest.WaitFor(t, 10*time.Second, "a Queue row in the project repo", func() bool {
		rows := rigs.QueueRows(t, h)
		return len(rows) == 1 && rows[0].ShowDiffDir
	})
}

func TestQueueAgentRows_IterationsNameTheRunnerAndTheRow(t *testing.T) {
	t.Parallel()
	h, fake := rigs.StartQueueRows(t, "pty")
	fake.SetState(rigs.ResumeLabel, agentrunner.StateWorking, "")

	servertest.WaitFor(t, 10*time.Second, "a live iteration", func() bool {
		its, err := h.Client.Reads.Iterations(context.Background())
		return err == nil && len(its) == 1
	})
	its, _ := h.Client.Reads.Iterations(context.Background())
	rows := rigs.QueueRows(t, h)
	if its[0].Runner != "pty" || len(rows) != 1 || its[0].QueueAgent != rows[0].ID {
		t.Errorf("iteration = %+v, Queue rows = %+v; want runner pty and the row's id", its[0], rows)
	}
}

func TestQueueAgentRows_HeldRunShowsRateLimited(t *testing.T) {
	t.Parallel()
	h, fake := rigs.StartQueueRows(t, "pty")
	fake.SetLimitedUnknownReset(rigs.ResumeLabel)
	fake.SetState(rigs.ResumeLabel, agentrunner.StateDone, "")

	servertest.WaitFor(t, 10*time.Second, "a rate-limited row", func() bool {
		rows := rigs.QueueRows(t, h)
		return len(rows) == 1 && rows[0].Status.State == wire.SessionRateLimited
	})
}

func TestQueueAgentRows_BlockedAgentKeepsItsRow(t *testing.T) {
	t.Parallel()
	h, fake := rigs.StartQueueRows(t, "pty")
	fake.SetState(rigs.ResumeLabel, agentrunner.StateBlocked, "permission")

	servertest.WaitFor(t, 10*time.Second, "a blocked row", func() bool {
		rows := rigs.QueueRows(t, h)
		return len(rows) == 1 && rows[0].Status.State == wire.SessionBlocked
	})
	if f := rigs.QueueRows(t, h)[0].Failure; f == nil || f.Kind != wire.FailureKindBlocked {
		t.Errorf("failure = %+v, want a blocked failure", f)
	}
}

// The block report can run before the loop marks its hold, so the row asks the
// runner itself.
func TestQueueAgentRows_LimitedBlockedAgentShowsRateLimitedBeforeTheHold(t *testing.T) {
	t.Parallel()
	gate, release := servertest.GateDwell()
	defer release()
	dwelling := make(chan struct{}, 1)
	signal := func(c *server.Config) {
		sleep := c.Sleep
		c.Sleep = func(d time.Duration) {
			if d == 15*time.Second {
				select {
				case dwelling <- struct{}{}:
				default:
				}
			}
			sleep(d)
		}
	}
	h, fake := rigs.StartQueueRows(t, "pty", gate, signal)
	fake.SetState(rigs.ResumeLabel, agentrunner.StateBlocked, "dialog open")
	select {
	case <-dwelling:
	case <-time.After(10 * time.Second):
		t.Fatal("the loop never entered the blocked dwell")
	}
	// Set only now: a limit the loop sees first becomes a hold.
	fake.SetRateLimit(rigs.ResumeLabel, time.Now().Add(time.Hour))

	rows := rigs.QueueRows(t, h)
	if len(rows) != 1 || rows[0].Status.State != wire.SessionRateLimited || rows[0].Status.Message != "" || rows[0].Failure != nil {
		t.Errorf("Queue rows = %+v, want one rate-limited row with no message or failure", rows)
	}
}

func TestQueueAgentRows_RowLeavesWhenTheRunFinishes(t *testing.T) {
	t.Parallel()
	h, fake := rigs.StartQueueRows(t, "pty")
	servertest.WaitFor(t, 10*time.Second, "a row", func() bool { return len(rigs.QueueRows(t, h)) == 1 })

	fake.SetState(rigs.ResumeLabel, agentrunner.StateDone, "")
	servertest.WaitFor(t, 20*time.Second, "the row to leave", func() bool { return len(rigs.QueueRows(t, h)) == 0 })
}

func TestQueueAgentChat_LivePtyAgentServesItsChatAndScreen(t *testing.T) {
	t.Parallel()
	h, row, release := rigs.StartQueueChat(t, "queue agent says hi")
	defer release()
	ctx := context.Background()

	servertest.WaitFor(t, 10*time.Second, "the agent's message in the chat", func() bool {
		chat, err := h.Client.Sessions.Chat(ctx, row.ID)
		return err == nil && slices.ContainsFunc(chat.Messages, func(m wire.SessionChatMessage) bool {
			return strings.Contains(m.Text, "queue agent says hi")
		})
	})
	screen, err := h.Client.Sessions.Screen(ctx, row.ID)
	if err != nil || len(screen.Rows) == 0 {
		t.Errorf("screen = %+v, %v; want the agent's rows", screen, err)
	}
}

func TestQueueAgentChat_GoneAgentReadsAsUnknownSession(t *testing.T) {
	t.Parallel()
	h, row, release := rigs.StartQueueChat(t, "bye")
	release()
	servertest.WaitFor(t, 20*time.Second, "the row to leave", func() bool { return len(rigs.QueueRows(t, h)) == 0 })
	ctx := context.Background()

	if _, err := h.Client.Sessions.Chat(ctx, row.ID); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("chat err = %v, want a 404", err)
	}
	if _, err := h.Client.Sessions.Screen(ctx, row.ID); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("screen err = %v, want a 404", err)
	}
}

func TestQueueAgentChat_WriteRoutesRefuseAQueueAgentAsUnknown(t *testing.T) {
	t.Parallel()
	h, row, release := rigs.StartQueueChat(t, "hello")
	defer release()
	ctx := context.Background()

	for name, call := range map[string]func() (wire.SessionResult, error){
		"stop":      func() (wire.SessionResult, error) { return h.Client.Sessions.Stop(ctx, row.ID) },
		"interrupt": func() (wire.SessionResult, error) { return h.Client.Sessions.Interrupt(ctx, row.ID) },
		"remove":    func() (wire.SessionResult, error) { return h.Client.Sessions.Remove(ctx, row.ID) },
	} {
		res, err := call()
		if err != nil || !res.Refused || res.Reason != wire.ReasonSessionUnknown {
			t.Errorf("%s = %+v, %v; want a refusal as unknown session", name, res, err)
		}
	}
}

func TestQueueAgentPrompt_TypesIntoAnIdleAgentThroughItsRunner(t *testing.T) {
	t.Parallel()
	h, fake := rigs.StartQueueRows(t, "pty")
	fake.SetState(rigs.ResumeLabel, agentrunner.StateIdle, "")
	var row wire.SessionInfo
	servertest.WaitFor(t, 10*time.Second, "an idle row", func() bool {
		rows := rigs.QueueRows(t, h)
		if len(rows) != 1 || rows[0].Status.State != wire.SessionIdle {
			return false
		}
		row = rows[0]
		return true
	})
	before := len(fake.Prompts(rigs.ResumeLabel))

	res, err := h.Client.Sessions.Prompt(context.Background(), wire.SessionPromptRequest{ID: row.ID, Text: "take over"})
	if err != nil || res.Refused {
		t.Fatalf("prompt = %+v, %v; want accepted", res, err)
	}
	servertest.WaitFor(t, 10*time.Second, "the runner to get the text", func() bool {
		p := fake.Prompts(rigs.ResumeLabel)
		return len(p) > before && p[len(p)-1] == "take over"
	})
}

func TestQueueAgentPrompt_RefusesAWorkingAgentAndAGoneOne(t *testing.T) {
	t.Parallel()
	h, fake := rigs.StartQueueRows(t, "pty")
	fake.SetState(rigs.ResumeLabel, agentrunner.StateWorking, "")
	var row wire.SessionInfo
	servertest.WaitFor(t, 10*time.Second, "a working row", func() bool {
		rows := rigs.QueueRows(t, h)
		if len(rows) != 1 || rows[0].Status.State != wire.SessionWorking {
			return false
		}
		row = rows[0]
		return true
	})
	ctx := context.Background()
	res, err := h.Client.Sessions.Prompt(ctx, wire.SessionPromptRequest{ID: row.ID, Text: "hi"})
	if err != nil || !res.Refused || res.Reason != wire.ReasonSessionNotIdle {
		t.Errorf("working prompt = %+v, %v; want refused %s", res, err, wire.ReasonSessionNotIdle)
	}
	res, err = h.Client.Sessions.Prompt(ctx, wire.SessionPromptRequest{ID: "queue-proj~nope~99", Text: "hi"})
	if err != nil || !res.Refused || res.Reason != wire.ReasonSessionUnknown {
		t.Errorf("gone prompt = %+v, %v; want refused %s", res, err, wire.ReasonSessionUnknown)
	}
}

func TestQueueAgentRows_ReplyGivesCountAndLevel(t *testing.T) {
	t.Parallel()
	h, _, release := rigs.StartQueueChatTokens(t, "hello", 80000)
	defer release()
	var row wire.SessionInfo
	servertest.WaitFor(t, 10*time.Second, "the row's context count", func() bool {
		rows := rigs.QueueRows(t, h)
		if len(rows) != 1 || rows[0].ContextTokens == nil {
			return false
		}
		row = rows[0]
		return true
	})
	if *row.ContextTokens != 80000 || row.ContextLevel != agent.LevelYellow {
		t.Errorf("context = %d/%q, want 80000/yellow", *row.ContextTokens, row.ContextLevel)
	}
	if row.ContextCeiling != agent.SmartZoneCeiling {
		t.Errorf("context ceiling = %d, want %d", row.ContextCeiling, agent.SmartZoneCeiling)
	}
}

func TestQueueAgentRows_HeadlessRunsAreAbsent(t *testing.T) {
	t.Parallel()
	h, _ := rigs.StartQueueRows(t, "headless")
	if rows := rigs.QueueRows(t, h); len(rows) != 0 {
		t.Errorf("headless rows = %+v, want none", rows)
	}
}
