package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/server/wire/closedchat"
	"github.com/elentok/gx/server/wire/subagent"
	"github.com/elentok/gx/testutil/claudefake"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/transcript"
)

func TestAgentsCreateAndList_JSON(t *testing.T) {
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	ctx := context.Background()
	dir := t.TempDir()

	var out bytes.Buffer
	req := wire.CreateSessionRequest{Project: "proj", Dir: dir, Name: "spike", Harness: string(agentfake.HarnessKind)}
	if err := runAgentsCreate(ctx, h.Client, &out, true, req); err != nil {
		t.Fatal(err)
	}
	var created wire.SessionResult
	if err := json.Unmarshal(out.Bytes(), &created); err != nil {
		t.Fatalf("create output %q: %v", out.String(), err)
	}
	if created.Refused || created.Session == nil || created.Session.Name != "spike" {
		t.Fatalf("create = %+v, want the session", created)
	}

	out.Reset()
	if err := runAgentsList(ctx, h.Client, &out, true); err != nil {
		t.Fatal(err)
	}
	var listed []wire.SessionInfo
	if err := json.Unmarshal(out.Bytes(), &listed); err != nil {
		t.Fatalf("list output %q: %v", out.String(), err)
	}
	if len(listed) != 1 || listed[0].ID != created.Session.ID || listed[0].Dir != dir {
		t.Errorf("list = %s, want session %s", out.String(), created.Session.ID)
	}

	out.Reset()
	cmdtest.RequireRefusalExit(t, runAgentsCreate(ctx, h.Client, &out, true, wire.CreateSessionRequest{Dir: dir}))
	var refused wire.SessionResult
	if err := json.Unmarshal(out.Bytes(), &refused); err != nil || !refused.Refused || refused.Reason != wire.ReasonSessionBadRequest {
		t.Errorf("create without project = %s, want refused %s", out.String(), wire.ReasonSessionBadRequest)
	}
}

func TestAgentsList_JSONKeepsTheSameIDsUnderTheUnarchivedAddress(t *testing.T) {
	store := t.TempDir()
	servertest.WriteCompleteEpic(t, store, "foo")
	f := rigs.StartDesignsIn(t, store)
	res, err := f.H.Client.Sessions.Create(f.Ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Ticket: "proj:foo/01", FixOf: "proj:foo/01"})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	id := res.Session.ID
	if r, err := f.H.Client.Admin.ArchiveEpics(f.Ctx, []string{"proj:foo"}, true, false); err != nil || r.Results[0].Status != wire.TargetDone {
		t.Fatalf("archive = %+v, %v", r, err)
	}
	servertest.WriteCompleteEpic(t, store, "foo") // a new active foo takes the name
	if r, err := f.H.Client.Admin.UnarchiveEpics(f.Ctx, []string{"proj:foo"}); err != nil || r.Results[0].NewAddress != "proj:foo-2" {
		t.Fatalf("unarchive = %+v, %v", r, err)
	}

	var out bytes.Buffer
	if err := runAgentsList(f.Ctx, f.H.Client, &out, true); err != nil {
		t.Fatal(err)
	}
	var listed []wire.SessionInfo
	if err := json.Unmarshal(out.Bytes(), &listed); err != nil {
		t.Fatalf("list output %q: %v", out.String(), err)
	}
	if len(listed) != 1 || listed[0].ID != id || listed[0].Ticket != "proj:foo-2/01" || listed[0].FixOf != "proj:foo-2/01" {
		t.Errorf("list = %s, want session %s under proj:foo-2/01", out.String(), id)
	}
}

func TestAgentsChat_JSON(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	ctx := context.Background()
	res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	var out bytes.Buffer
	if err := runAgentsChat(ctx, h.Client, &out, true, false, "", res.Session.ID); err != nil {
		t.Fatal(err)
	}
	var chat wire.SessionChatResponse
	if err := json.Unmarshal(out.Bytes(), &chat); err != nil {
		t.Fatalf("chat output %q: %v", out.String(), err)
	}
	if chat.ConversationID == "" || !chat.Unsupported {
		t.Errorf("chat = %s, want the conversation id and unsupported (fake harness is not claude)", out.String())
	}
}

