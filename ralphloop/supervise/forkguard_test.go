package supervise

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/tickets"
)

const forkGuardTestAbove = verifyCapTestZone - ContextCapMargin + 1

func countEvents(t *testing.T, scratchDir string, eventType events.Type) int {
	t.Helper()
	evs, _, err := runlog.ReadEvents(scratchDir, "epic")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, ev := range evs {
		if ev.Type == string(eventType) {
			n++
		}
	}
	return n
}

func TestWaitForFinish_ForkGuard_InterruptsImplementOnceWithoutCompacting(t *testing.T) {
	t.Parallel()
	for _, ticketType := range []string{"implement", ""} {
		got := runVerifyCapWait(t, ticketType, agent.AgentClaude, verifyCapTestZone, 4, constOccupancy(forkGuardTestAbove))
		if got.Err != nil {
			t.Fatal(got.Err)
		}
		prompts := got.R.Prompts("iter-19")
		if got.R.Interrupts != 1 || len(prompts) != 1 {
			t.Fatalf("type %q: interrupts=%d prompts=%q, want one of each", ticketType, got.R.Interrupts, prompts)
		}
		for _, want := range []string{"110000 tokens", "Do not compact", "child tickets", "Forking when the ticket outgrows budget", "gx-implement", "finish"} {
			if !strings.Contains(prompts[0], want) {
				t.Errorf("type %q: prompt %q lacks %q", ticketType, prompts[0], want)
			}
		}
		if n := countEvents(t, got.ScratchDir, events.ForkGuardFired); n != 1 {
			t.Errorf("type %q: fork-guard-fired events = %d, want 1", ticketType, n)
		}
		if n := fakes.CapStopEvents(t, got.ScratchDir); n != 0 {
			t.Errorf("type %q: verify-cap-stopped events = %d, want 0", ticketType, n)
		}
	}
}

func TestWaitForFinish_ForkGuard_LeavesOtherSessionsAlone(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, ticketType string
		zone, occupancy  int
	}{
		{"at the limit", "implement", verifyCapTestZone, verifyCapTestZone - ContextCapMargin},
		{"code review", "code-review", verifyCapTestZone, forkGuardTestAbove},
		{"small smart zone", "implement", ContextCapMargin, ContextCapMargin - 1},
	} {
		got := runVerifyCapWait(t, tc.ticketType, agent.AgentClaude, tc.zone, 2, constOccupancy(tc.occupancy))
		if got.Err != nil {
			t.Fatalf("%s: %v", tc.name, got.Err)
		}
		if got.R.Interrupts != 0 || len(got.R.Prompts("iter-19")) != 0 {
			t.Errorf("%s: interrupts=%d prompts=%q, want neither", tc.name, got.R.Interrupts, got.R.Prompts("iter-19"))
		}
	}
}

func TestWaitForFinish_ForkGuard_SmartZoneStillCompactsAfterwards(t *testing.T) {
	t.Parallel()
	got := runVerifyCapWait(t, "implement", agent.AgentClaude, verifyCapTestZone, 3, func(prompts []string) int {
		switch {
		case slices.Contains(prompts, "/compact"):
			return 10_000
		case len(prompts) == 0:
			return forkGuardTestAbove
		}
		return verifyCapTestZone + 1
	})
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	prompts := got.R.Prompts("iter-19")
	if len(prompts) < 3 || !strings.Contains(prompts[0], "child tickets") || prompts[1] != "/compact" {
		t.Errorf("prompts = %q, want fork prompt then /compact and its finish-up", prompts)
	}
}

func TestWaitForFinish_ForkGuard_SentInterruptPromptsOnceIdle(t *testing.T) {
	t.Parallel()
	var busyPrompts []int
	// Past the smart zone too, so recovery would send a second key if it ran
	// while the cap prompt is owed.
	got := runVerifyCapWait(t, "implement", agent.AgentClaude, verifyCapTestZone, 0, constOccupancy(verifyCapTestZone+1),
		func(r *fakes.BlipRunner) {
			r.InterruptErr = agentrunner.ErrInterruptSent
			r.TimeoutIf = func(n int) bool {
				if n > 3 {
					return false
				}
				busyPrompts = append(busyPrompts, len(r.Prompts("iter-19")))
				return true
			}
		})
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	if got.R.Interrupts != 1 {
		t.Errorf("interrupts = %d, want the sent key never resent", got.R.Interrupts)
	}
	if !slices.Equal(busyPrompts, []int{0, 0, 0}) {
		t.Errorf("prompts seen at each busy poll = %v, want none", busyPrompts)
	}
	if prompts := got.R.Prompts("iter-19"); len(prompts) != 1 || !strings.Contains(prompts[0], "child tickets") {
		t.Errorf("prompts = %q, want the fork prompt once idle", prompts)
	}
	if n := countEvents(t, got.ScratchDir, events.InterruptPending); n != 1 {
		t.Errorf("interrupt-pending events = %d, want 1", n)
	}
}

