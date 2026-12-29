package supervise

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/transcript"
)

const forkGuardTestAbove = verifyCapTestZone - ForkGuardMargin + 1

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

// assertAutomatedStop checks that a prompt sent after an interrupt cannot be
// read as coming from a person.
func assertAutomatedStop(t *testing.T, prompt string) {
	t.Helper()
	for _, want := range []string{"automated message from gx", "no person sent it", "\"user rejected\"", "\"interrupted by user\"", "from this stop", "Continue with",
		"may have taken effect", "reads as rejected", "check its result", "run it again",
		"rejected edit or write may already be applied", "`git status`", "`git diff`"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt %q lacks %q", prompt, want)
		}
	}
	if strings.Contains(prompt, "I stopped you") {
		t.Errorf("prompt %q speaks as a person", prompt)
	}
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
		for _, want := range []string{"120000 tokens", "Do not compact", "child tickets", "Forking when the ticket outgrows budget", "gx-implement", "finish", "`gx check` is still allowed and required", "run it again", "only finishing steps", "10K of work or less", "in this session", "restore any temporary break", "too big to finish", "revert", "as a patch", "only when the ticket has no commit of its own and `git status` is clean", "--overrun", "2x", "expected_context_window", "subagent", "cannot be resumed", "fresh subagent", "child ticket", "none of its inherited mock states", "mock-review --note"} {
			if !strings.Contains(prompts[0], want) {
				t.Errorf("type %q: prompt %q lacks %q", ticketType, prompts[0], want)
			}
		}
		assertAutomatedStop(t, prompts[0])
		if n := countEvents(t, got.ScratchDir, events.ForkGuardFired); n != 1 {
			t.Errorf("type %q: fork-guard-fired events = %d, want 1", ticketType, n)
		}
		if n := fakes.CapStopEvents(t, got.ScratchDir); n != 0 {
			t.Errorf("type %q: verify-cap-stopped events = %d, want 0", ticketType, n)
		}
	}
}

// seedEvents appends cap events of ticket 19 to the wait's run log before it starts.
func seedEvents(t *testing.T, scratchDir, sessionID string, evs ...runlog.Event) {
	t.Helper()
	for _, ev := range evs {
		ev.Ticket, ev.AgentSession = "19", sessionID
		if err := runlog.AppendEvent(scratchDir, "epic", ev); err != nil {
			t.Fatal(err)
		}
	}
}

// assertCapLookup runs a wait over the limit on a fresh ContextCapState, as a
// resume does, against a run log seeded with earlier events of the ticket.
func assertCapLookup(t *testing.T, ticketType string, capEvent events.Type) {
	t.Helper()
	fired := runlog.Event{Type: string(capEvent)}
	owed := runlog.Event{Type: string(capEvent), PromptOwed: true}
	delivered := runlog.Event{Type: string(events.CapPromptDelivered)}
	for _, tc := range []struct {
		name, session string
		seed          []runlog.Event
		want          int
	}{
		{"same session", "sess-19", []runlog.Event{fired}, 0},
		{"same session, prompt delivered", "sess-19", []runlog.Event{owed, delivered}, 0},
		{"same session, prompt never delivered", "sess-19", []runlog.Event{owed}, 1},
		{"another session", "sess-old", []runlog.Event{fired}, 1},
	} {
		got := runSeededCapWait(t, ticketType, 3, constOccupancy(forkGuardTestAbove),
			func(scratchDir string) { seedEvents(t, scratchDir, tc.session, tc.seed...) })
		if got.Err != nil {
			t.Fatalf("%s: %v", tc.name, got.Err)
		}
		if prompts := got.R.Prompts("iter-19"); got.R.Interrupts != tc.want || len(prompts) != tc.want {
			t.Errorf("%s: interrupts=%d prompts=%q, want %d of each", tc.name, got.R.Interrupts, prompts, tc.want)
		}
	}
}

func TestWaitForFinish_ForkGuard_ReadsFiredStateFromRunLog(t *testing.T) {
	t.Parallel()
	assertCapLookup(t, "implement", events.ForkGuardFired)
}