func TestAgentsChat_ClosedChatPrintsEveryConversation(t *testing.T) {
	t.Parallel()
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	ctx := context.Background()
	created, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Name: "spike", Harness: string(agentfake.HarnessKind)})
	if err != nil || created.Session == nil {
		t.Fatalf("create = %+v, %v", created, err)
	}
	id := created.Session.ID
	servertest.WaitForHolder(t, filepath.Join(h.SessionsDir, id))
	var out bytes.Buffer
	if err := runAgentsChat(ctx, h.Client, &out, true, false, "", id); err != nil {
		t.Fatal(err)
	}
	var live wire.SessionChatResponse
	if err := json.Unmarshal(out.Bytes(), &live); err != nil {
		t.Fatalf("chat output %q: %v", out.String(), err)
	}
	if res, err := h.Client.Sessions.Stop(ctx, id); err != nil || res.Refused {
		t.Fatalf("stop = %+v, %v", res, err)
	}
	// An earlier conversation of the same chat, then the one it stopped on.
	earlier := agentfake.NewConversationID(t)
	if err := conversations.Save(h.ConversationsDir, conversations.Record{ID: earlier, ChatID: live.ConversationID, Harness: string(agentfake.HarnessKind)}); err != nil {
		t.Fatal(err)
	}
	projects := filepath.Join(h.Env("CLAUDE_CONFIG_DIR"), "projects", "-some-repo")
	if err := os.MkdirAll(projects, 0o755); err != nil {
		t.Fatal(err)
	}
	for conv, text := range map[string]string{earlier: "before", live.ConversationID: "after"} {
		line := `{"type":"user","uuid":"p","message":{"content":"` + text + `"}}` + "\n"
		if err := os.WriteFile(filepath.Join(projects, conv+".jsonl"), []byte(line), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cmd := newAgentsChatCmd(Deps{Env: cmdbase.Env{NewClient: func() (*apiclient.Client, error) { return h.Client, nil }}})
	var got bytes.Buffer
	cmd.SetOut(&got)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--closed", live.ConversationID})
	// The stop may still be on its way to the session's record.
	if !servertest.Poll(10*time.Second, func() bool { got.Reset(); return cmd.Execute() == nil }) {
		t.Fatalf("closed chat never read: %s", got.String())
	}
	want := "person\tprompt\tbefore\n\tconversation\tNew conversation\nperson\tprompt\tafter\n"
	if got.String() != want {
		t.Errorf("output = %q, want %q", got.String(), want)
	}
}

func TestAgentsChat_JSONLinks(t *testing.T) {
	t.Parallel()
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder(), servertest.WithChatHarness(string(agentfake.HarnessKind)))
	ctx := context.Background()
	res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	read := func() (chat struct {
		ConversationID string `json:"conversation_id"`
		Links          []map[string]any
	}) {
		var out bytes.Buffer
		if err := runAgentsChat(ctx, h.Client, &out, true, false, "", res.Session.ID); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(out.Bytes(), &chat); err != nil {
			t.Fatalf("chat output %q: %v", out.String(), err)
		}
		return chat
	}
	path := filepath.Join(h.Env("CLAUDE_CONFIG_DIR"), "projects", transcript.Slugify(res.Session.Dir), read().ConversationID+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"user","uuid":"p","message":{"content":"see [docs](https://docs.dev)"}}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	want := []map[string]any{{"url": "https://docs.dev", "label": "docs", "starred": false}}
	if got := read().Links; !reflect.DeepEqual(got, want) {
		t.Errorf("links = %v, want %v", got, want)
	}
}

func TestAgentsChat_ListsAnImagesOnlyMessage(t *testing.T) {
	t.Parallel()
	imgs := []wire.SessionChatImage{{ID: "aa11"}, {Placeholder: true}}
	for _, c := range []struct {
		msg  wire.SessionChatMessage
		want string
	}{
		{wire.SessionChatMessage{Role: "person", Kind: "prompt", Images: imgs}, "person\tprompt\t[2 images]"},
		{wire.SessionChatMessage{Role: "person", Kind: "prompt", Text: "look", Images: imgs[:1]}, "person\tprompt\tlook [1 image]"},
		{wire.SessionChatMessage{Role: "agent", Kind: "text", Text: "hi"}, "agent\ttext\thi"},
		{wire.SessionChatMessage{Role: "person", Kind: "prompt", Files: []wire.PromptFile{{Name: "a"}}}, "person\tprompt\t[1 file]"},
		{wire.SessionChatMessage{Role: "person", Kind: "prompt", Text: "look", Images: imgs, Files: []wire.PromptFile{{Name: "a"}, {Name: "b"}}}, "person\tprompt\tlook [2 images] [2 files]"},
	} {
		if got := chatLine(c.msg); got != c.want {
			t.Errorf("chatLine(%+v) = %q, want %q", c.msg, got, c.want)
		}
	}
}

