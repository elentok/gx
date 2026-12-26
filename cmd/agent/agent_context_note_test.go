package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockresults"
)

// contextNoteRun runs the hook once over its own state dir and returns stdout.
func contextNoteRun(t *testing.T, state, stdin string) string {
	t.Helper()
	var stdout bytes.Buffer
	d := agentTestDeps(&stdout, nil)
	d.Env.Env = []string{"XDG_STATE_HOME=" + state}
	d.Stdin = strings.NewReader(stdin)
	if err := execute(t, []string{"agent", "context-note"}, d); err != nil {
		t.Fatalf("context-note: %v", err)
	}
	return stdout.String()
}

// contextTranscript is a transcript whose last turn occupies total tokens.
func contextTranscript(t *testing.T, total int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.jsonl")
	line := fmt.Sprintf(`{"type":"assistant","message":{"usage":{"input_tokens":10,"cache_read_input_tokens":%d,"output_tokens":0}}}`+"\n", total-10)
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func contextPayload(session, transcript, agentID string) string {
	data, _ := json.Marshal(map[string]string{"session_id": session, "transcript_path": transcript, "agent_id": agentID})
	return string(data)
}

func assertContextNote(t *testing.T, out string) {
	t.Helper()
	var got struct {
		Hook struct {
			Event   string `json:"hookEventName"`
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output %q is not one hook JSON: %v", out, err)
	}
	if got.Hook.Event != "PostToolUse" {
		t.Errorf("hookEventName = %q, want PostToolUse", got.Hook.Event)
	}
	for _, want := range []string{"automated note from gx", "no person sent it", "does not stop you", "105000", "Forking when the ticket outgrows budget", "gx-implement", "just finish", "only finishing steps", "10K of work or less", "in this session", "too big to finish", "reverted", "as a patch"} {
		if !strings.Contains(got.Hook.Context, want) {
			t.Errorf("note %q lacks %q", got.Hook.Context, want)
		}
	}
	handOver := strings.Index(got.Hook.Context, "mock-review --note")
	if handOver < 0 || handOver > strings.Index(got.Hook.Context, "fork now") {
		t.Errorf("note %q does not name the hand-over before the fork step", got.Hook.Context)
	}
}

func TestAgentContextNote_BelowThresholdIsSilent(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	if out := contextNoteRun(t, state, contextPayload("s-1", contextTranscript(t, 104_999), "")); out != "" {
		t.Errorf("output = %q, want none", out)
	}
	// A quiet call must not use up the session's one note.
	assertContextNote(t, contextNoteRun(t, state, contextPayload("s-1", contextTranscript(t, 105_000), "")))
}

func TestAgentContextNote_OncePerSession(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	payload := contextPayload("s-1", contextTranscript(t, 105_000), "")
	assertContextNote(t, contextNoteRun(t, state, payload))
	if out := contextNoteRun(t, state, payload); out != "" {
		t.Errorf("second call printed %q, want none", out)
	}
	assertContextNote(t, contextNoteRun(t, state, contextPayload("s-2", contextTranscript(t, 120_000), "")))
}

func TestAgentContextNote_SubagentLeavesTheNoteForTheMainAgent(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	transcript := contextTranscript(t, 110_000)
	if out := contextNoteRun(t, state, contextPayload("s-1", transcript, "a-1")); out != "" {
		t.Errorf("subagent call printed %q, want none", out)
	}
	assertContextNote(t, contextNoteRun(t, state, contextPayload("s-1", transcript, "")))
}

// codexContextNoteRun runs the hook in its Codex mode over one rollout whose
// total context is tokens.
func codexContextNoteRun(t *testing.T, state string, tokens int, agentID string) string {
	t.Helper()
	var stdout bytes.Buffer
	d := agentTestDeps(&stdout, nil)
	d.Env.Env = []string{"XDG_STATE_HOME=" + state}
	d.Stdin = strings.NewReader(fmt.Sprintf(`{"session_id":"thread-1","cwd":"/wt","transcript_path":null,"agent_id":%q}`, agentID))
	d.VerifyCodexSession = func(cwd, sessionID string) (bool, error) {
		return cwd == "/wt" && sessionID == "thread-1", nil
	}
	d.ReadCodexContext = func(cwd, sessionID string) (int, bool, error) {
		return tokens, cwd == "/wt" && sessionID == "thread-1", nil
	}
	if err := execute(t, []string{"agent", "context-note", "--harness", "codex"}, d); err != nil {
		t.Fatalf("context-note: %v", err)
	}
	return stdout.String()
}

func TestAgentContextNote_CodexOncePerSessionAtThreshold(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	if out := codexContextNoteRun(t, state, 104_999, ""); out != "" {
		t.Errorf("below the threshold printed %q, want none", out)
	}
	if out := codexContextNoteRun(t, state, 110_000, "a-1"); out != "" {
		t.Errorf("subagent call printed %q, want none", out)
	}
	assertContextNote(t, codexContextNoteRun(t, state, 105_000, ""))
	if out := codexContextNoteRun(t, state, 120_000, ""); out != "" {
		t.Errorf("second call printed %q, want none", out)
	}
}

func TestAgentContextNote_FailuresAreSilent(t *testing.T) {
	t.Parallel()
	full := contextTranscript(t, 110_000)
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct{ state, stdin string }{
		"bad payload":         {t.TempDir(), "not json"},
		"missing transcript":  {t.TempDir(), contextPayload("s-1", filepath.Join(t.TempDir(), "none.jsonl"), "")},
		"unreadable":          {t.TempDir(), contextPayload("s-1", t.TempDir(), "")},
		"no session id":       {t.TempDir(), contextPayload("", full, "")},
		"unsafe session id":   {t.TempDir(), contextPayload("../s-1", full, "")},
		"unwritable marker":   {blocked, contextPayload("s-1", full, "")},
		"no assistant yet":    {t.TempDir(), contextPayload("s-1", os.DevNull, "")},
		"no transcript field": {t.TempDir(), contextPayload("s-1", "", "")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if out := contextNoteRun(t, tc.state, tc.stdin); out != "" {
				t.Errorf("output = %q, want none", out)
			}
		})
	}
}

// contextResultTranscript is a 95K turn, then a tool result t1 of resultBytes
// when resultBytes > 0.
func contextResultTranscript(t *testing.T, resultBytes int) string {
	t.Helper()
	body := `{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":10,"cache_read_input_tokens":94990,"output_tokens":0}}}` + "\n"
	if resultBytes > 0 {
		body += fmt.Sprintf(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":%q}]}}`+"\n", strings.Repeat("x", resultBytes))
	}
	path := filepath.Join(t.TempDir(), "t.jsonl")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func contextToolPayload(transcript, tool string, response any) string {
	data, _ := json.Marshal(map[string]any{"session_id": "s-1", "transcript_path": transcript, "tool_name": tool, "tool_use_id": "t1", "tool_response": response})
	return string(data)
}

func TestAgentContextNote_CountsToolOutputTheTurnUsageLacks(t *testing.T) {
	t.Parallel()
	bash := map[string]string{"stdout": strings.Repeat("x", 40_000)}
	edit := map[string]any{"filePath": "a.go", "originalFile": strings.Repeat("x", 40_000)}
	for name, tc := range map[string]struct {
		transcript string
		payload    func(transcript string) string
		want       bool
	}{
		"result in the transcript": {contextResultTranscript(t, 40_000), func(p string) string { return contextPayload("s-1", p, "") }, true},
		"result only in payload":   {contextResultTranscript(t, 0), func(p string) string { return contextToolPayload(p, "Bash", bash) }, true},
		"result in both counted once": {contextResultTranscript(t, 30_000), func(p string) string {
			return contextToolPayload(p, "Bash", map[string]string{"stdout": strings.Repeat("x", 30_000)})
		}, false},
		"edit response adds nothing": {contextResultTranscript(t, 0), func(p string) string { return contextToolPayload(p, "Edit", edit) }, false},
		"odd response is silent":     {contextResultTranscript(t, 0), func(p string) string { return contextToolPayload(p, "Bash", "text") }, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out := contextNoteRun(t, t.TempDir(), tc.payload(tc.transcript))
			if !tc.want {
				if out != "" {
					t.Errorf("output = %q, want none", out)
				}
				return
			}
			assertContextNote(t, out)
		})
	}
}

const mockStatesHTML = `<section data-mock-state="down" data-mock-width="390">
  <b data-mock-part="pill"></b><i data-mock-part="strip"></i>
</section>`

// mockWorktree is a repo on iteration branch ralph-loop/demo-item-02 whose
// project holds ticket demo/02 listing check as its mock states. It returns
// the repo, the project dir and the ticket path.
func mockWorktree(t *testing.T, check string) (repo, project, ticket string) {
	t.Helper()
	repo = testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "webui/src/a.ts", "a")
	testutil.WriteFile(t, repo, "testutil/gxfixture/f.go", "package gxfixture")
	testutil.WriteFile(t, repo, ".gitignore", "webui/dist/\n")
	testutil.GitOutput(t, repo, "add", ".")
	testutil.GitOutput(t, repo, "commit", "-m", "web")
	testutil.GitOutput(t, repo, "checkout", "-b", "ralph-loop/demo-item-02")
	testutil.WriteFile(t, repo, "webui/dist/index.html", "<html>")
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(repo, "webui/dist/index.html"), later, later); err != nil {
		t.Fatal(err)
	}
	project = cmdtest.AddProject(t, cmdtest.IsolateTicketStore(t), "demo", repo)
	mock := filepath.Join(project, "demo", "mocks", "01.html")
	testutil.WriteFile(t, project, "demo/mocks/01.html", mockStatesHTML)
	body := "# T\n\n## Mock check\n\n" + strings.ReplaceAll(check, "{mock}", mock) + "\n\n## Other\n\nkeep\n"
	testutil.WriteFile(t, project, "demo/issues/02-t.md", "---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n\n"+body)
	return repo, project, filepath.Join(project, "demo", "issues", "02-t.md")
}

