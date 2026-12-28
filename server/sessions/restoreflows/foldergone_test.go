package restoreflows_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

// goneChat is a fake Claude chat of project proj in a folder of its own.
type goneChat struct {
	h              *servertest.Harness
	ctx            context.Context
	evs            <-chan wire.Event
	id, conv, gone string
	home           string
	// repo is the project root and side its linked worktree.
	repo, side, transcripts string
}

// startGoneChat is a stopped chat whose folder was deleted.
func startGoneChat(t *testing.T) goneChat {
	t.Helper()
	f := startChatInOwnFolder(t)
	stopFakeSession(f.ctx, t, f.h, f.evs, f.id)
	if err := os.RemoveAll(f.gone); err != nil {
		t.Fatal(err)
	}
	return f
}

// startChatInOwnFolder is a live, Idle chat with a transcript in the folder
// f.gone.
func startChatInOwnFolder(t *testing.T, opts ...func(*server.Config)) goneChat {
	t.Helper()
	store, bin, home := t.TempDir(), t.TempDir(), t.TempDir()
	repo, side := testutil.TempRepoWithLinkedWorktree(t, "side")
	testutil.WriteFile(t, store, "proj/project.json", `{"name":"proj"}`)
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	// A test that writes require-trust asks the trust dialog of later launches.
	script := "#!/bin/sh\nexport " + agentfake.TUIEnv + "=1\n" +
		"[ -f '" + filepath.Join(home, "require-trust") + "' ] && export " + agentfake.TUITrustEnv + "=1\n" +
		"exec '" + os.Args[0] + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, store, append([]func(*server.Config){servertest.WithTestHolder(),
		func(c *server.Config) { c.KeysSettleStep = 20 * time.Millisecond },
		servertest.WithEnv("PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
			"HOME="+home, "CLAUDE_CONFIG_DIR="+filepath.Join(home, ".claude"))}, opts...)...)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	evs, err := h.Client.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(t.TempDir(), "old")
	if err := os.Mkdir(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	f := goneChat{h: h, ctx: ctx, evs: evs, gone: gone, home: home, repo: repo, side: side,
		transcripts: filepath.Join(home, ".claude", "projects")}
	res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: gone, Harness: "claude", Name: "kept"})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	f.id = res.Session.ID
	f.conv, _ = readMeta(t, h, f.id)["conversation_id"].(string)
	f.waitState(t, wire.SessionIdle)
	f.appendTurn(t, 1111)
	return f
}

// appendTurn has the fake Claude write one turn of tokens to its transcript,
// which must stay the chat's only one.
func (f goneChat) appendTurn(t *testing.T, tokens int) {
	t.Helper()
	if err := agentfake.SendTUIControl(f.home, f.conv, agentfake.Control{Action: agentfake.ActionUsage, Tokens: tokens}); err != nil {
		t.Fatal(err)
	}
	f.waitTranscript(t, fmt.Sprintf(`"input_tokens":%d`, tokens))
}

func recordedDir(t *testing.T, f goneChat) string {
	t.Helper()
	rec, err := conversations.Read(f.h.ConversationsDir, f.conv)
	if err != nil {
		t.Fatal(err)
	}
	return rec.Dir
}

func (f goneChat) waitState(t *testing.T, state string) {
	t.Helper()
	servertest.WaitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Status.State == state })
}

// waitTranscript waits until the chat's only transcript holds text.
func (f goneChat) waitTranscript(t *testing.T, text string) {
	t.Helper()
	testutil.WaitFor(t, 10*time.Second, "the transcript to hold "+text, func() bool {
		paths, _ := filepath.Glob(filepath.Join(f.transcripts, "*", f.conv+".jsonl"))
		if len(paths) != 1 {
			return false
		}
		data, err := os.ReadFile(paths[0])
		return err == nil && strings.Contains(string(data), text)
	})
}