func TestAgentsChat_SubagentTextOrder(t *testing.T) {
	t.Parallel()
	msgs := []wire.SessionChatMessage{{Role: "agent", Kind: "text", Text: "looked"}}
	for _, c := range []struct {
		name string
		chat wire.SessionChatResponse
		want []string
	}{
		{"finished claude", wire.SessionChatResponse{Messages: msgs, Subagent: &subagent.SessionSubagent{
			Title: "Explore", Type: "Explore", Status: "done", Model: "opus", Tokens: 1200, ToolCalls: 3, Prompt: "find it", Result: "found it",
		}}, []string{"Explore · Explore · done · opus · 1200 tokens · 3 tool calls", "find it", "agent\ttext\tlooked", "found it"}},
		{"no empty parts", wire.SessionChatResponse{Subagent: &subagent.SessionSubagent{
			Title: "Explore", Status: "done", Prompt: "find it", Result: "ok",
		}}, []string{"Explore · done", "find it", "ok"}},
		{"codex child", wire.SessionChatResponse{Subagent: &subagent.SessionSubagent{
			Status: "done", Prompt: "Prompt not readable", Result: "ok",
		}}, []string{"done", "Prompt not readable", "ok"}},
		{"starting", wire.SessionChatResponse{Subagent: &subagent.SessionSubagent{
			Title: "Explore", Status: "running", Unavailable: subagent.SubagentUnavailableStarting, Prompt: "find it",
		}}, []string{"Explore · running", "find it", "Starting…"}},
		{"gone", wire.SessionChatResponse{Subagent: &subagent.SessionSubagent{
			Title: "Explore", Status: "not_available", Unavailable: subagent.SubagentUnavailableGone,
		}}, []string{"Explore · not_available", "Transcript no longer available"}},
		{"compressed", wire.SessionChatResponse{Subagent: &subagent.SessionSubagent{
			Status: "not_available", Unavailable: subagent.SubagentUnavailableCompressed,
		}}, []string{"not_available", "Transcript no longer available", "The transcript file is compressed"}},
		{"archived parent", wire.SessionChatResponse{Archived: true, Subagent: &subagent.SessionSubagent{Status: "done"}},
			[]string{"done", "The parent session is archived: decode it from the chat page"}},
		// The shape writeParentGone sends for a parent that exists only as .jsonl.zst.
		{"archived parent gone", wire.SessionChatResponse{Archived: true, Subagent: &subagent.SessionSubagent{
			Status: "not_available", Unavailable: subagent.SubagentUnavailableCompressed,
		}}, []string{"not_available", "Transcript no longer available", "The parent session is archived: decode it from the chat page"}},
		{"unreadable parent", wire.SessionChatResponse{Unreadable: true}, nil},
	} {
		var out bytes.Buffer
		if err := writeSubagentChat(&out, c.chat); err != nil {
			t.Fatal(err)
		}
		want := strings.Join(c.want, "\n")
		if want != "" {
			want += "\n"
		}
		if out.String() != want {
			t.Errorf("%s: output = %q, want %q", c.name, out.String(), want)
		}
	}
}

func TestAgentsChat_SubagentUnknownSessionPrintsTheBody(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	var out bytes.Buffer
	err := runAgentsChat(context.Background(), h.Client, &out, false, false, "toolu_x", "no-such-session")
	if err == nil || strings.Contains(err.Error(), "server returned") || strings.Contains(err.Error(), "is `gx server` running") {
		t.Errorf("err = %v, want the 404 body alone", err)
	}
}

func TestAgentsChat_SubagentJSONIsTheRoutesResponse(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	ctx := context.Background()
	res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	want, err := h.Client.Sessions.ChatSubagent(ctx, res.Session.ID, "toolu_x")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runAgentsChat(ctx, h.Client, &out, true, false, "toolu_x", res.Session.ID); err != nil {
		t.Fatal(err)
	}
	var got wire.SessionChatResponse
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.ConversationID != want.ConversationID || got.Unsupported != want.Unsupported {
		t.Errorf("json = %s (%v), want %+v", out.String(), err, want)
	}
}

func TestAgentsScreen_JSON(t *testing.T) {
	t.Parallel()
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	ctx := context.Background()
	res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	var out bytes.Buffer
	if err := runAgentsSessionScreen(ctx, h.Client, &out, true, screenFilter{}, res.Session.ID); err != nil {
		t.Fatal(err)
	}
	var screen wire.SessionScreenResponse
	if err := json.Unmarshal(out.Bytes(), &screen); err != nil || screen.Rows == nil {
		t.Errorf("screen output %q: rows %v, %v; want a rows array", out.String(), screen.Rows, err)
	}
}

