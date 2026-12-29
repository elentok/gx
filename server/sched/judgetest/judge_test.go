package judgetest_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/agent/judgeargs"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

const judgeLabel = "epic-a-iter-01"

// The plain part limit each harness's judge prompt states: the split limit of
// 60000 tokens over the harness's start ratio (1.49 and 2.05), rounded down.
const (
	claudePartLimit = 40268
	codexPartLimit  = 29268
)

// queueJudge queues a judge ticket, with its record, under agentName, on a
// machine whose claude reports version. It returns the ticket store too. setup
// runs on the fake runner before anything can start.
func queueJudge(t *testing.T, agentName, version string, setup ...func(*runnerfake.Runner, *server.Config)) (*servertest.Harness, *runnerfake.Runner, string) {
	t.Helper()
	return queueJudges(t, []string{"01"}, agentName, version, setup...)
}

// queueJudges is queueJudge for the judge tickets ids of one epic.
func queueJudges(t *testing.T, ids []string, agentName, version string, setup ...func(*runnerfake.Runner, *server.Config)) (*servertest.Harness, *runnerfake.Runner, string) {
	t.Helper()
	return queueJudgesAt(t, testutil.TempRepo(t), "", ids, agentName, version, setup...)
}

// queueJudgesAt is queueJudges for a project at repo, with projectJSON added to
// its project.json.
func queueJudgesAt(t *testing.T, repo, projectJSON string, ids []string, agentName, version string, setup ...func(*runnerfake.Runner, *server.Config)) (*servertest.Harness, *runnerfake.Runner, string) {
	t.Helper()
	var rows []judgeRow
	for _, id := range ids {
		rows = append(rows, judgeRow{id: id, agent: agentName, followUp: "07"})
	}
	return queueJudgeRows(t, repo, projectJSON, rows, version, setup...)
}

// judgeRow is one judge ticket to queue, with its harness and the id of the
// follow-up it judges.
type judgeRow struct{ id, agent, followUp string }

