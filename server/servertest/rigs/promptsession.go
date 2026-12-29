package rigs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/codex"
)

// FirstPromptGrace is the short wait for a typed prompt's turn to start that
// the prompt tests give the server.
const FirstPromptGrace = 300 * time.Millisecond

// StartCodexPromptSession runs a session on the fake Codex, Idle, with
// extraEnv added to the env it runs in. The conversation id is per test: the
// fake's control FIFO is keyed by it, so parallel tests sharing one id would
// steal each other's controls.
func StartCodexPromptSession(t *testing.T, extraEnv ...string) PromptFixture {
	t.Helper()
	return StartCodexPromptSessionWithGrace(t, FirstPromptGrace, extraEnv...)
}

// StartCodexPromptSessionWithGrace is StartCodexPromptSession with a longer
// wait for an answer to take effect, for a test whose fake does real work first.
func StartCodexPromptSessionWithGrace(t *testing.T, grace time.Duration, extraEnv ...string) PromptFixture {
	t.Helper()
	return StartCodexPromptSessionWith(t, func(c *server.Config) { c.PromptGrace = grace }, extraEnv...)
}

// StartCodexPromptSessionWith is StartCodexPromptSession with cfg applied to
// the server's config.
func StartCodexPromptSessionWith(t *testing.T, cfg func(*server.Config), extraEnv ...string) PromptFixture {
	t.Helper()
	return StartCodexPromptSessionAs(t, cfg, wire.CreateSessionRequest{}, extraEnv...)
}

// StartCodexPromptSessionAs is StartCodexPromptSessionWith with the session
// made from create (a Fix agent has FixOf set). Project, Dir and Harness default.
func StartCodexPromptSessionAs(t *testing.T, cfg func(*server.Config), create wire.CreateSessionRequest, extraEnv ...string) PromptFixture {
	t.Helper()
	conv := "thread-server-prompt-" + strings.ReplaceAll(t.Name(), "/", "-")
	path := strings.Join([]string{standInGxDir(t), servertest.FakeCodexDir(t), os.Getenv("PATH")}, string(os.PathListSeparator))
	home := t.TempDir()
	f := StartDesigns(t, cfg,
		servertest.WithChatHarness("codex"),
		servertest.WithEnv(append([]string{
			"PATH=" + path,
			"HOME=" + home,
			"CODEX_HOME=" + filepath.Join(home, ".codex"),
			codex.CodexIDEnv + "=" + conv,
			agentfake.ProgramDirEnv + "=" + agentfake.NewProgramDir(t),
		}, extraEnv...)...))
	create.Project, create.Dir, create.Harness = "proj", t.TempDir(), "codex"
	res, err := f.H.Client.Sessions.Create(f.Ctx, create)
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	id := res.Session.ID
	servertest.WaitForHolder(t, filepath.Join(f.H.SessionsDir, id))
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	return PromptFixture{DesignsFixture: f, ID: id, Conv: conv, CodexHome: filepath.Join(home, ".codex")}
}