func TestAgentsScreenCmd_TrimAndTail(t *testing.T) {
	t.Parallel()
	sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	rows := []string{"one", "", "two", "  \t ", "three", ""}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(wire.SessionScreenResponse{Rows: rows})
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	run := func(args ...string) (string, error) {
		dial := func() (*apiclient.Client, error) { return apiclient.New(sock), nil }
		cmd := newAgentsScreenCmd(Deps{Env: cmdbase.Env{NewClient: dial}})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(io.Discard)
		cmd.SetArgs(append([]string{"s1"}, args...))
		err := cmd.Execute()
		return out.String(), err
	}
	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{"neither", nil, rows},
		{"trim", []string{"--trim"}, []string{"one", "two", "three"}},
		{"tail", []string{"--tail", "3"}, []string{"  \t ", "three", ""}},
		{"both", []string{"--trim", "--tail", "2"}, []string{"two", "three"}},
		{"tail beyond the rows", []string{"--tail", "20"}, rows},
		{"tail zero", []string{"--tail", "0"}, rows},
	} {
		text, err := run(tc.args...)
		if want := strings.Join(tc.want, "\n") + "\n"; err != nil || text != want {
			t.Errorf("%s: text = %q, %v; want %q", tc.name, text, err, want)
		}
		raw, err := run(append(tc.args, "--json")...)
		if err != nil {
			t.Errorf("%s: --json: %v", tc.name, err)
			continue
		}
		var screen wire.SessionScreenResponse
		if err := json.Unmarshal([]byte(raw), &screen); err != nil || !slices.Equal(screen.Rows, tc.want) {
			t.Errorf("%s: json rows = %q, %v; want %q", tc.name, screen.Rows, err, tc.want)
		}
	}
	if _, err := run("--tail", "-1"); err == nil || !strings.Contains(err.Error(), "--tail") {
		t.Errorf("--tail -1 = %v, want a refusal naming --tail", err)
	}
}

func TestAgentsCreateCmd_WorktreeAndPrompt(t *testing.T) {
	sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var got wire.CreateSessionRequest
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/sessions/create" {
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		_ = json.NewEncoder(w).Encode(wire.SessionResult{Session: &wire.SessionInfo{ID: "s1", Name: got.Worktree}})
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	cmd := newAgentsCreateCmd(func() (*apiclient.Client, error) { return apiclient.New(sock), nil })
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--project", "proj", "--worktree", "feat", "--prompt", "fix the bug", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if got.Worktree != "feat" || got.Prompt != "fix the bug" || got.Dir != "" {
		t.Errorf("request = %+v, want worktree and prompt with no dir", got)
	}
	var res wire.SessionResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil || res.Session == nil || res.Session.ID != "s1" {
		t.Errorf("output = %q, %v; want the created session as JSON", out.String(), err)
	}
}

func TestAgentsCreateCmd_Tier(t *testing.T) {
	sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var got wire.CreateSessionRequest
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		_ = json.NewEncoder(w).Encode(wire.SessionResult{Session: &wire.SessionInfo{ID: "s1"}})
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	run := func(args ...string) string {
		cmd := newAgentsCreateCmd(func() (*apiclient.Client, error) { return apiclient.New(sock), nil })
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs(append([]string{"--project", "proj", "--harness", "codex", "--json"}, args...))
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		return string(got.Tier)
	}
	if tier := run(); tier != "worker" {
		t.Errorf("default tier = %q, want worker", tier)
	}
	if tier := run("--tier", "strongest"); tier != "strongest" {
		t.Errorf("tier = %q, want strongest", tier)
	}
	var help bytes.Buffer
	cmd := newAgentsCreateCmd(func() (*apiclient.Client, error) { return nil, nil })
	cmd.SetOut(&help)
	cmd.SetArgs([]string{"--help"})
	_ = cmd.Execute()
	if !strings.Contains(help.String(), "--tier") {
		t.Errorf("help = %q, want --tier", help.String())
	}
	if strings.Contains(help.String(), "default claude") || !strings.Contains(help.String(), "Default harness") {
		t.Errorf("help = %q, want --harness to name the Default harness", help.String())
	}
}

// Large: create or fix could lose the server's refusal title and print a bare error, which needs a running server.
func TestClaudeStartRefusal_AgentsCreateAndFixPrintTheTitle(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", "loop", "01", "broken", servertest.TicketOpts{PauseReason: "merge-conflict"})
	fake := claudefake.New(t)
	fake.Update(func(s *claudefake.State) { s.LoggedIn, s.API = false, claudefake.APILoggedOut })
	f := rigs.StartDesignsIn(t, store, servertest.WithClaudeLogin(fake), servertest.WithDefaultHarness("claude"))
	servertest.WaitState(t, 10*time.Second, "claude logged out", func() (bool, string) {
		s := f.H.Server.ClaudeLogin().Status()
		return s.Known && s.State == claudeauth.StateLoggedOut, string(s.State)
	})
	want := "refused (" + loginwire.ReasonClaudeLoggedOut + "): Claude is logged out"
	for _, args := range [][]string{
		{"agents", "create", "--project", "proj", "--dir", f.Repo, "--harness", "claude"},
		{"agents", "fix", "proj:loop/01"},
	} {
		var out bytes.Buffer
		err := execute(t, args, draftsCmdDeps(f, "", &out))
		if err == nil || err.Error() != want {
			t.Errorf("%v err = %v, want %q", args, err, want)
		}
	}
}

