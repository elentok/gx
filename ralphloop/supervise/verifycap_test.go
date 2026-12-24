package supervise

import (
	"errors"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/tickets"
)

const verifyCapTestZone = 130_000

func runVerifyCapWait(t *testing.T, ticketType string, agent agent.AgentKind, smartZone, polls int, occupancy func(prompts []string) int, tweak ...func(*fakes.BlipRunner)) fakes.VerifyCapFixture {
	t.Helper()
	r := fakes.BoundGiveUpRunner(func(wait int) bool { return wait <= polls })
	for _, f := range tweak {
		f(r)
	}
	return runCapWait(t, r, fixture.EpicScratchDir(t, "epic"), ticketType, agent, smartZone, occupancy)
}

// runSeededCapWait is a Claude wait at verifyCapTestZone whose run log seed may
// fill before it starts.
func runSeededCapWait(t *testing.T, ticketType string, polls int, occupancy func(prompts []string) int, seed func(scratchDir string), tweak ...func(*fakes.BlipRunner)) fakes.VerifyCapFixture {
	t.Helper()
	r := fakes.BoundGiveUpRunner(func(wait int) bool { return wait <= polls })
	for _, f := range tweak {
		f(r)
	}
	scratchDir := fixture.EpicScratchDir(t, "epic")
	if seed != nil {
		seed(scratchDir)
	}
	return runCapWait(t, r, scratchDir, ticketType, agent.AgentClaude, verifyCapTestZone, occupancy)
}

func runCapWait(t *testing.T, r *fakes.BlipRunner, scratchDir, ticketType string, agent agent.AgentKind, smartZone int, occupancy func(prompts []string) int, setup ...func(*deps.Deps)) fakes.VerifyCapFixture {
	t.Helper()
	read := func(string, string) (int, bool, error) { return occupancy(r.Prompts("iter-19")), true, nil }
	d := deps.Deps{
		Runner:           r,
		ReadOccupancy:    read,
		ReadCodexContext: read,
		Sleep:            func(time.Duration) {},
	}
	for _, f := range setup {
		f(&d)
	}
	p := boundGiveUpParams()
	p.Agent = agent
	p.SmartZone = smartZone
	p.TicketData = tickets.Ticket{Identifier: "19", Type: ticketType}
	p.ContextCap = new(ContextCapState)
	p.ScratchDir = scratchDir
	p.EpicName = "epic"
	err := WaitForFinish(d, p, "sess-19")
	return fakes.VerifyCapFixture{R: r, ScratchDir: scratchDir, Err: err}
}

func constOccupancy(n int) func([]string) int { return func([]string) int { return n } }

func TestWaitForFinish_VerifyCap_StopsVerify(t *testing.T) {
	t.Parallel()
	above := constOccupancy(verifyCapTestZone - VerifyCapMargin + 1)

	v := runVerifyCapWait(t, "verify", agent.AgentClaude, verifyCapTestZone, 2, above)
	if v.Err != nil {
		t.Fatal(v.Err)
	}
	if v.R.Interrupts != 1 {
		t.Errorf("verify interrupts = %d, want 1", v.R.Interrupts)
	}
	prompts := v.R.Prompts("iter-19")
	if len(prompts) != 1 || !strings.Contains(prompts[0], "cap-stop step") || !strings.Contains(prompts[0], agent.VerifySkill) {
		t.Fatalf("verify prompts = %q, want one finish-up prompt naming the %s cap-stop step", prompts, agent.VerifySkill)
	}
	assertAutomatedStop(t, prompts[0])
	for _, want := range []string{"--overrun", "2x", "expected_context_window"} {
		if !strings.Contains(prompts[0], want) {
			t.Errorf("verify prompt lacks %q: %q", want, prompts[0])
		}
	}
	if !strings.Contains(prompts[0], "110000 tokens") {
		t.Errorf("verify prompt %q lacks the limit", prompts[0])
	}
	if got := fakes.CapStopEvents(t, v.ScratchDir); got != 1 {
		t.Errorf("verify-cap-stopped events = %d, want 1", got)
	}
}

func TestWaitForFinish_VerifyCap_FiredStateSurvivesASecondWait(t *testing.T) {
	t.Parallel()
	r := fakes.BoundGiveUpRunner(func(wait int) bool { return wait == 1 || wait == 3 })
	read := func(string, string) (int, bool, error) { return verifyCapTestZone, true, nil }
	d := deps.Deps{Runner: r, ReadOccupancy: read, ReadCodexContext: read, Sleep: func(time.Duration) {}}
	p := boundGiveUpParams()
	p.SmartZone = verifyCapTestZone
	p.TicketData = tickets.Ticket{Identifier: "19", Type: "verify"}
	p.ScratchDir = fixture.EpicScratchDir(t, "epic")
	p.EpicName = "epic"
	p.ContextCap = new(ContextCapState)
	for i := range 2 {
		if err := WaitForFinish(d, p, "sess-19"); err != nil {
			t.Fatalf("wait %d: %v", i, err)
		}
	}
	if got := len(r.Prompts("iter-19")); got != 1 {
		t.Errorf("cap prompts across two waits = %d, want 1", got)
	}
}

