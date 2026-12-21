package chatdrafts_test

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

func arm(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func disarm(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.Remove(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}

func hookRig(t *testing.T, dir string) rigs.DesignsFixture {
	t.Helper()
	return rigs.StartDesigns(t, func(c *server.Config) { c.ForkHookDir = dir })
}

func rawCreate(t *testing.T, f rigs.DesignsFixture, req ops.ChatDraftCreateRequest) (int, string) {
	t.Helper()
	b, _ := json.Marshal(req)
	return servertest.WebPostJSON(t, f.Base+"/v1/agents/drafts/create", string(b), f.Ck, "", servertest.JSONPost(f.Base))
}

func TestForkHooks_SaveFailRefusesTheChatDraftCreateAndStoresNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := hookRig(t, dir)
	req := ops.ChatDraftCreateRequest{Project: "proj", Brief: "do it", Folder: ops.ChatDraftFolderTrunk}

	arm(t, dir, chatdrafts.HookSaveFail)
	if code, body := rawCreate(t, f, req); code != http.StatusInternalServerError {
		t.Fatalf("armed create = %d %s, want 500", code, body)
	}
	disarm(t, dir, chatdrafts.HookSaveFail)
	res := create(t, f, req)
	if res.Draft == nil {
		t.Fatalf("disarmed create = %+v, want a draft", res)
	}
}

// worktreeFolder is where a draft's worktree name lands, and whether its
// branch exists.
func worktreeFolder(t *testing.T, f rigs.DesignsFixture, name string) (folder string, branch bool) {
	t.Helper()
	repo, err := git.FindRepo(f.Repo)
	if err != nil {
		t.Fatal(err)
	}
	err = exec.Command("git", "-C", f.Repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+name).Run()
	return filepath.Join(repo.LinkedWorktreeDir(), name), err == nil
}

func TestForkHooks_StartFailRemovesTheWorktreeAndTheBranchThenStartWorks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := hookRig(t, dir)
	d := mustCreate(t, f, ops.ChatDraftCreateRequest{Folder: ops.ChatDraftFolderWorktree, Worktree: "hook-wt"})

	arm(t, dir, chatdrafts.HookStartFail)
	res := post(t, f, "start", ops.ChatDraftReadRequest{ID: d.ID})
	if !res.Refused || res.Message != chatdrafts.ErrHookStartFail.Error() {
		t.Fatalf("armed start = %+v", res)
	}
	got := post(t, f, "read", ops.ChatDraftReadRequest{ID: d.ID}).Draft
	if got == nil || got.StartError != chatdrafts.ErrHookStartFail.Error() {
		t.Fatalf("draft after failed start = %+v, want the error", got)
	}
	folder, branch := worktreeFolder(t, f, "hook-wt")
	if _, err := os.Stat(folder); !os.IsNotExist(err) || branch {
		t.Errorf("after a failed start: folder stat = %v, branch exists = %v, want both gone", err, branch)
	}

	disarm(t, dir, chatdrafts.HookStartFail)
	if res := post(t, f, "start", ops.ChatDraftReadRequest{ID: d.ID}); res.Started == "" {
		t.Fatalf("disarmed start = %+v, want a chat", res)
	}
}

// postCheckout makes git run script in each new worktree and returns the hook's
// path.
func postCheckout(t *testing.T, f rigs.DesignsFixture, script string) string {
	t.Helper()
	hook := filepath.Join(f.Repo, ".git", "hooks", "post-checkout")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return hook
}

// refusedStart starts draft id, expects a refusal that makes no chat and is
// saved on the draft, and returns its message.
func refusedStart(t *testing.T, f rigs.DesignsFixture, id string) string {
	t.Helper()
	res := post(t, f, "start", ops.ChatDraftReadRequest{ID: id})
	if !res.Refused || res.Started != "" || res.Reason != wire.ReasonSessionWorktreeExists {
		t.Fatalf("start = %+v, want a %s refusal", res, wire.ReasonSessionWorktreeExists)
	}
	if got := post(t, f, "read", ops.ChatDraftReadRequest{ID: id}).Draft; got == nil || got.StartError != res.Message {
		t.Fatalf("draft = %+v, want %q saved", got, res.Message)
	}
	return res.Message
}

func gitIn(t *testing.T, repo string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func TestForkHooks_StartFailKeepsAWorktreeWithChangesAndNamesIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := hookRig(t, dir)
	hook := postCheckout(t, f, "echo x > dirty.txt")
	d := mustCreate(t, f, ops.ChatDraftCreateRequest{Folder: ops.ChatDraftFolderWorktree, Worktree: "dirty-wt"})

	arm(t, dir, chatdrafts.HookStartFail)
	res := post(t, f, "start", ops.ChatDraftReadRequest{ID: d.ID})
	folder, _ := worktreeFolder(t, f, "dirty-wt")
	if !res.Refused || !strings.Contains(res.Message, folder+" was kept") {
		t.Fatalf("armed start = %+v, want the error naming %s", res, folder)
	}
	if _, err := os.Stat(folder); err != nil {
		t.Errorf("worktree folder: %v", err)
	}
	if got := post(t, f, "read", ops.ChatDraftReadRequest{ID: d.ID}).Draft; got == nil || got.StartError != res.Message {
		t.Fatalf("draft = %+v, want the error saved", got)
	}

	disarm(t, dir, chatdrafts.HookStartFail)
	want := "the folder " + folder + " and the branch dirty-wt already exist; remove them or pick another worktree name"
	if msg := refusedStart(t, f, d.ID); msg != want {
		t.Errorf("retry message = %q, want %q", msg, want)
	}
	if _, err := os.Stat(filepath.Join(folder, "dirty.txt")); err != nil {
		t.Errorf("the retry touched the kept worktree: %v", err)
	}

	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	gitIn(t, f.Repo, "worktree", "remove", "--force", folder)
	want = "the branch dirty-wt already exists; remove it or pick another worktree name"
	if msg := refusedStart(t, f, d.ID); msg != want {
		t.Errorf("branch-only message = %q, want %q", msg, want)
	}
	gitIn(t, f.Repo, "branch", "-D", "dirty-wt")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	want = "the folder " + folder + " already exists; remove it or pick another worktree name"
	if msg := refusedStart(t, f, d.ID); msg != want {
		t.Errorf("folder-only message = %q, want %q", msg, want)
	}
	if err := os.Remove(folder); err != nil {
		t.Fatal(err)
	}
	if res := post(t, f, "start", ops.ChatDraftReadRequest{ID: d.ID}); res.Started == "" {
		t.Fatalf("start after removing the leftovers = %+v, want a chat", res)
	}
}