func TestAgentsStartInitiative(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	rigs.SeedInitiatives(t, store)
	f := rigs.StartDesignsIn(t, store)
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := execute(t, append([]string{"agents", "start-initiative"}, args...), draftsCmdDeps(f, "", &out))
		return out.String(), err
	}

	out, err := run("proj:finisher")
	if live := f.Live(t); err != nil || len(live) != 1 || out != live[0].ID+"\n" {
		t.Errorf("text mode: out = %q, err = %v, live = %+v", out, err, live)
	}
	if _, err := run("proj:alpha"); err == nil || !strings.Contains(err.Error(), wire.ReasonSessionBadRequest) {
		t.Errorf("text refusal: err = %v", err)
	}
	if out, err := run("proj:alpha", "--json"); err == nil || !strings.Contains(out, wire.ReasonSessionBadRequest) {
		t.Errorf("--json refusal: out = %q, err = %v", out, err)
	}

	dead := apiclient.New(filepath.Join(cmdtest.ShortTempDir(t), "dead.sock"))
	cmd := newAgentsStartInitiativeCmd(Deps{Env: cmdbase.Env{Env: cmdtest.EnvFor(t), NewClient: func() (*apiclient.Client, error) { return dead, nil }}})
	cmd.SetArgs([]string{"proj:finisher"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), wire.ReasonServerNotRunning) {
		t.Errorf("no server: err = %v", err)
	}
}

func TestAgentsCreateCmd_HarnessIsEmptyUnlessGiven(t *testing.T) {
	sock := filepath.Join(cmdtest.ShortTempDir(t), "a.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var got wire.CreateSessionRequest
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		_ = json.NewEncoder(w).Encode(wire.SessionResult{Session: &wire.SessionInfo{ID: "s1"}})
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	run := func(args ...string) string {
		cmd := newAgentsCreateCmd(func() (*apiclient.Client, error) { return apiclient.New(sock), nil })
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetArgs(append([]string{"--project", "proj", "--json"}, args...))
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		return got.Harness
	}
	if h := run(); h != "" {
		t.Errorf("harness = %q, want empty so the server resolves the default", h)
	}
	if h := run("--harness", "codex"); h != "codex" {
		t.Errorf("harness = %q, want codex", h)
	}
}

func TestAgentActionable(t *testing.T) {
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	ctx := context.Background()
	created, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || created.Session == nil {
		t.Fatalf("create = %+v, %v", created, err)
	}
	client := func() (*apiclient.Client, error) { return h.Client, nil }

	var out bytes.Buffer
	req := wire.MarkActionableRequest{ID: created.Session.ID, Reason: "review ready", Action: []string{"/review"}}
	if err := runAgentActionable(ctx, client, &out, true, req); err != nil {
		t.Fatal(err)
	}
	var res wire.SessionResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("output %q: %v", out.String(), err)
	}
	if res.Refused || res.Session == nil || res.Session.Actionable.Reason != "review ready" || len(res.Session.Actionable.Action) != 1 {
		t.Errorf("actionable = %s, want the reason and action", out.String())
	}

	out.Reset()
	noServer := func() (*apiclient.Client, error) {
		t.Error("outside a session the server was called")
		return h.Client, nil
	}
	if err := runAgentActionable(ctx, noServer, &out, false, wire.MarkActionableRequest{Reason: "x"}); err != nil || out.Len() == 0 {
		t.Errorf("outside a session = %q, %v; want a note and success", out.String(), err)
	}
}

func TestAgentActionable_NoServerInSession(t *testing.T) {
	client := func() (*apiclient.Client, error) {
		return apiclient.New(filepath.Join(cmdtest.ShortTempDir(t), "a.sock")), nil
	}
	var out bytes.Buffer
	req := wire.MarkActionableRequest{ID: "s1", Reason: "x"}
	if err := runAgentActionable(context.Background(), client, &out, false, req); err != nil {
		t.Errorf("no server = %q, %v; want success", out.String(), err)
	}
}

