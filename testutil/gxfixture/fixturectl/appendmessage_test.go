package fixturectl

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/transcript"
)

func appendMessageFixture(t *testing.T) (output.Output, string) {
	t.Helper()
	root := t.TempDir()
	data, home := filepath.Join(root, "data"), filepath.Join(root, "home")
	meta := sessions.Meta{ConversationID: "conv-1", Dir: "/work/demo"}
	dir := filepath.Join(data, "gx", "sessions", "s1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := sessions.WriteMeta(dir, meta); err != nil {
		t.Fatal(err)
	}
	path := transcript.PathIn(home, meta.Dir, meta.ConversationID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{\"type\":\"user\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return output.Output{Env: []string{"HOME=" + home, "XDG_DATA_HOME=" + data}}, path
}

func TestAppendMessage_AddsOneAssistantLine(t *testing.T) {
	info, path := appendMessageFixture(t)
	if err := appendMessage(info, "s1", "hello there"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %d, want 2: %q", len(lines), lines)
	}
	var got struct {
		Type    string
		Message struct {
			Role    string
			Content []struct{ Type, Text string }
		}
	}
	if err := json.Unmarshal([]byte(lines[1]), &got); err != nil {
		t.Fatal(err)
	}
	if got.Type != "assistant" || got.Message.Role != "assistant" ||
		len(got.Message.Content) != 1 || got.Message.Content[0].Type != "text" || got.Message.Content[0].Text != "hello there" {
		t.Errorf("last line = %+v", got)
	}
}

func TestAppendMessage_RefusesAnUnknownSessionAndEmptyText(t *testing.T) {
	info, _ := appendMessageFixture(t)
	if err := appendMessage(info, "nope", "hi"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("unknown session err = %v", err)
	}
	if err := appendMessage(info, "s1", "  "); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("empty text err = %v", err)
	}
}