func (f goneChat) resume(t *testing.T, req wire.SessionResumeRequest) wire.SessionResult {
	t.Helper()
	req.ID = f.id
	res, err := f.h.Client.Sessions.ResumeOnModel(f.ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (f goneChat) worktrees(t *testing.T) string {
	t.Helper()
	return testutil.GitOutput(t, f.repo, "worktree", "list", "--porcelain")
}

func realPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestRestoreFolderGone_ContinuesInThePickedFolder(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		// pick returns the request and the folder it should run in.
		pick    func(t *testing.T, f goneChat) (wire.SessionResumeRequest, string)
		removed bool
		made    bool
	}{
		"project root": {pick: func(_ *testing.T, f goneChat) (wire.SessionResumeRequest, string) {
			return wire.SessionResumeRequest{Dir: f.repo}, f.repo
		}},
		"existing worktree of a removed chat": {removed: true, pick: func(t *testing.T, f goneChat) (wire.SessionResumeRequest, string) {
			wt := realPath(t, f.side)
			return wire.SessionResumeRequest{Dir: wt}, wt
		}},
		"new worktree": {made: true, pick: func(_ *testing.T, _ goneChat) (wire.SessionResumeRequest, string) {
			return wire.SessionResumeRequest{Worktree: "fresh"}, ""
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startGoneChat(t)
			kept := map[string]any{"name": "kept", "project": "proj", "model": "opus", "effort": "high",
				"tier": "strongest", "initiative": "ini", "initiative_step": "step"}
			editMeta(t, f.h, f.id, kept)
			req, want := tc.pick(t, f)
			if tc.removed {
				removeChat(f.ctx, t, f.h, f.id)
				f.id = f.conv // A removed chat has no session id to name it.
			}
			res := f.resume(t, req)
			if res.Refused || res.Session == nil {
				t.Fatalf("restore = %+v, want the chat running", res)
			}
			if tc.removed {
				f.id = res.Session.ID
			} else if res.Session.ID != f.id {
				t.Errorf("id = %q, want %q", res.Session.ID, f.id)
			}
			dir := res.Session.Dir
			if want == "" {
				if filepath.Base(dir) != "fresh" || !strings.Contains(f.worktrees(t), "branch refs/heads/fresh") {
					t.Errorf("dir = %q, want a new worktree fresh", dir)
				}
			} else if realPath(t, dir) != realPath(t, want) {
				t.Errorf("dir = %q, want %q", dir, want)
			}
			meta := readMeta(t, f.h, f.id)
			made, _ := meta["made_worktree"].(bool)
			if meta["dir"] != dir || made != tc.made || meta["conversation_id"] != f.conv {
				t.Errorf("meta = %v, want dir %s, made %v and the same conversation", meta, dir, tc.made)
			}
			for key, want := range kept {
				if meta[key] != want {
					t.Errorf("meta %s = %v, want %v", key, meta[key], want)
				}
			}
			if got := recordedDir(t, f); got != dir {
				t.Errorf("record dir = %q, want %q", got, dir)
			}
			f.waitState(t, wire.SessionIdle)
			f.appendTurn(t, 2222)
		})
	}
}

func TestRestoreFolderGone_ServerStartMovesNothing(t *testing.T) {
	t.Parallel()
	f := startChatInOwnFolder(t, resumeOnStart)
	before := f.worktrees(t)
	killWhileDown(t, f.h, f.id)
	if err := os.RemoveAll(f.gone); err != nil {
		t.Fatal(err)
	}

	f.h.Restart(t)

	waitForSnapshot(f.ctx, t, f.h, f.id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
	if res := f.resume(t, wire.SessionResumeRequest{}); res.Reason != wire.ReasonSessionDirGone || res.GoneDir != f.gone {
		t.Errorf("no folder = %+v, want dir-gone with %s", res, f.gone)
	}
	if meta := readMeta(t, f.h, f.id); meta["dir"] != f.gone || f.worktrees(t) != before {
		t.Errorf("dir = %v, want the chat left in %s and no new worktree", meta["dir"], f.gone)
	}
}

func TestRestoreFolderGone_PickedFolderAsksForTrust(t *testing.T) {
	t.Parallel()
	f := startGoneChat(t)
	if err := os.WriteFile(filepath.Join(f.home, "require-trust"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if res := f.resume(t, wire.SessionResumeRequest{Dir: f.repo}); res.Refused {
		t.Fatalf("restore = %+v", res)
	}
	testutil.WaitFor(t, 10*time.Second, "the trust card", func() bool {
		chat, err := f.h.Client.Sessions.Chat(f.ctx, f.id)
		return err == nil && len(chat.Questions) == 1 && chat.Questions[0].Source == wire.CardSourceClaudeDialog
	})
}

func TestRestoreFolderGone_NewWorktreeAnswersTrust(t *testing.T) {
	t.Parallel()
	f := startGoneChat(t)
	if err := os.WriteFile(filepath.Join(f.home, "require-trust"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if res := f.resume(t, wire.SessionResumeRequest{Worktree: "fresh"}); res.Refused {
		t.Fatalf("restore = %+v", res)
	}
	f.waitState(t, wire.SessionIdle)
}

func TestRestoreFolderGone_ProjectGoneToo(t *testing.T) {
	t.Parallel()
	for name, removed := range map[string]bool{"stopped": false, "removed": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startGoneChat(t)
			editMeta(t, f.h, f.id, map[string]any{"project": "old-site"})
			if removed {
				removeChat(f.ctx, t, f.h, f.id)
				f.id = f.conv
			}

			res := f.resume(t, wire.SessionResumeRequest{})

			if res.Reason != wire.ReasonSessionNoProject || res.GoneDir != "" {
				t.Errorf("restore = %+v, want project-not-registered with no old folder", res)
			}
		})
	}
}

func TestRestoreFolderGone_Refusals(t *testing.T) {
	t.Parallel()
	f := startGoneChat(t)
	deleted := realPath(t, f.side)
	if err := os.RemoveAll(deleted); err != nil {
		t.Fatal(err)
	}
	before := f.worktrees(t)

	res := f.resume(t, wire.SessionResumeRequest{})
	if res.Reason != wire.ReasonSessionDirGone || res.GoneDir != f.gone {
		t.Errorf("no folder = %+v, want dir-gone with %s", res, f.gone)
	}
	for name, req := range map[string]wire.SessionResumeRequest{
		"foreign folder":  {Dir: t.TempDir()},
		"deleted folder":  {Dir: deleted},
		"existing branch": {Worktree: "main"},
		"bad name":        {Worktree: "../escape"},
	} {
		if res := f.resume(t, req); !res.Refused || res.Reason != wire.ReasonSessionBadRequest {
			t.Errorf("%s = %+v, want a bad-request refusal", name, res)
		}
	}
	if after := f.worktrees(t); after != before {
		t.Errorf("worktrees = %q, want them unchanged", after)
	}

	for name, kind := range map[string]map[string]any{
		"design": {"flow": "design"},
		"ticket": {"flow": "", "ticket": "proj:epic/01"},
	} {
		editMeta(t, f.h, f.id, kind)
		if res := f.resume(t, wire.SessionResumeRequest{Dir: f.repo}); res.Reason != wire.ReasonSessionDirGone || res.GoneDir != "" {
			t.Errorf("%s session = %+v, want dir-gone with no old folder", name, res)
		}
	}
	if meta := readMeta(t, f.h, f.id); meta["dir"] != f.gone {
		t.Errorf("dir = %v, want the refused chat left in %s", meta["dir"], f.gone)
	}
}