// queueJudgeRows is queueJudgesAt for judges that differ from each other.
func queueJudgeRows(t *testing.T, repo, projectJSON string, rows []judgeRow, version string, setup ...func(*runnerfake.Runner, *server.Config)) (*servertest.Harness, *runnerfake.Runner, string) {
	t.Helper()
	store := t.TempDir()
	for _, row := range rows {
		servertest.WriteTicketWith(t, store, "proj", "epic-a", row.id, "judge", servertest.TicketOpts{Type: "judge"})
	}
	if err := servertest.WriteProjectRepo(store, "proj", repo,
		projectJSON+`,"agents":{"env":["JUDGE_VAR=row","MCP_TIMEOUT=1","CLAUDE_CODE_PLUGIN_DIRS=/rows","CODEX_SQLITE_HOME=/rows"],`+
			`"claude":{"judge":{"model":"judge-model","effort":"high"}},`+
			`"codex":{"judge":{"model":"codex-judge","effort":"medium"}}}`); err != nil {
		t.Fatal(err)
	}
	fake := runnerfake.NewRunner()
	h := servertest.StartWithStore(t, store, servertest.WithRunner(fake), func(c *server.Config) {
		c.ClaudeVersion = func([]string) string { return version }
		for _, s := range setup {
			s(fake, c)
		}
	})
	// Every record is written first: queuing one ticket lets the epic launch.
	var addrs []tickets.Address
	for _, row := range rows {
		judge := tickets.Address{Project: "proj", Epic: "epic-a", ID: row.id}
		followUp := tickets.Address{Project: "proj", Epic: "follow-ups", ID: row.followUp}
		records := judges.New(judges.Deps{StateDir: h.StateDir, Harness: func(string) string { return row.agent }})
		if err := records.Create(judge, followUp, ""); err != nil {
			t.Fatal(err)
		}
		addrs = append(addrs, judge)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for i, judge := range addrs {
		if res, err := h.Client.Queue.Add(ctx, judge.String(), rows[i].agent); err != nil || res.Refused {
			t.Fatalf("add: %+v, %v", res, err)
		}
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
	args := judgeargs.JudgeArgs(agent.JudgeLaunch{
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
	prompt, err := skills.JudgePrompt(claudePartLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !got.PromptInArgs || got.Prompt != prompt {
		t.Errorf("PromptInArgs = %v, Prompt = %q; want the judge prompt in the arguments", got.PromptInArgs, got.Prompt)
	}
	if got.TurnStartTimeout != 140*time.Second {
		t.Errorf("TurnStartTimeout = %v, want 140s", got.TurnStartTimeout)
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
	prompt, err := skills.JudgePrompt(claudePartLimit)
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

func TestJudgeCheckout_IsDetachedAtTrunkWithNoInstall(t *testing.T) {
	t.Parallel()
	repo := testutil.TempRepo(t)
	trunk := judgeGit(t, repo, "rev-parse", "main")
	// The live checkout moves off trunk, so its HEAD is not the answer.
	judgeGit(t, repo, "switch", "-c", "other")
	judgeGit(t, repo, "commit", "--allow-empty", "-m", "off trunk")
	var installs atomic.Int32
	h, fake, _ := queueJudgesAt(t, repo, "", []string{"01"}, "claude", "2.1.328 (Claude Code)", func(_ *runnerfake.Runner, c *server.Config) {
		c.InstallDeps = func(context.Context, string, string, deps.SetupPlan) (deps.InstallResult, error) {
			installs.Add(1)
			return deps.InstallResult{}, nil
		}
	})
	awaitJudgeRun(t, h, fake, 1)

	cwd := fake.StartCwds(judgeLabel)[0]
	if got := judgeGit(t, cwd, "rev-parse", "HEAD"); got != trunk {
		t.Errorf("judge HEAD = %s, want trunk's commit %s", got, trunk)
	}
	if branch := judgeGit(t, cwd, "branch", "--show-current"); branch != "" {
		t.Errorf("judge checkout is on branch %q, want detached", branch)
	}
	if n := installs.Load(); n != 0 {
		t.Errorf("installs = %d, want none", n)
	}
	markJudgeReady(t, h)
	fake.Finish(judgeLabel)
}

func TestJudgeCheckout_WithoutGitRunsInTheProjectFolderAndKeepsIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	kept := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(kept, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	var followUp string
	h, fake, store := queueJudgesAt(t, dir, `,"vcs":"none"`, []string{"01"}, "claude", "2.1.328 (Claude Code)", func(_ *runnerfake.Runner, c *server.Config) {
		// An earlier judge's commit, from when the project had git.
		servertest.WriteTicketWith(t, c.TicketStore, "proj", "follow-ups", "07", "old", servertest.TicketOpts{})
		followUp = filepath.Join(c.TicketStore, "proj", "follow-ups", "issues", "07-old.md")
		if err := schema.UpdateTicket(followUp, func(tk *schema.Ticket) {
			tk.CurrentJudge, tk.JudgeCommit = "proj:epic-a/01", "abc1234"
		}); err != nil {
			t.Fatal(err)
		}
	})
	awaitJudgeRun(t, h, fake, 1)
	if tk, err := schema.ParseTicket(followUp); err != nil || tk.JudgeCommit != "" {
		t.Errorf("judge_commit = %q, %v; want none without git", tk.JudgeCommit, err)
	}
	if cwd := fake.StartCwds(judgeLabel)[0]; cwd != dir {
		t.Errorf("judge cwd = %s, want the project folder %s", cwd, dir)
	}

	markJudgeReady(t, h)
	path := filepath.Join(store, "proj", "epic-a", "issues", "01-judge.md")
	if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.IterationStatus = schema.IterationStatusFinished }); err != nil {
		t.Fatal(err)
	}
	fake.Finish(judgeLabel)
	waitJudgeTicket(t, store, "status: done")
	servertest.WaitFor(t, 10*time.Second, "the run to settle", func() bool { return len(h.Server.Runs()) == 0 })
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("project folder after the judge ended: %v", err)
	}
}

// A Judge holds the agent env variables ahead of gx's own entries, so its tool
// timeout wins over a row, and a name gx removes stays removed.
func TestJudgeLaunch_GetsTheVariablesAheadOfItsOwnEntries(t *testing.T) {
	t.Parallel()
	t.Run("claude", func(t *testing.T) {
		t.Parallel()
		_, fake, _ := queueJudge(t, "claude", "2.1.328 (Claude Code)")
		servertest.WaitFor(t, 10*time.Second, "the judge start", func() bool { return len(fake.StartOptions(judgeLabel)) == 1 })
		got := fake.StartOptions(judgeLabel)[0]
		if !slices.Contains(got.Env, "JUDGE_VAR=row") {
			t.Errorf("env %q lacks the row", got.Env)
		}
		if v := harness.LookupEnv(got.Env, "MCP_TIMEOUT"); v != "120000" {
			t.Errorf("MCP_TIMEOUT = %q, want gx's 120000 to win over the row", v)
		}
		if !slices.Equal(got.UnsetEnv, []string{"CLAUDE_CODE_PLUGIN_DIRS"}) {
			t.Errorf("UnsetEnv = %q, want the plugin dirs removed", got.UnsetEnv)
		}
	})
	t.Run("codex", func(t *testing.T) {
		t.Parallel()
		_, withLogin := withCodexLogin(t, true)
		_, fake, _ := queueJudge(t, "codex", "2.1.328 (Claude Code)", withLogin)
		servertest.WaitFor(t, 10*time.Second, "the judge start", func() bool { return len(fake.StartOptions(judgeLabel)) == 1 })
		got := fake.StartOptions(judgeLabel)[0]
		if !slices.Contains(got.Env, "JUDGE_VAR=row") {
			t.Errorf("env %q lacks the row", got.Env)
		}
		if !slices.Equal(got.UnsetEnv, []string{"CODEX_SQLITE_HOME"}) {
			t.Errorf("UnsetEnv = %q, want the sqlite home removed", got.UnsetEnv)
		}
	})
}

func judgeGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// withCodexLogin points the server at a Codex home of the person's, holding an
// auth.json when loggedIn.
func withCodexLogin(t *testing.T, loggedIn bool) (string, func(*runnerfake.Runner, *server.Config)) {
	t.Helper()
	login := t.TempDir()
	if loggedIn {
		if err := os.WriteFile(filepath.Join(login, "auth.json"), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return login, func(_ *runnerfake.Runner, c *server.Config) {
		servertest.WithEnv("CODEX_HOME=" + login)(c)
	}
}

// wantCodexJudgeStart checks one start of judge against the whole launch and
// returns the judge's own Codex home.
func wantCodexJudgeStart(t *testing.T, h *servertest.Harness, judge, login string, got agentrunner.StartOptions) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	args, err := judgeargs.CodexJudgeArgs(agent.JudgeLaunch{
		Model: "codex-judge", Effort: "medium", Exe: exe,
		Judge: judge, FollowUp: "proj:follow-ups/07",
		Socket:   server.SocketPath(h.StateDir),
		Checkout: got.Cwd, Env: harness.LaunchEnv(os.Environ(), got.Env),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Args, args) {
		t.Errorf("args = %q, want %q", got.Args, args)
	}
	if !got.OwnArgs || !slices.Equal(got.UnsetEnv, []string{"CODEX_SQLITE_HOME"}) {
		t.Errorf("OwnArgs = %v, UnsetEnv = %q; want own args without the sqlite home", got.OwnArgs, got.UnsetEnv)
	}
	prompt, err := skills.JudgePrompt(codexPartLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !got.PromptInArgs || got.Prompt != prompt {
		t.Errorf("PromptInArgs = %v, Prompt = %q; want the judge prompt in the arguments", got.PromptInArgs, got.Prompt)
	}
	if got.TurnStartTimeout != 140*time.Second {
		t.Errorf("TurnStartTimeout = %v, want 140s", got.TurnStartTimeout)
	}
	if !slices.Contains(got.Env, projects.AgentEnv+"=codex") {
		t.Errorf("env lacks the agent")
	}
	for _, unwanted := range agent.JudgeEnv() {
		if slices.Contains(got.Env, unwanted) {
			t.Errorf("env holds the claude entry %s", unwanted)
		}
	}
	home := harness.LookupEnv(got.Env, "CODEX_HOME")
	if !strings.HasPrefix(home, h.StateDir+string(filepath.Separator)) {
		t.Fatalf("CODEX_HOME = %q, want a dir under the state dir %s", home, h.StateDir)
	}
	if info, err := os.Stat(home); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("home = %v, %v; want a 0700 dir", info, err)
	}
	for _, name := range []string{"auth.json", "auth.lock"} {
		target, err := os.Readlink(filepath.Join(home, name))
		if want := filepath.Join(login, name); err != nil || target != want {
			t.Errorf("%s links to %q (%v), want %s", name, target, err, want)
		}
	}
	return home
}

// savedCodexHome is the Codex home in the lasting record of the judge.
func savedCodexHome(t *testing.T, h *servertest.Harness, judge string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(h.StateDir, "judges", url.QueryEscape(judge)+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		CodexHome string `json:"codex_home"`
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	return rec.CodexHome
}

func TestJudgeLaunch_CodexGetsItsOwnHome(t *testing.T) {
	t.Parallel()
	const first, second = "proj:epic-a/01", "proj:epic-a/02"
	const secondLabel = "epic-a-iter-02"
	login, setup := withCodexLogin(t, true)
	h, fake, _ := queueJudges(t, []string{"01", "02"}, "codex", "unknown", setup)
	// awaitRuns waits for both runs, the first judge on its start number starts.
	awaitRuns := func(starts int) {
		t.Helper()
		servertest.WaitFor(t, 10*time.Second, "both judge runs", func() bool {
			return len(fake.StartOptions(judgeLabel)) == starts && len(fake.Prompts(judgeLabel)) == 1 &&
				len(fake.Prompts(secondLabel)) == 1 && len(h.Server.Runs()) == 2 &&
				// A run is listed before its launch returns; the session comes with it.
				!slices.ContainsFunc(h.Server.Runs(), func(r runs.Run) bool { return r.Session.Label == "" })
		})
	}
	awaitRuns(1)
	home := wantCodexJudgeStart(t, h, first, login, fake.StartOptions(judgeLabel)[0])
	other := wantCodexJudgeStart(t, h, second, login, fake.StartOptions(secondLabel)[0])
	if home == other {
		t.Errorf("both judges got the home %q", home)
	}
	for _, run := range h.Server.Runs() {
		want := map[string]string{first: home, second: other}[run.Address]
		if run.CodexHome != want {
			t.Errorf("run %s home = %q, want %q", run.Address, run.CodexHome, want)
		}
		if got := savedCodexHome(t, h, run.Address); got != want {
			t.Errorf("record %s home = %q, want %q", run.Address, got, want)
		}
	}

	fake.SetCallErr(judgeLabel, agentrunner.ErrHolderDead)
	awaitRuns(2)
	if again := wantCodexJudgeStart(t, h, first, login, fake.StartOptions(judgeLabel)[1]); again != home {
		t.Errorf("relaunch home = %q, want %q", again, home)
	}
	markJudgeReady(t, h)
	fake.Finish(judgeLabel)
	fake.Finish(secondLabel)
}

func TestJudgeLaunch_RefusesCodexWithoutALoginFile(t *testing.T) {
	t.Parallel()
	_, setup := withCodexLogin(t, false)
	_, fake, store := queueJudge(t, "codex", "unknown", setup)
	const reason = "a keyring login is not visible in a judge's home"
	servertest.WaitFor(t, 10*time.Second, "a start or the reason", func() bool {
		return len(fake.StartOptions(judgeLabel)) > 0 || strings.Contains(readJudgeTicket(t, store), reason)
	})
	if starts := fake.StartOptions(judgeLabel); len(starts) != 0 {
		t.Fatalf("starts = %+v, want none", starts)
	}
	wantRefused(t, fake, store, reason)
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
	turnEndedUnready    = "launch failed: the judge's turn ended before gx_ready succeeded: its prompt was blocked or never ran"
	turnEndedUnanswered = "launch failed: the judge's turn ended before the model answered: its prompt was blocked or never ran"
	exitedUnready       = "launch failed: the judge agent exited before its first model request"
	noResult            = "the judge ended without a result"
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
	res, err := judges.New(judges.Deps{StateDir: h.StateDir}).Records.Ready(wirejudges.ReadyRequest{Judge: "proj:epic-a/01"})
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
			h, fake, store := queueJudge(t, "claude", "2.1.328 (Claude Code)", spentRetry(t))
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
	h, fake, store := queueJudge(t, "claude", "2.1.328 (Claude Code)", spentRetry(t), func(_ *runnerfake.Runner, c *server.Config) {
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
	for name, tc := range map[string]struct {
		err    error
		reason string
	}{
		"died": {agentrunner.SessionDied("claude exited (code 1)"), "agentrunner: session died: claude exited (code 1)"},
		// A session already gone when the wait looks for it.
		"not found": {agentrunner.ErrNotFound, "agentrunner: session not found"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, fake, store := queueJudge(t, "claude", "2.1.328 (Claude Code)", spentRetry(t), func(fake *runnerfake.Runner, _ *server.Config) {
				fake.DieAfterPrompt(judgeLabel, tc.err)
			})
			wantJudgePause(t, fake, store, exitedUnready+": "+tc.reason)
		})
	}
}

func TestJudgeStart_ExitDuringDeliveryFails(t *testing.T) {
	t.Parallel()
	_, _, store := queueJudge(t, "claude", "2.1.328 (Claude Code)", spentRetry(t), func(fake *runnerfake.Runner, _ *server.Config) {
		// Both StartAndPrompt attempts.
		fake.FailNextPrompts(judgeLabel, 2, fmt.Errorf("%w: claude exited", agentrunner.ErrNotDelivered))
	})
	waitJudgeTicket(t, store, "claude exited")
}

func TestJudgeStart_ReadyJudgeIsNoFailedStart(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328 (Claude Code)", spentRetry(t))
	awaitJudgeRun(t, h, fake, 1)
	markJudgeReady(t, h)
	fake.Finish(judgeLabel)
	wantJudgePause(t, fake, store, noResult)
	if body := readJudgeTicket(t, store); strings.Contains(body, "gx_ready") || strings.Contains(body, exitedUnready) {
		t.Errorf("ticket = %s, want no failed start", body)
	}
}

// Nothing marks a Codex judge ready, so a turn the model answered is no failed
// start.
func TestJudgeStart_CodexFinishedTurnIsNoFailedStart(t *testing.T) {
	t.Parallel()
	for name, state := range map[string]agentrunner.State{
		"idle": agentrunner.StateIdle,
		"done": agentrunner.StateDone,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, setup := withCodexLogin(t, true)
			h, fake, store := queueJudge(t, "codex", "unknown", setup, spentRetry(t))
			awaitJudgeRun(t, h, fake, 1)
			writeJudgeAnswer(t, fake.StartOptions(judgeLabel)[0])
			fake.SetState(judgeLabel, state, "")
			wantJudgePause(t, fake, store, noResult)
			if body := readJudgeTicket(t, store); strings.Contains(body, "launch failed") {
				t.Errorf("ticket = %s, want no failed start", body)
			}
		})
	}
}

func TestJudgeStart_CodexTurnEndingUnansweredFails(t *testing.T) {
	t.Parallel()
	for name, rollout := range map[string]bool{"no rollout": false, "rollout with no answer": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, setup := withCodexLogin(t, true)
			h, fake, store := queueJudge(t, "codex", "unknown", setup, spentRetry(t))
			awaitJudgeRun(t, h, fake, 1)
			if rollout {
				writeJudgeSession(t, fake.StartOptions(judgeLabel)[0], "")
			}
			fake.SetState(judgeLabel, agentrunner.StateIdle, "")
			wantJudgePause(t, fake, store, turnEndedUnanswered)
		})
	}
}

func TestJudgeStart_CodexExit(t *testing.T) {
	t.Parallel()
	const died = "agentrunner: session died: codex exited (code 1); screen: required MCP server failed"
	for name, tc := range map[string]struct {
		answered bool
		reason   string
	}{
		"before the first model request": {false, exitedUnready + ": " + died},
		"after the model answered":       {true, died},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, setup := withCodexLogin(t, true)
			h, fake, store := queueJudge(t, "codex", "unknown", setup, spentRetry(t))
			awaitJudgeRun(t, h, fake, 1)
			if tc.answered {
				writeJudgeAnswer(t, fake.StartOptions(judgeLabel)[0])
			}
			fake.SetCallErr(judgeLabel, agentrunner.SessionDied("codex exited (code 1); screen: required MCP server failed"))
			wantJudgePause(t, fake, store, tc.reason)
			if got := strings.Contains(readJudgeTicket(t, store), exitedUnready); got == tc.answered {
				t.Errorf("failed start = %v, want %v", got, !tc.answered)
			}
		})
	}
}

// writeJudgeAnswer writes the rollout of a Codex judge whose model answered one
// request.
func writeJudgeAnswer(t *testing.T, start agentrunner.StartOptions) {
	t.Helper()
	writeJudgeSession(t, start, `{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":10}}}}`+"\n")
}

// writeJudgeSession writes a Codex judge's rollout: its session_meta line and
// then events. With no events, the model never answered.
func writeJudgeSession(t *testing.T, start agentrunner.StartOptions, events string) {
	t.Helper()
	dir := filepath.Join(harness.LookupEnv(start.Env, "CODEX_HOME"), "sessions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta := fmt.Sprintf(`{"type":"session_meta","payload":{"cwd":%q,"source":"cli","timestamp":%q}}`,
		start.Cwd, time.Now().Format(time.RFC3339Nano))
	if err := os.WriteFile(filepath.Join(dir, "rollout.jsonl"), []byte(meta+"\n"+events), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Ready belongs to one session: a relaunch must earn it again.
func TestJudgeStart_RelaunchClearsReady(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328 (Claude Code)", spentRetry(t))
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

// spentRetry is a setup that uses up the judge's retry before its first launch,
// so that one failure pauses it.
func spentRetry(t *testing.T) func(*runnerfake.Runner, *server.Config) {
	return func(_ *runnerfake.Runner, c *server.Config) {
		ev := ticketlog.LogEvent{Type: ticketlog.EventJudgeAttemptFailed, By: ticketlog.SourceGx}
		if _, err := ticketlog.AppendLog(judgePath(c.TicketStore), ev); err != nil {
			t.Fatal(err)
		}
	}
}

// wantRefused waits for the judge to pause for reason and checks no agent
// started.
func wantRefused(t *testing.T, fake *runnerfake.Runner, store, reason string) {
	t.Helper()
	waitRetryExhausted(t, store)
	waitJudgeTicket(t, store, reason)
	if starts := fake.StartOptions(judgeLabel); len(starts) != 0 {
		t.Errorf("starts = %+v, want none", starts)
	}
}
