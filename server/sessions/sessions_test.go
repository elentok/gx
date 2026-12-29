package sessions_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/designs/drafts"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

func TestCreateSession_StartsHolderAndListsSession(t *testing.T) {
	t.Parallel()
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	evs, err := h.Client.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()

	res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{
		Project: "proj", Dir: dir, Name: "spike", Ticket: "proj:epic/01",
		Harness: string(agentfake.HarnessKind), Cols: 90, Rows: 30,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Refused || res.Session == nil || res.Session.ID == "" {
		t.Fatalf("create = %+v, want a session", res)
	}
	id := res.Session.ID
	servertest.WaitForEvent(ctx, t, evs, wire.EventSessionChanged, id)

	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Sessions) != 1 {
		t.Fatalf("snapshot sessions = %+v, want one", snap.Sessions)
	}
	got := snap.Sessions[0]
	want := wire.SessionInfo{
		ID: id, Name: "spike", Project: "proj", Dir: dir, Harness: string(agentfake.HarnessKind),
		Ticket: "proj:epic/01", Status: wire.SessionStatus{State: wire.SessionStarting},
	}
	got.StatusChangedAt = time.Time{}
	if got.ID != want.ID || got.Name != want.Name || got.Project != want.Project || got.Dir != want.Dir ||
		got.Harness != want.Harness || got.Ticket != want.Ticket || got.Status != want.Status {
		t.Errorf("snapshot session = %+v, want %+v", got, want)
	}
	list, err := h.Client.Sessions.List(ctx)
	if err != nil || len(list) != 1 || list[0].ID != id {
		t.Errorf("sessions = %+v, %v; want %s", list, err, id)
	}

	sessionDir := filepath.Join(h.SessionsDir, id)
	data, err := os.ReadFile(filepath.Join(sessionDir, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string]any
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]any{"project": "proj", "dir": dir, "name": "spike", "ticket": "proj:epic/01", "harness": string(agentfake.HarnessKind), "cols": 90.0, "rows": 30.0} {
		if meta[k] != v {
			t.Errorf("meta[%s] = %v, want %v", k, meta[k], v)
		}
	}
	if meta["conversation_id"] == "" || meta["conversation_id"] == nil {
		t.Error("meta has no conversation id")
	}

	if c := waitForHolder(t, sessionDir); c.ChildPID() == 0 {
		t.Error("holder reports no child")
	}
	if runs := h.Server.Runs(); len(runs) != 0 {
		t.Errorf("runs = %+v, want none", runs)
	}
	if _, err := os.Stat(filepath.Join(h.StateDir, "agents")); !os.IsNotExist(err) {
		t.Errorf("loop agents root exists (%v); a session must not use it", err)
	}
}

func uniqueNameReq(name string, t *testing.T) wire.CreateSessionRequest {
	return wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Name: name, UniqueName: true, Harness: string(agentfake.HarnessKind)}
}

func TestCreateSession_ConcurrentUniqueNamesMakeOneSession(t *testing.T) {
	t.Parallel()
	h, ctx, _, _, _ := startFakeSession(t)
	results := make([]wire.SessionResult, 4)
	var wg sync.WaitGroup
	for i := range results {
		req := uniqueNameReq("fixer", t)
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := h.Client.Sessions.Create(ctx, req)
			if err != nil {
				t.Error(err)
			}
			results[i] = res
		}()
	}
	wg.Wait()
	made, refused := 0, 0
	for _, res := range results {
		switch {
		case res.Session != nil:
			made++
		case res.Refused && res.Reason == wire.ReasonSessionNameTaken:
			refused++
		}
	}
	if made != 1 || refused != len(results)-1 {
		t.Errorf("made %d, refused %d of %+v; want 1 made, rest %s", made, refused, results, wire.ReasonSessionNameTaken)
	}
}

func TestCreateSession_UniqueNameIgnoresAnExitedSession(t *testing.T) {
	t.Parallel()
	h, ctx, evs, _, _ := startFakeSession(t)
	first, err := h.Client.Sessions.Create(ctx, uniqueNameReq("fixer", t))
	if err != nil || first.Session == nil {
		t.Fatalf("create first = %+v, %v", first, err)
	}
	id := first.Session.ID
	waitForHolder(t, filepath.Join(h.SessionsDir, id))
	if res, err := h.Client.Sessions.Stop(ctx, id); err != nil || res.Refused {
		t.Fatalf("stop = %+v, %v", res, err)
	}
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })

	second, err := h.Client.Sessions.Create(ctx, uniqueNameReq("fixer", t))
	if err != nil || second.Session == nil {
		t.Errorf("create next to the exited one = %+v, %v; want a session", second, err)
	}
}

