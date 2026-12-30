package sessions_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/progress"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

func TestResumeSession_KeepsSessionOnSavedConversation(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startFakeSession(t)
	registerProj(t, h)
	idleWithAction(ctx, t, h, evs, id, conv, "/review")
	stopFakeSession(ctx, t, h, evs, id)

	res, err := h.Client.Sessions.Resume(ctx, id)
	if err != nil || res.Refused || res.Session == nil {
		t.Fatalf("resume = %+v, %v", res, err)
	}
	got := res.Session
	if got.ID != id || got.Name != "proj-1" || got.Status.State != wire.SessionStarting || got.Stopped || got.Exit != "" {
		t.Errorf("resumed session = %+v, want %s proj-1 starting, not stopped", got, id)
	}
	if got.Actionable.Reason != "" {
		t.Errorf("actionable = %+v, want the exit to have cleared it", got.Actionable)
	}

	waitForHolder(t, filepath.Join(h.SessionsDir, id))
	report(t, conv, agentfake.Control{State: "working"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
}

func TestResumeSession_KeepsFixOf(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, _ := startFakeSessionWith(t, wire.CreateSessionRequest{FixOf: "proj:loop/01"})
	stopFakeSession(ctx, t, h, evs, id)

	res, err := h.Client.Sessions.Resume(ctx, id)
	if err != nil || res.Refused || res.Session == nil {
		t.Fatalf("resume = %+v, %v", res, err)
	}
	if res.Session.FixOf != "proj:loop/01" {
		t.Errorf("resumed FixOf = %q, want proj:loop/01", res.Session.FixOf)
	}
}

func TestResumeSession_UsesNewestConversation(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startFakeSession(t)
	registerProj(t, h)
	// Unique, since the fake's control FIFO is named after it.
	newer := conv + "-cleared"
	if err := agentfake.SendProgramControl(conv, agentfake.Control{Action: agentfake.ActionConversation, ConversationID: newer}); err != nil {
		t.Fatal(err)
	}
	report(t, conv, agentfake.Control{State: "idle"})
	waitForSession(ctx, t, h, evs, id, func(wire.SessionInfo) bool { return readMeta(t, h, id)["conversation_id"] == newer })
	stopFakeSession(ctx, t, h, evs, id)

	if res, err := h.Client.Sessions.Resume(ctx, id); err != nil || res.Refused {
		t.Fatalf("resume = %+v, %v", res, err)
	}
	report(t, newer, agentfake.Control{State: "working"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
}

// Restore of an Exited Codex session needs the conversation's rollout: without
// it a fresh Codex would lose the conversation silently.
func TestResumeSession_CodexNeedsItsRollout(t *testing.T) {
	t.Parallel()
	codexHome := t.TempDir()
	h, ctx, id, conv, dir := stoppedCodexSession(t, servertest.WithEnv("CODEX_HOME="+codexHome))
	registerProj(t, h)

	res, err := h.Client.Sessions.Resume(ctx, id)
	if err != nil || !res.Refused || res.Reason != wire.ReasonSessionNoResume || !strings.Contains(res.Message, "rollout") {
		t.Fatalf("resume without rollout = %+v, %v; want refused %s naming the rollout", res, err, wire.ReasonSessionNoResume)
	}

	writeCodexRollout(t, codexHome, conv, dir)
	// Past the rollout check; a host without codex still refuses, for the missing binary.
	res, err = h.Client.Sessions.Resume(ctx, id)
	if err != nil || res.Reason == wire.ReasonSessionNoResume {
		t.Errorf("resume with rollout = %+v, %v; want it past the rollout check", res, err)
	}
}

// Restore of an Exited interactive Codex session runs `codex resume <conv> --cd <dir>`.
func TestResumeSession_CodexLaunchesCodexResume(t *testing.T) {
	t.Parallel()
	bin, argsFile, codexHome := t.TempDir(), filepath.Join(t.TempDir(), "args"), t.TempDir()
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$FAKE_CODEX_ARGS\"\nexec sleep 30\n"
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	h, ctx, id, conv, dir := stoppedCodexSession(t, servertest.WithEnv(
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"CODEX_HOME="+codexHome,
		"FAKE_CODEX_ARGS="+argsFile,
	))
	registerProj(t, h)
	writeCodexRollout(t, codexHome, conv, dir)

	if res, err := h.Client.Sessions.Resume(ctx, id); err != nil || res.Refused {
		t.Fatalf("resume = %+v, %v", res, err)
	}
	var args []string
	waitFor(t, func() bool {
		data, err := os.ReadFile(argsFile)
		args = strings.Fields(string(data))
		return err == nil && len(args) > 0
	})
	if len(args) < 4 || !slices.Equal(args[:4], []string{"resume", conv, "--cd", dir}) {
		t.Errorf("codex args = %q, want to start with resume %s --cd %s", args, conv, dir)
	}
}

// A model Codex later marks v1 stops a Design from resuming, not a chat.
func TestResumeSession_CodexV1ModelRefusesOnlyADesign(t *testing.T) {
	t.Parallel()
	for _, design := range []bool{true, false} {
		t.Run(fmt.Sprintf("design=%v", design), func(t *testing.T) {
			t.Parallel()
			bin, codexHome := t.TempDir(), t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\nexec sleep 30\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			h, ctx, id, conv, dir := stoppedCodexSession(t, servertest.WithEnv(
				"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
				"CODEX_HOME="+codexHome,
			))
			registerProj(t, h)
			writeCodexRollout(t, codexHome, conv, dir)
			meta := readMeta(t, h, id)
			meta["model"] = "old-model"
			if design {
				meta["flow"] = "design"
			}
			data, err := json.Marshal(meta)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(h.SessionsDir, id, "meta.json"), data, 0o644); err != nil {
				t.Fatal(err)
			}
			rigs.MarkCodexV1(t, codexHome, "old-model", "older-model")

			res, err := h.Client.Sessions.Resume(ctx, id)

			if err != nil {
				t.Fatal(err)
			}
			if !design {
				if res.Refused {
					t.Errorf("resume of a chat = %+v, want it resumed", res)
				}
				return
			}
			if !res.Refused || res.Reason != wire.ReasonSessionCodexV1 || res.Role != wire.CodexRoleDesign || res.Model != "old-model" || !strings.Contains(res.Message, "old-model") {
				t.Errorf("resume = %+v, want a %s refusal naming old-model", res, wire.ReasonSessionCodexV1)
			}

			res, err = h.Client.Sessions.ResumeOnModel(ctx, wire.SessionResumeRequest{ID: id, Model: "older-model"})
			if err != nil || !res.Refused || res.Model != "older-model" {
				t.Errorf("resume on a picked v1 model = %+v, %v, want it refused", res, err)
			}
			res, err = h.Client.Sessions.ResumeOnModel(ctx, wire.SessionResumeRequest{ID: id, Model: "new-model", Effort: "high"})
			if err != nil || res.Refused {
				t.Fatalf("resume on a picked model = %+v, %v, want it resumed", res, err)
			}
			if got := readMeta(t, h, id); got["model"] != "new-model" || got["effort"] != "high" || got["switched_by_hand"] != true {
				t.Errorf("meta = %v %v %v, want the hand-picked new-model high", got["model"], got["effort"], got["switched_by_hand"])
			}
		})
	}
}

func TestSwitchSession_RecordsOnlyOnceTheNewAgentIsIdle(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startIdleSwitchable(t)
	if res, err := h.Client.Sessions.StartProgress(ctx, progress.ProgressStartRequest{ID: id, Steps: []string{"Build"}}); err != nil || res.Refused {
		t.Fatalf("start progress = %+v, %v", res, err)
	}
	before := readMeta(t, h, id)

	res, err := h.Client.Sessions.Switch(ctx, wire.SessionSwitchRequest{ID: id, Model: "opus", Effort: "high"})
	if err != nil || res.Refused || res.Session == nil {
		t.Fatalf("switch = %+v, %v", res, err)
	}
	if s := res.Session; s.ID != id || s.Stopped || s.SwitchingModel != "opus" || s.SwitchingEffort != "high" {
		t.Errorf("switch session = %+v, want %s not stopped, switching to opus high", s, id)
	}
	meta := readMeta(t, h, id)
	if meta["model"] != before["model"] || meta["effort"] != before["effort"] || meta["switched_by_hand"] != nil || meta["stopped"] != nil {
		t.Errorf("meta before idle = %v, want the old model %v, effort %v and flag", meta, before["model"], before["effort"])
	}
	if meta["conversation_id"] != conv || meta["run"] == before["run"] {
		t.Errorf("meta before idle = %v, want conversation %s resumed in a new run", meta, conv)
	}
	if res, err := h.Client.Sessions.Switch(ctx, wire.SessionSwitchRequest{ID: id, Model: "sonnet"}); err != nil || !res.Refused || res.Reason != wire.ReasonSessionNotIdle {
		t.Errorf("second switch = %+v, %v; want refused %s", res, err, wire.ReasonSessionNotIdle)
	}

	waitForHolder(t, filepath.Join(h.SessionsDir, id))
	report(t, conv, agentfake.Control{State: "idle"})
	got := waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool {
		return s.Status.State == wire.SessionIdle && s.SwitchingModel == "" && readMeta(t, h, id)["model"] == "opus"
	})
	meta = readMeta(t, h, id)
	if meta["effort"] != "high" || meta["switched_by_hand"] != true || meta["switch_unconfirmed"] != true || got.SwitchingEffort != "" {
		t.Errorf("meta after idle = %v, session %+v; want opus high recorded by hand", meta, got)
	}
	if got.Progress == nil || len(got.Progress.Steps) != 1 || got.Progress.Steps[0].Name != "Build" {
		t.Errorf("progress after the switch = %+v, want the Build step kept", got.Progress)
	}
}

// A server that dies while the new agent is not yet idle leaves the old model
// and effort in the record, with nothing marked as switched, so a resume
// launches on the old flags (story 24).
func TestSwitchSession_RestartMidSwitchKeepsTheOldRecord(t *testing.T) {
	t.Parallel()
	h, ctx, _, id, _ := startIdleSwitchable(t)
	before := readMeta(t, h, id)

	if res, err := h.Client.Sessions.Switch(ctx, wire.SessionSwitchRequest{ID: id, Model: "opus", Effort: "high"}); err != nil || res.Refused {
		t.Fatalf("switch = %+v, %v", res, err)
	}
	waitForHolder(t, filepath.Join(h.SessionsDir, id))
	h.Restart(t)

	after := readMeta(t, h, id)
	for _, k := range []string{"model", "effort", "tier", "switched_by_hand", "switch_unconfirmed", "switch_prev", "switched_at", "conversation_id"} {
		if !reflect.DeepEqual(after[k], before[k]) {
			t.Errorf("meta[%s] = %v after the restart, want %v as before the switch", k, after[k], before[k])
		}
	}
	snap := waitForSnapshot(ctx, t, h, id, func(wire.SessionInfo) bool { return true })
	if snap.SwitchingModel != "" || snap.SwitchingEffort != "" {
		t.Errorf("session = %+v after the restart, want no switch pending", snap)
	}
}

func TestSwitchSession_Refusals(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startIdleSwitchable(t)
	req := wire.SessionSwitchRequest{ID: id, Model: "opus"}
	before := readMeta(t, h, id)
	for _, tc := range []struct {
		name   string
		req    wire.SessionSwitchRequest
		reason string
	}{
		{"no model", wire.SessionSwitchRequest{ID: id}, wire.ReasonSessionBadRequest},
		{"unknown session", wire.SessionSwitchRequest{ID: "nope", Model: "opus"}, wire.ReasonSessionUnknown},
	} {
		if res, err := h.Client.Sessions.Switch(ctx, tc.req); err != nil || !res.Refused || res.Reason != tc.reason {
			t.Errorf("%s: switch = %+v, %v; want refused %s", tc.name, res, err, tc.reason)
		}
	}

	report(t, conv, agentfake.Control{State: "working"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	if res, err := h.Client.Sessions.Switch(ctx, req); err != nil || !res.Refused || res.Reason != wire.ReasonSessionNotIdle {
		t.Errorf("switch working = %+v, %v; want refused %s", res, err, wire.ReasonSessionNotIdle)
	}

	stopFakeSession(ctx, t, h, evs, id)
	if res, err := h.Client.Sessions.Switch(ctx, req); err != nil || !res.Refused || res.Reason != wire.ReasonSessionNotLive {
		t.Errorf("switch exited = %+v, %v; want refused %s", res, err, wire.ReasonSessionNotLive)
	}
	if m := readMeta(t, h, id); m["model"] != before["model"] || m["effort"] != before["effort"] || m["switched_by_hand"] != nil {
		t.Errorf("meta after refusals = %v, want the model and effort of %v", m, before)
	}
}

// A harness that is neither Claude nor Codex has no model list.
func TestSwitchSession_RefusesUnsupportedHarness(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startFakeSessionWith(t, wire.CreateSessionRequest{Harness: string(agentfake.NoResumeHarnessKind)})
	waitForHolder(t, filepath.Join(h.SessionsDir, id))
	report(t, conv, agentfake.Control{State: "idle"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	if res, err := h.Client.Sessions.Switch(ctx, wire.SessionSwitchRequest{ID: id, Model: "opus"}); err != nil || !res.Refused || res.Reason != wire.ReasonSessionUnknownHarness {
		t.Errorf("switch = %+v, %v; want refused %s", res, err, wire.ReasonSessionUnknownHarness)
	}
}

// The web variant shares the interrupt route's token and Queue checks, which
// run before the switch does anything.
func TestSwitchSession_WebNeedsTheStateToken(t *testing.T) {
	t.Parallel()
	h, base, cookie, ctx, _, design, _ := startWebDesign(t)
	waitForHolder(t, h.SessionsDir+"/"+design)
	for _, tc := range []struct{ name, state, want string }{
		{"no token", "", wire.ReasonStale},
		{"stale token", "stale", wire.ReasonStale},
		{"fresh token", sessionToken(ctx, t, h, design), wire.ReasonSessionBadRequest},
	} {
		code, body := webSessionWrite(t, base, cookie, "switch", design, tc.state)
		if code != http.StatusOK || servertest.ReasonOf(t, body) != tc.want {
			t.Errorf("web switch with %s = %d %s, want %s", tc.name, code, body, tc.want)
		}
	}
}

func TestSwitchAfterHandoffCrashResume_StaysOnSwitchedModel(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startIdleSwitchable(t)
	registerProj(t, h)
	meta := readMeta(t, h, id)
	meta["tier"], meta["handoff_tier"] = "worker", true
	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.SessionsDir, id, "meta.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	if res, err := h.Client.Sessions.Switch(ctx, wire.SessionSwitchRequest{ID: id, Model: "opus", Effort: "high"}); err != nil || res.Refused {
		t.Fatalf("switch = %+v, %v", res, err)
	}
	waitForHolder(t, filepath.Join(h.SessionsDir, id))
	report(t, conv, agentfake.Control{State: "idle"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool {
		return s.Status.State == wire.SessionIdle && readMeta(t, h, id)["model"] == "opus"
	})
	child := killHolder(t, h, id)
	t.Cleanup(func() { _ = syscall.Kill(-child, syscall.SIGKILL) })
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })

	if res, err := h.Client.Sessions.Resume(ctx, id); err != nil || res.Refused {
		t.Fatalf("resume = %+v, %v", res, err)
	}
	got := readMeta(t, h, id)
	if got["model"] != "opus" || got["effort"] != "high" {
		t.Errorf("model/effort after the crashed resume = %v/%v, want the switched opus/high", got["model"], got["effort"])
	}
	if got["handoff_tier"] == true {
		t.Errorf("handoff_tier still set after the crashed resume")
	}
}

// restoreRemoved restores the removed chat named by chat and returns the meta of
// its new session.
func restoreRemoved(ctx context.Context, t *testing.T, h *servertest.Harness, req wire.SessionResumeRequest) (string, map[string]any) {
	t.Helper()
	res, err := h.Client.Sessions.ResumeOnModel(ctx, req)
	if err != nil || res.Refused || res.Session == nil {
		t.Fatalf("restore %s = %+v, %v", req.ID, res, err)
	}
	return res.Session.ID, readMeta(t, h, res.Session.ID)
}

func TestResumeSession_RestoresARemovedChat(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := idleChat(t, wire.CreateSessionRequest{Name: "mine"})
	registerProj(t, h)
	worktree := t.TempDir()
	set := map[string]any{
		"model": "opus", "effort": "high", "tier": "strongest", "switched_by_hand": true,
		"linked_worktree": worktree, "made_worktree": true, "initiative": "init", "initiative_step": "step",
	}
	editMeta(t, h, id, set)
	stopFakeSession(ctx, t, h, evs, id)
	removeChat(ctx, t, h, id, false)
	if _, err := h.Client.Admin.CreateWorkspace(ctx, "Bugs"); err != nil {
		t.Fatal(err)
	}

	newID, meta := restoreRemoved(ctx, t, h, wire.SessionResumeRequest{ID: conv, Workspace: "Bugs"})

	if newID == id {
		t.Errorf("restored session id = %s, want a new session", newID)
	}
	set["chat_id"], set["conversation_id"], set["name"] = conv, conv, "mine"
	for key, want := range set {
		if meta[key] != want {
			t.Errorf("meta[%s] = %v, want %v", key, meta[key], want)
		}
	}
	if meta["restored_after_remove"] != true || meta["first_prompt"] != nil {
		t.Errorf("restored_after_remove = %v, first_prompt = %v; want true and no prompt", meta["restored_after_remove"], meta["first_prompt"])
	}
	list, err := h.Client.Reads.Workspaces(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range list.Workspaces {
		if w.Name == "Bugs" && w.Members != 1 {
			t.Errorf("Bugs members = %d, want the restored chat", w.Members)
		}
	}
	again, _ := restoreRemoved(ctx, t, h, wire.SessionResumeRequest{ID: conv})
	if again != newID {
		t.Errorf("second restore = %s, want the session %s opened", again, newID)
	}
}

func TestResumeSession_RemovedChatNamesAndGoneWorktree(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ given, want string }{
		"hand-given name is kept":    {given: "mine", want: "mine"},
		"automatic name is replaced": {want: "proj-2"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, ctx, evs, id, conv := idleChat(t, wire.CreateSessionRequest{Name: tc.given})
			registerProj(t, h)
			editMeta(t, h, id, map[string]any{"linked_worktree": filepath.Join(t.TempDir(), "gone")})
			stopFakeSession(ctx, t, h, evs, id)
			removeChat(ctx, t, h, id, false)
			taker, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Name: tc.given, Harness: string(agentfake.HarnessKind)})
			if err != nil || taker.Session == nil {
				t.Fatalf("create = %+v, %v", taker, err)
			}

			_, meta := restoreRemoved(ctx, t, h, wire.SessionResumeRequest{ID: conv})

			if meta["name"] != tc.want || meta["linked_worktree"] != nil {
				t.Errorf("name, linked_worktree = %v, %v; want %s and none", meta["name"], meta["linked_worktree"], tc.want)
			}
		})
	}
}

func TestResumeSession_RestoresAnOldRecord(t *testing.T) {
	t.Parallel()
	repo := testutil.TempDotBareRepoWithWorktrees(t, "feat")
	store := t.TempDir()
	testutil.WriteFile(t, store, "app/project.json", `{"name":"app","repo":"`+filepath.Join(repo, ".bare")+`"}`)
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder())
	conv := agentfake.NewConversationID(t)
	if err := conversations.Save(h.ConversationsDir, conversations.Record{
		ID: conv, Kind: conversations.KindSession, Harness: string(agentfake.HarnessKind), Name: "old name",
		Dir: filepath.Join(repo, "feat"), Initiative: "init", InitiativeStep: "step", InitiativeMilestone: 3, RecordedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	_, meta := restoreRemoved(t.Context(), t, h, wire.SessionResumeRequest{ID: conv})

	for key, want := range map[string]any{
		"name": "old name", "auto_name": nil, "project": "app", "tier": "worker", "switched_by_hand": nil,
		"initiative": "init", "initiative_step": "step", "initiative_milestone": 3.0, "chat_id": conv,
	} {
		if meta[key] != want {
			t.Errorf("meta[%s] = %v, want %v", key, meta[key], want)
		}
	}
}

func TestResumeSession_RestoresARemovedCodexChat(t *testing.T) {
	t.Parallel()
	bin, argsFile, codexHome := t.TempDir(), filepath.Join(t.TempDir(), "args"), t.TempDir()
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$FAKE_CODEX_ARGS\"\nexec sleep 30\n"
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	h, ctx, id, conv, dir := stoppedCodexSession(t, servertest.WithEnv(
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"CODEX_HOME="+codexHome,
		"FAKE_CODEX_ARGS="+argsFile,
	))
	registerProj(t, h)
	writeCodexRollout(t, codexHome, conv, dir)
	removeChat(ctx, t, h, id, false)

	restoreRemoved(ctx, t, h, wire.SessionResumeRequest{ID: conv})

	var args []string
	waitFor(t, func() bool {
		data, err := os.ReadFile(argsFile)
		args = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		return err == nil && len(data) > 0
	})
	if len(args) < 4 || !slices.Equal(args[:4], []string{"resume", conv, "--cd", dir}) {
		t.Errorf("codex args = %q, want to start with resume %s --cd %s", args, conv, dir)
	}
}

func TestResumeSession_RestoredChatShowsItsPastedImage(t *testing.T) {
	t.Parallel()
	r, id, conv := newChatRig(t, "pasted")
	registerProj(t, r.h)
	copyPath := filepath.Join(r.h.SessionsDir, id, "images", "img-1-aa11aa11.png")
	writeLines(t, copyPath, []byte(pastedPNG))
	r.claudeFile(t, conv, claudePasted(pastedPNG, copyPath)...)
	r.stop(t, id)
	removeChat(r.ctx, t, r.h, id, false)

	newID, _ := restoreRemoved(r.ctx, t, r.h, wire.SessionResumeRequest{ID: conv})
	waitForHolder(t, filepath.Join(r.h.SessionsDir, newID))
	report(t, conv, agentfake.Control{State: "done"})
	r.waitState(t, newID, wire.SessionIdle)
	// The fake harness has no chat reader.
	editMeta(t, r.h, newID, map[string]any{"harness": "claude"})

	image := onlyImage(t, r.read(t, newID))
	if image.Placeholder {
		t.Fatalf("image = %+v, want one from the conversation", image)
	}
	r.wantPNG(t, newID, image.ID)
}

// A removed chat has no row, so the web sends no state token for it.
func TestResumeSession_WebRestoresARemovedChat(t *testing.T) {
	t.Parallel()
	h, base, cookie, ctx, evs, _, _ := startWebDesign(t)
	registerProj(t, h)
	res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	id := res.Session.ID
	conv, _ := readMeta(t, h, id)["conversation_id"].(string)
	waitForHolder(t, filepath.Join(h.SessionsDir, id))
	report(t, conv, agentfake.Control{State: "done"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	stopFakeSession(ctx, t, h, evs, id)
	removeChat(ctx, t, h, id, false)

	code, body := webSessionWrite(t, base, cookie, "resume", conv, "")

	if code != http.StatusOK || servertest.ReasonOf(t, body) != "" {
		t.Errorf("web restore = %d %s, want it restored", code, body)
	}
}

func sessionCount(ctx context.Context, t *testing.T, h *servertest.Harness) int {
	t.Helper()
	list, err := h.Client.Sessions.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return len(list)
}

func TestResumeSession_ContinuesAnEarlierConversationWithAFile(t *testing.T) {
	t.Parallel()
	bin, argsFile, codexHome := t.TempDir(), filepath.Join(t.TempDir(), "args"), t.TempDir()
	script := "#!/bin/sh\n[ \"$1\" = unarchive ] && exit 0\nprintf '%s\\n' \"$@\" > \"$FAKE_CODEX_ARGS\"\nexec sleep 30\n"
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	h, ctx, id, conv, dir := stoppedCodexSession(t, servertest.WithEnv(
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"CODEX_HOME="+codexHome,
		"FAKE_CODEX_ARGS="+argsFile,
	))
	registerProj(t, h)
	newer := "11111111-2222-3333-4444-555555555555"
	for i, c := range []string{conv, newer} {
		if err := conversations.Save(h.ConversationsDir, conversations.Record{
			ID: c, ChatID: conv, Kind: conversations.KindSession, Harness: "codex", Dir: dir,
			LastUsedAt: time.Now().Add(time.Duration(i) * time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
	}
	editMeta(t, h, id, map[string]any{"conversation_id": newer, "chat_id": conv})

	res, err := h.Client.Sessions.Resume(ctx, id)
	if err != nil || !res.Refused || res.Reason != wire.ReasonSessionNoResume {
		t.Fatalf("resume with no file left = %+v, %v; want refused %s", res, err, wire.ReasonSessionNoResume)
	}

	// An archived, compressed rollout is still a file.
	writeCodexRollout(t, codexHome, conv, dir)
	archived := filepath.Join(codexHome, "archived_sessions")
	if err := os.MkdirAll(archived, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "rollout-2026-10-30T00-00-00-" + conv + ".jsonl"
	if err := os.Rename(filepath.Join(codexHome, "sessions", "2026", "10", "30", name), filepath.Join(archived, name+".zst")); err != nil {
		t.Fatal(err)
	}
	res, err = h.Client.Sessions.Resume(ctx, id)

	if err != nil || res.Refused || res.Session == nil || res.Session.ID != id {
		t.Fatalf("resume = %+v, %v; want %s restored", res, err, id)
	}
	if meta := readMeta(t, h, id); meta["conversation_id"] != conv || meta["chat_id"] != conv {
		t.Errorf("conversation_id, chat_id = %v, %v; want %s for both", meta["conversation_id"], meta["chat_id"], conv)
	}
	waitFor(t, func() bool {
		data, err := os.ReadFile(argsFile)
		return err == nil && strings.HasPrefix(string(data), "resume\n"+conv+"\n")
	})
}

func TestResumeSession_TwoRestoresAtOnceGiveOneSession(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := idleChat(t, wire.CreateSessionRequest{})
	registerProj(t, h)
	stopFakeSession(ctx, t, h, evs, id)
	removeChat(ctx, t, h, id, false)

	ids := make(chan string, 2)
	for range 2 {
		go func() {
			res, err := h.Client.Sessions.Resume(ctx, conv)
			if err != nil || res.Session == nil {
				ids <- fmt.Sprintf("%+v, %v", res, err)
				return
			}
			ids <- res.Session.ID
		}()
	}
	first, second := <-ids, <-ids

	if n := sessionCount(ctx, t, h); first != second || n != 1 {
		t.Errorf("restores = %s and %s with %d sessions; want one session", first, second, n)
	}
}

func TestResumeSession_OpensTheSessionThatHoldsTheConversation(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := idleChat(t, wire.CreateSessionRequest{})
	stopFakeSession(ctx, t, h, evs, id)
	removeChat(ctx, t, h, id, false)
	holder := createFakeSession(ctx, t, h)
	waitForHolder(t, filepath.Join(h.SessionsDir, holder))
	editMeta(t, h, holder, map[string]any{"conversation_id": conv, "chat_id": "another-chat"})

	res, err := h.Client.Sessions.Resume(ctx, conv)

	if n := sessionCount(ctx, t, h); err != nil || res.Session == nil || res.Session.ID != holder || n != 1 {
		t.Errorf("restore = %+v, %v with %d sessions; want %s opened", res, err, n, holder)
	}
}

func TestResumeSession_RefusesAnUnregisteredProject(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := idleChat(t, wire.CreateSessionRequest{})
	stopFakeSession(ctx, t, h, evs, id)

	for _, chat := range []string{id, conv} {
		res, err := h.Client.Sessions.Resume(ctx, chat)
		if err != nil || !res.Refused || res.Reason != wire.ReasonSessionNoProject {
			t.Errorf("resume %s = %+v, %v; want refused %s", chat, res, err, wire.ReasonSessionNoProject)
		}
		if chat == id {
			removeChat(ctx, t, h, id, false)
		}
	}
}

func TestResumeSession_Refusals(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, _ := startFakeSession(t)
	if res, err := h.Client.Sessions.Resume(ctx, id); err != nil || res.Refused || res.Session == nil || res.Session.ID != id {
		t.Errorf("resume live = %+v, %v; want the session opened", res, err)
	}
	if run := readMeta(t, h, id)["run"]; run != nil {
		t.Errorf("run = %v, want the live session left as it is", run)
	}
	design, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind), FixOf: "proj:loop/01"})
	if err != nil || design.Session == nil {
		t.Fatalf("create = %+v, %v", design, err)
	}
	if res, err := h.Client.Sessions.Resume(ctx, design.Session.ID); err != nil || !res.Refused || res.Reason != wire.ReasonSessionLive {
		t.Errorf("resume a live fix session = %+v, %v; want refused %s", res, err, wire.ReasonSessionLive)
	}

	noResume, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.NoResumeHarnessKind)})
	if err != nil || noResume.Session == nil {
		t.Fatalf("create = %+v, %v", noResume, err)
	}
	stopFakeSession(ctx, t, h, evs, noResume.Session.ID)
	if res, err := h.Client.Sessions.Resume(ctx, noResume.Session.ID); err != nil || !res.Refused || res.Reason != wire.ReasonSessionNoResume {
		t.Errorf("resume without harness resume = %+v, %v; want refused %s", res, err, wire.ReasonSessionNoResume)
	}

	stopFakeSession(ctx, t, h, evs, id)
	dir, _ := readMeta(t, h, id)["dir"].(string)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	registerProj(t, h)
	res, err := h.Client.Sessions.Resume(ctx, id)
	if err != nil || !res.Refused || res.Reason != wire.ReasonSessionDirGone || res.Message != "dir is gone" {
		t.Errorf("resume with dir gone = %+v, %v; want refused %s", res, err, wire.ReasonSessionDirGone)
	}
}
