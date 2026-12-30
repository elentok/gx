package designflows

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/checkstatus"
	"github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/transcript"
)

// Large: a refused finish followed by an ask could pause without the self-reported reason or open round, which only a live agent and server show.
func TestRefusedAskScenario_RefusedFinishThenAskPausesSelfReported(t *testing.T) {
	t.Parallel()
	r := start(t, "refused-ask")
	const addr = "demo:refused-epic/01"
	// Each check runs a gx subprocess, so it polls once a second.
	if !testutil.Poll(60*time.Second, time.Second, func() bool { return r.TicketStatus(t, addr) == "needs-answer" }) {
		t.Logf("history: %+v", r.History(t, addr).Events)
		t.Fatalf("ticket %s is %q, want needs-answer", addr, r.TicketStatus(t, addr))
	}
	d := r.Detail(t, addr)
	if d.PauseReason != "self-reported" || d.Latest == nil {
		t.Errorf("pause_reason = %q, latest = %v; want self-reported with an open round", d.PauseReason, d.Latest)
	}
	r.Stop(t)
}

// waitBlockedSession waits for the ticket's agent to sit on a blocked pane. It
// stops there: the 15 s dwell before the pause is covered by the injected-Sleep
// tests in ralphloop and by the Playwright pause and codex flows.
func (r *running) waitBlockedSession(t *testing.T, addr string) {
	t.Helper()
	var list []wire.SessionInfo
	if !testutil.Poll(60*time.Second, time.Second, func() bool {
		list = nil
		if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(list, func(s wire.SessionInfo) bool {
			return s.Ticket == addr && s.Status.State == wire.SessionBlocked
		})
	}) {
		t.Fatalf("no blocked session on %s; sessions = %+v", addr, list)
	}
}

// Large: a codex model error could go unseen by the server instead of leaving the agent blocked, which only a live codex pane shows.
func TestCodexErrorScenario_ModelErrorLeavesTheAgentBlocked(t *testing.T) {
	t.Parallel()
	r := start(t, "codex-error")
	r.waitBlockedSession(t, "demo:codex-error-epic/01")
	r.Stop(t)
}

// Large: the usage sample could fail to reach the server's queue decision, which only the live server and its explain output show.
func TestUsageGatedScenario_ServerSeesTheUsageSample(t *testing.T) {
	t.Parallel()
	r := start(t, "usage-gated")
	const gated = "demo:gated-epic/01"
	if !testutil.Poll(60*time.Second, time.Second, func() bool {
		return strings.Contains(r.ExplainText(t, gated), "Claude usage: 99% of the weekly limit")
	}) {
		t.Fatalf("explain %s = %q, want the usage gate", gated, r.ExplainText(t, gated))
	}
	r.Stop(t)
}

const (
	pausedEpic  = "demo:paused-epic/"
	approveAddr = "demo:approve-epic/01"
)

// Large: a pause could show the wrong reason or offer the wrong recovery action once the live server derives it from real ticket logs and git.
func TestPausedScenario_OneTicketPerRecoveryPath(t *testing.T) {
	t.Parallel()
	r := readView(t, "paused")
	cases := []struct {
		id, reason, action string
	}{
		{"03", "self-reported", wire.ActionAnswer},
		{"04", "ambiguous-base", wire.ActionChooseBase},
		{"05", "merge-conflict", wire.ActionMerge},
		{"06", "zero-commit", wire.ActionRetry},
	}
	for _, c := range cases {
		d := r.Detail(t, pausedEpic+c.id)
		if d.PauseReason != c.reason || d.PauseLabel == "" {
			t.Errorf("%s: reason %q label %q, want reason %q", c.id, d.PauseReason, d.PauseLabel, c.reason)
		}
		if !slices.Contains(d.Actions, c.action) {
			t.Errorf("%s: actions = %v, want %q", c.id, d.Actions, c.action)
		}
	}
	if bases := r.Detail(t, pausedEpic+"04").Bases; !slices.Equal(bases, []string{"01", "02"}) {
		t.Errorf("choose-base bases = %v, want 01 and 02", bases)
	}

	repair := r.Detail(t, pausedEpic+"07")
	if repair.PauseReason != "iteration-error" || repair.Status != "needs-repair" {
		t.Errorf("repair ticket: reason %q status %q, want iteration-error and needs-repair", repair.PauseReason, repair.Status)
	}

	d := r.WaitPermission(t, approveAddr)
	if d.Permission.Tool != "Bash command" || d.Permission.Description != agentfake.PermissionCommand || !slices.Contains(d.Actions, wire.ActionApprove) {
		t.Errorf("approve ticket: permission %+v actions %v, want the Bash prompt and approve", d.Permission, d.Actions)
	}
}

