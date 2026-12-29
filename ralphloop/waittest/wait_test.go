// Package waittest tests the finish wait (WaitIterationFinished). It is apart
// from ralphloop, whose tests are at their size limit.
package waittest

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/agent/agentskill"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/ralphloop/supervise/startprompt"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/transcript"
)

func addressOf(t tickets.Ticket) string {
	a, _ := tickets.AddressOfPath(t.Path, t.Identifier)
	return a.String()
}

func runEventsOf(t *testing.T, scratch, epic, typ string) []runlog.Event {
	t.Helper()
	evs, _, err := runlog.ReadEvents(scratch, epic)
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(evs, func(e runlog.Event) bool { return e.Type != typ })
}

// An agent that ends its turn with a backgrounded test run still going reads as
// idle. The server must keep waiting, or it pauses the ticket zero-commit before
// the agent commits.
func TestWaitIterationFinished_HoldsWhileBackgroundTaskRuns(t *testing.T) {
	t.Parallel()
	var sleeps, reads int
	d := fakes.IdleBackgroundTaskDeps(func(string, string) (transcript.BackgroundTaskReading, error) {
		reads++
		status := transcript.BackgroundTaskOutstandingFresh
		if reads >= 3 {
			status = transcript.BackgroundTaskResolved
		}
		return transcript.BackgroundTaskReading{Markers: []transcript.BackgroundTaskMarker{{TaskID: "task-1", Status: status}}}, nil
	}, &sleeps)
	d.Runner = fakes.IdleRunner("iter-27")

	one := ralphloop.OneIteration{Agent: agent.AgentClaude}
	wt := ralphloop.IterationWorktree{Label: "iter-27", Path: "/repo/iter-27"}
	if err := ralphloop.WaitIterationFinished(d, one, wt, agentrunner.Session{Label: "iter-27", ID: "pane-1"}); err != nil {
		t.Fatalf("ralphloop.WaitIterationFinished: %v", err)
	}
	if reads != 3 {
		t.Errorf("ReadBackgroundTasks calls = %d, want 3 (held, held, resolved)", reads)
	}
}

// An unreported finish with a live task is checked every 10 minutes from state
// only: one still-waiting line per check and nothing typed to the agent, until
// the process is gone with no notification.
func TestWaitIterationFinished_LiveTaskLogsStillWaitingAndTypesNothing(t *testing.T) {
	t.Parallel()
	scratch := fixture.EpicScratchDir(t, "epic")
	var sleeps, checks int
	d := fakes.IdleBackgroundTaskDeps(func(string, string) (transcript.BackgroundTaskReading, error) {
		return transcript.BackgroundTaskReading{Markers: []transcript.BackgroundTaskMarker{
			{TaskID: "task-1", Status: transcript.BackgroundTaskOutstandingFresh},
		}}, nil
	}, &sleeps)
	d.ReadBackgroundProcess = func(string, string) (deps.BackgroundProcess, error) {
		checks++
		return deps.BackgroundProcess{Known: true, Alive: checks <= 2}, nil
	}
	runner := fakes.IdleRunner("iter-27")
	d.Runner = runner

	one := ralphloop.OneIteration{Agent: agent.AgentClaude, ScratchDir: scratch, Epic: "epic"}
	wt := ralphloop.IterationWorktree{Label: "iter-27", Path: "/repo/iter-27"}
	if err := ralphloop.WaitIterationFinished(d, one, wt, agentrunner.Session{Label: "iter-27", ID: "pane-1"}); err != nil {
		t.Fatalf("ralphloop.WaitIterationFinished: %v", err)
	}
	if waiting := len(runEventsOf(t, scratch, "epic", string(events.BackgroundTaskStillWaiting))); waiting != 2 {
		t.Errorf("still-waiting lines = %d, want 2", waiting)
	}
	if got := runner.Prompts("iter-27"); len(got) != 0 {
		t.Errorf("prompts typed to the agent = %q, want none", got)
	}
}