// standInGxDir holds a `gx` that fails every call, so the Codex hooks never
// reach the installed one. Exit 2 makes a guard block, which shows on screen.
func standInGxDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\necho \"gx test stand-in: $*\" >&2\nexit 2\n"
	if err := os.WriteFile(filepath.Join(dir, "gx"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// StartCodexPermissionSession is a Codex session with its own conversation id,
// because the fake's control channel is named by it and these tests run in
// parallel. It has a turn running, ready for the fake's approval dialog.
func StartCodexPermissionSession(t *testing.T) PromptFixture {
	t.Helper()
	conv := "thread-perm-" + strings.ReplaceAll(t.Name(), "/", "-")
	// An answer ends the fake's turn, which runs its hooks first.
	f := StartCodexPromptSessionWithGrace(t, 10*time.Second, codex.CodexIDEnv+"="+conv)
	f.Conv = conv
	// A deny ends a turn, so there must be one.
	if res := f.Prompt(t, "run it"); res.Refused {
		t.Fatalf("prompt = %+v", res)
	}
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	return f
}

// SeedSession writes a session record with no holder behind it.
func SeedSession(t *testing.T, f PromptFixture, id, state string) {
	t.Helper()
	dir := filepath.Join(f.H.SessionsDir, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta, _ := json.Marshal(map[string]any{"id": id, "harness": "claude", "project": "proj", "dir": t.TempDir(), "status": map[string]any{"state": state}})
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), meta, 0o644); err != nil {
		t.Fatal(err)
	}
}

// Keys sends req to the session; an empty req.ID means the fixture's session.
func (f PromptFixture) Keys(t *testing.T, req wire.SessionKeysRequest) wire.SessionResult {
	t.Helper()
	if req.ID == "" {
		req.ID = f.ID
	}
	res, err := f.H.Client.Sessions.Keys(f.Ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// KeysWeb posts the request to the web mux and returns the refusal reason.
func (f PromptFixture) KeysWeb(t *testing.T, req wire.SessionKeysRequest) string {
	t.Helper()
	if req.ID == "" {
		req.ID = f.ID
	}
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	code, out := servertest.WebPostJSON(t, f.Base+"/v1/sessions/keys", string(body), f.Ck, "", servertest.JSONPost(f.Base))
	if code != 200 {
		t.Fatalf("web keys = %d %s", code, out)
	}
	return servertest.ReasonOf(t, out)
}

// Block sends c to the fake and waits for the session to report Blocked.
func (f PromptFixture) Block(t *testing.T, c agentfake.Control) {
	t.Helper()
	if err := agentfake.SendProgramControl(f.Conv, c); err != nil {
		t.Fatal(err)
	}
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionBlocked })
}

// BlockOn opens a dialog that Enter or Esc closes.
func (f PromptFixture) BlockOn(t *testing.T, rows []string) {
	t.Helper()
	f.Block(t, agentfake.Control{Action: agentfake.ActionDialogBlock, Dialog: rows, Message: "run ls?"})
}

// BlockCodex opens Codex's approval dialog for command, which nothing but a
// key answers. An empty command leaves a dialog gx cannot read.
func (f PromptFixture) BlockCodex(t *testing.T, command string) {
	t.Helper()
	f.Block(t, agentfake.Control{Action: agentfake.ActionPermission, Command: command})
	// The fake reports Blocked before it draws the dialog.
	servertest.WaitForScreen(t, servertest.WaitForHolder(t, filepath.Join(f.H.SessionsDir, f.ID)), agentfake.CodexApprovalFooter)
}

// Permission answers the pending permission request with decision.
func (f PromptFixture) Permission(t *testing.T, decision, requestID string) wire.SessionResult {
	t.Helper()
	return f.Keys(t, wire.SessionKeysRequest{Permission: decision, RequestID: requestID})
}

// WebPost posts body to the web mux route and returns the session result.
func (f PromptFixture) WebPost(t *testing.T, route string, body any) wire.SessionResult {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	_, out := servertest.WebPostJSON(t, f.Base+route, string(b), f.Ck, "", servertest.JSONPost(f.Base))
	var res wire.SessionResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("%s = %s: %v", route, out, err)
	}
	return res
}

// SendNext sends text as the session's Next prompt.
func (f PromptFixture) SendNext(t *testing.T, text string, ids ...string) wire.SessionResult {
	t.Helper()
	return f.WebPost(t, "/v1/sessions/prompt", wire.SessionPromptRequest{ID: f.ID, Text: text, Images: ids, SendNext: true})
}

// GoWorking has the fake start a turn and waits for the session to report it.
func (f PromptFixture) GoWorking(t *testing.T) {
	t.Helper()
	servertest.Report(t, f.Conv, agentfake.Control{State: "working"})
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool {
		return s.Status.State == wire.SessionWorking && !s.Status.Background
	})
}

// StoredNext is the Next prompt in the session's meta, nil when there is none.
func (f PromptFixture) StoredNext(t *testing.T) map[string]any {
	t.Helper()
	next, _ := servertest.ReadMeta(t, f.H, f.ID)["next_prompt"].(map[string]any)
	return next
}

// HoldNext marks the stored Next prompt held.
func (f PromptFixture) HoldNext(t *testing.T) {
	t.Helper()
	servertest.EditMeta(t, f.H, f.ID, func(meta map[string]any) {
		next, ok := meta["next_prompt"].(map[string]any)
		if !ok {
			t.Fatal("no Next prompt to hold")
		}
		next["held"] = true
	})
}

// Upload saves n images to the session and returns their ids and paths.
func (f PromptFixture) Upload(t *testing.T, n int) (ids, paths []string) {
	t.Helper()
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 8)...)
	for range n {
		res, err := f.H.Client.Sessions.AddImage(f.Ctx, f.ID, png)
		if err != nil || res.Refused {
			t.Fatalf("upload = %+v, %v", res, err)
		}
		ids = append(ids, res.ID)
		paths = append(paths, filepath.Join(f.H.SessionsDir, f.ID, "images", res.Name))
	}
	return ids, paths
}

// PastedEntry is the submitted-log line of a prompt with images: each path
// pasted, a space, the text.
func PastedEntry(text string, paths ...string) string {
	var sb strings.Builder
	for _, p := range paths {
		sb.WriteString("\x1b[200~" + p + "\x1b[201~")
	}
	sb.WriteString(" " + text)
	return strconv.Quote(sb.String()) + "\n"
}

// NothingSent closes the dialog from the fake's side and sends a Tab: any key
// the refused answer sent would be logged ahead of it.
func (f PromptFixture) NothingSent(t *testing.T) {
	t.Helper()
	servertest.Report(t, f.Conv, agentfake.Control{State: "idle"})
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	if res := f.Keys(t, wire.SessionKeysRequest{Key: "Tab"}); res.Refused {
		t.Fatalf("tab = %+v", res)
	}
	servertest.WaitForSubmitted(t, f.Conv, strconv.Quote("<tab>")+"\n")
}