// roundTypes is the event type of each pause round in the ticket's log.
func roundTypes(t *testing.T, root, project, epic, id string) []string {
	t.Helper()
	paths, _ := filepath.Glob(filepath.Join(root, "data", "gx", "tickets", project, epic, "issues", id+"-*.md"))
	if len(paths) != 1 {
		t.Fatalf("ticket files for %s = %v", id, paths)
	}
	evs, err := ticketlog.ReadLog(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	var types []string
	for _, round := range ticketlog.AllRounds(evs) {
		types = append(types, round.Question.Type)
	}
	return types
}

// Large: a pause could write a question round where a repair round belongs, or the reverse, which only the real ticket log written by the server shows.
func TestPausedScenario_EachPauseHasTheRoundOfItsKind(t *testing.T) {
	t.Parallel()
	r := readView(t, "paused")
	// A question only where the reply goes to the agent.
	for id, want := range map[string]string{
		"03": ticketlog.EventPauseQuestion,
		"04": ticketlog.EventPauseQuestion,
		"05": ticketlog.EventPauseRepair,
		"06": ticketlog.EventPauseQuestion,
		"07": ticketlog.EventPauseRepair,
		"08": ticketlog.EventPauseRepair,
		"09": ticketlog.EventPauseRepair,
	} {
		if got := roundTypes(t, r.Root(), "demo", "paused-epic", id); !slices.Equal(got, []string{want}) {
			t.Errorf("%s rounds = %v, want [%s]", id, got, want)
		}
	}
	if d := r.Detail(t, pausedEpic+"09"); d.Recommendation == nil || d.Recommendation.Verb != wire.ActionRetry {
		t.Errorf("09 recommendation = %+v, want retry", d.Recommendation)
	}
	repo := r.Repo()
	if out, err := exec.Command("git", "-C", repo, "rev-parse", "--verify", "ralph-loop/paused-epic-item-05").CombinedOutput(); err != nil {
		t.Errorf("05 has no iteration branch: %v\n%s", err, out)
	}
}

func TestDirtyTrunkScenario_RootPausedOnADirtyCheckout(t *testing.T) {
	t.Parallel()
	r := start(t, "dirty-trunk")
	repo := filepath.Join(filepath.Dir(filepath.Dir(r.StateDir)), "repo")
	status, err := exec.Command("git", "-C", repo, "status", "--porcelain").Output()
	if err != nil || !strings.Contains(string(status), "same.txt") {
		t.Errorf("trunk status = %q, %v; want a dirty same.txt", status, err)
	}
	var found bool
	for _, c := range r.cardsOf(t) {
		if c.Name == "dirty-epic" {
			found = true
			if c.MergeBlockKind != "dirty-trunk" || c.Section != wire.SectionNeedsYou {
				t.Errorf("dirty-epic card = %+v, want a needs-you card blocked on dirty-trunk", c)
			}
		}
	}
	if !found {
		t.Error("no dirty-epic card")
	}
	r.Stop(t)
}

func TestSquashMergeScenario_MergeGivesMainOneCommit(t *testing.T) {
	t.Parallel()
	r := start(t, "squash-merge")
	repo := filepath.Join(filepath.Dir(filepath.Dir(r.StateDir)), "repo")
	rev := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	cards := r.cardsOf(t)
	if len(cards) != 1 || cards[0].State != wire.EpicListAwaitingMerge {
		t.Fatalf("cards = %+v, want one awaiting merge", cards)
	}
	main := rev("rev-parse", "main")

	r.Web(t).Post(t, "/v1/epics/merge", map[string]string{"address": "demo:squash-epic", "state": string(wire.EpicStateAwaitingMerge)})

	if got := rev("rev-list", "--count", main+"..main"); got != "1" {
		t.Errorf("new commits on main = %s, want 1", got)
	}
	r.Stop(t)
}

// Large: a web recovery button could post to a route that does not clear its pause, which only the real web routes against the live server show.
func TestPausedScenario_WebRecoveryClearsEachPause(t *testing.T) {
	t.Parallel()
	r := start(t, "paused")
	w := r.Web(t)

	// The route each verb's button posts to, as webui/src/ticket/recover.ts has it.
	routes := map[string]string{
		wire.ActionAnswer:     "/v1/tickets/answer",
		wire.ActionResume:     "/v1/tickets/resume",
		wire.ActionChooseBase: "/v1/tickets/resume",
		wire.ActionRetry:      "/v1/tickets/retry",
		wire.ActionMerge:      "/v1/tickets/merge",
	}
	ids := []string{"03", "04", "05", "06", "07", "08", "09"}
	for _, id := range ids {
		d := r.Detail(t, pausedEpic+id)
		if len(d.Actions) == 0 {
			t.Fatalf("%s has no actions: %+v", id, d)
		}
		verb := d.Actions[0]
		body := map[string]any{"address": d.Address, "state": d.State}
		switch verb {
		case wire.ActionAnswer:
			body["text"] = "go ahead"
		case wire.ActionChooseBase:
			body["base"] = "01"
		}
		w.Post(t, routes[verb], body)
	}
	for _, id := range ids {
		// A merge lands the ticket and a retry relaunches it, so only the pause is checked.
		if d := r.Detail(t, pausedEpic+id); d.Status == "needs-answer" || d.Status == "needs-repair" {
			t.Errorf("%s is still %q (reason %q) after its recovery", id, d.Status, d.PauseReason)
		}
	}

	p := r.WaitPermission(t, approveAddr).Permission
	w.Post(t, "/v1/agents/answer", map[string]any{"address": approveAddr, "decision": "allow", "request_id": p.RequestID})
	if d := r.Detail(t, approveAddr); d.Permission != nil {
		t.Errorf("permission after approve = %+v, want it cleared", d.Permission)
	}
	r.Stop(t)
}

// checksOf is `gx server checks --json`, by project.
func (r *running) checksOf(t *testing.T) map[string]checkstatus.ProjectChecks {
	t.Helper()
	var st checkstatus.ChecksStatus
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "checks", "--json")), &st); err != nil {
		t.Fatal(err)
	}
	out := map[string]checkstatus.ProjectChecks{}
	for _, p := range st.Projects {
		out[p.Project] = p
	}
	return out
}

