package convflows_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/designs/drafts"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/claudefake"
)

// blockingStates are the login states that refuse a new Claude session.
var blockingStates = []struct {
	name   string
	block  func(*claudefake.State)
	state  claudeauth.State
	reason string
	title  string
}{
	{"logged out", logOutClaude, claudeauth.StateLoggedOut, loginwire.ReasonClaudeLoggedOut, "Claude is logged out"},
	{"keychain locked", lockKeychain, claudeauth.StateLocked, loginwire.ReasonClaudeKeychainLocked, "The keychain on the gx Mac is locked"},
}

// The flows that make a draft, a map or a worktree before the session.
// Large: a refused start leaving a stray worktree, draft change or epic only shows with the real git repo, drafts and login together.
func TestClaudeStartRefusalFlows_DraftsAndDesigns(t *testing.T) {
	t.Parallel()
	for _, c := range blockingStates {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			// A started Codex draft finds this TUI fake on PATH, never a real codex.
			bin := t.TempDir()
			script := "#!/bin/sh\nexport " + agentfake.TUIEnv + "=1\nexec '" + os.Args[0] + "' \"$@\"\n"
			if err := os.WriteFile(filepath.Join(bin, "codex"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			fake := claudefake.New(t)
			// The default harness is claude; the live design session names the fake.
			f := rigs.StartPromptSessionWith(t, 5*time.Second, servertest.WithClaudeLogin(fake), servertest.WithDefaultHarness("claude"),
				servertest.WithEnv("PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "CODEX_HOME="+t.TempDir()))
			waitClaudeLogin(t, f.H, claudeauth.StateLoggedIn)

			plain := createChatDraft(t, f.DesignsFixture, ops.ChatDraftCreateRequest{Folder: ops.ChatDraftFolderWorktree, Worktree: "draft-wt"})
			png := "\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 16)
			if code, out := servertest.WebPostJSON(t, f.Base+"/v1/agents/drafts/images?id="+plain, png, f.Ck, "", servertest.JSONPost(f.Base)); code != http.StatusOK {
				t.Fatalf("upload = %d %s", code, out)
			}
			forked := createChatDraft(t, f.DesignsFixture, ops.ChatDraftCreateRequest{Folder: ops.ChatDraftFolderTrunk, FromSession: f.ID})
			codex := createChatDraft(t, f.DesignsFixture, ops.ChatDraftCreateRequest{Folder: ops.ChatDraftFolderTrunk, Harness: "codex"})
			designDraft, err := f.H.Client.Sessions.CreateDesignDraft(f.Ctx, ops.DesignDraftCreateRequest{Project: "proj", Slug: "fresh-idea", Idea: "an idea"})
			if err != nil || designDraft.Draft == nil {
				t.Fatalf("create design draft = %+v, %v", designDraft, err)
			}

			fake.Update(c.block)
			waitClaudeLogin(t, f.H, c.state)

			gitState := func() string {
				t.Helper()
				var all []byte
				for _, args := range [][]string{{"worktree", "list"}, {"branch", "--list"}} {
					out, err := exec.Command("git", append([]string{"-C", f.Repo}, args...)...).CombinedOutput()
					if err != nil {
						t.Fatalf("git %v: %v\n%s", args, err, out)
					}
					all = append(all, out...)
				}
				return string(all)
			}
			gitBefore := gitState()
			checkRefusal := func(entry string, refused bool, reason, msg string) {
				t.Helper()
				if !refused || reason != c.reason || msg != c.title {
					t.Errorf("%s = refused %v %q %q; want %s %q", entry, refused, reason, msg, c.reason, c.title)
				}
				if after := gitState(); after != gitBefore {
					t.Errorf("%s changed git:\n%s\nwant\n%s", entry, after, gitBefore)
				}
				if live := f.Live(t); len(live) != 1 || live[0].ID != f.ID {
					t.Errorf("%s: live sessions = %+v, want only %s", entry, live, f.ID)
				}
			}

			chats := chatdrafts.New(f.H.StateDir)
			for name, id := range map[string]string{"chat draft start": plain, "forked draft start": forked} {
				before, err := chats.Get(id)
				if err != nil {
					t.Fatal(err)
				}
				res := startChatDraft(t, f.DesignsFixture, id)
				checkRefusal(name, res.Refused, res.Reason, res.Message)
				if after, err := chats.Get(id); err != nil || !reflect.DeepEqual(after, before) {
					t.Errorf("%s: draft = %+v, %v; want %+v", name, after, err, before)
				}
			}

			designs := drafts.New(f.H.StateDir)
			id := designDraft.Draft.ID
			before, err := designs.Get(id)
			if err != nil {
				t.Fatal(err)
			}
			res, err := f.H.Client.Sessions.OpenDesign(f.Ctx, wire.DesignOpenRequest{Epic: "fresh-idea", NewDesign: true, Idea: "an idea", Project: "proj", DraftID: id})
			if err != nil {
				t.Fatal(err)
			}
			checkRefusal("new design", res.Refused, res.Reason, res.Message)
			if after, err := designs.Get(id); err != nil || !reflect.DeepEqual(after, before) {
				t.Errorf("new design: draft = %+v, %v; want %+v", after, err, before)
			}
			if _, err := os.Stat(filepath.Join(f.H.TicketStore, "proj", "fresh-idea")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("new design: epic stat = %v, want no epic", err)
			}

			open := f.Open(t, "proj:map", true)
			checkRefusal("design open", open.Refused, open.Reason, open.Message)
			if attach := f.Open(t, "proj:map", false); attach.Session == nil || attach.Session.ID != f.ID {
				t.Errorf("open of the live design = %+v, want session %s", attach, f.ID)
			}

			if res := startChatDraft(t, f.DesignsFixture, codex); res.Refused || res.Started == "" {
				t.Errorf("codex draft start = %+v, want a chat", res)
			}
		})
	}
}

func postChatDraft(t *testing.T, f rigs.DesignsFixture, path string, body any) ops.ChatDraftResult {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	code, out := servertest.WebPostJSON(t, f.Base+"/v1/agents/drafts/"+path, string(b), f.Ck, "", servertest.JSONPost(f.Base))
	var res ops.ChatDraftResult
	if code != http.StatusOK || json.Unmarshal([]byte(out), &res) != nil {
		t.Fatalf("POST %s = %d %s", path, code, out)
	}
	return res
}

func createChatDraft(t *testing.T, f rigs.DesignsFixture, req ops.ChatDraftCreateRequest) string {
	t.Helper()
	req.Project, req.Brief = "proj", "do the thing"
	res := postChatDraft(t, f, "create", req)
	if res.Draft == nil {
		t.Fatalf("create draft = %+v", res)
	}
	return res.Draft.ID
}

func startChatDraft(t *testing.T, f rigs.DesignsFixture, id string) ops.ChatDraftResult {
	t.Helper()
	return postChatDraft(t, f, "start", ops.ChatDraftStartRequest{ID: id})
}

func TestClaudeStartRefusalFlows(t *testing.T) {
	t.Parallel()
	for _, c := range blockingStates {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fake := claudefake.New(t)
			f := rigs.StartPromptSessionWith(t, 5*time.Second, servertest.WithClaudeLogin(fake), servertest.WithChatHarness("claude"))
			waitClaudeLogin(t, f.H, claudeauth.StateLoggedIn)
			fake.Update(c.block)
			waitClaudeLogin(t, f.H, c.state)

			mark, err := f.H.Client.Sessions.MarkActionable(f.Ctx, wire.MarkActionableRequest{ID: f.ID, Reason: "next", Action: []string{"/clear", "/gx-design proj:map"}})
			if err != nil || mark.Refused {
				t.Fatalf("mark actionable = %+v, %v", mark, err)
			}
			// The login only gates the claude harness, which the fake program is not.
			dir := filepath.Join(f.H.SessionsDir, f.ID)
			setHarness(t, dir, "claude")
			// Only a chat reader derives a design Continue, so write it.
			before := readSessionMeta(t, dir)
			before.Actionable.DesignContinue = true
			if err := sessions.WriteMeta(dir, before); err != nil {
				t.Fatal(err)
			}

			check := func(entry string, res wire.SessionResult, err error) {
				t.Helper()
				if err != nil || !res.Refused || res.Reason != c.reason {
					t.Errorf("%s = %+v, %v; want refusal %s", entry, res, err, c.reason)
				}
				after := readSessionMeta(t, dir)
				if after.Run != before.Run || after.Actionable.Reason != before.Actionable.Reason || !after.Actionable.DesignContinue {
					t.Errorf("%s: run %d actionable %+v, want run %d and the Actionable kept", entry, after.Run, after.Actionable, before.Run)
				}
			}

			res, err := f.H.Client.Sessions.Switch(f.Ctx, wire.SessionSwitchRequest{ID: f.ID, Model: "opus"})
			check("switch", res, err)
			res, err = f.H.Client.Sessions.Prompt(f.Ctx, wire.SessionPromptRequest{ID: f.ID, Continue: true})
			check("prompt continue", res, err)
			run, err := f.H.Client.Sessions.RunAction(f.Ctx, f.ID)
			check("run action", run, err)

			if res := f.Prompt(t, "still here"); res.Refused {
				t.Errorf("typed message = %+v, want sent", res)
			}

			setHarness(t, dir, "codex")
			res, err = f.H.Client.Sessions.Switch(f.Ctx, wire.SessionSwitchRequest{ID: f.ID, Model: "gpt"})
			if res.Reason == c.reason {
				t.Errorf("codex switch = %+v, %v; want no login refusal", res, err)
			}
		})
	}
}

func readSessionMeta(t *testing.T, dir string) sessions.Meta {
	t.Helper()
	meta, err := sessions.ReadMeta(dir)
	if err != nil {
		t.Fatal(err)
	}
	return meta
}

func setHarness(t *testing.T, dir, name string) {
	t.Helper()
	meta := readSessionMeta(t, dir)
	meta.Harness = name
	if err := sessions.WriteMeta(dir, meta); err != nil {
		t.Fatal(err)
	}
}