func TestAgentTranscript(t *testing.T) {
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	ctx := context.Background()
	created, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || created.Session == nil {
		t.Fatalf("create = %+v, %v", created, err)
	}
	client := func() (*apiclient.Client, error) { return h.Client, nil }
	noServer := func() (*apiclient.Client, error) {
		t.Error("outside a session the server was called")
		return h.Client, nil
	}
	decode := func(out *bytes.Buffer) wire.SessionTranscriptResponse {
		t.Helper()
		var got wire.SessionTranscriptResponse
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("output %q: %v", out.String(), err)
		}
		return got
	}

	t.Run("outside a session, text", func(t *testing.T) {
		var out bytes.Buffer
		if err := runAgentTranscript(ctx, noServer, &out, false, ""); err == nil || out.Len() != 0 {
			t.Errorf("err = %v, stdout = %q; want an error and empty stdout", err, out.String())
		}
	})
	t.Run("outside a session, json", func(t *testing.T) {
		var out bytes.Buffer
		if err := runAgentTranscript(ctx, noServer, &out, true, ""); err != nil {
			t.Fatal(err)
		}
		if got := decode(&out); got != (wire.SessionTranscriptResponse{}) {
			t.Errorf("got %+v, want found=false and no harness", got)
		}
	})
	t.Run("session without a file, text", func(t *testing.T) {
		var out bytes.Buffer
		if err := runAgentTranscript(ctx, client, &out, false, created.Session.ID); err == nil || out.Len() != 0 {
			t.Errorf("err = %v, stdout = %q; want an error and empty stdout", err, out.String())
		}
	})
	t.Run("session without a file, json", func(t *testing.T) {
		var out bytes.Buffer
		if err := runAgentTranscript(ctx, client, &out, true, created.Session.ID); err != nil {
			t.Fatal(err)
		}
		if got := decode(&out); got.Found || got.Path != "" {
			t.Errorf("got %+v, want found=false", got)
		}
	})
}

func TestAgentLink(t *testing.T) {
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	ctx := context.Background()
	created, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || created.Session == nil {
		t.Fatalf("create = %+v, %v", created, err)
	}
	client := func() (*apiclient.Client, error) { return h.Client, nil }

	var out bytes.Buffer
	if err := runAgentLink(ctx, client, &out, true, wire.LinkSessionRequest{ID: created.Session.ID, Ticket: "auth/03"}); err != nil {
		t.Fatal(err)
	}
	var res wire.SessionResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("output %q: %v", out.String(), err)
	}
	if res.Refused || res.Session == nil || res.Session.Ticket != "proj:auth/03" {
		t.Errorf("link = %s, want the ticket qualified with the project", out.String())
	}

	out.Reset()
	noServer := func() (*apiclient.Client, error) {
		t.Error("outside a session the server was called")
		return h.Client, nil
	}
	if err := runAgentLink(ctx, noServer, &out, false, wire.LinkSessionRequest{Ticket: "x"}); err != nil || out.Len() == 0 {
		t.Errorf("outside a session = %q, %v; want a note and success", out.String(), err)
	}
}

func TestPrintSessionResult_PrintsTheRebaseNoteOnlyWhenSet(t *testing.T) {
	var out bytes.Buffer
	res := wire.SessionResult{Session: &wire.SessionInfo{ID: "s1"}}
	if err := printSessionResult(&out, false, res, nil); err != nil || out.String() != "s1\n" {
		t.Errorf("no note = %q, %v; want just the id", out.String(), err)
	}

	out.Reset()
	res.Session.RebaseNote = "design branch not rebased: conflict"
	if err := printSessionResult(&out, false, res, nil); err != nil || out.String() != "s1\ndesign branch not rebased: conflict\n" {
		t.Errorf("with note = %q, %v; want the id then the note", out.String(), err)
	}

	out.Reset()
	if err := printSessionResult(&out, true, res, nil); err != nil || !strings.Contains(out.String(), `"rebase_note"`) {
		t.Errorf("json = %q, %v; want rebase_note", out.String(), err)
	}
}

func TestAgentLinkAndStep_IgnoreTheClaudeSessionVariable(t *testing.T) {
	t.Setenv("CLAUDE_CODE_SESSION_ID", "claude-1")
	t.Setenv(holder.AgentSessionEnv, "")
	for _, args := range [][]string{{"agent", "link", "auth/03"}, {"agent", "step", "spec"}} {
		var out bytes.Buffer
		d := agentTestDeps(&out, nil)
		d.NewClient = func() (*apiclient.Client, error) {
			t.Errorf("%v: a Claude variable alone reached the server", args)
			return nil, errors.New("unexpected dial")
		}
		if err := execute(t, args, d); err != nil || !strings.Contains(out.String(), "not in a gx session") {
			t.Errorf("%v = %q, %v; want the outside-a-session note", args, out.String(), err)
		}
	}
}

func TestAgentStep_OutsideASessionIsANote(t *testing.T) {
	noServer := func() (*apiclient.Client, error) {
		t.Error("outside a session the server was called")
		return nil, nil
	}
	var out bytes.Buffer
	if err := runAgentStep(context.Background(), noServer, &out, false, wire.ReportStepRequest{Step: "spec"}); err != nil || out.Len() == 0 {
		t.Errorf("outside a session = %q, %v; want a note and success", out.String(), err)
	}
}