func TestCreateSession_TypedNameStaysNonUniqueWithoutTheOption(t *testing.T) {
	t.Parallel()
	h, ctx, _, _, _ := startFakeSession(t)
	for range 2 {
		req := uniqueNameReq("twin", t)
		req.UniqueName = false
		if res, err := h.Client.Sessions.Create(ctx, req); err != nil || res.Session == nil {
			t.Fatalf("create = %+v, %v; want a session", res, err)
		}
	}
}

func TestCreateSession_RefusesBadRequests(t *testing.T) {
	t.Parallel()
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	ctx := context.Background()
	for name, tc := range map[string]struct {
		req    wire.CreateSessionRequest
		reason string
	}{
		"no project":      {wire.CreateSessionRequest{Dir: t.TempDir()}, wire.ReasonSessionBadRequest},
		"missing dir":     {wire.CreateSessionRequest{Project: "p", Dir: filepath.Join(t.TempDir(), "gone")}, wire.ReasonSessionBadRequest},
		"unknown harness": {wire.CreateSessionRequest{Project: "p", Dir: t.TempDir(), Harness: "nope"}, wire.ReasonSessionUnknownHarness},
	} {
		res, err := h.Client.Sessions.Create(ctx, tc.req)
		if err != nil {
			t.Fatal(err)
		}
		if !res.Refused || res.Reason != tc.reason {
			t.Errorf("%s: create = %+v, want refused %s", name, res, tc.reason)
		}
	}
	if list, _ := h.Client.Sessions.List(ctx); len(list) != 0 {
		t.Errorf("sessions = %+v, want none", list)
	}
}

func TestSessionStatus_FollowsHolderWatch(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startFakeSession(t)

	var last time.Time
	for _, step := range []struct {
		report agentfake.Control
		want   wire.SessionStatus
	}{
		{agentfake.Control{State: "done"}, wire.SessionStatus{State: wire.SessionIdle}},
		{agentfake.Control{State: "working"}, wire.SessionStatus{State: wire.SessionWorking}},
		{agentfake.Control{State: "blocked", Kind: "permission", Message: "run ls?"},
			wire.SessionStatus{State: wire.SessionBlocked, Kind: "permission", Message: "run ls?"}},
		{agentfake.Control{State: "done"}, wire.SessionStatus{State: wire.SessionIdle}},
	} {
		step.report.Action = agentfake.ActionReport
		if err := agentfake.SendProgramControl(conv, step.report); err != nil {
			t.Fatal(err)
		}
		got := waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status == step.want })
		if !got.StatusChangedAt.After(last) {
			t.Errorf("%s: status changed at %v, not after %v", step.want.State, got.StatusChangedAt, last)
		}
		last = got.StatusChangedAt
		if saved := readMeta(t, h, id); saved["status"].(map[string]any)["state"] != step.want.State {
			t.Errorf("%s: saved status = %v", step.want.State, saved["status"])
		}
	}

	if err := agentfake.SendProgramControl(conv, agentfake.Control{Action: agentfake.ActionConversation, ConversationID: "conv-2"}); err != nil {
		t.Fatal(err)
	}
	waitForSession(ctx, t, h, evs, id, func(wire.SessionInfo) bool {
		return readMeta(t, h, id)["conversation_id"] == "conv-2"
	})
}

func TestSessionStatus_ExitedCleanOrCrashed(t *testing.T) {
	t.Parallel()
	for name, code := range map[string]int{wire.SessionExitClean: 0, wire.SessionExitCrashed: 1} {
		t.Run(name, func(t *testing.T) {
			h, ctx, evs, id, conv := startFakeSession(t)
			if err := agentfake.SendProgramControl(conv, agentfake.Control{Action: agentfake.ActionExit, Code: code}); err != nil {
				t.Fatal(err)
			}
			got := waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
			if got.Exit != name {
				t.Errorf("exit = %q, want %q", got.Exit, name)
			}
			if saved := readMeta(t, h, id); saved["exit"] != name {
				t.Errorf("saved exit = %v, want %s", saved["exit"], name)
			}
		})
	}
}

