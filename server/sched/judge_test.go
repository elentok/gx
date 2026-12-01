package sched_test

import (
	"context"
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
	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
)

const judgeLabel = "epic-a-iter-01"

// queueJudge queues a judge ticket, with its record, under agentName, on a
// machine whose claude reports version. It returns the ticket store too.
func queueJudge(t *testing.T, agentName, version string) (*servertest.Harness, *runnerfake.Runner, string) {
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

// wantRefused waits for reason in the judge ticket and checks no agent started.
func wantRefused(t *testing.T, fake *runnerfake.Runner, store, reason string) {
	t.Helper()
	path := filepath.Join(store, "proj", "epic-a", "issues", "01-judge.md")
	servertest.WaitFor(t, 10*time.Second, "the refusal in the ticket", func() bool {
		body, err := os.ReadFile(path)
		return err == nil && strings.Contains(string(body), reason)
	})
	if starts := fake.StartOptions(judgeLabel); len(starts) != 0 {
		t.Errorf("starts = %+v, want none", starts)
	}
}