func TestAgentStep_UnknownValueFailsBeforeAnyServerCall(t *testing.T) {
	noServer := func() (*apiclient.Client, error) {
		t.Error("a bad step reached the server")
		return nil, nil
	}
	for _, id := range []string{"", "abcdef"} { // outside a session and inside one
		var out bytes.Buffer
		err := runAgentStep(context.Background(), noServer, &out, false, wire.ReportStepRequest{ID: id, Step: "specc"})
		if err == nil || out.Len() != 0 {
			t.Errorf("id %q: = %q, %v; want an error and no output", id, out.String(), err)
		}
	}
}

func TestAgentsRemoveExited_PrintsIdsAndDryRunKeepsThem(t *testing.T) {
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	ctx := context.Background()
	created, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || created.Session == nil {
		t.Fatalf("create = %+v, %v", created, err)
	}
	id := created.Session.ID
	evs, err := h.Client.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runAgentsRemoveExited(ctx, h.Client, &out, false, false); err != nil || out.Len() != 0 {
		t.Fatalf("sweep with a live session = %q, %v; want nothing removed", out.String(), err)
	}
	servertest.StopFakeSession(ctx, t, h, evs, id)
	if err := runAgentsRemoveExited(ctx, h.Client, &out, false, true); err != nil || out.String() != id+"\n" {
		t.Fatalf("dry run = %q, %v; want %q", out.String(), err, id+"\n")
	}
	out.Reset()
	if err := runAgentsRemoveExited(ctx, h.Client, &out, false, false); err != nil || out.String() != id+"\n" {
		t.Fatalf("sweep = %q, %v; want %q", out.String(), err, id+"\n")
	}
	list, err := h.Client.Sessions.List(ctx)
	if err != nil || len(list) != 0 {
		t.Errorf("sessions after sweep = %+v, %v; want none", list, err)
	}
}

