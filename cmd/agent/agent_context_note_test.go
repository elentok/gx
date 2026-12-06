package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	for _, want := range []string{"automated note from gx", "no person sent it", "does not stop you", "90000", "Forking when the ticket outgrows budget", "gx-implement", "just finish", "only finishing steps", "10K of work or less", "in this session", "too big to finish", "reverted", "as a patch"} {
		if !strings.Contains(got.Hook.Context, want) {
			t.Errorf("note %q lacks %q", got.Hook.Context, want)
		}
	}
}

func TestAgentContextNote_BelowThresholdIsSilent(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	if out := contextNoteRun(t, state, contextPayload("s-1", contextTranscript(t, 89_999), "")); out != "" {
		t.Errorf("output = %q, want none", out)
	}
	// A quiet call must not use up the session's one note.
	assertContextNote(t, contextNoteRun(t, state, contextPayload("s-1", contextTranscript(t, 90_000), "")))
}

func TestAgentContextNote_OncePerSession(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	payload := contextPayload("s-1", contextTranscript(t, 90_000), "")
	assertContextNote(t, contextNoteRun(t, state, payload))
	if out := contextNoteRun(t, state, payload); out != "" {
		t.Errorf("second call printed %q, want none", out)
	}
	assertContextNote(t, contextNoteRun(t, state, contextPayload("s-2", contextTranscript(t, 120_000), "")))
}

func TestAgentContextNote_SubagentLeavesTheNoteForTheMainAgent(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	transcript := contextTranscript(t, 100_000)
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
	if out := codexContextNoteRun(t, state, 89_999, ""); out != "" {
		t.Errorf("below the threshold printed %q, want none", out)
	}
	if out := codexContextNoteRun(t, state, 100_000, "a-1"); out != "" {
		t.Errorf("subagent call printed %q, want none", out)
	}
	assertContextNote(t, codexContextNoteRun(t, state, 90_000, ""))
	if out := codexContextNoteRun(t, state, 120_000, ""); out != "" {
		t.Errorf("second call printed %q, want none", out)
	}
}

func TestAgentContextNote_FailuresAreSilent(t *testing.T) {
	t.Parallel()
	full := contextTranscript(t, 100_000)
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

// contextResultTranscript is an 80K turn, then a tool result t1 of resultBytes
// when resultBytes > 0.
func contextResultTranscript(t *testing.T, resultBytes int) string {
	t.Helper()
	body := `{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":10,"cache_read_input_tokens":79990,"output_tokens":0}}}` + "\n"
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
