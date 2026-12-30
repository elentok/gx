package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/server/wire/prompttext"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/spf13/cobra"
)

func TestDesignOpenRequest(t *testing.T) {
	t.Setenv(holder.AgentSessionEnv, "")
	got, err := designOpenRequest("fresh", "an idea", "proj", nil, false)
	want := wire.DesignOpenRequest{Epic: "fresh", NewDesign: true, Idea: "an idea", Project: "proj"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("request = %+v, %v, want %+v", got, err, want)
	}
	if got, err := designOpenRequest("proj:map", "", "", nil, true); err != nil || !reflect.DeepEqual(got, wire.DesignOpenRequest{Epic: "proj:map", New: true}) {
		t.Errorf("plain request = %+v, %v", got, err)
	}
}

func TestDesignOpenRequest_MakesImagePathsAbsolute(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cmd := newDesignsOpenCmd(Deps{Env: cmdbase.Env{Env: cmdtest.EnvFor(t)}})
	if err := cmd.ParseFlags([]string{"--image", "a.png", "--image", "/tmp/b,c.png"}); err != nil {
		t.Fatal(err)
	}
	images, err := cmd.Flags().GetStringArray("image")
	if err != nil {
		t.Fatal(err)
	}
	got, err := designOpenRequest("fresh", "an idea", "proj", images, false)
	want := []string{filepath.Join(cwd, "a.png"), "/tmp/b,c.png"}
	if err != nil || !reflect.DeepEqual(got.ImagePaths, want) {
		t.Errorf("image paths = %q, %v, want %q", got.ImagePaths, err, want)
	}
}

func TestDesignOpenRequest_SendsTheCallingSession(t *testing.T) {
	t.Setenv(holder.AgentSessionEnv, "chat-1")
	got, err := designOpenRequest("fresh", "an idea", "proj", nil, false)
	if err != nil || got.FromSession != "chat-1" {
		t.Errorf("request = %+v, %v, want from_session chat-1", got, err)
	}
}

func TestDesignsOpenCmd_UsageErrors(t *testing.T) {
	for name, args := range map[string][]string{
		"idea without project": {"fresh", "--idea", "x"},
		"project without idea": {"fresh", "--project", "proj"},
		"new with new design":  {"fresh", "--new", "--idea", "x", "--project", "proj"},
		"image without idea":   {"proj:map", "--image", "a.png"},
	} {
		cmd := newDesignsOpenCmd(Deps{Env: cmdbase.Env{Env: cmdtest.EnvFor(t)}})
		cmd.SetArgs(args)
		cmd.SilenceUsage, cmd.SilenceErrors = true, true
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "--") {
			t.Errorf("%s: err = %v, want a usage error", name, err)
		}
	}
}

func TestDesignsOpen_NewDesignJSON(t *testing.T) {
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "plain", "01", "first", "")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder(), servertest.WithChatHarness(string(agentfake.HarnessKind)), servertest.WithDefaultHarness(string(agentfake.HarnessKind)))

	for name, tc := range map[string]struct {
		slug   string
		reason string
	}{"started": {"fresh-idea", ""}, "bad slug": {"Bad Slug", wire.ReasonSessionBadRequest}} {
		req, err := designOpenRequest(tc.slug, "an idea", "proj", nil, false)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		err = runDesignsOpen(context.Background(), h.Client, &out, true, req)
		if tc.reason != "" {
			cmdtest.RequireRefusalExit(t, err)
		} else if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var res wire.SessionResult
		if err := json.Unmarshal(out.Bytes(), &res); err != nil {
			t.Fatalf("%s: output %q: %v", name, out.String(), err)
		}
		if tc.reason == "" && (res.Refused || res.Session == nil || !res.Session.Design) {
			t.Errorf("%s: result = %+v, want a Design session", name, res)
		}
		if tc.reason != "" && (!res.Refused || res.Reason != tc.reason) {
			t.Errorf("%s: result = %+v, want refusal %q", name, res, tc.reason)
		}
	}
}

func TestDesignsOpen_FailedStart(t *testing.T) {
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "plain", "01", "first", "")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder(), servertest.WithChatHarness("no-such-harness"), servertest.WithDefaultHarness("no-such-harness"))
	req := wire.DesignOpenRequest{Epic: "fresh-idea", NewDesign: true, Idea: "idea", Project: "proj"}

	var out bytes.Buffer
	err := runDesignsOpen(context.Background(), h.Client, &out, false, req)
	if err == nil {
		t.Fatal("text mode: err = nil, want non-zero exit")
	}
	if out.String() != "proj:fresh-idea\n" {
		t.Errorf("text output = %q, want only the address (the error carries the start error)", out.String())
	}
	if !strings.Contains(err.Error(), "proj:fresh-idea") {
		t.Errorf("err = %q, want it to name the design and the start error", err)
	}

	req.Epic = "other-idea"
	out.Reset()
	if err := runDesignsOpen(context.Background(), h.Client, &out, true, req); err != nil {
		t.Fatalf("json mode: %v", err)
	}
	var res wire.SessionResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil || !res.EpicCreated || res.StartError == "" {
		t.Errorf("json result = %+v, %v, want epic_created and start_error", res, err)
	}
}