func TestSessionStatus_HolderDeathIsCrashed(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, _ := startFakeSession(t)
	child := killHolder(t, h, id)
	t.Cleanup(func() { _ = syscall.Kill(-child, syscall.SIGKILL) })
	got := waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
	if got.Exit != wire.SessionExitCrashed || !got.Unread.Unread {
		t.Errorf("session = %+v, want exited crashed and unread", got)
	}
}

func TestStop_DraftKeyRefused(t *testing.T) {
	t.Parallel()
	h := servertest.Start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := h.Client.Sessions.Stop(ctx, drafts.MemberKey("0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Refused {
		t.Errorf("stop of a draft key = %+v, want refused", res)
	}
}

func TestStopSession_ExitsCleanAndStopped(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, _ := startFakeSession(t)
	dir := filepath.Join(h.SessionsDir, id)
	waitForHolder(t, dir)

	res, err := h.Client.Sessions.Stop(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if res.Refused {
		t.Fatalf("stop = %+v, want it to succeed", res)
	}
	got := waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
	if got.Exit != wire.SessionExitClean || !got.Stopped || got.Unread.Unread {
		t.Errorf("stopped session = %+v, want exited clean, stopped and read", got)
	}
	if _, err := holder.DialHolder(dir); err == nil {
		t.Error("holder still serves after stop")
	}
	if _, err := os.Stat(filepath.Join(dir, holder.LastScreenFile)); err != nil {
		t.Errorf("last screen not kept: %v", err)
	}

	res, err = h.Client.Sessions.Stop(ctx, id)
	if err != nil || !res.Refused || res.Reason != wire.ReasonSessionNotLive {
		t.Errorf("stop again = %+v, %v; want refused %s", res, err, wire.ReasonSessionNotLive)
	}
}

// A stop right after create comes before the holder opens its socket; the
// holder must still be stopped, not left running.
func TestStopSession_StopsAHolderStillStarting(t *testing.T) {
	t.Parallel()
	h, ctx, _, id, _ := startFakeSession(t)
	dir := filepath.Join(h.SessionsDir, id)

	res, err := h.Client.Sessions.Stop(ctx, id)
	if err != nil || res.Refused {
		t.Fatalf("stop = %+v, %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(dir, holder.ExitCodeFile)); err != nil {
		t.Errorf("holder saved no exit by the time stop returned: %v", err)
	}
	servertest.WaitFor(t, 5*time.Second, "the holder to stop serving", func() bool {
		_, err := holder.DialHolder(dir)
		return err != nil
	})
}

// A test killed before its cleanup runs must not leave its holders running:
// a test holder exits once the test process is gone.
func TestTestHolder_ExitsWithItsTestProcess(t *testing.T) {
	t.Parallel()
	test := exec.Command("sleep", "60")
	if err := test.Start(); err != nil {
		t.Fatal(err)
	}
	// The holder watches this stand-in for the test process.
	h, _, _, id, conv := startFakeSession(t, servertest.WithEnv(servertest.TestPidEnv+"="+strconv.Itoa(test.Process.Pid)))
	waitForHolder(t, filepath.Join(h.SessionsDir, id))

	_ = test.Process.Kill()
	_ = test.Wait()
	// The holder and its program both carry the conversation id.
	if !servertest.Poll(5*time.Second, func() bool { return exec.Command("pgrep", "-f", conv).Run() != nil }) {
		_ = exec.Command("pkill", "-f", conv).Run()
		t.Fatal("the session's holder outlived its test")
	}
}

func TestRemoveSession_RefusedWhileLiveThenDeletesDir(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, _ := startFakeSession(t)
	dir := filepath.Join(h.SessionsDir, id)

	res, err := h.Client.Sessions.Remove(ctx, id)
	if err != nil || !res.Refused || res.Reason != wire.ReasonNeedsYes {
		t.Fatalf("remove live = %+v, %v; want refused %s", res, err, wire.ReasonNeedsYes)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("refused remove touched the state dir: %v", err)
	}

	if res, err := h.Client.Sessions.Stop(ctx, id); err != nil || res.Refused {
		t.Fatalf("stop = %+v, %v", res, err)
	}
	res, err = h.Client.Sessions.Remove(ctx, id)
	if err != nil || res.Refused {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventSessionChanged, id)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("state dir after remove: %v, want gone", err)
	}
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Sessions) != 0 {
		t.Errorf("snapshot sessions = %+v, want none", snap.Sessions)
	}

	res, err = h.Client.Sessions.Remove(ctx, id)
	if err != nil || !res.Refused || res.Reason != wire.ReasonSessionUnknown {
		t.Errorf("remove gone = %+v, %v; want refused %s", res, err, wire.ReasonSessionUnknown)
	}
}

func TestRemoveExited_DryRunListsThenSweepsOnlyExited(t *testing.T) {
	t.Parallel()
	h, ctx, evs, exited, conv := startFakeSession(t)
	res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || res.Session == nil {
		t.Fatalf("create live = %+v, %v", res, err)
	}
	live := res.Session.ID
	report(t, conv, agentfake.Control{State: "working"})
	waitForSession(ctx, t, h, evs, exited, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	if res, err := h.Client.Sessions.ReportStep(ctx, wire.ReportStepRequest{ID: exited, Step: "resolve-tickets", Title: "Add the cache"}); err != nil || res.Refused {
		t.Fatalf("report step = %+v, %v", res, err)
	}
	// The report reaches spend.db only when the session goes idle.
	report(t, conv, agentfake.Control{State: "done"})
	waitForSession(ctx, t, h, evs, exited, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	servertest.StopFakeSession(ctx, t, h, evs, exited)

	dry, err := h.Client.Sessions.RemoveExited(ctx, true)
	if err != nil || !dry.DryRun || len(dry.Removed) != 1 || dry.Removed[0] != exited {
		t.Fatalf("dry run = %+v, %v; want only %s", dry, err, exited)
	}
	if _, err := os.Stat(filepath.Join(h.SessionsDir, exited)); err != nil {
		t.Fatalf("dry run touched the exited state dir: %v", err)
	}

	got, err := h.Client.Sessions.RemoveExited(ctx, false)
	if err != nil || got.DryRun || len(got.Removed) != 1 || got.Removed[0] != exited {
		t.Fatalf("sweep = %+v, %v; want only %s", got, err, exited)
	}
	if _, err := os.Stat(filepath.Join(h.SessionsDir, exited)); !os.IsNotExist(err) {
		t.Errorf("exited state dir after sweep: %v, want gone", err)
	}
	if _, err := os.Stat(filepath.Join(h.SessionsDir, live)); err != nil {
		t.Errorf("sweep touched the live session: %v", err)
	}
	if r := lastStored(t, h.StateDir, exited); r.Step != "resolve-tickets" {
		t.Errorf("stored report after sweep = %+v, want the step kept", r)
	}
}

func TestFirstPrompt_WaitsOutBlockedThenTypedAtIdle(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startFakeSessionWith(t, wire.CreateSessionRequest{Prompt: "fix the bug"})
	holder := waitForHolder(t, filepath.Join(h.SessionsDir, id))

	report(t, conv, agentfake.Control{State: "blocked", Kind: "permission", Message: "trust?"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionBlocked })
	if screenHas(t, holder, "fix the bug") {
		t.Fatal("first prompt typed while Blocked")
	}

	report(t, conv, agentfake.Control{State: "done"})
	waitForScreen(t, holder, "fix the bug")
	if _, ok := readMeta(t, h, id)["first_prompt"]; ok {
		t.Error("first prompt still saved after it was typed")
	}
}

func TestFirstPrompt_DroppedOnExit(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startFakeSessionWith(t, wire.CreateSessionRequest{Prompt: "fix the bug"})
	if readMeta(t, h, id)["first_prompt"] != "fix the bug" {
		t.Fatal("first prompt not saved")
	}
	if err := agentfake.SendProgramControl(conv, agentfake.Control{Action: agentfake.ActionExit}); err != nil {
		t.Fatal(err)
	}
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
	if p, ok := readMeta(t, h, id)["first_prompt"]; ok {
		t.Errorf("first prompt %v kept after exit", p)
	}
}

func TestSessionName_FallsBackToDisplayNameThenProjectN(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startFakeSessionWith(t, wire.CreateSessionRequest{})
	got := waitForSession(ctx, t, h, evs, id, func(wire.SessionInfo) bool { return true })
	if got.Name != "proj-1" {
		t.Errorf("name = %q, want proj-1", got.Name)
	}

	typed, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Name: "mine", Harness: string(agentfake.HarnessKind)})
	if err != nil || typed.Session == nil || typed.Session.Name != "mine" {
		t.Fatalf("create typed = %+v, %v", typed, err)
	}
	second, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || second.Session == nil || second.Session.Name != "proj-2" {
		t.Fatalf("create second = %+v, %v; want proj-2", second, err)
	}

	title(t, conv, "Fix bug")
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Name == "Fix bug" })
	title(t, conv, "Fix the other bug")
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Name == "Fix the other bug" })

	typedConv, _ := readMeta(t, h, typed.Session.ID)["conversation_id"].(string)
	title(t, typedConv, "Some title")
	report(t, typedConv, agentfake.Control{State: "done"})
	got = waitForSession(ctx, t, h, evs, typed.Session.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	if got.Name != "mine" {
		t.Errorf("typed name = %q, want mine kept", got.Name)
	}
}