// A first idle the debounce disproves (the agent went back to work) must not end the wait.
func TestWaitIterationFinished_TransientIdleKeepsWaiting(t *testing.T) {
	t.Parallel()
	r := &fakes.BlipRunner{Runner: fakes.IdleRunner("iter-27"), TimeoutOn: 2}
	d := deps.Deps{Runner: r, Sleep: func(time.Duration) {}}
	one := ralphloop.OneIteration{Agent: agent.AgentClaude}
	if err := ralphloop.WaitIterationFinished(d, one, ralphloop.IterationWorktree{Label: "iter-27"}, agentrunner.Session{Label: "iter-27", ID: "pane-1"}); err != nil {
		t.Fatalf("ralphloop.WaitIterationFinished: %v", err)
	}
	if r.Waits != 4 {
		t.Errorf("Runner.Wait calls = %d, want 4 (idle, blip, idle, confirmed)", r.Waits)
	}
}

// stallNudgeFixture is an idle agent whose ticket carries iterationStatus ("" for none).
func stallNudgeFixture(t *testing.T, iterationStatus string, delay time.Duration) (deps.Deps, *runnerfake.Runner, ralphloop.OneIteration, *[]time.Duration) {
	t.Helper()
	front := "---\nid: \"01\"\nstatus: claimed\ntype: implement\n"
	if iterationStatus != "" {
		front += "iteration_status: " + iterationStatus + "\n"
	}
	scratchDir := fixture.WriteEpic(t, "epic", map[string]string{"01-a.md": front + "---\n# A\n"})
	r := fakes.IdleRunner("iter-01")
	r.PromptState = agentrunner.StateIdle
	var sleeps []time.Duration
	d := deps.Deps{Runner: r, Sleep: func(d time.Duration) { sleeps = append(sleeps, d) }}
	one := ralphloop.OneIteration{
		Agent: agent.AgentClaude, Epic: "epic", ScratchDir: scratchDir, StallNudgeDelay: delay,
		Ticket: tickets.Ticket{Identifier: "01", Path: filepath.Join(scratchDir, "epic", "issues", "01-a.md")},
	}
	return d, r, one, &sleeps
}

func waitStallFixture(t *testing.T, d deps.Deps, one ralphloop.OneIteration) {
	t.Helper()
	if err := ralphloop.WaitIterationFinished(d, one, ralphloop.IterationWorktree{Label: "iter-01"}, agentrunner.Session{Label: "iter-01", ID: "pane-1"}); err != nil {
		t.Fatalf("ralphloop.WaitIterationFinished: %v", err)
	}
}

func stallNudgeEvents(t *testing.T, one ralphloop.OneIteration) []runlog.Event {
	t.Helper()
	return runEventsOf(t, one.ScratchDir, one.Epic, string(events.StallNudged))
}

// resendWaits are the sleeps of a minute or more: the classifier re-send waits.
func resendWaits(sleeps []time.Duration) []time.Duration {
	return slices.DeleteFunc(slices.Clone(sleeps), func(s time.Duration) bool { return s < time.Minute })
}

// An idle agent with no question and no finished report gets one nudge after
// the delay, then the wait ends and the existing finish path applies.
func TestWaitIterationFinished_NudgesIdleAgentWithNoReportOnce(t *testing.T) {
	t.Parallel()
	d, r, one, sleeps := stallNudgeFixture(t, "", 2*time.Minute)
	waitStallFixture(t, d, one)
	if got := r.Prompts("iter-01"); len(got) != 1 || got[0] != startprompt.StallNudgeText {
		t.Errorf("prompts = %q, want exactly the stall nudge", got)
	}
	if !slices.Contains(*sleeps, 2*time.Minute) {
		t.Errorf("sleeps = %v, want the 2m delay", *sleeps)
	}
	if evs := stallNudgeEvents(t, one); len(evs) != 1 || evs[0].Text != startprompt.StallNudgeText || evs[0].Ticket != "01" {
		t.Errorf("run log stall-nudged events = %+v, want one with the nudge text", evs)
	}
}