func TestWaitForFinish_ForkGuard_CodexExhaustionWaitsForOwedPrompt(t *testing.T) {
	t.Parallel()
	got := runVerifyCapWait(t, "implement", agent.AgentCodex, verifyCapTestZone, 0, constOccupancy(forkGuardTestAbove),
		func(r *fakes.BlipRunner) {
			r.InterruptErr = agentrunner.ErrInterruptSent
			r.TimeoutIf = func(n int) bool {
				if n == 2 {
					r.ContextExhausted = "context_length_exceeded"
				}
				return n <= 2
			}
		})
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	if prompts := got.R.Prompts("iter-19"); got.R.Interrupts != 1 || len(prompts) != 1 {
		t.Errorf("interrupts=%d prompts=%q, want one of each", got.R.Interrupts, prompts)
	}
}

func TestWaitForFinish_ForkGuard_FailedSendIsRetriedOnIdlePolls(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		interruptErr error
		sendErr      error
	}{
		{"not delivered", nil, agentrunner.ErrNotDelivered},
		{"busy polls do not count", agentrunner.ErrInterruptSent, agentrunner.ErrNotReady},
	} {
		got := runVerifyCapWait(t, "implement", agent.AgentClaude, verifyCapTestZone, 5, constOccupancy(forkGuardTestAbove),
			func(r *fakes.BlipRunner) {
				r.InterruptErr = tc.interruptErr
				r.FailNextPrompts("iter-19", maxCapPromptSends-1, tc.sendErr)
			})
		if got.Err != nil {
			t.Fatalf("%s: %v", tc.name, got.Err)
		}
		if prompts := got.R.Prompts("iter-19"); got.R.Interrupts != 1 || len(prompts) != 1 {
			t.Errorf("%s: interrupts=%d prompts=%q, want one of each", tc.name, got.R.Interrupts, prompts)
		}
	}
}

func TestWaitForFinish_ForkGuard_UndeliverablePromptEndsTheWait(t *testing.T) {
	t.Parallel()
	for _, sendErr := range []error{agentrunner.ErrNotDelivered, errors.New("send failed")} {
		got := runVerifyCapWait(t, "implement", agent.AgentClaude, verifyCapTestZone, 1, constOccupancy(forkGuardTestAbove),
			func(r *fakes.BlipRunner) { r.PromptErr = sendErr })
		if !errors.Is(got.Err, sendErr) {
			t.Errorf("WaitForFinish() = %v, want %v", got.Err, sendErr)
		}
		if got.R.Interrupts != 1 {
			t.Errorf("%v: interrupts = %d, want 1", sendErr, got.R.Interrupts)
		}
	}
}

func TestWaitForFinish_SentInterruptWaitsForIdleThenCompacts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		setup func(r *fakes.BlipRunner)
	}{
		{"smart zone", func(*fakes.BlipRunner) {}},
		{"codex exhaustion", func(r *fakes.BlipRunner) { r.ContextExhausted = "context_length_exceeded" }},
	} {
		var busyPrompts []int
		got := runVerifyCapWait(t, "code-review", agent.AgentCodex, verifyCapTestZone, 0, constOccupancy(verifyCapTestZone+1),
			func(r *fakes.BlipRunner) {
				r.InterruptErr = agentrunner.ErrInterruptSent
				// Every Wait counts: the one for idle stops on the finish states too.
				r.TimeoutIf = func(n int) bool {
					if n > 3 {
						return false
					}
					busyPrompts = append(busyPrompts, len(r.Prompts("iter-19")))
					return true
				}
				tc.setup(r)
			})
		if got.Err != nil {
			t.Fatalf("%s: %v", tc.name, got.Err)
		}
		if got.R.Interrupts != 1 {
			t.Errorf("%s: interrupts = %d, want 1", tc.name, got.R.Interrupts)
		}
		if !slices.Equal(busyPrompts, []int{0, 0, 0}) {
			t.Errorf("%s: prompts seen at each busy poll = %v, want none", tc.name, busyPrompts)
		}
		if prompts := got.R.Prompts("iter-19"); len(prompts) != 2 || prompts[0] != "/compact" {
			t.Errorf("%s: prompts = %q, want /compact then finish-up", tc.name, prompts)
		}
		if n := countEvents(t, got.ScratchDir, events.InterruptPending); n != 1 {
			t.Errorf("%s: interrupt-pending events = %d, want 1", tc.name, n)
		}
	}
}

func TestInterruptOrRetry_SentKeyWaitIsBoundedByFinishTimeout(t *testing.T) {
	t.Parallel()
	r := &fakes.BlipRunner{
		Runner:       fakes.IdlePromptRunner("iter-19", "sess-19"),
		InterruptErr: agentrunner.ErrInterruptSent,
		TimeoutIf:    func(int) bool { return true },
	}
	p := boundGiveUpParams()
	p.FinishTimeoutMs = 3 * SmartZonePollMs
	_, err := interruptOrRetry(deps.Deps{Runner: r}, p, "sess-19", "smart-zone breach")
	if !errors.Is(err, agentrunner.ErrTimeout) || r.Waits != 3 {
		t.Errorf("err=%v waits=%d, want a timeout after 3 polls", err, r.Waits)
	}
}

func TestContextCap_ImplementOptInOnly(t *testing.T) {
	t.Parallel()
	p := boundGiveUpParams()
	p.TicketData = tickets.Ticket{Identifier: "19", Type: "implement"}
	if NewContextCap(p, verifyCapTestZone) != nil {
		t.Error("a pane that did not opt in got a cap")
	}
	p.ContextCap = new(ContextCapState)
	if NewContextCap(p, verifyCapTestZone) == nil {
		t.Error("an opted-in implement pane got no cap")
	}
}