func TestDesignsOpenCmd_ImageTakesAFileThatIsNotAnImage(t *testing.T) {
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "plain", "01", "first", "")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder(), servertest.WithChatHarness(string(agentfake.HarnessKind)), servertest.WithDefaultHarness(string(agentfake.HarnessKind)))
	file := filepath.Join(t.TempDir(), "notes.log")
	if err := os.WriteFile(file, []byte("a log\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := runDesignsCmd(t, newDesignsOpenCmd, h.Client, "with-log", "--idea", "x", "--project", "proj", "--image", file); err != nil {
		t.Fatal(err)
	}
	epic := filepath.Join(store, "proj", "with-log")
	copies, err := filepath.Glob(filepath.Join(epic, ".attached-files", "*", "notes.log"))
	if err != nil || len(copies) != 1 {
		t.Fatalf("copies = %v, %v; want one notes.log", copies, err)
	}
	body, err := os.ReadFile(filepath.Join(epic, "ticket.md"))
	if err != nil || !strings.Contains(string(body), "Files:\n"+copies[0]+"\n") {
		t.Errorf("map = %q, %v; want %s under Files:", body, err, copies[0])
	}
}

func TestDesignsOpenCmd_IdeaFromStdin(t *testing.T) {
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "plain", "01", "first", "")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder(), servertest.WithChatHarness(string(agentfake.HarnessKind)), servertest.WithDefaultHarness(string(agentfake.HarnessKind)))

	for name, tc := range map[string]struct {
		slug, idea, reason string
	}{
		"fits":     {"stdin-idea", "an idea", ""},
		"too long": {"long-idea", strings.Repeat("a", prompttext.MaxSessionPromptBytes+1), wire.ReasonPromptTextTooLong},
	} {
		cmd := newDesignsOpenCmd(Deps{Env: cmdbase.Env{
			Env:       cmdtest.EnvFor(t),
			NewClient: func() (*apiclient.Client, error) { return h.Client, nil },
		}})
		var out bytes.Buffer
		cmd.SetIn(strings.NewReader(tc.idea))
		cmd.SetOut(&out)
		cmd.SetArgs([]string{tc.slug, "--idea", "-", "--project", "proj"})
		cmd.SilenceUsage, cmd.SilenceErrors = true, true
		err := cmd.ExecuteContext(context.Background())
		if tc.reason == "" && err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if tc.reason != "" && (err == nil || !strings.Contains(err.Error(), tc.reason)) {
			t.Errorf("%s: err = %v, want refusal %q", name, err, tc.reason)
		}
	}
}

func TestDesignsDelete_RefusalIsAnErrorAndSuccessDeletes(t *testing.T) {
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "plain", "01", "first", "")
	bare := filepath.Join(store, "proj", "bare")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bare, "ticket.md"), []byte("---\nkind: map\n---\n\n## Initial prompt\n\nidea\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder(), servertest.WithChatHarness(string(agentfake.HarnessKind)), servertest.WithDefaultHarness(string(agentfake.HarnessKind)))

	var out bytes.Buffer
	err := runDesignsDelete(context.Background(), h.Client, &out, false, "proj:plain")
	if err == nil || !strings.Contains(err.Error(), wire.ReasonDesignNotMapEpic) {
		t.Errorf("delete of a loop epic: err = %v, want a refusal", err)
	}
	out.Reset()
	if err := runDesignsDelete(context.Background(), h.Client, &out, false, "proj:bare"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("successful delete printed %q, want nothing", out.String())
	}
	if _, err := os.Stat(bare); !os.IsNotExist(err) {
		t.Errorf("epic dir still there: %v", err)
	}
}