func TestAgentsList_Closed(t *testing.T) {
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	ctx := context.Background()
	created, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Name: "spike", Harness: string(agentfake.HarnessKind)})
	if err != nil || created.Session == nil {
		t.Fatalf("create = %+v, %v", created, err)
	}
	id := created.Session.ID
	servertest.WaitForHolder(t, filepath.Join(h.SessionsDir, id))
	if res, err := h.Client.Sessions.Stop(ctx, id); err != nil || res.Refused {
		t.Fatalf("stop = %+v, %v", res, err)
	}
	run := func(args ...string) string {
		cmd := newAgentsListCmd(Deps{Env: cmdbase.Env{NewClient: func() (*apiclient.Client, error) { return h.Client, nil }}})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(io.Discard)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	var rows []closedchat.Chat
	if !servertest.Poll(10*time.Second, func() bool {
		out := run("--closed", "--json")
		if err := json.Unmarshal([]byte(out), &rows); err != nil {
			t.Fatalf("list output %q: %v", out, err)
		}
		return len(rows) == 1
	}) {
		t.Fatalf("closed = %+v, want the stopped chat", rows)
	}

	for search, want := range map[string]int{"SPI": 1, "no such chat": 0} {
		var found []closedchat.Chat
		out := run("--closed", "--json", "--search", search)
		if err := json.Unmarshal([]byte(out), &found); err != nil {
			t.Fatalf("search output %q: %v", out, err)
		}
		if len(found) != want {
			t.Errorf("search %q = %+v, want %d rows", search, found, want)
		}
	}

	got := run("--closed")

	row := rows[0]
	if row.Title != "spike" || row.State != closedchat.ChatStateStopped || len(row.Conversations) != 1 {
		t.Errorf("row = %+v, want the stopped chat spike with its conversation", row)
	}
	want := strings.Join([]string{row.ID, "Stopped", "proj", string(agentfake.HarnessKind), "spike", row.ClosedAt.Format(time.RFC3339), row.Conversations[0], row.Reason}, "\t") + "\n"
	if got != want {
		t.Errorf("list = %q, want %q", got, want)
	}

	projects, err := harness.ClaudeProjectsDirIn([]string{"HOME=" + h.Env("HOME"), "CLAUDE_CONFIG_DIR=" + h.Env("CLAUDE_CONFIG_DIR")})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(projects, "-some-repo", row.Conversations[0]+".jsonl")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`{"type":"user","uuid":"u1","message":{"content":"the cookie jar"}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := run("--closed", "--search", "cookie"); !strings.HasSuffix(got, "\tthe cookie jar\n") {
		t.Errorf("search = %q, want the row to end with the matching line", got)
	}
}

func TestAgentsDismiss(t *testing.T) {
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	ctx := context.Background()
	created, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || created.Session == nil {
		t.Fatalf("create = %+v, %v", created, err)
	}
	id := created.Session.ID
	cardOf := func() string {
		l, err := h.Client.Sessions.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range l {
			if s.ID == id {
				return s.Actionable.Reason
			}
		}
		return ""
	}
	seed := func(a wire.SessionActionable) {
		meta := servertest.ReadMeta(t, h, id)
		meta["actionable"] = a
		data, err := json.Marshal(meta)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(h.SessionsDir, id, "meta.json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
		servertest.WaitFor(t, 10*time.Second, "the card to show", func() bool { return cardOf() == a.Reason })
	}
	dismiss := func() (wire.SessionResult, int) {
		var out bytes.Buffer
		err := runAgentsSessionWrite(ctx, h.Client, &out, true, (*apiclient.Sessions).Dismiss, id)
		var res wire.SessionResult
		if jerr := json.Unmarshal(out.Bytes(), &res); jerr != nil {
			t.Fatalf("output %q: %v", out.String(), jerr)
		}
		var exit *cmdbase.ExitError
		if errors.As(err, &exit) {
			return res, exit.Code
		}
		if err != nil {
			t.Fatal(err)
		}
		return res, 0
	}

	seed(wire.SessionActionable{Kind: wire.DeliverySendFailed, Reason: "card", GxRaised: true})
	if res, code := dismiss(); code != 0 || res.Refused || res.Session == nil || cardOf() != "" {
		t.Errorf("dismiss a delivery card = %+v exit %d, card %q; want cleared, exit 0", res, code, cardOf())
	}
	if res, code := dismiss(); code != 1 || res.Reason != wire.ReasonSessionNoCard {
		t.Errorf("dismiss with no card = %+v exit %d; want %s exit 1", res, code, wire.ReasonSessionNoCard)
	}
	seed(wire.SessionActionable{Reason: "draft", Blocking: wire.BlockingDraft, GxRaised: true})
	if res, code := dismiss(); code != 1 || res.Reason != wire.ReasonSessionNotDeliveryCard {
		t.Errorf("dismiss a draft card = %+v exit %d; want %s exit 1", res, code, wire.ReasonSessionNotDeliveryCard)
	}
}

func TestAgentsStopAndRemove_ManyIDs(t *testing.T) {
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	ctx := context.Background()
	create := func() string {
		created, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
		if err != nil || created.Session == nil {
			t.Fatalf("create = %+v, %v", created, err)
		}
		return created.Session.ID
	}
	a, b := create(), create()
	ids := []string{a, b}

	remove := func(yes, jsonOut bool) (string, error) {
		var out bytes.Buffer
		err := runAgentsTargets(ctx, &out, jsonOut, ids, func(ctx context.Context) (wire.TargetsResult, error) {
			return h.Client.Sessions.RemoveMany(ctx, ids, yes)
		})
		return out.String(), err
	}
	var exit *cmdbase.ExitError
	out, err := remove(false, true)
	if !errors.As(err, &exit) || exit.Code != 1 {
		t.Fatalf("remove live without yes = %v, want exit 1", err)
	}
	var env wire.TargetsResult
	if err := json.Unmarshal([]byte(out), &env); err != nil || len(env.Results) != 2 {
		t.Fatalf("envelope %q: %v", out, err)
	}
	for _, r := range env.Results {
		if r.Reason != wire.ReasonNeedsYes {
			t.Errorf("%s = %+v, want %s", r.Target, r, wire.ReasonNeedsYes)
		}
	}

	// The plain route sends no token and does not refuse a Queue-shaped id.
	stopIDs := []string{a, "queue-x"}
	var stopped bytes.Buffer
	err = runAgentsTargets(ctx, &stopped, false, stopIDs, func(ctx context.Context) (wire.TargetsResult, error) {
		return h.Client.Sessions.StopMany(ctx, stopIDs)
	})
	if !errors.As(err, &exit) || !strings.Contains(stopped.String(), "done "+a) || !strings.Contains(stopped.String(), "1 done, 1 refused") {
		t.Errorf("stop of a live and an unknown id = %q, %v; want a line each and the summary", stopped.String(), err)
	}
	if strings.Contains(stopped.String(), wire.ReasonSessionQueue) {
		t.Errorf("the plain route refused a Queue-shaped id: %q", stopped.String())
	}

	out, err = remove(true, false)
	if err != nil || !strings.Contains(out, "2 done, 0 refused") {
		t.Fatalf("remove with yes = %q, %v; want both removed", out, err)
	}
	if list, err := h.Client.Sessions.List(ctx); err != nil || len(list) != 0 {
		t.Errorf("sessions after remove = %+v, %v; want none", list, err)
	}
}
