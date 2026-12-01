package sched_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
)

const judgeLabel = "epic-a-iter-01"

// queueJudge queues a judge ticket, with its record, under agentName, on a
// machine whose claude reports version. It returns the ticket store too. setup
// runs on the fake runner before anything can start.
func queueJudge(t *testing.T, agentName, version string, setup ...func(*runnerfake.Runner, *server.Config)) (*servertest.Harness, *runnerfake.Runner, string) {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "01", "judge", servertest.TicketOpts{Type: "judge"})
	if err := servertest.WriteProjectRepo(store, "proj", repo,
		`,"agents":{"claude":{"judge":{"model":"judge-model","effort":"high"}}}`); err != nil {
		t.Fatal(err)
	}
	fake := runnerfake.NewRunner()
	h := servertest.StartWithStore(t, store, servertest.WithRunner(fake), func(c *server.Config) {
		c.ClaudeVersion = func([]string) string { return version }
		for _, s := range setup {
			s(fake, c)
		}
	})
	judge := tickets.Address{Project: "proj", Epic: "epic-a", ID: "01"}
	followUp := tickets.Address{Project: "proj", Epic: "follow-ups", ID: "07"}
	if err := judges.New(judges.Deps{StateDir: h.StateDir}).Create(judge, followUp, ""); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if res, err := h.Client.Queue.Add(ctx, judge.String(), agentName); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	return h, fake, store
}

// wantJudgeStart checks one start of the judge against the whole launch.
func wantJudgeStart(t *testing.T, h *servertest.Harness, got agentrunner.StartOptions) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	args := agent.JudgeArgs(agent.JudgeLaunch{
		Model: "judge-model", Effort: "high", Exe: exe,
		Judge: "proj:epic-a/01", FollowUp: "proj:follow-ups/07",
		Socket: server.SocketPath(h.StateDir),
	})
	if !slices.Equal(got.Args, args) {
		t.Errorf("args = %q, want %q", got.Args, args)
	}
	if !got.OwnArgs || !slices.Equal(got.UnsetEnv, []string{"CLAUDE_CODE_PLUGIN_DIRS"}) {
		t.Errorf("OwnArgs = %v, UnsetEnv = %q; want own args without the plugin dirs", got.OwnArgs, got.UnsetEnv)
	}
	prompt, err := skills.JudgePrompt(60000)
	if err != nil {
		t.Fatal(err)
	}
	if !got.PromptInArgs || got.Prompt != prompt {
		t.Errorf("PromptInArgs = %v, Prompt = %q; want the judge prompt in the arguments", got.PromptInArgs, got.Prompt)
	}
	if got.TurnStartTimeout != 2*time.Minute {
		t.Errorf("TurnStartTimeout = %v, want 2m", got.TurnStartTimeout)
	}
	for _, want := range append(agent.JudgeEnv(), projects.AgentEnv+"=claude") {
		if !slices.Contains(got.Env, want) {
			t.Errorf("env lacks %s", want)
		}
	}
	if got.NoteFile != "" || got.ResumeSessionID != "" {
		t.Errorf("NoteFile = %q, ResumeSessionID = %q; want neither", got.NoteFile, got.ResumeSessionID)
	}
}

func TestJudgeLaunch_IsLockedDownAndKeptOnRelaunch(t *testing.T) {
	t.Parallel()
	h, fake, _ := queueJudge(t, "claude", "2.1.328 (Claude Code)")
	servertest.WaitFor(t, 10*time.Second, "the judge prompt", func() bool { return len(fake.Prompts(judgeLabel)) == 1 })
	prompt, err := skills.JudgePrompt(60000)
	if err != nil {
		t.Fatal(err)
	}
	if got := fake.Prompts(judgeLabel)[0]; got != prompt {
		t.Errorf("prompt = %.80q, want the judge prompt", got)
	}
	wantJudgeStart(t, h, fake.StartOptions(judgeLabel)[0])
	servertest.WaitFor(t, 10*time.Second, "the judge run", func() bool {
		runs := h.Server.Runs()
		return len(runs) == 1 && runs[0].Session.Label == judgeLabel
	})
	if run := h.Server.Runs()[0]; run.Model != "judge-model" || run.Effort != "high" {
		t.Errorf("run = %+v, want the judge model and effort", run)
	}

	fake.SetCallErr(judgeLabel, agentrunner.ErrHolderDead)
	servertest.WaitFor(t, 10*time.Second, "the relaunch prompt", func() bool {
		return len(fake.StartOptions(judgeLabel)) == 2 && len(fake.Prompts(judgeLabel)) == 1
	})
	wantJudgeStart(t, h, fake.StartOptions(judgeLabel)[1])
	// End the agent's turn so its run settles before the harness tears down.
	fake.Finish(judgeLabel)
}

func TestJudgeLaunch_RefusesCodex(t *testing.T) {
	t.Parallel()
	_, fake, store := queueJudge(t, "codex", "2.1.328 (Claude Code)")
	wantRefused(t, fake, store, "a Codex judge is not supported yet")
}

func TestJudgeLaunch_RefusesAnOldClaude(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ version, found string }{
		"older":   {"2.1.327 (Claude Code)", "2.1.327"},
		"unknown": {"unknown", "unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, fake, store := queueJudge(t, "claude", tc.version)
			wantRefused(t, fake, store,
				"launch failed: a judge needs Claude Code 2.1.328 or later, found "+tc.found)
		})
	}
}

const (
	turnEndedUnready = "launch failed: the judge's turn ended before gx_ready succeeded: its prompt was blocked or never ran"
	exitedUnready    = "launch failed: the judge agent exited before its first model request"
)