// A task that goes live between the stall decision and the type step gets
// nothing typed: the wait goes back to the finish wait and nudges only once the
// task has resolved.
func TestWaitIterationFinished_NudgeRereadsSignalAndWaitsWhenTaskIsLive(t *testing.T) {
	t.Parallel()
	d, r, one, _ := stallNudgeFixture(t, "", 2*time.Minute)
	var reads int
	d.ReadBackgroundTasks = func(string, string) (transcript.BackgroundTaskReading, error) {
		reads++
		status := transcript.BackgroundTaskResolved
		if reads == 2 {
			status = transcript.BackgroundTaskOutstandingFresh
		}
		return transcript.BackgroundTaskReading{Markers: []transcript.BackgroundTaskMarker{{TaskID: "task-1", Status: status}}}, nil
	}
	waitStallFixture(t, d, one)
	if reads != 5 {
		t.Errorf("ReadBackgroundTasks calls = %d, want 5 (wait, live re-read, wait again, clear re-read, wait after the nudge)", reads)
	}
	if got := r.Prompts("iter-01"); len(got) != 1 || got[0] != startprompt.StallNudgeText {
		t.Errorf("prompts = %q, want exactly one nudge, after the task resolved", got)
	}
}

// A classifier outage is re-sent "continue" after 1, 2 and 4 minutes in the same
// session; the unchanged stall nudge only comes once the outage has cleared.
func TestWaitIterationFinished_ClassifierOutageResendsContinueThenNudgesAnotherStall(t *testing.T) {
	t.Parallel()
	d, r, one, sleeps := stallNudgeFixture(t, "", 30*time.Second)
	d.ReadClassifierOutage = func(string, string) (int, error) {
		if len(r.Prompts("iter-01")) < 3 {
			return 2, nil
		}
		return 0, nil
	}
	waitStallFixture(t, d, one)
	want := []string{"continue", "continue", "continue", startprompt.StallNudgeText}
	if got := r.Prompts("iter-01"); !slices.Equal(got, want) {
		t.Errorf("prompts = %q, want %q", got, want)
	}
	if got, want := resendWaits(*sleeps), []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute}; !slices.Equal(got, want) {
		t.Errorf("resend waits = %v, want %v", got, want)
	}
}

// While the outage shows, no stall nudge is typed and the wait records nothing
// as the agent's choice; after the retries the ticket pauses classifier-outage.
func TestWaitIterationFinished_ClassifierOutageSkipsStallNudge(t *testing.T) {
	t.Parallel()
	d, r, one, _ := stallNudgeFixture(t, "", 30*time.Second)
	d.ReadClassifierOutage = func(string, string) (int, error) { return 1, nil }
	err := ralphloop.WaitIterationFinished(d, one, ralphloop.IterationWorktree{Label: "iter-01"}, agentrunner.Session{Label: "iter-01", ID: "pane-1"})
	if _, paused := errors.AsType[*supervise.BlockedPausedError](err); !paused {
		t.Fatalf("ralphloop.WaitIterationFinished = %v, want a BlockedPausedError", err)
	}
	if got := r.Prompts("iter-01"); !slices.Equal(got, []string{"continue", "continue", "continue"}) {
		t.Errorf("prompts = %q, want only the three re-sends", got)
	}
	if evs := stallNudgeEvents(t, one); len(evs) != 0 {
		t.Errorf("stall-nudged events = %+v, want none", evs)
	}
	paused := 0
	for _, ev := range runEventsOf(t, one.ScratchDir, one.Epic, string(events.Paused)) {
		if ev.Kind == string(events.ClassifierOutage) {
			paused++
			assertNamesAgent(t, ev, d, "iter-01")
		}
	}
	if paused != 1 {
		t.Errorf("classifier-outage pauses = %d, want 1", paused)
	}
}

// timeoutRunner makes chosen Wait calls time out, as while the agent is working.
type timeoutRunner struct {
	*runnerfake.Runner
	calls   int
	timeout map[int]bool
	onCall  func(call int)
}

func (r *timeoutRunner) Wait(s agentrunner.Session, states []agentrunner.State, d time.Duration) (agentrunner.Status, error) {
	r.calls++
	r.onCall(r.calls)
	if r.timeout[r.calls] {
		return agentrunner.Status{}, agentrunner.ErrTimeout
	}
	return r.Runner.Wait(s, states, d)
}