func TestCreateSession_NewWorktreeFromTrunkAnswersTrust(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic", "01", "a", "")
	repo := testutil.TempRepo(t)
	servertest.SetProjectRepo(t, store, "proj", repo)
	trunk := gitOut(t, repo, "rev-parse", "main")
	// HEAD off trunk, so a worktree made from HEAD would show.
	gitOut(t, repo, "checkout", "-q", "-b", "other")
	gitOut(t, repo, "commit", "-q", "--allow-empty", "-m", "off trunk")

	h := servertest.StartWithStore(t, store, servertest.WithTestHolder(), servertest.WithEnv(agentfake.ProgramTrustEnv+"=1"))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	evs, err := h.Client.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{
		Project: "proj", Worktree: "feat", Harness: string(agentfake.HarnessKind),
	})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	info, err := git.FindRepo(repo)
	if err != nil {
		t.Fatal(err)
	}
	id, wt := res.Session.ID, filepath.Join(info.LinkedWorktreeDir(), "feat")
	if res.Session.Dir != wt || res.Session.Name != "feat" {
		t.Errorf("session dir, name = %s, %s; want %s, feat", res.Session.Dir, res.Session.Name, wt)
	}
	if got := gitOut(t, wt, "rev-parse", "--abbrev-ref", "HEAD"); got != "feat" {
		t.Errorf("worktree branch = %s, want feat", got)
	}
	if got := gitOut(t, wt, "rev-parse", "HEAD"); got != trunk {
		t.Errorf("worktree HEAD = %s, want trunk %s", got, trunk)
	}

	sessionDir := filepath.Join(h.SessionsDir, id)
	hc := waitForHolder(t, sessionDir)
	servertest.WaitFor(t, 10*time.Second, "the trust dialog to be shown and answered", func() bool {
		raw, _ := os.ReadFile(filepath.Join(sessionDir, holder.RawLogFile))
		return strings.Contains(string(raw), agentfake.ProgramTrustPrompt) && !screenHas(t, hc, agentfake.ProgramTrustPrompt)
	})

	if res, err := h.Client.Sessions.Stop(ctx, id); err != nil || res.Refused {
		t.Fatalf("stop = %+v, %v", res, err)
	}
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
	if res, err := h.Client.Sessions.Remove(ctx, id); err != nil || res.Refused {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	if _, err := os.Stat(wt); err != nil {
		t.Errorf("worktree after remove: %v, want kept", err)
	}
}