func kindOf(p checkstatus.ProjectChecks, kind string) checkstatus.KindCheck {
	for _, k := range p.Kinds {
		if k.Kind == kind {
			return k
		}
	}
	return checkstatus.KindCheck{}
}

func TestChecksMissingScenarioReportsBothProjectsMissing(t *testing.T) {
	t.Parallel()
	got := start(t, "checks-missing").checksOf(t)
	if !got["demo"].Missing || !got["auto"].Missing {
		t.Fatalf("want demo and auto missing, got %+v", got)
	}
	test := kindOf(got["demo"], "test")
	if test.Recommended == nil || test.Recommended.Source != "Makefile · test" {
		t.Errorf("demo test recommendation = %+v", test.Recommended)
	}
	if tc := kindOf(got["demo"], "typecheck"); tc.Recommended != nil {
		t.Errorf("demo typecheck should have no candidate, got %+v", tc.Recommended)
	}
}

// Large: a plain chat could start no turn or die at once, which only a live agent and server show.
func TestChecksMissingScenarioTakesAScanChatTurn(t *testing.T) {
	t.Parallel()
	r := start(t, "checks-missing")
	var created wire.SessionResult
	r.Web(t).PostInto(t, "/v1/sessions/create", wire.CreateSessionRequest{Project: "demo", Dir: r.Repo(), Prompt: "/gx-project demo"}, &created)
	if created.Session == nil {
		t.Fatalf("create = %+v, want a session", created)
	}
	id := created.Session.ID

	var list []wire.SessionInfo
	if !testutil.Poll(20*time.Second, 200*time.Millisecond, func() bool {
		list = r.sessionsOf(t)
		return len(list) == 1 && !list[0].RunStartedAt.IsZero() && list[0].Status.State == wire.SessionIdle
	}) {
		t.Fatalf("sessions = %+v; want one session, idle after a turn", list)
	}

	// Only the chat knob answers a plain prompt, which is how the chat is shown to work.
	r.Gx(t, "agents", "prompt", id, "hello")
	var chat wire.SessionChatResponse
	if !testutil.Poll(20*time.Second, 200*time.Millisecond, func() bool {
		chat = wire.SessionChatResponse{}
		if err := json.Unmarshal([]byte(r.Gx(t, "agents", "chat", id, "--json")), &chat); err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(chat.Messages, func(m wire.SessionChatMessage) bool { return m.Role == transcript.ChatRoleAgent })
	}) {
		t.Fatalf("chat = %+v; want an agent reply", chat.Messages)
	}
	r.Stop(t)
}

// Large: the seeded logout could not reach the live server's login state, or could hide the missing checks.
func TestChecksMissingLoggedOutScenarioShowsClaudeLoggedOut(t *testing.T) {
	t.Parallel()
	r := start(t, "checks-missing-logged-out")
	var snap wire.Snapshot
	r.Web(t).Get(t, "/v1/snapshot", &snap)
	if snap.ClaudeLogin == nil || snap.ClaudeLogin.State != claudelogin.ClaudeLoginStateLoggedOut {
		t.Errorf("claude_login = %+v, want logged out", snap.ClaudeLogin)
	}
	got := r.checksOf(t)
	if !got["demo"].Missing || !got["auto"].Missing {
		t.Fatalf("want demo and auto missing, got %+v", got)
	}
	if test := kindOf(got["demo"], "test"); test.Recommended == nil || test.Recommended.Source != "Makefile · test" {
		t.Errorf("demo test recommendation = %+v", test.Recommended)
	}
}