// Each outage gets its own 3 re-sends: outages split by working turns (a wait
// timeout) do not spend one budget, so a 4th outage is not paused at once.
func TestWaitIterationFinished_ClassifierOutageBudgetResetsBetweenOutages(t *testing.T) {
	t.Parallel()
	d, r, one, sleeps := stallNudgeFixture(t, "", 30*time.Second)
	target := 0 // the outage shows until this many prompts were sent
	d.ReadClassifierOutage = func(string, string) (int, error) {
		if len(r.Prompts("iter-01")) < target {
			return 1, nil
		}
		return 0, nil
	}
	targets := map[int]int{1: 1, 3: 2, 5: 3, 7: 1000}
	d.Runner = &timeoutRunner{Runner: r, timeout: map[int]bool{2: true, 4: true, 6: true}, onCall: func(call int) {
		if n, ok := targets[call]; ok {
			target = n
		}
	}}
	err := ralphloop.WaitIterationFinished(d, one, ralphloop.IterationWorktree{Label: "iter-01"}, agentrunner.Session{Label: "iter-01", ID: "pane-1"})
	if _, paused := errors.AsType[*supervise.BlockedPausedError](err); !paused {
		t.Fatalf("ralphloop.WaitIterationFinished = %v, want a BlockedPausedError", err)
	}
	if got := r.Prompts("iter-01"); len(got) != 6 {
		t.Errorf("prompts = %q, want 6 (one per early outage, three for the 4th)", got)
	}
	want := []time.Duration{time.Minute, time.Minute, time.Minute, time.Minute, 2 * time.Minute, 4 * time.Minute}
	if got := resendWaits(*sleeps); !slices.Equal(got, want) {
		t.Errorf("resend waits = %v, want %v", got, want)
	}
}

// Codex has no classifier, so an outage reading never applies to it.
func TestWaitIterationFinished_ClassifierOutageIgnoredForCodex(t *testing.T) {
	t.Parallel()
	d, r, one, _ := stallNudgeFixture(t, "", 30*time.Second)
	one.Agent = agent.AgentCodex
	d.ReadClassifierOutage = func(string, string) (int, error) { return 1, nil }
	waitStallFixture(t, d, one)
	if got := r.Prompts("iter-01"); !slices.Equal(got, []string{startprompt.StallNudgeText}) {
		t.Errorf("prompts = %q, want only the stall nudge", got)
	}
}

func TestWaitIterationFinished_NoNudgeWhileQuestionOpenOrFinished(t *testing.T) {
	t.Parallel()
	for _, status := range []string{string(schema.IterationStatusAsking), "finished"} {
		t.Run(status, func(t *testing.T) {
			t.Parallel()
			d, r, one, sleeps := stallNudgeFixture(t, status, 2*time.Minute)
			if status == "asking" { // a live task never holds a question
				d.ReadBackgroundTasks = fakes.IdleBackgroundTaskDeps(func(string, string) (transcript.BackgroundTaskReading, error) {
					return transcript.BackgroundTaskReading{Markers: []transcript.BackgroundTaskMarker{{TaskID: "t", Status: transcript.BackgroundTaskOutstandingFresh}}}, nil
				}, new(int)).ReadBackgroundTasks
			}
			waitStallFixture(t, d, one)
			if got := r.Prompts("iter-01"); len(got) != 0 {
				t.Errorf("prompts = %q, want none", got)
			}
			if slices.Contains(*sleeps, 2*time.Minute) {
				t.Errorf("sleeps = %v, want no stall delay", *sleeps)
			}
			if evs := stallNudgeEvents(t, one); len(evs) != 0 {
				t.Errorf("stall-nudged events = %+v, want none", evs)
			}
		})
	}
}