// A held resume that started fresh is another session in the same iteration.
func TestWaitForFinish_ForkGuard_FiresAgainForAFreshSession(t *testing.T) {
	t.Parallel()
	read := func(string, string) (int, bool, error) { return forkGuardTestAbove, true, nil }
	p := boundGiveUpParams()
	p.SmartZone = verifyCapTestZone
	p.TicketData = tickets.Ticket{Identifier: "19", Type: "implement"}
	p.ScratchDir = fixture.EpicScratchDir(t, "epic")
	p.EpicName = "epic"
	p.ContextCap = new(ContextCapState)
	for _, session := range []string{"sess-19", "sess-fresh"} {
		r := fakes.BoundGiveUpRunner(func(wait int) bool { return wait == 1 })
		d := deps.Deps{Runner: r, ReadOccupancy: read, Sleep: func(time.Duration) {}}
		if err := WaitForFinish(d, p, session); err != nil {
			t.Fatalf("%s: %v", session, err)
		}
		if got := len(r.Prompts("iter-19")); got != 1 {
			t.Errorf("%s: fork prompts = %d, want 1", session, got)
		}
	}
}

// The prompt names a limit the fresh agent never passed.
func TestContextCap_OwedPromptIsNotSentToAFreshSession(t *testing.T) {
	t.Parallel()
	r := fakes.BoundGiveUpRunner(func(int) bool { return false })
	p := boundGiveUpParams()
	p.TicketData = tickets.Ticket{Identifier: "19", Type: "implement"}
	p.ContextCap = &ContextCapState{Fired: true, owed: true, session: "sess-19"}
	held, err := NewContextCap(p, verifyCapTestZone).Deliver(deps.Deps{Runner: r}, p, "sess-fresh")
	if err != nil {
		t.Fatal(err)
	}
	if prompts := r.Prompts("iter-19"); held || len(prompts) != 0 {
		t.Errorf("held = %v, prompts = %q, want neither", held, prompts)
	}
}

func TestContextCap_OwedPromptIsDroppedAfterAFinishedReport(t *testing.T) {
	t.Parallel()
	r := fakes.BoundGiveUpRunner(func(int) bool { return false })
	p := boundGiveUpParams()
	p.TicketData = tickets.Ticket{Identifier: "19", Type: "implement"}
	p.TicketPath = fixture.WriteTicket(t, "---\nid: \"19\"\nstatus: claimed\ntype: implement\niteration_status: finished\n---\n# T\n")
	p.ContextCap = &ContextCapState{Fired: true, owed: true, session: "sess-19"}
	held, err := NewContextCap(p, verifyCapTestZone).Deliver(deps.Deps{Runner: r}, p, "sess-19")
	if err != nil {
		t.Fatal(err)
	}
	if prompts := r.Prompts("iter-19"); held || len(prompts) != 0 {
		t.Errorf("held = %v, prompts = %q, want neither", held, prompts)
	}
}

// A resumed wait must find the stop that this code logged itself.
func TestWaitForFinish_ForkGuard_ResumeAfterRealStop(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		promptErr error
		want      int
	}{
		{"delivered", nil, 0},
		{"never delivered", agentrunner.ErrNotDelivered, 1},
	} {
		first := runSeededCapWait(t, "implement", 3, constOccupancy(forkGuardTestAbove), nil,
			func(r *fakes.BlipRunner) { r.PromptErr = tc.promptErr })
		if (first.Err != nil) != (tc.promptErr != nil) || first.R.Interrupts != 1 {
			t.Fatalf("%s: first wait err=%v interrupts=%d", tc.name, first.Err, first.R.Interrupts)
		}
		second := runSeededCapWait(t, "implement", 3, constOccupancy(forkGuardTestAbove),
			func(scratchDir string) {
				evs, _, err := runlog.ReadEvents(first.ScratchDir, "epic")
				if err != nil {
					t.Fatal(err)
				}
				for _, ev := range evs {
					if err := runlog.AppendEvent(scratchDir, "epic", ev); err != nil {
						t.Fatal(err)
					}
				}
			})
		if second.Err != nil {
			t.Fatalf("%s: %v", tc.name, second.Err)
		}
		if second.R.Interrupts != tc.want {
			t.Errorf("%s: resumed interrupts = %d, want %d", tc.name, second.R.Interrupts, tc.want)
		}
	}
}

