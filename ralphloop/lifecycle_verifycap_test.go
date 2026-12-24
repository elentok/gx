package ralphloop

import (
	"errors"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/supervise"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/tickets"
)

const armedPoll, normalPoll = supervise.ContextCapPollMs * time.Millisecond, supervise.SmartZonePollMs * time.Millisecond

// serverCap wires a wait on r with the occupancy reader fixed at occupancy.
func serverCap(t *testing.T, r *fakes.BlipRunner, ticketType string, agent agent.AgentKind, occupancy int) (deps.Deps, OneIteration) {
	t.Helper()
	// The server's wait does not stop on blocked here, so every Wait is a poll.
	r.FinishPollsOnly = false
	read := func(string, string) (int, bool, error) { return occupancy, true, nil }
	d := deps.Deps{Runner: r, ReadOccupancy: read, ReadCodexContext: read, Sleep: func(time.Duration) {}}
	return d, OneIteration{
		Agent: agent, Epic: "epic", ScratchDir: fixture.EpicScratchDir(t, "epic"),
		Ticket: tickets.Ticket{Identifier: "19", Type: ticketType},
	}
}

func waitCap(d deps.Deps, one OneIteration) error {
	return WaitIterationFinished(d, one, IterationWorktree{Label: "iter-19", Path: "/repo/iter-19"}, agentrunner.Session{Label: "iter-19", ID: "pane-1"})
}

// serverVerifyCapWait waits on a pane whose first polls time out.
func serverVerifyCapWait(t *testing.T, ticketType string, agent agent.AgentKind, polls, occupancy int, tweak ...func(*fakes.BlipRunner)) fakes.VerifyCapFixture {
	t.Helper()
	r := fakes.BoundGiveUpRunner(func(wait int) bool { return wait <= polls })
	for _, f := range tweak {
		f(r)
	}
	d, one := serverCap(t, r, ticketType, agent, occupancy)
	err := waitCap(d, one)
	return fakes.VerifyCapFixture{R: r, ScratchDir: one.ScratchDir, Err: err}
}

func TestWaitIterationFinished_ForkGuard_OncePerRunAcrossWaits(t *testing.T) {
	t.Parallel()
	r := fakes.BoundGiveUpRunner(func(wait int) bool { return wait == 1 || wait == 3 })
	d, one := serverCap(t, r, "implement", agent.AgentClaude, agent.DefaultSmartZone-supervise.ForkGuardMargin+1)
	one.ContextCap = new(supervise.ContextCapState)
	for i := range 2 {
		if err := waitCap(d, one); err != nil {
			t.Fatalf("wait %d: %v", i, err)
		}
	}
	if r.Interrupts != 1 || len(r.Prompts("iter-19")) != 1 {
		t.Errorf("interrupts=%d prompts=%q across two waits, want one of each", r.Interrupts, r.Prompts("iter-19"))
	}
}

func TestWaitIterationFinished_ForkGuard_LeavesImplementAtTheVerifyLimit(t *testing.T) {
	t.Parallel()
	got := serverVerifyCapWait(t, "implement", agent.AgentClaude, 2, agent.DefaultSmartZone-supervise.VerifyCapMargin+1)
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	if got.R.Interrupts != 0 || len(got.R.Prompts("iter-19")) != 0 {
		t.Errorf("interrupts=%d prompts=%q, want neither", got.R.Interrupts, got.R.Prompts("iter-19"))
	}
}

func TestWaitIterationFinished_VerifyCap_StopsVerifyOnce(t *testing.T) {
	t.Parallel()
	above := agent.DefaultSmartZone - supervise.VerifyCapMargin + 1

	v := serverVerifyCapWait(t, "verify", agent.AgentClaude, 3, above)
	if v.Err != nil {
		t.Fatal(v.Err)
	}
	v.R.WantPolls(t, armedPoll, normalPoll)
	prompts := v.R.Prompts("iter-19")
	if v.R.Interrupts != 1 || len(prompts) != 1 || !strings.Contains(prompts[0], "cap-stop step") || slices.Contains(prompts, "/compact") {
		t.Errorf("interrupts=%d prompts=%q, want one interrupt and one finish-up prompt", v.R.Interrupts, prompts)
	}
	if n := fakes.CapStopEvents(t, v.ScratchDir); n != 1 {
		t.Errorf("verify-cap-stopped events = %d, want 1", n)
	}
}

func TestWaitIterationFinished_VerifyCap_SentInterruptPromptsBeforeReturning(t *testing.T) {
	t.Parallel()
	above := agent.DefaultSmartZone - supervise.VerifyCapMargin + 1
	got := serverVerifyCapWait(t, "verify", agent.AgentClaude, 1, above,
		func(r *fakes.BlipRunner) { r.InterruptErr = agentrunner.ErrInterruptSent })
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	if prompts := got.R.Prompts("iter-19"); got.R.Interrupts != 1 || len(prompts) != 1 {
		t.Errorf("interrupts=%d prompts=%q, want one of each", got.R.Interrupts, prompts)
	}
}

func TestWaitIterationFinished_VerifyCap_UndeliverablePromptEndsTheWait(t *testing.T) {
	t.Parallel()
	above := agent.DefaultSmartZone - supervise.VerifyCapMargin + 1
	got := serverVerifyCapWait(t, "verify", agent.AgentClaude, 1, above,
		func(r *fakes.BlipRunner) { r.PromptErr = agentrunner.ErrNotDelivered })
	if !errors.Is(got.Err, agentrunner.ErrNotDelivered) {
		t.Errorf("WaitIterationFinished() = %v, want ErrNotDelivered", got.Err)
	}
}

func TestWaitIterationFinished_VerifyCap_BelowCapAndCodex(t *testing.T) {
	t.Parallel()
	below := serverVerifyCapWait(t, "verify", agent.AgentClaude, 2, agent.DefaultSmartZone-supervise.VerifyCapMargin)
	if below.Err != nil {
		t.Fatal(below.Err)
	}
	below.R.WantPolls(t, armedPoll, armedPoll)
	if below.R.Interrupts != 0 || len(below.R.Prompts("iter-19")) != 0 {
		t.Errorf("below the cap: interrupts=%d prompts=%q, want neither", below.R.Interrupts, below.R.Prompts("iter-19"))
	}
	uncapped := serverVerifyCapWait(t, "code-review", agent.AgentClaude, 2, agent.DefaultSmartZone)
	uncapped.R.WantPolls(t, normalPoll, normalPoll)

	codex := serverVerifyCapWait(t, "verify", agent.AgentCodex, 2, agent.DefaultSmartZone-supervise.VerifyCapMargin+1)
	if codex.Err != nil {
		t.Fatal(codex.Err)
	}
	if codex.R.Interrupts != 1 || len(codex.R.Prompts("iter-19")) != 1 {
		t.Errorf("codex interrupts=%d prompts=%q, want one interrupt and one prompt", codex.R.Interrupts, codex.R.Prompts("iter-19"))
	}
}

func TestWaitIterationFinished_VerifyCap_FollowsOneIterationSmartZone(t *testing.T) {
	t.Parallel()
	r := fakes.BoundGiveUpRunner(func(wait int) bool { return wait <= 3 })
	d, one := serverCap(t, r, "verify", agent.AgentClaude, agent.DefaultSmartZone)
	one.SmartZone = agent.DefaultSmartZone + 40_000
	if err := waitCap(d, one); err != nil {
		t.Fatal(err)
	}
	if r.Interrupts != 0 {
		t.Errorf("interrupts = %d, want 0: occupancy is under the raised cap", r.Interrupts)
	}
}