// A question the agent already got an answer to must not read as a missing
// ask. The ticket log decides; the run log's ask events stand in only when the
// ticket log has no question.
func TestWaitIterationFinished_NudgeTextFollowsTheLatestQuestion(t *testing.T) {
	t.Parallel()
	question := ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion}
	answer := ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, Question: 1}
	asked := runlog.Event{Type: string(events.Paused), Kind: string(events.SelfReported), Ticket: "01"}
	otherAsked := asked
	otherAsked.Ticket = "02"
	gxPause := asked
	gxPause.Kind = string(events.ZeroCommit)
	launched := runlog.Event{Type: string(events.IterationStarted), Ticket: "01"}
	resumed := runlog.Event{Type: string(events.Resumed), Ticket: "01"}
	oldNudge := runlog.Event{Type: string(events.StallNudged), Ticket: "01", Time: time.Unix(1, 0)}
	answered, stall := startprompt.AnsweredNudgeText, startprompt.StallNudgeText
	for _, tc := range []struct {
		name string
		log  []ticketlog.LogEvent
		run  []runlog.Event
		want []string // one per stall, in order
	}{
		{name: "answered", log: []ticketlog.LogEvent{question, answer}, want: []string{answered, stall}},
		{
			name: "nudged before the answer",
			log:  []ticketlog.LogEvent{question, answer},
			run:  []runlog.Event{oldNudge},
			want: []string{answered},
		},
		{name: "open question", log: []ticketlog.LogEvent{question}, run: []runlog.Event{asked}, want: []string{stall}},
		{
			name: "closed without an answer",
			log:  []ticketlog.LogEvent{question, {Type: ticketlog.EventPauseClosed, Question: 1}},
			run:  []runlog.Event{asked},
			want: []string{stall},
		},
		{name: "asked, no question in the ticket log", run: []runlog.Event{asked}, want: []string{answered, stall}},
		{name: "asked before the last launch", run: []runlog.Event{asked, launched}, want: []string{stall}},
		{name: "asked before the last resume", run: []runlog.Event{asked, resumed}, want: []string{stall}},
		{name: "asked after the last resume", run: []runlog.Event{resumed, asked}, want: []string{answered}},
		{name: "only other asks in the run log", run: []runlog.Event{otherAsked, gxPause}, want: []string{stall}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d, r, one, _ := stallNudgeFixture(t, "", 2*time.Minute)
			for _, ev := range tc.log {
				if _, err := ticketlog.AppendLog(one.Ticket.Path, ev); err != nil {
					t.Fatal(err)
				}
			}
			for _, ev := range tc.run {
				if err := runlog.AppendEvent(one.ScratchDir, one.Epic, ev); err != nil {
					t.Fatal(err)
				}
			}
			for range tc.want {
				waitStallFixture(t, d, one)
			}
			if got := r.Prompts("iter-01"); !slices.Equal(got, tc.want) {
				t.Errorf("prompts = %q, want %q", got, tc.want)
			}
		})
	}
}

// A silent Codex agent reaches the same nudge as a Claude one.
func TestWaitIterationFinished_NudgesIdleCodexAgentOnce(t *testing.T) {
	t.Parallel()
	d, r, one, _ := stallNudgeFixture(t, "", 2*time.Minute)
	one.Agent = agent.AgentCodex
	waitStallFixture(t, d, one)
	if got := r.Prompts("iter-01"); len(got) != 1 || got[0] != startprompt.StallNudgeText {
		t.Errorf("prompts = %q, want exactly the stall nudge", got)
	}
	if evs := stallNudgeEvents(t, one); len(evs) != 1 {
		t.Errorf("stall-nudged events = %+v, want one", evs)
	}
}

// busyAfterWaitRunner refuses its first Prompt as a Codex agent does when it
// went back to work after the idle wait, and reads working once.
type busyAfterWaitRunner struct {
	*runnerfake.Runner
	refused, reportedWorking bool
}

func (r *busyAfterWaitRunner) Prompt(s agentrunner.Session, text string) error {
	if !r.refused {
		r.refused = true
		return fmt.Errorf("%w: busy", agentrunner.ErrNotReady)
	}
	return r.Runner.Prompt(s, text)
}

func (r *busyAfterWaitRunner) Status(s agentrunner.Session) (agentrunner.Status, error) {
	st, err := r.Runner.Status(s)
	if r.refused && !r.reportedWorking {
		r.reportedWorking = true
		st.State = agentrunner.StateWorking
	}
	return st, err
}