// Large: the live session list could group, order or flag sessions wrongly across projects and a worktree, which a smaller test with fixed sessions cannot see.
func TestAgentsScenario_EightSessionsInThreeProjectsAndAWorktree(t *testing.T) {
	t.Parallel()
	r := start(t, "agents")
	var list []wire.SessionInfo
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	type row struct {
		project, harness, state string
		design, unread          bool
		actionable              string
	}
	var got []row
	for _, s := range list {
		got = append(got, row{s.Project, s.Harness, s.Status.State, s.Design, s.Unread.Unread, s.Actionable.Reason})
	}
	want := []row{
		{"demo", "claude", wire.SessionIdle, false, false, ""},
		{"demo", "claude", wire.SessionWorking, false, false, ""},
		{"demo", "claude", wire.SessionIdle, true, false, "needs a decision"},
		{"demo", "codex", wire.SessionIdle, false, false, ""},
		{"other", "claude", wire.SessionIdle, false, true, ""},
		{"other", "claude", wire.SessionIdle, false, false, "needs a decision"},
		{"site", "claude", wire.SessionIdle, true, false, ""},
		{"site", "claude", wire.SessionExited, false, false, ""},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("sessions = %+v\nwant     %+v", got, want)
	}
	if list[7].Exit != wire.SessionExitCrashed {
		t.Errorf("c2 exit = %q, want crashed", list[7].Exit)
	}
	chatLen := func(i int) int {
		var chat wire.SessionChatResponse
		if err := json.Unmarshal([]byte(r.Gx(t, "agents", "chat", list[i].ID, "--json")), &chat); err != nil {
			t.Fatal(err)
		}
		return len(chat.Messages)
	}
	if chatLen(0) == 0 {
		t.Error("a1 has no chat messages")
	}
	if n := chatLen(5); n != 0 {
		t.Errorf("b2 has %d chat messages, want none", n)
	}

	var projects []wire.ProjectWorktrees
	if err := json.Unmarshal([]byte(r.Gx(t, "project", "worktrees", "--json")), &projects); err != nil {
		t.Fatal(err)
	}
	for _, p := range projects {
		if p.Project == "demo" && p.Root != "" && len(p.Worktrees) == 1 && strings.HasSuffix(p.Worktrees[0], "feature") {
			return
		}
	}
	t.Errorf("project worktrees = %+v, want demo with its root and one worktree", projects)
}

// Large: a real pane that failed could be classified as the wrong failure kind, which only the live server reading the pane shows.
func TestAgentsFailuresScenario_OneSessionPerFailureKind(t *testing.T) {
	t.Parallel()
	r := start(t, "agents-failures")
	var list []wire.SessionInfo
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, s := range list {
		if s.Failure == nil {
			t.Fatalf("session %s has no failure: %+v", s.ID, s.Status)
		}
		kinds = append(kinds, s.Failure.Kind)
		if s.Failure.Kind == wire.FailureKindRateLimit && !strings.Contains(s.Failure.Text, "resets at") {
			t.Errorf("rate-limit text = %q, want it to say when the limit resets", s.Failure.Text)
		}
	}
	want := []string{wire.FailureKindStalled, wire.FailureKindAuth, wire.FailureKindRateLimit, wire.FailureKindBlocked}
	if !slices.Equal(kinds, want) {
		t.Fatalf("failure kinds = %v, want %v", kinds, want)
	}
}

// Large: a started scenario could report its project checks as missing to the live server, which a smaller test without the real project setup cannot see.
func TestOtherScenariosReportNoMissingChecks(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"united", "empty"} {
		for p, c := range start(t, name).checksOf(t) {
			if c.Missing {
				t.Errorf("%s: project %s reports missing checks", name, p)
			}
		}
	}
}

// Large: a rejected first prompt could go unnoticed instead of showing as an unknown command failure, which only a live agent and server show.
func TestRejectedFirstPromptScenario_TheSessionShowsAnUnknownCommandFailure(t *testing.T) {
	t.Parallel()
	r := start(t, "rejected-first-prompt")
	var list []wire.SessionInfo
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("sessions = %d, want 1", len(list))
	}
	got := list[0].Actionable
	if !got.GxRaised || got.Kind != wire.DeliveryUnknownCommand {
		t.Errorf("actionable = %+v, want a gx-raised %s", got, wire.DeliveryUnknownCommand)
	}
	r.Stop(t)
}