func TestDesignsPromote_RefusalExitsNonZero(t *testing.T) {
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "plain", "01", "first", "")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder())
	dead, sock := deadClient(t)

	run := func(cl *apiclient.Client, args ...string) (string, error) {
		t.Helper()
		return runDesignsCmd(t, newDesignsPromoteCmd, cl, args...)
	}

	if _, err := run(h.Client, "proj:plain", "--findings", "x"); err == nil || !strings.Contains(err.Error(), wire.ReasonDesignNotMapEpic) {
		t.Errorf("text refusal: err = %v", err)
	}
	if out, err := run(h.Client, "proj:plain", "--findings", "x", "--json"); err == nil || !strings.Contains(out, wire.ReasonDesignNotMapEpic) {
		t.Errorf("--json refusal: out = %q, err = %v", out, err)
	}
	if _, err := run(dead, "proj:plain", "--findings", "x"); err == nil || !strings.Contains(err.Error(), wire.ReasonServerNotRunning) {
		t.Errorf("no server: err = %v", err)
	}
	if _, err := os.Stat(sock); !os.IsNotExist(err) {
		t.Errorf("a server was started on %s: %v", sock, err)
	}

	// The findings reach the server: stdin's text ends up in the Initiative.
	bare := filepath.Join(store, "proj", "bare")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bare, "ticket.md"), []byte("---\nkind: map\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := run(h.Client, "proj:bare", "--findings", "-")
	if err != nil || !strings.Contains(out, "proj:bare") {
		t.Errorf("--findings -: out = %q, err = %v", out, err)
	}
	if text, err := os.ReadFile(filepath.Join(bare, "ticket.md")); err != nil || !strings.Contains(string(text), "from stdin") {
		t.Errorf("Initiative = %q, %v, want the stdin findings", text, err)
	}
}

// deadClient dials a socket no server listens on.
func deadClient(t *testing.T) (cl *apiclient.Client, sock string) {
	t.Helper()
	// t.TempDir is too long for a unix socket path.
	sockDir, err := os.MkdirTemp("", "gx")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sock = filepath.Join(sockDir, "s")
	return apiclient.New(sock), sock
}

// runDesignsCmd runs one designs verb against cl, with "from stdin" on stdin.
func runDesignsCmd(t *testing.T, newCmd func(Deps) *cobra.Command, cl *apiclient.Client, args ...string) (string, error) {
	t.Helper()
	cmd := newCmd(Deps{Env: cmdbase.Env{Env: cmdtest.EnvFor(t), NewClient: func() (*apiclient.Client, error) { return cl, nil }}})
	var out bytes.Buffer
	cmd.SetArgs(args)
	cmd.SetIn(strings.NewReader("from stdin\n"))
	cmd.SetOut(&out)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	err := cmd.Execute()
	return out.String(), err
}