// A refused nudge to an agent that is working again is skipped, not failed;
// the nudge comes once the agent settles.
func TestWaitIterationFinished_CodexBackToWorkDuringDelayGetsNoErrorAndOneNudge(t *testing.T) {
	t.Parallel()
	d, r, one, _ := stallNudgeFixture(t, "", 2*time.Minute)
	one.Agent = agent.AgentCodex
	d.Runner = &busyAfterWaitRunner{Runner: r}
	waitStallFixture(t, d, one)
	if got := r.Prompts("iter-01"); len(got) != 1 || got[0] != startprompt.StallNudgeText {
		t.Errorf("prompts = %q, want one stall nudge after the agent settled", got)
	}
	if evs := stallNudgeEvents(t, one); len(evs) != 1 {
		t.Errorf("stall-nudged events = %+v, want one (the skipped try is not logged)", evs)
	}
}

// A session whose transcript has no user record never got its task (a Codex
// session with no rollout likewise): the nudge resends the launch prompt, and
// the run log carries that text. With a user record the generic nudge stays.
func TestWaitIterationFinished_LaunchRecordDecidesNudgeText(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name             string
		kind             agent.AgentKind
		recorded, exists bool
		launch           bool
	}{
		{"no user record", agent.AgentClaude, false, true, true},
		{"codex no rollout", agent.AgentCodex, false, false, true},
		{"user record", agent.AgentClaude, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d, r, one, _ := stallNudgeFixture(t, "", 2*time.Minute)
			one.Agent = tc.kind
			d.ReadLaunchRecorded = func(agent.AgentKind, string, string, string) (bool, bool, error) { return tc.recorded, tc.exists, nil }
			waitStallFixture(t, d, one)
			want := startprompt.StallNudgeText
			if tc.launch {
				want = agentskill.SkillPrompt(one.Agent, agentskill.LaunchSkill(one.Ticket, agent.DefaultWorkerSkill), addressOf(one.Ticket))
			}
			if got := r.Prompts("iter-01"); len(got) != 1 || got[0] != want {
				t.Errorf("prompts = %q, want %q", got, want)
			}
			if evs := stallNudgeEvents(t, one); len(evs) != 1 || evs[0].Text != want {
				t.Errorf("stall-nudged events = %+v, want one with %q", evs, want)
			}
		})
	}
}

func inputNotEmptyErr() error {
	return fmt.Errorf("%w: %w", agentrunner.ErrNotDelivered, &claudeui.InputNotEmptyError{Screen: "> draft"})
}

func TestWaitIterationFinished_InputNotEmptyIsRetriedOnce(t *testing.T) {
	t.Parallel()
	d, r, one, _ := stallNudgeFixture(t, "", 2*time.Minute)
	r.FailNextPrompts("iter-01", 1, inputNotEmptyErr())
	waitStallFixture(t, d, one)
	if got := r.Prompts("iter-01"); len(got) != 1 || got[0] != startprompt.StallNudgeText {
		t.Errorf("prompts = %q, want the nudge delivered once after the retry", got)
	}
	retries := 0
	for _, ev := range runEventsOf(t, one.ScratchDir, one.Epic, string(events.PromptNudged)) {
		if strings.Contains(ev.Reason, "input not empty") {
			retries++
		}
	}
	if retries != 1 {
		t.Errorf("logged retries = %d, want 1", retries)
	}
}

func TestWaitIterationFinished_InputNotEmptyTwicePauses(t *testing.T) {
	t.Parallel()
	d, r, one, _ := stallNudgeFixture(t, "", 2*time.Minute)
	r.FailNextPrompts("iter-01", 2, inputNotEmptyErr())
	err := ralphloop.WaitIterationFinished(d, one, ralphloop.IterationWorktree{Label: "iter-01"}, agentrunner.Session{Label: "iter-01", ID: "pane-1"})
	if !errors.Is(err, claudeui.ErrInputNotEmpty) {
		t.Fatalf("err = %v, want the input-not-empty failure", err)
	}
	if evs, _, _ := runlog.ReadEvents(one.ScratchDir, one.Epic); len(evs) != 2 || evs[0].Screen != "> draft" || evs[1].Screen != "> draft" {
		t.Errorf("events = %+v, want the retry and the failure, each with the screen", evs)
	}
}

