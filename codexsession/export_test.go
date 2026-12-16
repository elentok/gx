package codexsession

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRollout(t *testing.T, home, sessionID, contents string) {
	t.Helper()
	path := filepath.Join(home, "sessions", "2026", "10", "25", "rollout-2026-10-25T10-00-00-"+sessionID+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func TestExportMarkdownInKeepsMessageTextOnly(t *testing.T) {
	home := t.TempDir()
	writeRollout(t, home, "s1", `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"text":"<skill>\n<name>gx-grilling</name>\nSkill body.\n</skill>"}]}}
{"type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"c1","input":"CALL-INPUT"}}
{"type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"c1","output":"CALL-OUTPUT"}}
`)

	got, ok, err := ExportMarkdownIn(home, "s1")
	want := "## User\n\n<skill>\n<name>gx-grilling</name>\nSkill body.\n</skill>\n"
	if err != nil || !ok || got != want {
		t.Errorf("ExportMarkdownIn = (%q, %t, %v), want (%q, true, nil)", got, ok, err, want)
	}
}

func TestExportDigestIn_KeepsAStringResultThatIsNotContentItems(t *testing.T) {
	outputs := map[string]string{
		`[{"a":1}]`:                                      `[{"a":1}]`,
		`[{"type":"file","name":"a"}]`:                   `[{"type":"file","name":"a"}]`,
		`[{"text":"x","id":1}]`:                          `[{"text":"x","id":1}]`,
		`[{"type":"input_text","text":"only the text"}]`: "only the text",
	}
	for output, want := range outputs {
		t.Run(output, func(t *testing.T) {
			home := t.TempDir()
			quoted, _ := json.Marshal(output)
			writeRollout(t, home, "s1", `{"type":"response_item","payload":{"type":"function_call_output","call_id":"c1","output":`+string(quoted)+`}}`+"\n")

			got, ok, err := ExportDigestIn(home, "s1", strings.NewReplacer())
			if err != nil || !ok {
				t.Fatalf("ExportDigestIn = (%q, %t, %v)", got, ok, err)
			}
			if block := "**Result:**\n```\n" + want + "\n```"; !strings.Contains(got, block) {
				t.Errorf("want %q in\n%s", block, got)
			}
		})
	}
}

func TestLastAssistantTextIn_ReturnsTheLastAssistantMessage(t *testing.T) {
	home := t.TempDir()
	writeRollout(t, home, "s1", `{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"text":"first"}]}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"text":"hi"}]}}
{"type":"response_item","payload":{"type":"function_call","role":"assistant"}}
{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"text":"second"},{"text":"third"}]}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"text":"later"}]}}
`)

	got, ok, err := LastAssistantTextIn(home, "s1")
	if err != nil || !ok || got != "second\n\nthird" {
		t.Errorf("LastAssistantTextIn = (%q, %t, %v), want (\"second\\n\\nthird\", true, nil)", got, ok, err)
	}
}

func TestLastAssistantTextIn_MissingRolloutOrNoAssistantTextIsNotOK(t *testing.T) {
	home := t.TempDir()
	writeRollout(t, home, "s2", `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"text":"hi"}]}}
`)

	for _, id := range []string{"s2", "absent", ""} {
		if got, ok, err := LastAssistantTextIn(home, id); err != nil || ok {
			t.Errorf("LastAssistantTextIn(%q) = (%q, %t, %v), want not ok", id, got, ok, err)
		}
	}
}