func TestDesignsRetryPromote(t *testing.T) {
	hooks := t.TempDir()
	hook := filepath.Join(hooks, chatdrafts.HookPromoteCreateFail)
	if err := os.WriteFile(hook, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	h, _ := startPromotable(t, string(agentfake.HarnessKind), func(c *server.Config) { c.ForkHookDir = hooks })
	for _, epic := range []string{"proj:bare", "proj:other"} {
		var out bytes.Buffer
		if err := runDesignsPromote(t.Context(), h.Client, &out, false, ops.DesignPromoteRequest{Epic: epic, Findings: "found"}); err == nil {
			t.Fatalf("promote %s = %q, want an unfinished promote", epic, out.String())
		}
	}
	run := func(cl *apiclient.Client, args ...string) (string, error) {
		t.Helper()
		return runDesignsCmd(t, newDesignsRetryPromoteCmd, cl, args...)
	}

	if _, err := run(h.Client, "proj:bare"); err == nil || !strings.Contains(err.Error(), ops.ReasonPromoteDesignDeleted) {
		t.Errorf("failed retry: err = %v", err)
	}
	out, err := run(h.Client, "proj:bare", "--json")
	var exit *cmdbase.ExitError
	if !errors.As(err, &exit) || exit.Code != 1 || !strings.Contains(out, ops.ReasonPromoteDesignDeleted) {
		t.Errorf("failed retry --json: out = %q, err = %v", out, err)
	}
	dead, sock := deadClient(t)
	if _, err := run(dead, "proj:bare"); err == nil || !strings.Contains(err.Error(), wire.ReasonServerNotRunning) {
		t.Errorf("no server: err = %v", err)
	}
	if _, err := os.Stat(sock); !os.IsNotExist(err) {
		t.Errorf("a server was started on %s: %v", sock, err)
	}

	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	if out, err := run(h.Client, "proj:bare"); err != nil || !strings.HasPrefix(out, "proj:bare is now an Initiative\n") {
		t.Errorf("retry: out = %q, err = %v", out, err)
	}
	if out, err := run(h.Client, "proj:other", "--json"); err != nil || !strings.Contains(out, `"epic_created": true`) {
		t.Errorf("retry --json: out = %q, err = %v", out, err)
	}
	if _, err := run(h.Client, "proj:bare"); err == nil || !strings.Contains(err.Error(), ops.ReasonPromoteNothingToRetry) {
		t.Errorf("nothing to retry: err = %v", err)
	}
}

// startPromotable is a server whose Design proj:bare can be promoted with the
// given default harness.
func startPromotable(t *testing.T, harnessName string, opts ...func(*server.Config)) (h *servertest.Harness, repo string) {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "plain", "01", "first", "")
	for _, slug := range []string{"bare", "other"} {
		dir := filepath.Join(store, "proj", slug)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "ticket.md"), []byte("---\nkind: map\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	repo = testutil.TempRepo(t)
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	opts = append(opts, servertest.WithTestHolder(), servertest.WithChatHarness(harnessName), servertest.WithDefaultHarness(harnessName))
	return servertest.StartWithStore(t, store, opts...), repo
}

func TestDesignsPromote_StartsTheInitiativeSession(t *testing.T) {
	h, repo := startPromotable(t, string(agentfake.HarnessKind))
	ctx := context.Background()
	if err := h.Server.Workspaces().Create("side"); err != nil {
		t.Fatal(err)
	}
	if err := h.Server.Workspaces().SetMember("proj:bare", "side"); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := runDesignsPromote(ctx, h.Client, &out, false, ops.DesignPromoteRequest{Epic: "proj:bare", Findings: "found"}); err != nil {
		t.Fatal(err)
	}
	snap, err := h.Client.Snapshot(ctx)
	if err != nil || len(snap.Sessions) != 1 || snap.Sessions[0].Status.State == wire.SessionExited {
		t.Fatalf("sessions = %+v, %v, want one live session", snap.Sessions, err)
	}
	id := snap.Sessions[0].ID
	if want := "proj:bare is now an Initiative\n" + id + "\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
	meta := servertest.ReadMeta(t, h, id)
	for key, want := range map[string]any{
		"dir": repo, "harness": string(agentfake.HarnessKind), "tier": "strongest", "flow": nil, "ticket": nil,
	} {
		if meta[key] != want {
			t.Errorf("meta[%s] = %v, want %v", key, meta[key], want)
		}
	}
	if got := h.Server.Workspaces().Workspace(id); got != "side" {
		t.Errorf("workspace = %q, want side", got)
	}
}

func TestDesignsPromote_FailedStartLeavesTheInitiative(t *testing.T) {
	h, _ := startPromotable(t, "no-such-harness")
	ctx := context.Background()
	requireStartError := func(address, startError string) {
		t.Helper()
		page, err := h.Client.Reads.InitiativeDetail(ctx, address)
		if err != nil || page.StartError == "" || !strings.Contains(startError, page.StartError) {
			t.Errorf("%s page start error = %q (err %v), want it in %q", address, page.StartError, err, startError)
		}
	}

	var out bytes.Buffer
	err := runDesignsPromote(ctx, h.Client, &out, false, ops.DesignPromoteRequest{Epic: "proj:bare", Findings: "found"})
	if err == nil || !strings.Contains(err.Error(), "proj:bare") {
		t.Fatalf("text mode: err = %v, want a non-zero exit naming the Initiative", err)
	}
	if out.String() != "proj:bare\n" {
		t.Errorf("text output = %q, want only the address", out.String())
	}
	requireStartError("proj:bare", err.Error())

	out.Reset()
	if err := runDesignsPromote(ctx, h.Client, &out, true, ops.DesignPromoteRequest{Epic: "proj:other", Findings: "found"}); err != nil {
		t.Fatalf("json mode: %v", err)
	}
	var res wire.SessionResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil || !res.EpicCreated || res.StartError == "" || res.Refused {
		t.Fatalf("json result = %+v, %v, want epic_created and start_error", res, err)
	}
	requireStartError("proj:other", res.StartError)
}

func TestPrintPromoteResult(t *testing.T) {
	print := func(jsonOut bool, res wire.SessionResult) (string, error) {
		var out bytes.Buffer
		err := printPromoteResult(&out, jsonOut, "proj:idea", res, nil)
		return out.String(), err
	}
	created := wire.SessionResult{EpicCreated: true}
	deleted := wire.SessionResult{
		Reason:  ops.ReasonPromoteDesignDeleted,
		Message: "the Design was deleted, but the Initiative was not created: disk full. The saved copy of the inputs is at /store/proj/.promotes/idea",
	}

	if out, err := print(false, created); err != nil || out != "proj:idea is now an Initiative\n" {
		t.Errorf("success: out = %q, err = %v", out, err)
	}
	if out, err := print(true, created); err != nil || !strings.Contains(out, `"epic_created": true`) {
		t.Errorf("success --json: out = %q, err = %v", out, err)
	}
	out, err := print(false, deleted)
	if err == nil || out != "" || !strings.Contains(err.Error(), "disk full") || !strings.Contains(err.Error(), "/store/proj/.promotes/idea") ||
		!strings.Contains(err.Error(), "the Design was deleted") {
		t.Errorf("deleted: out = %q, err = %v", out, err)
	}
	out, err = print(true, deleted)
	var exit *cmdbase.ExitError
	if !errors.As(err, &exit) || exit.Code != 1 || !strings.Contains(out, ops.ReasonPromoteDesignDeleted) || !strings.Contains(out, "/store/proj/.promotes/idea") {
		t.Errorf("deleted --json: out = %q, err = %v", out, err)
	}
}

func TestDesignsWorktree_PlannedSplitIgnoresTheUnsplitImplBranch(t *testing.T) {
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "map", "01", "first", "")
	if err := os.WriteFile(filepath.Join(store, "proj", "map", "ticket.md"), []byte("---\nkind: map\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rigs.WritePlannedSplit(t, filepath.Join(store, "proj", "map"), "map")
	repo := testutil.TempRepo(t)
	if out, err := exec.Command("git", "-C", repo, "branch", "map-impl").CombinedOutput(); err != nil {
		t.Fatalf("git branch: %v\n%s", err, out)
	}
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder())

	var out bytes.Buffer
	if err := runDesignsWorktree(context.Background(), h.Client, &out, true, wire.DesignWorktreeRequest{Epic: "proj:map"}); err != nil {
		t.Fatal(err)
	}
	var res wire.DesignWorktreeResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("output %q: %v", out.String(), err)
	}
	if res.AfterBranch || filepath.Base(res.Path) != "map-design" {
		t.Errorf("worktree = %+v, want the map-design worktree before Branch", res)
	}
}