func TestWaitForFinish_ForkGuard_LeavesOtherSessionsAlone(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, ticketType string
		zone, occupancy  int
	}{
		{"at the limit", "implement", verifyCapTestZone, verifyCapTestZone - ForkGuardMargin},
		{"past the verify limit", "implement", verifyCapTestZone, verifyCapTestZone - VerifyCapMargin + 1},
		{"code review", "code-review", verifyCapTestZone, forkGuardTestAbove},
		{"small smart zone", "implement", ForkGuardMargin, ForkGuardMargin - 1},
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

// A smart zone too small for a verify cap still has room for the fork guard.
func TestWaitForFinish_ForkGuard_CapsASmartZoneWithNoVerifyCap(t *testing.T) {
	t.Parallel()
	got := runVerifyCapWait(t, "implement", agent.AgentClaude, VerifyCapMargin, 2, constOccupancy(VerifyCapMargin-ForkGuardMargin+1))
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	if got.R.Interrupts != 1 || len(got.R.Prompts("iter-19")) != 1 {
		t.Errorf("interrupts=%d prompts=%q, want one of each", got.R.Interrupts, got.R.Prompts("iter-19"))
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
	if n := countEvents(t, got.ScratchDir, events.CapPromptDelivered); n != 1 {
		t.Errorf("cap-prompt-delivered events = %d, want 1", n)
	}
}

// backgroundTaskWhile reports one background task, outstanding while live() and
// resolved afterwards.
func backgroundTaskWhile(live func() bool) func(*deps.Deps) {
	return func(d *deps.Deps) {
		d.ReadBackgroundTasks = func(string, string) (transcript.BackgroundTaskReading, error) {
			status := transcript.BackgroundTaskResolved
			if live() {
				status = transcript.BackgroundTaskOutstandingFresh
			}
			return transcript.BackgroundTaskReading{Markers: []transcript.BackgroundTaskMarker{{TaskID: "bg-1", Status: status}}}, nil
		}
	}
}

func TestWaitForFinish_ForkGuard_DefersWhileBackgroundTaskLive(t *testing.T) {
	t.Parallel()
	const livePolls = 3
	var interruptsAtPoll []int
	r := fakes.BoundGiveUpRunner(nil)
	r.TimeoutIf = func(n int) bool {
		interruptsAtPoll = append(interruptsAtPoll, r.Interrupts)
		return n <= livePolls+1
	}
	live := func() bool { return r.FinishPolls <= livePolls }
	// Past the smart zone while the task runs, so recovery would interrupt if it
	// ran during the deferral.
	occupancy := func([]string) int {
		if live() {
			return verifyCapTestZone + 1
		}
		return forkGuardTestAbove
	}
	got := runCapWait(t, r, fixture.EpicScratchDir(t, "epic"), "implement", agent.AgentClaude, verifyCapTestZone, occupancy,
		backgroundTaskWhile(live))
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	// The last two are the idle poll and its confirmation, after the one tick
	// that found no task.
	if want := []int{0, 0, 0, 0, 1, 1}; !slices.Equal(interruptsAtPoll, want) {
		t.Errorf("interrupts before each poll = %v, want %v", interruptsAtPoll, want)
	}
	if prompts := r.Prompts("iter-19"); r.Interrupts != 1 || len(prompts) != 1 || !strings.Contains(prompts[0], "child tickets") {
		t.Errorf("interrupts=%d prompts=%q, want one interrupt and the fork prompt", r.Interrupts, prompts)
	}
}

// claude reads as busy while only a sub-agent runs, so an ended turn is what
// shows that the agent waits on the task.
func TestWaitForFinish_ForkGuard_DefersForABusyAgentWhoseTurnEnded(t *testing.T) {
	t.Parallel()
	const livePolls = 3
	var interruptsAtPoll []int
	r := fakes.BoundGiveUpRunner(nil)
	r.TimeoutIf = func(n int) bool {
		interruptsAtPoll = append(interruptsAtPoll, r.Interrupts)
		return n <= livePolls+1
	}
	r.StatusFn = func() agentrunner.Status {
		return agentrunner.Status{State: agentrunner.StateWorking}
	}
	live := func() bool { return r.FinishPolls <= livePolls }
	turnEnded := func(d *deps.Deps) {
		d.ReadTurnEnded = func(string, string) (bool, error) { return true, nil }
	}
	got := runCapWait(t, r, fixture.EpicScratchDir(t, "epic"), "implement", agent.AgentClaude, verifyCapTestZone,
		constOccupancy(forkGuardTestAbove), backgroundTaskWhile(live), turnEnded)
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	if len(interruptsAtPoll) <= livePolls || slices.Max(interruptsAtPoll[:livePolls]) != 0 {
		t.Errorf("interrupts before each poll = %v, want none while the task runs", interruptsAtPoll)
	}
	if n := countEvents(t, got.ScratchDir, events.CapDeferred); n != 1 {
		t.Errorf("cap-deferred events = %d, want 1", n)
	}
}

func TestWaitForFinish_ForkGuard_StopsWorkingAgentWithLiveBackgroundTask(t *testing.T) {
	t.Parallel()
	const livePolls = 4
	var interruptsAtPoll []int
	r := fakes.BoundGiveUpRunner(nil)
	r.TimeoutIf = func(n int) bool {
		interruptsAtPoll = append(interruptsAtPoll, r.Interrupts)
		return n <= livePolls
	}
	live := func() bool { return r.FinishPolls <= livePolls }
	r.StatusFn = func() agentrunner.Status {
		return agentrunner.Status{State: agentrunner.StateWorking}
	}
	got := runCapWait(t, r, fixture.EpicScratchDir(t, "epic"), "implement", agent.AgentClaude, verifyCapTestZone,
		constOccupancy(forkGuardTestAbove), backgroundTaskWhile(live))
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	// The task is live through poll 4; the stop must come at the first tick.
	if len(interruptsAtPoll) < 3 || interruptsAtPoll[0] != 0 || interruptsAtPoll[1] != 1 {
		t.Errorf("interrupts before each poll = %v, want the first at poll 1's tick", interruptsAtPoll)
	}
	if prompts := r.Prompts("iter-19"); r.Interrupts != 1 || len(prompts) != 1 || !strings.Contains(prompts[0], "child tickets") {
		t.Errorf("interrupts=%d prompts=%q, want one interrupt and the fork prompt", r.Interrupts, prompts)
	}
	if n := countEvents(t, got.ScratchDir, events.CapDeferred); n != 0 {
		t.Errorf("cap-deferred events = %d, want none for a working agent", n)
	}
}

func TestWaitForFinish_ForkGuard_DefersAndLogsOncePerTask(t *testing.T) {
	t.Parallel()
	const livePolls = 4
	for _, tc := range []struct {
		name   string
		status agentrunner.Status
	}{
		{"idle", agentrunner.Status{State: agentrunner.StateIdle, Background: true}},
		{"codex-shaped working with Background", agentrunner.Status{State: agentrunner.StateWorking, Background: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := fakes.BoundGiveUpRunner(func(n int) bool { return n <= livePolls })
			r.StatusFn = func() agentrunner.Status { return tc.status }
			taskID := func() string {
				if r.FinishPolls <= 2 {
					return "bg-1"
				}
				return "bg-2"
			}
			setup := func(d *deps.Deps) {
				d.ReadBackgroundTasks = func(string, string) (transcript.BackgroundTaskReading, error) {
					status := transcript.BackgroundTaskResolved
					if r.FinishPolls <= livePolls {
						status = transcript.BackgroundTaskOutstandingFresh
					}
					return transcript.BackgroundTaskReading{Markers: []transcript.BackgroundTaskMarker{{TaskID: taskID(), Status: status}}}, nil
				}
			}
			got := runCapWait(t, r, fixture.EpicScratchDir(t, "epic"), "implement", agent.AgentClaude, verifyCapTestZone,
				constOccupancy(forkGuardTestAbove), setup)
			if got.Err != nil {
				t.Fatal(got.Err)
			}
			evs, _, err := runlog.ReadEvents(got.ScratchDir, "epic")
			if err != nil {
				t.Fatal(err)
			}
			var tasks []string
			for _, ev := range evs {
				if ev.Type == string(events.CapDeferred) {
					tasks = append(tasks, ev.TaskID)
					if !strings.Contains(ev.Reason, "fork guard") {
						t.Errorf("reason = %q, want occupancy and the cap name", ev.Reason)
					}
				}
			}
			if want := []string{"bg-1", "bg-2"}; !slices.Equal(tasks, want) {
				t.Errorf("cap-deferred tasks = %q, want one event per task %q", tasks, want)
			}
		})
	}
}

func TestWaitForFinish_ForkGuard_PausesWhenTaskOutlastsHoldCap(t *testing.T) {
	t.Setenv(BackgroundTaskHoldCapEnv, "1m")
	for _, tc := range []struct {
		name string
		// secondFrom is the first poll that sees bg-2 in place of bg-1.
		secondFrom, wantPolls int
		wantTask              string
	}{
		// Deferred from the first poll, so the third one is a full minute later.
		{"one task", 100, 3, "bg-1"},
		// bg-1 ends with no poll seeing no task, and bg-2 gets its own minute.
		{"a later task starts its own deferral", 2, 4, "bg-2"},
	} {
		r := fakes.BoundGiveUpRunner(func(n int) bool { return n <= 5 })
		start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		got := runCapWait(t, r, fixture.EpicScratchDir(t, "epic"), "implement", agent.AgentClaude, verifyCapTestZone,
			constOccupancy(verifyCapTestZone+1),
			func(d *deps.Deps) {
				d.Now = func() time.Time { return start.Add(time.Duration(r.FinishPolls) * 30 * time.Second) }
				d.ReadBackgroundTasks = func(string, string) (transcript.BackgroundTaskReading, error) {
					id := "bg-1"
					if r.FinishPolls >= tc.secondFrom {
						id = "bg-2"
					}
					return transcript.BackgroundTaskReading{Markers: []transcript.BackgroundTaskMarker{{TaskID: id, Status: transcript.BackgroundTaskOutstandingFresh}}}, nil
				}
			})
		var paused *BlockedPausedError
		if !errors.As(got.Err, &paused) || !strings.Contains(paused.Reason, "background task "+tc.wantTask) {
			t.Fatalf("%s: WaitForFinish() = %v, want a pause naming %s", tc.name, got.Err, tc.wantTask)
		}
		if r.FinishPolls != tc.wantPolls || r.Interrupts != 0 || len(r.Prompts("iter-19")) != 0 {
			t.Errorf("%s: polls=%d interrupts=%d prompts=%q, want a pause at poll %d and no stop", tc.name, r.FinishPolls, r.Interrupts, r.Prompts("iter-19"), tc.wantPolls)
		}
		evs, _, err := runlog.ReadEvents(got.ScratchDir, "epic")
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(evs, func(ev runlog.Event) bool {
			return ev.Type == string(events.Paused) && ev.Kind == string(events.BackgroundTaskGate)
		}) {
			t.Errorf("%s: events = %+v, want a background-task-gate pause", tc.name, evs)
		}
	}
}

func TestWaitForFinish_ForkGuard_PauseInAWokenTurnReleasesEveryHeldTask(t *testing.T) {
	t.Parallel()
	reads := 0
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	got := runCapWait(t, fakes.BoundGiveUpRunner(nil), fixture.EpicScratchDir(t, "epic"), "implement", agent.AgentClaude, verifyCapTestZone,
		constOccupancy(forkGuardTestAbove),
		func(d *deps.Deps) {
			// Each read is a whole cap later, so the second woken tick pauses.
			d.Now = func() time.Time { return start.Add(time.Duration(reads) * BackgroundTaskHoldCap) }
			d.ReadBackgroundTasks = func(string, string) (transcript.BackgroundTaskReading, error) {
				reads++
				return transcript.BackgroundTaskReading{AwaitingTurnEnd: true, Markers: []transcript.BackgroundTaskMarker{
					{TaskID: "bg-1", Status: transcript.BackgroundTaskOutstandingFresh},
					{TaskID: "bg-2", Status: transcript.BackgroundTaskOutstandingFresh},
				}}, nil
			}
		})
	var paused *BlockedPausedError
	if !errors.As(got.Err, &paused) {
		t.Fatalf("WaitForFinish() = %v, want a pause", got.Err)
	}
	evs, _, err := runlog.ReadEvents(got.ScratchDir, "epic")
	if err != nil {
		t.Fatal(err)
	}
	var released []string
	for _, ev := range evs {
		if ev.Type == string(events.BackgroundTaskGateReleased) {
			released = append(released, ev.TaskID)
		}
	}
	slices.Sort(released)
	if want := []string{"bg-1", "bg-2"}; !slices.Equal(released, want) {
		t.Errorf("released tasks = %q, want %q", released, want)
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

func TestWaitForFinish_ForkGuard_PollsFasterOnlyWhileArmed(t *testing.T) {
	t.Parallel()
	const armed, normal = ContextCapPollMs * time.Millisecond, SmartZonePollMs * time.Millisecond
	for _, tc := range []struct {
		name, ticketType string
		occupancy        int
		want             []time.Duration
	}{
		{"armed", "implement", 1000, []time.Duration{armed, armed, armed}},
		{"fired", "implement", forkGuardTestAbove, []time.Duration{armed, normal, normal}},
		{"no cap", "code-review", forkGuardTestAbove, []time.Duration{normal, normal, normal}},
	} {
		got := runVerifyCapWait(t, tc.ticketType, agent.AgentClaude, verifyCapTestZone, len(tc.want), constOccupancy(tc.occupancy))
		if got.Err != nil {
			t.Fatalf("%s: %v", tc.name, got.Err)
		}
		t.Log(tc.name)
		got.R.WantPolls(t, tc.want...)
	}
}

func TestWaitForFinish_ForkGuard_FinishTimeoutCountsTheShortPolls(t *testing.T) {
	t.Parallel()
	r := fakes.BoundGiveUpRunner(func(int) bool { return true })
	read := func(string, string) (int, bool, error) { return 1000, true, nil }
	p := boundGiveUpParams()
	p.SmartZone = verifyCapTestZone
	p.TicketData = tickets.Ticket{Identifier: "19", Type: "implement"}
	p.ContextCap = new(ContextCapState)
	p.FinishTimeoutMs = SmartZonePollMs
	if err := WaitForFinish(deps.Deps{Runner: r, ReadOccupancy: read}, p, "sess-19"); err == nil {
		t.Fatal("WaitForFinish() = nil, want a finish timeout")
	}
	var waited time.Duration
	for _, d := range r.Timeouts {
		waited += d
	}
	if want := SmartZonePollMs * time.Millisecond; waited != want || len(r.Timeouts) < 2 {
		t.Errorf("poll timeouts = %v, want several adding up to %v", r.Timeouts, want)
	}
}

func TestContextCap_PollIntervalKeepsAShorterOne(t *testing.T) {
	t.Parallel()
	p := boundGiveUpParams()
	p.TicketData = tickets.Ticket{Identifier: "19", Type: "implement"}
	p.ContextCap = new(ContextCapState)
	if got := NewContextCap(p, verifyCapTestZone).PollInterval(time.Second); got != time.Second {
		t.Errorf("PollInterval(1s) = %v, want 1s", got)
	}
}

func TestContextCap_VerifyPromptNamesSubagents(t *testing.T) {
	t.Parallel()
	for _, ticketType := range []string{"verify", "implement"} {
		p := boundGiveUpParams()
		p.TicketData = tickets.Ticket{Identifier: "19", Type: ticketType}
		p.ContextCap = new(ContextCapState)
		c := NewContextCap(p, verifyCapTestZone)
		got := fmt.Sprintf(c.prompt, c.limit)
		for _, want := range []string{"subagent", "cannot be resumed", "fresh subagent", "child ticket"} {
			if !strings.Contains(got, want) {
				t.Errorf("type %q: prompt %q lacks %q", ticketType, got, want)
			}
		}
		if strings.Contains(got, "%!") {
			t.Errorf("type %q: prompt has a format error: %q", ticketType, got)
		}
		if ticketType == "verify" && strings.Contains(got, "mock-review") {
			t.Errorf("verify cap prompt %q names the mock hand-over", got)
		}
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
