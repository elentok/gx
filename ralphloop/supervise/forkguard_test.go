package supervise

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/agent"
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

func TestWaitForFinish_ForkGuard_FailedSendIsLoggedNotRetried(t *testing.T) {
	t.Parallel()
	got := runVerifyCapWait(t, "implement", agent.AgentClaude, verifyCapTestZone, 3, constOccupancy(forkGuardTestAbove),
		func(r *fakes.BlipRunner) { r.PromptErr = errors.New("send failed") })
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	if got.R.Interrupts != 1 {
		t.Errorf("interrupts = %d, want 1", got.R.Interrupts)
	}
	if n := countEvents(t, got.ScratchDir, events.ForkGuardFired); n != 2 {
		t.Errorf("fork-guard-fired events = %d, want the stop plus the failed send", n)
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