func TestDesignsWorktree_JSON(t *testing.T) {
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "map", "01", "first", "")
	mapTicket := filepath.Join(store, "proj", "map", "ticket.md")
	if err := os.WriteFile(mapTicket, []byte("---\nkind: map\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo := testutil.TempRepo(t)
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder())

	run := func() wire.DesignWorktreeResult {
		t.Helper()
		var out bytes.Buffer
		if err := runDesignsWorktree(context.Background(), h.Client, &out, true, wire.DesignWorktreeRequest{Epic: "proj:map"}); err != nil {
			t.Fatal(err)
		}
		var res wire.DesignWorktreeResult
		if err := json.Unmarshal(out.Bytes(), &res); err != nil {
			t.Fatalf("output %q: %v", out.String(), err)
		}
		return res
	}
	first := run()
	if first.Refused || first.Path == "" || first.Note != "" || first.AfterBranch {
		t.Fatalf("first = %+v", first)
	}
	for dir, content := range map[string]string{first.Path: "design\n", repo: "trunk\n"} {
		if err := os.WriteFile(filepath.Join(dir, "c.txt"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"add", "c.txt"}, {"commit", "-m", "change"}} {
			if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
	}
	if res := run(); res.Path != first.Path || !strings.Contains(res.Note, "conflict") {
		t.Errorf("after conflict = %+v", res)
	}

	if err := os.WriteFile(mapTicket, []byte("---\nkind: map\ndesign_step: branch\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := run(); !res.AfterBranch || res.Path != repo {
		t.Errorf("after Branch = %+v, want trunk checkout %s", res, repo)
	}
}

func TestDesignsOpen_JSON(t *testing.T) {
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "map", "01", "first", "")
	if err := os.WriteFile(filepath.Join(store, "proj", "map", "ticket.md"), []byte("---\nkind: map\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder(), servertest.WithChatHarness(string(agentfake.HarnessKind)), servertest.WithDefaultHarness(string(agentfake.HarnessKind)))

	var first, second wire.SessionResult
	for _, res := range []*wire.SessionResult{&first, &second} {
		var out bytes.Buffer
		if err := runDesignsOpen(context.Background(), h.Client, &out, true, wire.DesignOpenRequest{Epic: "proj:map"}); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(out.Bytes(), res); err != nil {
			t.Fatalf("output %q: %v", out.String(), err)
		}
	}
	if first.Refused || first.Session == nil || second.Session == nil || first.Session.ID != second.Session.ID {
		t.Errorf("open twice = %+v, %+v, want one session", first, second)
	}
}