func TestCreateSession_RequestCarriesMadeWorktreeAndRebaseNote(t *testing.T) {
	t.Parallel()
	h, _, _, id, _ := startFakeSessionWith(t, wire.CreateSessionRequest{MadeWorktree: true, RebaseNote: "not rebased: dirty"})
	meta := readMeta(t, h, id)
	if meta["made_worktree"] != true || meta["rebase_note"] != "not rebased: dirty" {
		t.Errorf("meta made_worktree, rebase_note = %v, %v; want true, the note", meta["made_worktree"], meta["rebase_note"])
	}
}

// Large: an existing dir could get its trust dialog answered, which needs a real session create.
func TestCreateSession_ExistingDirLeavesTrustDialog(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, _ := startFakeSession(t, servertest.WithEnv(agentfake.ProgramTrustEnv+"=1"))
	assertTrustDialogLeft(ctx, t, h, evs, map[string]string{"existing dir": id})
}

// assertTrustDialogLeft fails for each session, keyed by case name, whose
// trust dialog gx answered.
func assertTrustDialogLeft(ctx context.Context, t *testing.T, h *servertest.Harness, evs <-chan wire.Event, ids map[string]string) {
	t.Helper()
	blocked := wire.SessionStatus{State: wire.SessionBlocked, Kind: "dialog"}
	for _, id := range ids {
		waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status == blocked })
	}
	// Negative wait: outlasts the holder's trust key repeat, which is the only way the dialog would be answered.
	time.Sleep(time.Second)
	for name, id := range ids {
		if !screenHas(t, waitForHolder(t, filepath.Join(h.SessionsDir, id)), agentfake.ProgramTrustPrompt) {
			t.Errorf("%s: trust dialog answered for a dir gx did not make", name)
		}
	}
}