// contextPayloadAt is contextPayload with the tool call's working folder.
func contextPayloadAt(session, transcript, cwd string) string {
	data, _ := json.Marshal(map[string]string{"session_id": session, "transcript_path": transcript, "cwd": cwd})
	return string(data)
}

// contextNoteRunIn is contextNoteRun inside the isolated ticket store.
func contextNoteRunIn(t *testing.T, state, stdin string) string {
	t.Helper()
	var stdout bytes.Buffer
	d := agentTestDeps(&stdout, nil)
	d.Env.Env = append(slices.Clone(cmdtest.EnvFor(t)), "XDG_STATE_HOME="+state)
	d.Stdin = strings.NewReader(stdin)
	if err := execute(t, []string{"agent", "context-note"}, d); err != nil {
		t.Fatalf("context-note: %v", err)
	}
	return stdout.String()
}

func contextNoteText(t *testing.T, out string) string {
	t.Helper()
	assertContextNote(t, out)
	var got struct {
		Hook struct {
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	return got.Hook.Context
}

func TestAgentContextNote_UnsettledMockStatesAddALine(t *testing.T) {
	t.Parallel()
	for want, check := range map[string]string{
		"1": "- {mock}, down, 390px, parts: pill, strip",
		"2": "- {mock}, down, 390px, parts: pill\n- {mock}, up, 390px, parts: pill",
	} {
		repo, _, _ := mockWorktree(t, check)
		text := contextNoteText(t, contextNoteRunIn(t, t.TempDir(), contextPayloadAt("s-1", contextTranscript(t, 105_000), repo)))
		base, line, _ := strings.Cut(text, "\n")
		if base != contextNote || !strings.Contains(line, " "+want+" unchecked") || !strings.Contains(line, "mock states. They are not finishing steps") {
			t.Errorf("%s states: note = %q", want, text)
		}
	}
}

func TestAgentContextNote_FailedMockStateIsNotCounted(t *testing.T) {
	t.Parallel()
	repo, project, ticket := mockWorktree(t, "- {mock}, down, 390px, parts: pill\n- {mock}, up, 390px, parts: pill")
	ids, err := mockresults.CurrentIDs(repo)
	if err != nil {
		t.Fatal(err)
	}
	mock := filepath.Join(project, "demo", "mocks", "01.html")
	line := mockresults.Result{File: mock, State: "down", Width: "390", Part: "pill", Verdict: "fail",
		Binding: "web:" + ids.Web, MockHash: mockresults.Hashes{}.Of(mock, "down", false, nil), Note: "pill colour"}.Line()
	body, err := os.ReadFile(ticket)
	if err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, project, "demo/issues/02-t.md", string(body)+"\n## "+mockresults.Heading+"\n\n"+line+"\n")
	state := t.TempDir()
	payload := contextPayloadAt("s-1", contextTranscript(t, 105_000), repo)
	if text := contextNoteText(t, contextNoteRunIn(t, state, payload)); !strings.Contains(text, " 1 unchecked") {
		t.Errorf("note = %q, want 1 unchecked", text)
	}
	if out := contextNoteRunIn(t, state, payload); out != "" {
		t.Errorf("second call printed %q, want none", out)
	}
}

func TestAgentContextNote_NoUnsettledStateIsTheUsualNote(t *testing.T) {
	t.Parallel()
	repo, _, _ := mockWorktree(t, "")
	if text := contextNoteText(t, contextNoteRunIn(t, t.TempDir(), contextPayloadAt("s-1", contextTranscript(t, 105_000), repo))); text != contextNote {
		t.Errorf("note = %q, want the usual note", text)
	}
}

func TestAgentContextNote_UnreadableTicketIsTheUsualNote(t *testing.T) {
	t.Parallel()
	repo, _, ticket := mockWorktree(t, "- {mock}, down, 390px, parts: pill")
	if err := os.Remove(ticket); err != nil {
		t.Fatal(err)
	}
	if text := contextNoteText(t, contextNoteRunIn(t, t.TempDir(), contextPayloadAt("s-1", contextTranscript(t, 105_000), repo))); text != contextNote {
		t.Errorf("note = %q, want the usual note", text)
	}
}

func TestAgentContextNote_DetachedHeadIsTheUsualNote(t *testing.T) {
	t.Parallel()
	repo, _, _ := mockWorktree(t, "- {mock}, down, 390px, parts: pill")
	testutil.GitOutput(t, repo, "checkout", "--detach")
	if text := contextNoteText(t, contextNoteRunIn(t, t.TempDir(), contextPayloadAt("s-1", contextTranscript(t, 105_000), repo))); text != contextNote {
		t.Errorf("note = %q, want the usual note", text)
	}
}

func TestAgentContextNote_NonIterationBranchIsTheUsualNote(t *testing.T) {
	t.Parallel()
	repo, _, _ := mockWorktree(t, "- {mock}, down, 390px, parts: pill")
	testutil.GitOutput(t, repo, "checkout", "-b", "feature/x")
	if text := contextNoteText(t, contextNoteRunIn(t, t.TempDir(), contextPayloadAt("s-1", contextTranscript(t, 105_000), repo))); text != contextNote {
		t.Errorf("note = %q, want the usual note", text)
	}
}