func TestWaitForFinish_ForkGuard_FiredStateSurvivesASecondWait(t *testing.T) {
	t.Parallel()
	r := fakes.BoundGiveUpRunner(func(wait int) bool { return wait == 1 || wait == 3 })
	read := func(string, string) (int, bool, error) { return forkGuardTestAbove, true, nil }
	d := deps.Deps{Runner: r, ReadOccupancy: read, ReadCodexContext: read, Sleep: func(time.Duration) {}}
	p := boundGiveUpParams()
	p.SmartZone = verifyCapTestZone
	p.TicketData = tickets.Ticket{Identifier: "19", Type: "implement"}
	p.ScratchDir = fixture.EpicScratchDir(t, "epic")
	p.EpicName = "epic"
	p.ContextCap = new(ContextCapState)
	for i := range 2 {
		if err := WaitForFinish(d, p, "sess-19"); err != nil {
			t.Fatalf("wait %d: %v", i, err)
		}
	}
	if got := len(r.Prompts("iter-19")); got != 1 {
		t.Errorf("fork prompts across two waits = %d, want 1", got)
	}
}

func TestWaitForFinish_ContextCap_SkipsFinishedReport(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		ticketType string
		event      events.Type
	}{
		{"implement", events.ForkGuardFired},
		{"verify", events.VerifyCapStopped},
	} {
		t.Run(tc.ticketType, func(t *testing.T) {
			t.Parallel()
			r := fakes.BoundGiveUpRunner(func(wait int) bool { return wait == 1 || wait == 4 })
			// Above both the verify cap and the fork guard.
			read := func(string, string) (int, bool, error) { return forkGuardTestAbove, true, nil }
			d := deps.Deps{Runner: r, ReadOccupancy: read, ReadCodexContext: read, Sleep: func(time.Duration) {}}
			p := boundGiveUpParams()
			p.SmartZone = verifyCapTestZone
			p.TicketData = tickets.Ticket{Identifier: "19", Type: tc.ticketType}
			finished := "---\nid: \"19\"\nstatus: claimed\ntype: " + tc.ticketType + "\niteration_status: finished\n---\n# T\n"
			p.TicketPath = fixture.WriteTicket(t, finished)
			p.ScratchDir = fixture.EpicScratchDir(t, "epic")
			p.EpicName = "epic"
			p.ContextCap = new(ContextCapState)
			if err := WaitForFinish(d, p, "sess-19"); err != nil {
				t.Fatal(err)
			}
			if got := len(r.Prompts("iter-19")); r.Interrupts != 0 || got != 0 {
				t.Errorf("finished report: interrupts=%d prompts=%d, want none", r.Interrupts, got)
			}
			if got := countEvents(t, p.ScratchDir, tc.event); got != 0 {
				t.Errorf("%s events = %d, want 0", tc.event, got)
			}
			// The finish check cleared the report: the same session is still stoppable.
			cleared := strings.Replace(finished, "iteration_status: finished\n", "", 1)
			if err := os.WriteFile(p.TicketPath, []byte(cleared), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := WaitForFinish(d, p, "sess-19"); err != nil {
				t.Fatal(err)
			}
			if got := len(r.Prompts("iter-19")); r.Interrupts != 1 || got != 1 {
				t.Errorf("cleared report: interrupts=%d prompts=%d, want 1 and 1", r.Interrupts, got)
			}
		})
	}
}

func TestWaitForFinish_VerifyCap_ReadsFiredStateFromRunLog(t *testing.T) {
	t.Parallel()
	assertCapLookup(t, "verify", events.VerifyCapStopped)
}

func TestWaitForFinish_VerifyCap_FailedPromptSendLogsCapStopOnce(t *testing.T) {
	t.Parallel()
	got := runVerifyCapWait(t, "verify", agent.AgentClaude, verifyCapTestZone, 3, constOccupancy(verifyCapTestZone),
		func(r *fakes.BlipRunner) { r.PromptErr = errors.New("send failed") })
	if got.Err == nil || !strings.Contains(got.Err.Error(), "send failed") {
		t.Fatalf("WaitForFinish() = %v, want the send error", got.Err)
	}
	if n := fakes.CapStopEvents(t, got.ScratchDir); n != 1 {
		t.Errorf("verify-cap-stopped events = %d, want 1", n)
	}
	if n := countEvents(t, got.ScratchDir, events.SmartZoneRecoveryFailed); n != 0 {
		t.Errorf("smart-zone-recovery-failed events = %d, want 0", n)
	}
}