// Large: a scratch workspace could be left at the trust dialog, which needs a real session create.
func TestCreateSession_ScratchWorkspaceAnswersTrustDialog(t *testing.T) {
	t.Parallel()
	store := filepath.Join(t.TempDir(), "tickets")
	workspace := projects.ScratchWorkspace(store)
	sub, sibling := filepath.Join(workspace, "epic"), workspace+"-other"
	escape := filepath.Join(workspace, "escape")
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder(), servertest.WithEnv(agentfake.ProgramTrustEnv+"=1"))
	// After the start, which prunes the workspace's subdirs.
	for _, dir := range []string{sub, sibling} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(sibling, escape); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	evs, err := h.Client.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	create := func(dir string) string {
		res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{
			Project: projects.ScratchProject, Dir: dir, Harness: string(agentfake.HarnessKind),
		})
		if err != nil || res.Session == nil {
			t.Fatalf("create in %s = %+v, %v", dir, res, err)
		}
		return res.Session.ID
	}
	shown := func(id string) int {
		raw, _ := os.ReadFile(filepath.Join(h.SessionsDir, id, holder.RawLogFile))
		return strings.Count(string(raw), agentfake.ProgramTrustPrompt)
	}
	waitAnswered := func(id string, before int) {
		hc := waitForHolder(t, filepath.Join(h.SessionsDir, id))
		servertest.WaitFor(t, 10*time.Second, "the trust dialog to be shown and answered", func() bool {
			return shown(id) > before && !screenHas(t, hc, agentfake.ProgramTrustPrompt)
		})
	}

	subID := create(sub)
	waitAnswered(create(workspace), 0)
	waitAnswered(subID, 0)

	stopFakeSession(ctx, t, h, evs, subID)
	before := shown(subID)
	if res, err := h.Client.Sessions.Resume(ctx, subID); err != nil || res.Refused {
		t.Fatalf("resume = %+v, %v", res, err)
	}
	waitAnswered(subID, before)

	assertTrustDialogLeft(ctx, t, h, evs, map[string]string{"sibling": create(sibling), "symlink out": create(escape)})
}

func TestCreateSession_RefusesBadWorktrees(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic", "01", "a", "")
	repo := testutil.TempRepo(t)
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder())
	ctx := context.Background()
	for name, req := range map[string]wire.CreateSessionRequest{
		"unknown project":  {Project: "nope", Worktree: "feat"},
		"escaping name":    {Project: "proj", Worktree: "../feat"},
		"dir and worktree": {Project: "proj", Worktree: "feat", Dir: t.TempDir()},
		"existing branch":  {Project: "proj", Worktree: "main"},
	} {
		req.Harness = string(agentfake.HarnessKind)
		res, err := h.Client.Sessions.Create(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		if !res.Refused || res.Reason != wire.ReasonSessionBadRequest {
			t.Errorf("%s: create = %+v, want refused %s", name, res, wire.ReasonSessionBadRequest)
		}
	}
	if list, _ := h.Client.Sessions.List(ctx); len(list) != 0 {
		t.Errorf("sessions = %+v, want none", list)
	}
}