// A pane that stopped taking keys is not retried like a busy input: the wait
// asks for a relaunch, and no generic nudge failure comes back.
func TestWaitIterationFinished_HungPaneAsksForRelaunch(t *testing.T) {
	t.Parallel()
	d, r, one, _ := stallNudgeFixture(t, "", 2*time.Minute)
	r.FailNextPrompts("iter-01", 2, &claudeui.HungPaneError{Screen: "> frozen"})
	err := ralphloop.WaitIterationFinished(d, one, ralphloop.IterationWorktree{Label: "iter-01"}, agentrunner.Session{Label: "iter-01", ID: "pane-1"})
	if _, ok := errors.AsType[*ralphloop.RelaunchRequest](err); !ok {
		t.Fatalf("err = %v, want a relaunch request", err)
	}
	if !strings.Contains(err.Error(), "pane hung") || strings.Contains(err.Error(), "stall nudge for") {
		t.Errorf("err = %q, want the hung-pane error without the generic nudge failure text", err)
	}
	if evs, _, _ := runlog.ReadEvents(one.ScratchDir, one.Epic); len(evs) != 0 {
		t.Errorf("events = %+v, want no retry logged for a hung pane", evs)
	}
}

func TestWaitIterationFinished_ZeroDelayDisablesNudge(t *testing.T) {
	t.Parallel()
	d, r, one, _ := stallNudgeFixture(t, "", 0)
	waitStallFixture(t, d, one)
	if got := r.Prompts("iter-01"); len(got) != 0 {
		t.Errorf("prompts = %q, want none", got)
	}
}

// typeDuring makes the first sleep of dur press a key, as a person does.
func typeDuring(d *deps.Deps, r *runnerfake.Runner, dur time.Duration, sleeps *[]time.Duration) {
	typed := false
	d.Sleep = func(got time.Duration) {
		*sleeps = append(*sleeps, got)
		if got == dur && !typed {
			typed = true
			r.SendPersonInput("iter-01")
		}
	}
}

func countSleeps(sleeps []time.Duration, dur time.Duration) int {
	n := 0
	for _, s := range sleeps {
		if s == dur {
			n++
		}
	}
	return n
}

// A key inside the stall delay restarts it: the nudge comes a full delay after
// the last key.
func TestWaitIterationFinished_PersonInputRestartsStallDelay(t *testing.T) {
	t.Parallel()
	d, r, one, _ := stallNudgeFixture(t, "", 2*time.Minute)
	var sleeps []time.Duration
	typeDuring(&d, r, 2*time.Minute, &sleeps)
	waitStallFixture(t, d, one)
	if n := countSleeps(sleeps, 2*time.Minute); n != 2 {
		t.Errorf("stall delay slept %d times, want 2 (restarted by the key)", n)
	}
	if got := r.Prompts("iter-01"); len(got) != 1 || got[0] != startprompt.StallNudgeText {
		t.Errorf("prompts = %q, want the stall nudge once", got)
	}
}

// A key inside the finish debounce makes the loop wait the debounce again.
func TestWaitIterationFinished_PersonInputRestartsFinishDebounce(t *testing.T) {
	t.Parallel()
	d, r, one, _ := stallNudgeFixture(t, "", 0)
	var sleeps []time.Duration
	typeDuring(&d, r, supervise.FinishDebounceMs*time.Millisecond, &sleeps)
	waitStallFixture(t, d, one)
	if n := countSleeps(sleeps, supervise.FinishDebounceMs*time.Millisecond); n != 2 {
		t.Errorf("finish debounce slept %d times, want 2 (restarted by the key)", n)
	}
}

// No key, no change: each timer runs once.
func TestWaitIterationFinished_NoPersonInputKeepsTimersOnce(t *testing.T) {
	t.Parallel()
	d, _, one, sleeps := stallNudgeFixture(t, "", 2*time.Minute)
	waitStallFixture(t, d, one)
	if n := countSleeps(*sleeps, 2*time.Minute); n != 1 {
		t.Errorf("stall delay slept %d times, want 1", n)
	}
	if n := countSleeps(*sleeps, supervise.FinishDebounceMs*time.Millisecond); n < 1 {
		t.Errorf("finish debounce never slept")
	}
}

