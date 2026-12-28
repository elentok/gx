package transcript

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// claudeChatFixture is a transcript whose state spans lines: a tool run, an
// image prompt before its meta line, a background launch a later notification
// ends, a resumed agent and two lines of one message id.
func claudeChatFixture(t *testing.T, imagesDir string) []string {
	t.Helper()
	image := filepath.Join(imagesDir, SavedImageName(1, "0123abcd", ".png"))
	if err := os.WriteFile(image, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	at := func(sec int) string { return fmt.Sprintf("2026-08-12T17:00:%02d.000000000Z", sec) }
	use := func(sec int, uuid, id, name, input string) string {
		return fmt.Sprintf(`{"type":"assistant","uuid":%q,"timestamp":%q,"message":{"content":[{"type":"tool_use","id":%q,"name":%q,"input":%s}]}}`, uuid, at(sec), id, name, input)
	}
	result := func(sec int, id, toolUseResult string) string {
		return fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"content":[{"type":"tool_result","tool_use_id":%q,"content":"Output is being written to: /tmp/b1.output"}]},"toolUseResult":%s}`, at(sec), id, toolUseResult)
	}
	notify := func(sec int, task string) string {
		body := "<task-notification>\n<task-id>" + task + "</task-id>\n<status>completed</status>\n<summary>done (exit code 0)</summary>\n</task-notification>"
		return fmt.Sprintf(`{"type":"queue-operation","operation":"enqueue","timestamp":%q,"content":%q}`, at(sec), body)
	}
	return []string{
		fmt.Sprintf(`{"type":"user","uuid":"p1","promptId":"pr1","timestamp":%q,"message":{"content":[{"type":"text","text":"look [Image #1]"},{"type":"image"}]}}`, at(0)),
		fmt.Sprintf(`{"type":"user","uuid":"m1","promptId":"pr1","isMeta":true,"timestamp":%q,"message":{"content":[{"type":"text","text":"[Image: source: %s]"}]}}`, at(1), image),
		fmt.Sprintf(`{"type":"assistant","uuid":"a1","timestamp":%q,"message":{"id":"msg_1","content":[{"type":"text","text":"on it"}]}}`, at(2)),
		fmt.Sprintf(`{"type":"assistant","uuid":"a2","timestamp":%q,"message":{"id":"msg_1","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"make","run_in_background":true}}]}}`, at(2)),
		result(3, "t1", `{"backgroundTaskId":"b1"}`),
		use(4, "a3", "t2", "Agent", `{"description":"dig","prompt":"p","subagent_type":"Explore"}`),
		result(5, "t2", `{"status":"async_launched","agentId":"ag1"}`),
		use(6, "a4", "t3", "Read", `{"file_path":"/x"}`),
		notify(7, "b1"),
		notify(8, "ag1"),
		use(9, "a5", "t4", "SendMessage", `{"to":"ag1"}`),
		result(10, "t4", `{"resumedAgentId":"ag1"}`),
		fmt.Sprintf(`{"type":"assistant","uuid":"a6","timestamp":%q,"message":{"stop_reason":"end_turn","content":[{"type":"text","text":"waiting"}]}}`, at(11)),
		use(12, "a7", "t5", "Bash", `{"command":"sleep 5"}`),
	}
}

type claudeChatRead struct {
	want, got ClaudeChat
}

// fullClaudeChat is what the one-shot readers give for the file at path.
func fullClaudeChat(t *testing.T, path, imagesDir string) ClaudeChat {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var full ClaudeChat
	if full.Messages, err = ReadChatFrom(strings.NewReader(string(raw)), imagesDir); err != nil {
		t.Fatal(err)
	}
	if full.Records, full.InFlight, err = ReadTaskRecords(path); err != nil {
		t.Fatal(err)
	}
	return full
}

func TestClaudeChatFollower_AnySplitEqualsAFullRead(t *testing.T) {
	t.Parallel()
	imagesDir := t.TempDir()
	lines := claudeChatFixture(t, imagesDir)
	path := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	parsed := 0
	f := NewClaudeChatFollower(Images{Dir: imagesDir}, func() { parsed++ })

	var reads []claudeChatRead
	for i, line := range lines {
		// A read in the middle of a line must not use the half of it.
		appendText(t, path, line[:len(line)/2])
		if _, err := f.Read(path); err != nil {
			t.Fatal(err)
		}
		appendText(t, path, line[len(line)/2:]+"\n")
		got, err := f.Read(path)
		if err != nil {
			t.Fatal(err)
		}
		want := fullClaudeChat(t, path, imagesDir)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("after line %d:\n got %+v\nwant %+v", i, got, want)
		}
		reads = append(reads, claudeChatRead{want, got})
	}
	if parsed != len(lines) {
		t.Errorf("parsed %d lines, want %d", parsed, len(lines))
	}
	for i, r := range reads {
		if !reflect.DeepEqual(r.got, r.want) {
			t.Errorf("the snapshot after line %d changed later:\n now %+v\nwas %+v", i, r.got, r.want)
		}
	}

	last := reads[len(reads)-1].got
	if got := last.Messages[0].Images; len(got) != 1 || got[0].ID != "0123abcd" {
		t.Errorf("images = %+v, want the saved one", got)
	}
	// Both lines of msg_1 show: its text, and its call in the following run.
	if last.Messages[1].Text != "on it" || last.Messages[2].Calls[0] != "Bash: make" {
		t.Errorf("messages of one message id = %+v", last.Messages[1:3])
	}
}

func TestClaudeChatFollower_ShrunkFileGivesOnlyTheNewContent(t *testing.T) {
	t.Parallel()
	imagesDir := t.TempDir()
	lines := claudeChatFixture(t, imagesDir)
	path := writeTranscript(t, lines...)
	f := NewClaudeChatFollower(Images{Dir: imagesDir}, nil)
	if _, err := f.Read(path); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(lines[2]+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := f.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := fullClaudeChat(t, path, imagesDir); !reflect.DeepEqual(got, want) || len(got.Messages) != 1 {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}