func TestForkHooks_StartFailNamesABranchItCouldNotDelete(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := hookRig(t, dir)
	// A held ref lock fails the branch delete after the folder is removed.
	hook := postCheckout(t, f, `touch "$(git rev-parse --git-common-dir)/refs/heads/locked-wt.lock"`)
	d := mustCreate(t, f, ops.ChatDraftCreateRequest{Folder: ops.ChatDraftFolderWorktree, Worktree: "locked-wt"})

	arm(t, dir, chatdrafts.HookStartFail)
	want := chatdrafts.ErrHookStartFail.Error() + " (the branch locked-wt was kept)"
	if res := post(t, f, "start", ops.ChatDraftReadRequest{ID: d.ID}); !res.Refused || res.Message != want {
		t.Fatalf("armed start = %+v, want %q", res, want)
	}
	folder, branch := worktreeFolder(t, f, "locked-wt")
	if _, err := os.Stat(folder); !os.IsNotExist(err) || !branch {
		t.Fatalf("folder stat = %v, branch exists = %v, want only the branch left", err, branch)
	}

	disarm(t, dir, chatdrafts.HookStartFail)
	want = "the branch locked-wt already exists; remove it or pick another worktree name"
	if msg := refusedStart(t, f, d.ID); msg != want {
		t.Errorf("retry message = %q, want %q", msg, want)
	}

	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(f.Repo, ".git", "refs", "heads", "locked-wt.lock")); err != nil {
		t.Fatal(err)
	}
	gitIn(t, f.Repo, "branch", "-D", "locked-wt")
	if res := post(t, f, "start", ops.ChatDraftReadRequest{ID: d.ID}); res.Started == "" {
		t.Fatalf("start after removing the branch = %+v, want a chat", res)
	}
}

func TestForkHooks_StartFailDoesNothingWithoutAWorktreeFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := hookRig(t, dir)
	arm(t, dir, chatdrafts.HookStartFail)
	d := mustCreate(t, f, ops.ChatDraftCreateRequest{Folder: ops.ChatDraftFolderTrunk})
	if res := post(t, f, "start", ops.ChatDraftReadRequest{ID: d.ID}); res.Started == "" {
		t.Fatalf("trunk start with start-fail armed = %+v, want a chat", res)
	}
}

func TestForkHooks_UnsetDirRefusesNothing(t *testing.T) {
	t.Parallel()
	if chatdrafts.HookArmed("", chatdrafts.HookSaveFail) || chatdrafts.HookArmed("", chatdrafts.HookStartFail) {
		t.Fatal("an empty hook dir armed a hook")
	}
	f := hookRig(t, "")
	d := mustCreate(t, f, ops.ChatDraftCreateRequest{Folder: ops.ChatDraftFolderWorktree, Worktree: "plain-wt"})
	if res := post(t, f, "start", ops.ChatDraftReadRequest{ID: d.ID}); res.Started == "" {
		t.Fatalf("start with no hook dir = %+v, want a chat", res)
	}
}

func TestForkHooks_SaveFailFailsTheChatDraftSaveButNotTheStart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := hookRig(t, dir)
	d := mustCreate(t, f, ops.ChatDraftCreateRequest{Folder: ops.ChatDraftFolderTrunk})
	arm(t, dir, chatdrafts.HookSaveFail)

	b, _ := json.Marshal(ops.ChatDraftSaveRequest{ID: d.ID, Brief: "later", Revision: d.Revision})
	if code, body := servertest.WebPostJSON(t, f.Base+"/v1/agents/drafts/save", string(b), f.Ck, "", servertest.JSONPost(f.Base)); code != http.StatusInternalServerError {
		t.Fatalf("armed save = %d %s, want 500", code, body)
	}
	if got := post(t, f, "read", ops.ChatDraftReadRequest{ID: d.ID}).Draft; got == nil || got.Brief != d.Brief {
		t.Errorf("draft after failed save = %+v, want it unchanged", got)
	}
	res := post(t, f, "start", ops.ChatDraftStartRequest{ID: d.ID, Edit: &ops.ChatDraftEdit{Brief: "later"}})
	if res.Refused || res.Started == "" {
		t.Fatalf("start with save-fail armed = %+v, want a chat", res)
	}
}