// awaitJudgeRun waits until the judge has its prompt and a tracked run.
func awaitJudgeRun(t *testing.T, h *servertest.Harness, fake *runnerfake.Runner, starts int) {
	t.Helper()
	servertest.WaitFor(t, 10*time.Second, "the judge run", func() bool {
		return len(fake.StartOptions(judgeLabel)) == starts && len(fake.Prompts(judgeLabel)) == 1 &&
			len(h.Server.Runs()) == 1 && h.Server.Runs()[0].Session.Label == judgeLabel
	})
}

func markJudgeReady(t *testing.T, h *servertest.Harness) {
	t.Helper()
	res, err := judges.New(judges.Deps{StateDir: h.StateDir}).Ready(wirejudges.ReadyRequest{Judge: "proj:epic-a/01"})
	if err != nil || res.Refused {
		t.Fatalf("ready: %+v, %v", res, err)
	}
}

func TestJudgeStart_TurnEndingUnreadyFails(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		state  agentrunner.State
		reason string
	}{
		// A blocked prompt leaves the session idle.
		"idle": {agentrunner.StateIdle, turnEndedUnready},
		"done": {agentrunner.StateDone, exitedUnready},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, fake, store := queueJudge(t, "claude", "2.1.328 (Claude Code)")
			awaitJudgeRun(t, h, fake, 1)
			fake.SetState(judgeLabel, tc.state, "")
			wantJudgePause(t, fake, store, tc.reason)
		})
	}
}

// A nudge is a second prompt, which a Judge's fixed-text session must not get
// while it never became ready.
func TestJudgeStart_UnreadyJudgeIsNotNudged(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328 (Claude Code)", func(_ *runnerfake.Runner, c *server.Config) {
		c.StalledNudgeDelay = time.Millisecond
	})
	awaitJudgeRun(t, h, fake, 1)
	fake.SetState(judgeLabel, agentrunner.StateIdle, "")
	servertest.WaitFor(t, 10*time.Second, "a nudge or the pause", func() bool {
		return len(fake.Prompts(judgeLabel)) > 1 || !strings.Contains(readJudgeTicket(t, store), stillClaimed)
	})
	if got := fake.Prompts(judgeLabel); len(got) != 1 {
		t.Errorf("prompts = %d, want only the judge prompt", len(got))
	}
}

func TestJudgeStart_SessionDyingUnreadyFails(t *testing.T) {
	t.Parallel()
	_, fake, store := queueJudge(t, "claude", "2.1.328 (Claude Code)", func(fake *runnerfake.Runner, _ *server.Config) {
		fake.DieAfterPrompt(judgeLabel, agentrunner.SessionDied("claude exited (code 1)"))
	})
	wantJudgePause(t, fake, store, exitedUnready+": agentrunner: session died: claude exited (code 1)")
}

func TestJudgeStart_ExitDuringDeliveryFails(t *testing.T) {
	t.Parallel()
	_, _, store := queueJudge(t, "claude", "2.1.328 (Claude Code)", func(fake *runnerfake.Runner, _ *server.Config) {
		// Both StartAndPrompt attempts.
		fake.FailNextPrompts(judgeLabel, 2, fmt.Errorf("%w: claude exited", agentrunner.ErrNotDelivered))
	})
	waitJudgeTicket(t, store, "claude exited")
}

func TestJudgeStart_ReadyJudgeDoesNotFail(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328 (Claude Code)")
	awaitJudgeRun(t, h, fake, 1)
	markJudgeReady(t, h)
	fake.Finish(judgeLabel)
	servertest.WaitFor(t, 10*time.Second, "the run to settle", func() bool { return len(h.Server.Runs()) == 0 })
	if body := readJudgeTicket(t, store); strings.Contains(body, "gx_ready") || strings.Contains(body, exitedUnready) {
		t.Errorf("ticket = %s, want no failed start", body)
	}
}

// Ready belongs to one session: a relaunch must earn it again.
func TestJudgeStart_RelaunchClearsReady(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328 (Claude Code)")
	awaitJudgeRun(t, h, fake, 1)
	markJudgeReady(t, h)
	fake.SetCallErr(judgeLabel, agentrunner.ErrHolderDead)
	awaitJudgeRun(t, h, fake, 2)
	fake.SetState(judgeLabel, agentrunner.StateIdle, "")
	wantJudgePause(t, fake, store, turnEndedUnready)
}

const stillClaimed = "status: claimed"

// wantJudgePause waits for the prompted judge ticket to leave claimed, then
// checks why.
func wantJudgePause(t *testing.T, fake *runnerfake.Runner, store, reason string) {
	t.Helper()
	servertest.WaitFor(t, 10*time.Second, "the judge ticket to pause", func() bool {
		return len(fake.Prompts(judgeLabel)) == 1 && !strings.Contains(readJudgeTicket(t, store), stillClaimed)
	})
	if body := readJudgeTicket(t, store); !strings.Contains(body, reason) {
		t.Errorf("ticket = %s, want the reason %q", body, reason)
	}
}

func readJudgeTicket(t *testing.T, store string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(store, "proj", "epic-a", "issues", "01-judge.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func waitJudgeTicket(t *testing.T, store, text string) {
	t.Helper()
	path := filepath.Join(store, "proj", "epic-a", "issues", "01-judge.md")
	servertest.WaitFor(t, 10*time.Second, "the reason in the ticket", func() bool {
		body, err := os.ReadFile(path)
		return err == nil && strings.Contains(string(body), text)
	})
}

// wantRefused waits for reason in the judge ticket and checks no agent started.
func wantRefused(t *testing.T, fake *runnerfake.Runner, store, reason string) {
	t.Helper()
	waitJudgeTicket(t, store, reason)
	if starts := fake.StartOptions(judgeLabel); len(starts) != 0 {
		t.Errorf("starts = %+v, want none", starts)
	}
}