func TestWaitForFinish_VerifyCap_FollowsSmartZone(t *testing.T) {
	t.Parallel()
	const zone = 50_000
	got := runVerifyCapWait(t, "verify", agent.AgentClaude, zone, 1, constOccupancy(zone-VerifyCapMargin+1))
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	if got.R.Interrupts != 1 || len(got.R.Prompts("iter-19")) != 1 {
		t.Errorf("interrupts=%d prompts=%q, want the cap to sit at smart zone minus the margin", got.R.Interrupts, got.R.Prompts("iter-19"))
	}
}

func TestWaitForFinish_VerifyCap_AbsentAtSmallSmartZone(t *testing.T) {
	t.Parallel()
	// Occupancy is below the smart zone, so only a cap could act.
	got := runVerifyCapWait(t, "verify", agent.AgentClaude, VerifyCapMargin, 2, constOccupancy(VerifyCapMargin-1))
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	if got.R.Interrupts != 0 || len(got.R.Prompts("iter-19")) != 0 {
		t.Errorf("interrupts=%d prompts=%q, want no cap stop", got.R.Interrupts, got.R.Prompts("iter-19"))
	}

	// Past the smart zone, normal recovery still runs.
	got = runVerifyCapWait(t, "verify", agent.AgentClaude, VerifyCapMargin, 1, func(prompts []string) int {
		if slices.Contains(prompts, "/compact") {
			return 1
		}
		return VerifyCapMargin + 1
	})
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	if !slices.Contains(got.R.Prompts("iter-19"), "/compact") || fakes.CapStopEvents(t, got.ScratchDir) != 0 {
		t.Errorf("prompts = %q, want smart-zone recovery and no cap stop", got.R.Prompts("iter-19"))
	}
}

func TestWaitForFinish_VerifyCap_Codex(t *testing.T) {
	t.Parallel()
	got := runVerifyCapWait(t, "verify", agent.AgentCodex, verifyCapTestZone, 2, constOccupancy(verifyCapTestZone-VerifyCapMargin+1))
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	if got.R.Interrupts != 1 || len(got.R.Prompts("iter-19")) != 1 {
		t.Errorf("interrupts=%d prompts=%q, want one interrupt and one prompt", got.R.Interrupts, got.R.Prompts("iter-19"))
	}
}

func TestWaitForFinish_VerifyCap_FiresOncePerSession(t *testing.T) {
	t.Parallel()
	got := runVerifyCapWait(t, "verify", agent.AgentClaude, verifyCapTestZone, 4, constOccupancy(verifyCapTestZone-VerifyCapMargin+1))
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	prompts := got.R.Prompts("iter-19")
	if got.R.Interrupts != 1 || len(prompts) != 1 || slices.Contains(prompts, "/compact") {
		t.Errorf("interrupts=%d prompts=%q, want one interrupt, one prompt and no /compact", got.R.Interrupts, prompts)
	}
	if n := fakes.CapStopEvents(t, got.ScratchDir); n != 1 {
		t.Errorf("verify-cap-stopped events = %d, want 1", n)
	}
}

func TestWaitForFinish_VerifyCap_SmartZoneStillAppliesAfterwards(t *testing.T) {
	t.Parallel()
	got := runVerifyCapWait(t, "verify", agent.AgentClaude, verifyCapTestZone, 3, func(prompts []string) int {
		switch {
		case slices.Contains(prompts, "/compact"):
			return 10_000
		case len(prompts) == 0:
			return verifyCapTestZone - VerifyCapMargin + 1
		case len(prompts) == 1:
			return verifyCapTestZone + 1
		}
		return 10_000
	})
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	prompts := got.R.Prompts("iter-19")
	if len(prompts) < 3 || !strings.Contains(prompts[0], "cap-stop step") || prompts[1] != "/compact" || !strings.Contains(prompts[2], "gx-implement") {
		t.Errorf("prompts = %q, want cap finish-up, /compact, smart-zone finish-up", prompts)
	}
}

func TestVerifyCap_OptInOnly(t *testing.T) {
	t.Parallel()
	p := boundGiveUpParams()
	p.TicketData = tickets.Ticket{Identifier: "19", Type: "verify"}
	if NewContextCap(p, verifyCapTestZone) != nil {
		t.Error("a pane that did not opt in got a cap")
	}
	p.ContextCap = new(ContextCapState)
	if NewContextCap(p, verifyCapTestZone) == nil {
		t.Error("an opted-in verify pane got no cap")
	}
}