// blockedWaitFixture is a blocked agent on the named runner; onSleep runs when
// the loop sleeps (the dwell).
func blockedWaitFixture(t *testing.T, agent agent.AgentKind, runner agentrunner.Choice, onSleep func(*runnerfake.Runner)) (deps.Deps, *runnerfake.Runner, ralphloop.OneIteration, *[]time.Duration) {
	t.Helper()
	d, r, one, sleeps := stallNudgeFixture(t, "", 0)
	one.Agent, one.Runner = agent, runner
	r.SetState("iter-01", agentrunner.StateBlocked, "Bash: rm -rf x")
	d.Sleep = func(dur time.Duration) {
		*sleeps = append(*sleeps, dur)
		if onSleep != nil {
			onSleep(r)
		}
	}
	return d, r, one, sleeps
}

func waitBlocked(t *testing.T, d deps.Deps, one ralphloop.OneIteration) error {
	t.Helper()
	return ralphloop.WaitIterationFinished(d, one, ralphloop.IterationWorktree{Label: "iter-01"}, agentrunner.Session{Label: "iter-01", ID: "pane-1"})
}

// assertNamesAgent checks a pause event names the runner and label a late
// finish rebuilds the run from.
func assertNamesAgent(t *testing.T, ev runlog.Event, d deps.Deps, label string) {
	t.Helper()
	if want := d.Runner.Name(); want == "" || ev.Runner != want || ev.Label != label {
		t.Errorf("%s pause runner, label = %q, %q; want %q, %q", ev.Kind, ev.Runner, ev.Label, want, label)
	}
}

func TestWaitIterationFinished_HeadlessBlockedPausesAtOnce(t *testing.T) {
	d, _, one, sleeps := blockedWaitFixture(t, agent.AgentClaude, agentrunner.ChoiceHeadless, nil)
	var paused *supervise.BlockedPausedError
	if err := waitBlocked(t, d, one); !errors.As(err, &paused) {
		t.Fatalf("err = %v, want *supervise.BlockedPausedError", err)
	}
	evs := runEventsOf(t, one.ScratchDir, one.Epic, string(events.Paused))
	if len(evs) != 1 {
		t.Fatalf("paused events = %+v, want one", evs)
	}
	assertNamesAgent(t, evs[0], d, "iter-01")
	if len(*sleeps) != 0 {
		t.Errorf("sleeps = %v, want none", *sleeps)
	}
}

func TestWaitIterationFinished_DwellingRunnersPauseOnlyIfStillBlocked(t *testing.T) {
	cases := []struct {
		name   string
		agent  agent.AgentKind
		runner agentrunner.Choice
		want   []string
	}{
		{"pty claude", agent.AgentClaude, agentrunner.ChoicePTY, []string{"Approve", "card", "Retry", "gx server agents answer", "Show screen"}},
		{"pty codex", agent.AgentCodex, agentrunner.ChoicePTY, []string{"Approve", "card", "Retry", "gx server agents answer", "Show screen"}},
	}
	for _, c := range cases {
		t.Run(c.name+" still blocked", func(t *testing.T) {
			d, _, one, sleeps := blockedWaitFixture(t, c.agent, c.runner, nil)
			var paused *supervise.BlockedPausedError
			if err := waitBlocked(t, d, one); !errors.As(err, &paused) {
				t.Fatalf("err = %v, want *supervise.BlockedPausedError", err)
			}
			if !slices.Equal(*sleeps, []time.Duration{supervise.BlockedDwellMs * time.Millisecond}) {
				t.Errorf("sleeps = %v, want one dwell", *sleeps)
			}
			for _, w := range c.want {
				if !strings.Contains(paused.Reason, w) {
					t.Errorf("reason %q lacks %q", paused.Reason, w)
				}
			}
		})
		t.Run(c.name+" clears in the dwell", func(t *testing.T) {
			d, _, one, sleeps := blockedWaitFixture(t, c.agent, c.runner, func(r *runnerfake.Runner) {
				r.SetState("iter-01", agentrunner.StateIdle, "")
			})
			if err := waitBlocked(t, d, one); err != nil {
				t.Fatalf("err = %v, want the wait to finish", err)
			}
			if len(*sleeps) == 0 || (*sleeps)[0] != supervise.BlockedDwellMs*time.Millisecond {
				t.Errorf("sleeps = %v, want the dwell first", *sleeps)
			}
		})
	}
}
