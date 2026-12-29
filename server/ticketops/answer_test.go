package ticketops_test

import (
	"context"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

func answerCount(t *testing.T, ticketPath string) int {
	t.Helper()
	evs, err := ticketlog.ReadLog(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, ev := range evs {
		if ev.Type == ticketlog.EventPauseAnswer {
			n++
		}
	}
	return n
}

func TestAnswer_DeliversTheFrameAndClaimsTheTicket(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	state := pauseWithQuestion(t, ticketPath, optionsBlock)
	res, err := h.Client.Tickets.Answer(context.Background(), wire.QueueRequest{
		Address: answerAddr, State: state, Choice: "b", Note: "line1\r\nline2", Source: "cli",
	})
	if err != nil || res.Refused || res.Outcome != wire.OutcomeDelivered {
		t.Fatalf("answer = %+v, %v; want delivered", res, err)
	}
	prompts := fake.Prompts("epic-a-iter-01")
	want := "Reply from the user to your question 1: b\nline1\nline2"
	if len(prompts) != 1 || prompts[0] != want {
		t.Errorf("prompts = %q, want [%q]", prompts, want)
	}
	if n := answerCount(t, ticketPath); n != 1 {
		t.Errorf("pause.answer lines = %d, want 1", n)
	}
	// The body claims cli; the client's origin header decides, and an API client sets none.
	if got := answerEvents(t, ticketPath); len(got) != 1 || got[0].How != ticketlog.HowAnswer || got[0].Source != ticketlog.SourceCLI {
		t.Errorf("answers = %+v; want how: answer, source: cli", got)
	}
	tk, err := schema.ParseTicket(ticketPath)
	if err != nil || tk.Status != schema.StatusClaimed {
		t.Errorf("ticket = %+v, %v; want claimed", tk, err)
	}
}

func TestAnswer_OfARemovedEpicDeliversAndDoesNotQueueIt(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	ctx := context.Background()
	// An epic with no open ticket cannot be queued, so give it a second one.
	servertest.WriteTicket(t, h.TicketStore, "proj", "epic-a", "02", "second", "")
	waitFor(t, func() bool {
		res, err := h.Client.Queue.Add(ctx, "proj:epic-a", "")
		return err == nil && !res.Refused
	})
	if res, err := h.Client.Queue.Remove(ctx, "proj:epic-a"); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	state := pauseWithQuestion(t, ticketPath, optionsBlock)
	res, err := h.Client.Tickets.Answer(ctx, wire.QueueRequest{Address: answerAddr, State: state, Choice: "b", Source: "cli"})
	if err != nil || res.Refused || res.Outcome != wire.OutcomeDelivered {
		t.Fatalf("answer = %+v, %v; want delivered", res, err)
	}
	if prompts := fake.Prompts("epic-a-iter-01"); len(prompts) != 1 {
		t.Errorf("prompts = %q, want the one reply", prompts)
	}
	if items, err := h.Client.Queue.Items(ctx); err != nil || len(items) != 0 {
		t.Errorf("queue items = %+v, %v; want none", items, err)
	}
}

func TestAnswer_NoteAloneDeliversNoOptionPicked(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	state := pauseWithQuestion(t, ticketPath, optionsBlock)
	res, err := h.Client.Tickets.Answer(context.Background(), wire.QueueRequest{
		Address: answerAddr, State: state, Note: "neither fits", Source: "cli",
	})
	if err != nil || res.Refused || res.Outcome != wire.OutcomeDelivered {
		t.Fatalf("answer = %+v, %v; want delivered", res, err)
	}
	want := "Reply from the user to your question 1: no option picked\nneither fits"
	if prompts := fake.Prompts("epic-a-iter-01"); len(prompts) != 1 || prompts[0] != want {
		t.Errorf("prompts = %q, want [%q]", prompts, want)
	}
	if got := answerEvents(t, ticketPath); len(got) != 1 || got[0].Choice != "" || got[0].Note != "neither fits" {
		t.Errorf("answers = %+v; want an empty choice and the note", got)
	}
}

func TestAnswer_HuhDeliversTheMessageAndMarksTheLog(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	state := pauseWithQuestion(t, ticketPath, optionsBlock)
	res, err := h.Client.Tickets.Answer(context.Background(), wire.QueueRequest{
		Address: answerAddr, State: state, Huh: true, Source: "cli",
	})
	if err != nil || res.Refused || res.Outcome != wire.OutcomeDelivered {
		t.Fatalf("answer = %+v, %v; want delivered", res, err)
	}
	want := "Reply from the user to your question 1: " + wire.HuhMessage
	if prompts := fake.Prompts("epic-a-iter-01"); len(prompts) != 1 || prompts[0] != want {
		t.Errorf("prompts = %q, want [%q]", prompts, want)
	}
	if got := answerEvents(t, ticketPath); len(got) != 1 || !got[0].Huh || got[0].Choice != "" {
		t.Errorf("answers = %+v; want huh: true and no choice", got)
	}
}

func TestAnswer_NotAnswerable(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	for name, pause := range map[string]func(*schema.Ticket){
		"zero-commit pause": func(tk *schema.Ticket) {
			tk.Status, tk.PauseKind = schema.StatusLegacyAnswer, schema.PauseKindZeroCommit
		},
		"repair pause": func(tk *schema.Ticket) {
			tk.Status, tk.PauseKind = schema.StatusLegacyRepair, schema.PauseKindSelfReported
		},
	} {
		if err := schema.UpdateTicket(ticketPath, pause); err != nil {
			t.Fatal(err)
		}
		res, err := h.Client.Tickets.Answer(context.Background(), wire.QueueRequest{Address: answerAddr, Choice: "a"})
		if err != nil || res.Reason != wire.ReasonNotAnswerable {
			t.Errorf("%s: %+v, %v; want %s", name, res, err, wire.ReasonNotAnswerable)
		}
	}
	if n := answerCount(t, ticketPath); n != 0 {
		t.Errorf("refusals logged %d pause.answer lines, want 0", n)
	}
	if got := fake.Prompts("epic-a-iter-01"); len(got) != 0 {
		t.Errorf("refusals prompted the agent: %q", got)
	}
}

func TestAnswer_BudgetRefusalLogsAndPromptsNothing(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 5)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	state := pauseWithQuestion(t, ticketPath, optionsBlock)
	h.Server.Budget().RecordSpend("spent", 6)
	res, err := h.Client.Tickets.Answer(context.Background(), wire.QueueRequest{Address: answerAddr, State: state, Choice: "a"})
	if err != nil || res.Reason != wire.ReasonBudgetLimit {
		t.Fatalf("answer = %+v, %v; want %s", res, err, wire.ReasonBudgetLimit)
	}
	if n := answerCount(t, ticketPath); n != 0 {
		t.Errorf("pause.answer lines = %d, want 0", n)
	}
	if got := fake.Prompts("epic-a-iter-01"); len(got) != 0 {
		t.Errorf("budget refusal prompted the agent: %q", got)
	}
}

// A finish that arrived after a zero-commit pause is adopted by the answer
// verb, as it is by resume: the reply is not delivered.
// Large: the answer verb could deliver a reply to work that already finished late; only the state a zero-commit pause really
// leaves (ticket, worktree, commits) shows the adoption.
func TestAnswer_LateFinishIsAdoptedAndWritesNoAnswer(t *testing.T) {
	t.Parallel()
	p := pauseZeroCommit(t, false)
	commitAgentWork(t, p.WtPath)
	if err := schema.UpdateTicket(p.TicketPath, p.FinishedLate(false)); err != nil {
		t.Fatal(err)
	}
	res, err := p.H.Client.Tickets.Answer(context.Background(), wire.QueueRequest{Address: answerAddr, Choice: "a"})
	if err != nil || res.Refused || res.Outcome != wire.OutcomeAdopted {
		t.Fatalf("answer = %+v, %v; want adopted", res, err)
	}
	if n := answerCount(t, p.TicketPath); n != 0 {
		t.Errorf("pause.answer lines = %d, want 0", n)
	}
}

func TestAnswer_RunSettlesWhenTheAgentFinishes(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	state := pauseWithQuestion(t, ticketPath, optionsBlock)
	res, err := h.Client.Tickets.Answer(context.Background(), wire.QueueRequest{Address: answerAddr, State: state, Choice: "a"})
	if err != nil || res.Outcome != wire.OutcomeDelivered {
		t.Fatalf("answer = %+v, %v; want delivered", res, err)
	}
	fake.SetState("epic-a-iter-01", agentrunner.StateIdle, "")
	waitFor(t, func() bool { return len(h.Server.Runs()) == 0 })
	waitStatus(t, ticketPath, schema.StatusDone)
}

// requireQueued checks the outcome of an answer to a gone agent: logged,
// reopened, answered, and nothing launched.
func requireQueued(t *testing.T, h *servertest.Harness, ticketPath string, fake *headlessFake, res wire.QueueResult, err error) {
	t.Helper()
	if err != nil || res.Refused || res.Outcome != wire.OutcomeQueued {
		t.Fatalf("answer = %+v, %v; want queued", res, err)
	}
	if n := answerCount(t, ticketPath); n != 1 {
		t.Errorf("pause.answer lines = %d, want 1", n)
	}
	tk, err := schema.ParseTicket(ticketPath)
	if err != nil || tk.Status != schema.StatusOpen {
		t.Errorf("ticket = %+v, %v; want open", tk, err)
	}
	evs, err := ticketlog.ReadLog(ticketPath)
	if err != nil || !ticketlog.Answered(tk.Status, evs) {
		t.Errorf("Answered = false (%v), want true", err)
	}
	if runs := h.Server.Runs(); len(runs) != 0 {
		t.Errorf("Runs() = %+v, want none", runs)
	}
	if got := fake.Prompts("epic-a-iter-01"); len(got) > 1 {
		t.Errorf("prompts = %q, want at most the one racing prompt", got)
	}
}

func TestAnswer_GoneAgentQueues(t *testing.T) {
	t.Parallel()
	// The hard limit is spent: a queued answer skips the budget refusal.
	h, ticketPath, fake := startWaitingRestartFake(t, 5)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	state := pauseWithQuestion(t, ticketPath, optionsBlock)
	h.Server.Budget().RecordSpend("spent", 6)
	sess, ok, err := fake.Find("epic-a-iter-01")
	if err != nil || !ok {
		t.Fatalf("Find = %v, %v", ok, err)
	}
	if err := fake.Stop(sess); err != nil {
		t.Fatal(err)
	}
	res, err := h.Client.Tickets.Answer(context.Background(), wire.QueueRequest{Address: answerAddr, State: state, Choice: "a"})
	requireQueued(t, h, ticketPath, fake, res, err)
}

// The queued answer leaves the ticket's Handoff in its log, and the next
// Codex claim starts a fresh session whose prompt names the ticket to read it from.
func TestAnswer_GoneAgentThenCodexClaimStartsFromTheHandoff(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	state := pauseWithQuestion(t, ticketPath, optionsBlock)
	sess, ok, err := fake.Find("epic-a-iter-01")
	if err != nil || !ok {
		t.Fatalf("Find = %v, %v", ok, err)
	}
	if err := fake.Stop(sess); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	res, err := h.Client.Tickets.Answer(ctx, wire.QueueRequest{Address: answerAddr, State: state, Choice: "a"})
	requireQueued(t, h, ticketPath, fake, res, err)

	if res, err := h.Client.Queue.Add(ctx, answerAddr, "codex"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	waitFor(t, func() bool { return len(fake.Prompts("epic-a-iter-01")) > 0 && fake.Prompts("epic-a-iter-01")[0] != "" })
	prompts := fake.Prompts("epic-a-iter-01")
	if !strings.HasPrefix(prompts[0], "$") || !strings.Contains(prompts[0], answerAddr) {
		t.Errorf("claim prompt = %q, want a Codex skill command naming %s", prompts[0], answerAddr)
	}
	if got := fake.ResumeSessionID("epic-a-iter-01"); got != "" {
		t.Errorf("claim resumed session %q, want a cold start", got)
	}
	evs, err := ticketlog.ReadLog(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	var handoff string
	for _, ev := range evs {
		if ev.Type == ticketlog.EventPauseQuestion {
			handoff = ev.Handoff
		}
	}
	if handoff != "h" {
		t.Errorf("logged Handoff = %q, want h", handoff)
	}
}

func TestAnswer_DeathAfterPromptQueues(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	state := pauseWithQuestion(t, ticketPath, optionsBlock)
	fake.DieAfterPrompt("epic-a-iter-01", agentrunner.SessionDied("claude exited (code 1)"))
	res, err := h.Client.Tickets.Answer(context.Background(), wire.QueueRequest{Address: answerAddr, State: state, Choice: "a"})
	requireQueued(t, h, ticketPath, fake, res, err)
}

func TestAnswer_Refusals(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	ctx := context.Background()
	ask := func(req wire.QueueRequest) wire.QueueResult {
		t.Helper()
		req.Address = answerAddr
		res, err := h.Client.Tickets.Answer(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := ask(wire.QueueRequest{Choice: "a"}); res.Reason != wire.ReasonNotPaused {
		t.Errorf("claimed ticket: %+v, want %s", res, wire.ReasonNotPaused)
	}
	state := pauseWithQuestion(t, ticketPath, optionsBlock)
	cases := []struct {
		name   string
		req    wire.QueueRequest
		reason string
	}{
		{"stale", wire.QueueRequest{State: "99:paused", Choice: "a"}, wire.ReasonStale},
		{"bad choice", wire.QueueRequest{State: state, Choice: "zzz"}, wire.ReasonBadChoice},
		{"empty", wire.QueueRequest{State: state}, wire.ReasonEmptyAnswer},
		{"too long", wire.QueueRequest{State: state, Choice: "a", Note: strings.Repeat("x", 4001)}, wire.ReasonTooLong},
	}
	for _, c := range cases {
		if res := ask(c.req); !res.Refused || res.Reason != c.reason {
			t.Errorf("%s: %+v, want %s", c.name, res, c.reason)
		}
	}
	if res := ask(wire.QueueRequest{State: "99:paused", Choice: "a"}); res.Question == nil || res.State != state {
		t.Errorf("stale carries question %v state %q, want the current one (%q)", res.Question, res.State, state)
	}
	fake.SetState("epic-a-iter-01", agentrunner.StateBlocked, "permission")
	if res := ask(wire.QueueRequest{State: state, Choice: "a"}); res.Reason != wire.ReasonAgentNotReady {
		t.Errorf("blocked agent: %+v, want %s", res, wire.ReasonAgentNotReady)
	}
	if n := answerCount(t, ticketPath); n != 0 {
		t.Errorf("refusals logged %d pause.answer lines, want 0", n)
	}
	if got := fake.Prompts("epic-a-iter-01"); len(got) != 0 {
		t.Errorf("refusals prompted the agent: %q", got)
	}
}