func title(t *testing.T, conv, title string) {
	t.Helper()
	if err := agentfake.SendProgramControl(conv, agentfake.Control{Action: agentfake.ActionTitle, Title: title}); err != nil {
		t.Fatal(err)
	}
}

func TestReportSessionStep_StoredWhileBusyAndClearedOnIdle(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startFakeSession(t)
	report(t, conv, agentfake.Control{State: "working"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })

	res, err := h.Client.Sessions.ReportStep(ctx, wire.ReportStepRequest{ID: id, Step: "resolve-tickets", Title: "Add the cache"})
	if err != nil || res.Refused || res.Session == nil {
		t.Fatalf("report step = %+v, %v", res, err)
	}
	if s := res.Session; s.ReportedStep != "resolve-tickets" || s.ReportedTitle != "Add the cache" {
		t.Errorf("session = step %q, title %q; want the reported ones", s.ReportedStep, s.ReportedTitle)
	}
	if saved := readMeta(t, h, id); saved["reported_step"] != "resolve-tickets" || saved["reported_title"] != "Add the cache" {
		t.Errorf("saved meta = %v, want the step and title", saved)
	}

	report(t, conv, agentfake.Control{State: "done"})
	got := waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	if got.ReportedStep != "" || got.ReportedTitle != "" {
		t.Errorf("after idle = step %q, title %q; want both cleared", got.ReportedStep, got.ReportedTitle)
	}
	if r := lastStored(t, h.StateDir, id); r.Step != "resolve-tickets" || r.Conversation == "" {
		t.Errorf("stored report after idle = %+v, want the step and the session's conversation", r)
	}

	stopFakeSession(ctx, t, h, evs, id)
	if res, err := h.Client.Sessions.Remove(ctx, id); err != nil || res.Refused {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	if r := lastStored(t, h.StateDir, id); r.Step != "resolve-tickets" {
		t.Errorf("stored report after remove = %+v, want the step kept", r)
	}
}

// lastStored is the newest step report kept for the session; zero when none.
func lastStored(t *testing.T, stateDir, id string) spendstore.StepReport {
	t.Helper()
	st, err := spendstore.Open(filepath.Join(stateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	r, _, err := st.LastStepReport(id, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestReportSessionStep_Refusals(t *testing.T) {
	t.Parallel()
	h, ctx, _, id, _ := startFakeSession(t)
	for name, tc := range map[string]struct {
		req    wire.ReportStepRequest
		reason string
	}{
		"no step":           {wire.ReportStepRequest{ID: id}, wire.ReasonSessionBadRequest},
		"unknown session":   {wire.ReportStepRequest{ID: "abcdef", Step: "spec"}, wire.ReasonSessionUnknown},
		"not a design step": {wire.ReportStepRequest{ID: id, Step: "specc"}, wire.ReasonSessionBadRequest},
	} {
		res, err := h.Client.Sessions.ReportStep(ctx, tc.req)
		if err != nil || !res.Refused || res.Reason != tc.reason {
			t.Errorf("%s: report = %+v, %v; want refused %s", name, res, err, tc.reason)
		}
	}
	if r := lastStored(t, h.StateDir, id); r.Step != "" {
		t.Errorf("refused reports left a row: %+v", r)
	}
}

func TestSessionCreate_TierDefaultsToWorkerIsSavedAndResumeKeepsIt(t *testing.T) {
	t.Parallel()
	for asked, want := range map[agent.Tier]string{"": "worker", "strongest": "strongest"} {
		h, ctx, evs, id, _ := startFakeSessionWith(t, wire.CreateSessionRequest{Tier: asked})
		registerProj(t, h)
		if tier := readMeta(t, h, id)["tier"]; tier != want {
			t.Fatalf("tier %q: meta tier = %v, want %s", asked, tier, want)
		}
		stopFakeSession(ctx, t, h, evs, id)
		if r, err := h.Client.Sessions.Resume(ctx, id); err != nil || r.Refused {
			t.Fatalf("resume = %+v, %v", r, err)
		}
		if tier := readMeta(t, h, id)["tier"]; tier != want {
			t.Errorf("tier %q: meta tier after resume = %v, want %s", asked, tier, want)
		}
	}
}

func TestSessionCreate_UnknownTierIsRefused(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	res, err := f.h.Client.Sessions.Create(f.ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Tier: "huge"})
	if err != nil || !res.Refused || res.Reason != wire.ReasonSessionBadRequest {
		t.Errorf("create = %+v, %v; want a bad-request refusal", res, err)
	}
}

func TestWebSessionCreate_TierIsSaved(t *testing.T) {
	t.Parallel()
	f := startDesigns(t)
	code, res := f.webCreate(t, `{"project":"proj","dir":"`+f.projectRoot(t)+`","tier":"light"}`)
	if code != http.StatusOK || res.Refused || res.Session == nil {
		t.Fatalf("create = %d %+v", code, res)
	}
	if tier := readMeta(t, f.h, res.Session.ID)["tier"]; tier != "light" {
		t.Errorf("meta tier = %v, want light", tier)
	}
}

func TestWebSessionCreate_ChosenModel(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		extra       string
		wantRefused bool
		model       any
		effort      any
		byHand      any
	}{
		"model and effort": {extra: `,"model":"opus","effort":"high"`, model: "opus", effort: "high", byHand: true},
		"model only":       {extra: `,"model":"opus"`, model: "opus", effort: nil, byHand: true},
		"effort only":      {extra: `,"effort":"high"`, wantRefused: true},
		"neither":          {extra: ``, model: nil, effort: nil, byHand: nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startDesigns(t)
			code, res := f.webCreate(t, `{"project":"proj","dir":"`+f.projectRoot(t)+`","tier":"light"`+c.extra+`}`)
			if c.wantRefused {
				if code != http.StatusOK || !res.Refused || res.Reason != wire.ReasonSessionBadRequest {
					t.Fatalf("create = %d %+v, want bad-request refusal", code, res)
				}
				return
			}
			if code != http.StatusOK || res.Refused || res.Session == nil {
				t.Fatalf("create = %d %+v", code, res)
			}
			m := readMeta(t, f.h, res.Session.ID)
			if m["tier"] != "light" || m["switched_by_hand"] != c.byHand {
				t.Errorf("meta tier=%v switched_by_hand=%v, want light %v", m["tier"], m["switched_by_hand"], c.byHand)
			}
			if c.model != nil && (m["model"] != c.model || m["effort"] != c.effort) {
				t.Errorf("meta model=%v effort=%v, want %v %v", m["model"], m["effort"], c.model, c.effort)
			}
		})
	}
}

func TestFocusSession_TargetsLastFocusedTUI(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, _ := startFakeSession(t)
	openTUI(ctx, t, h, "tui-1")
	openTUI(ctx, t, h, "tui-2")
	reportFocus(ctx, t, h, wire.FocusReport{Client: "tui-1", Focused: true})
	reportFocus(ctx, t, h, wire.FocusReport{Client: "tui-2", Focused: true})
	reportFocus(ctx, t, h, wire.FocusReport{Client: "tui-2"})

	res, err := h.Client.Sessions.Focus(ctx, id)
	if err != nil || res.Refused || res.Client != "tui-2" {
		t.Fatalf("focus = %+v, %v; want target tui-2", res, err)
	}
	if ev := servertest.WaitForEvent(ctx, t, evs, wire.EventSessionFocus, ""); ev.Address != id || ev.Client != "tui-2" {
		t.Errorf("focus event = %+v, want session %s on tui-2", ev, id)
	}
}

func TestFocusSession_NoTUISucceedsWithNoTargetAndUnknownIDRefused(t *testing.T) {
	t.Parallel()
	h, ctx, _, id, _ := startFakeSession(t)
	drop := openTUI(ctx, t, h, "tui-1")
	reportFocus(ctx, t, h, wire.FocusReport{Client: "tui-1", Focused: true})
	drop()
	waitFor(t, func() bool {
		res, err := h.Client.Sessions.ReportFocus(ctx, wire.FocusReport{Client: "tui-1"})
		return err == nil && res.Reason == wire.ReasonFocusNotConnected
	})

	res, err := h.Client.Sessions.Focus(ctx, id)
	if err != nil || res.Refused || res.Client != "" {
		t.Fatalf("focus = %+v, %v; want success with no target", res, err)
	}
	res, err = h.Client.Sessions.Focus(ctx, "nope")
	if err != nil || res.Reason != wire.ReasonSessionUnknown {
		t.Fatalf("focus = %+v, %v; want %s", res, err, wire.ReasonSessionUnknown)
	}
}
