package codexsession

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/transcript"
)

// newShape stands in for the caller's version rule.
func newShape(version string) bool { return version >= "0.144.1" }

func followMetaLine(version string) string {
	return fmt.Sprintf(`{"timestamp":%q,"ordinal":0,"type":"session_meta","payload":{"cli_version":%q}}`, at(0), version)
}

// followLines is a rollout whose state crosses every cut: a tool run, an exec
// cell with a wait poll, a subagent that ends later, lines with and without an
// ordinal, and a compaction followed by a repeated token_count.
func followLines(version string) []string {
	tokens := `{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":100,"cached_input_tokens":60},"total_token_usage":{"input_tokens":100,"total_tokens":110},"model_context_window":475000}}}`
	fresh := `{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":50},"total_token_usage":{"total_tokens":400}}}}`
	lines := []string{
		followMetaLine(version),
		`{"ordinal":1,"type":"event_msg","payload":{"type":"task_started"}}`,
		fmt.Sprintf(`{"timestamp":%q,"ordinal":2,"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"hello"}]}}`, at(1)),
		fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"f","arguments":"{\"cmd\":\"ls\"}"}}`, at(1)),
		execLine(2, "a", `await tools.exec_command({cmd:"sleep 9"})`),
		cellOut(3, "a", "Script running with cell ID 1"),
		tokens,
		waitCall(4, "w", 1),
	}
	lines = append(lines, subagentLines()...)
	return append(lines,
		subActivity(5, "started", "sp1", "th1"),
		`{"type":"compacted"}`,
		tokens,
		"not json",
		"",
		waitOut(6, "w", "Script completed"),
		fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"done"}]}}`, at(6)),
		subActivity(7, "completed", "sp1", "th1"),
		agentWaitCall(8, "aw", "wait_agent"),
		execLine(9, "b", `await tools.exec_command({cmd:"two"})`),
		fresh,
		`{"type":"event_msg","payload":{"type":"task_complete"}}`,
		fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"function_call","name":"apply_patch","call_id":"p","arguments":"{}"}}`, at(10)),
	)
}

func appendTo(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// fullRead is what the one-shot readers give for the rollout at path.
func fullRead(t *testing.T, path string) (FollowedChat, ContextUsage) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	chat, err := ReadChat(bytes.NewReader(data), "")
	if err != nil {
		t.Fatal(err)
	}
	rollout, err := ReadRollout(path, newShape(chat.Version))
	if err != nil {
		t.Fatal(err)
	}
	usage, err := ReadContextUsage(path)
	if err != nil {
		t.Fatal(err)
	}
	return FollowedChat{Chat: chat, Rollout: rollout}, usage
}

type followers struct {
	t     *testing.T
	path  string
	chat  func() FollowedChat
	usage func() ContextUsage
	lines int
}

func newFollowers(t *testing.T) *followers {
	t.Helper()
	f := &followers{t: t, path: filepath.Join(t.TempDir(), "rollout.jsonl")}
	chat := NewChatFollower(transcript.Images{}, newShape, func() { f.lines++ })
	usage := NewUsageFollower(nil)
	f.chat = func() FollowedChat {
		t.Helper()
		got, err := chat.Read(f.path)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	f.usage = func() ContextUsage {
		t.Helper()
		got, err := usage.Read(f.path)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	return f
}

// check compares both followed states with one full read.
func (f *followers) check(when string) FollowedChat {
	f.t.Helper()
	want, wantUsage := fullRead(f.t, f.path)
	got, gotUsage := f.chat(), f.usage()
	if !reflect.DeepEqual(got, want) {
		f.t.Fatalf("%s: followed = %s\none full read = %s", when, asJSON(f.t, got), asJSON(f.t, want))
	}
	if !reflect.DeepEqual(gotUsage, wantUsage) {
		f.t.Fatalf("%s: followed usage = %s, one full read = %s", when, asJSON(f.t, gotUsage), asJSON(f.t, wantUsage))
	}
	return got
}

func TestFollow_EveryCutEqualsOneFullRead(t *testing.T) {
	t.Parallel()
	for _, version := range []string{"0.144.0", "0.166.0"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			f := newFollowers(t)
			lines := followLines(version)
			var snaps []FollowedChat
			var taken []string
			for i, line := range lines {
				appendTo(t, f.path, line+"\n")
				snaps = append(snaps, f.check(fmt.Sprintf("after line %d", i)))
				taken = append(taken, asJSON(t, snaps[i]))
			}
			for i, snap := range snaps {
				if got := asJSON(t, snap); got != taken[i] {
					t.Errorf("snapshot %d changed:\n got %s\nwant %s", i, got, taken[i])
				}
			}
			if f.lines != len(lines) {
				t.Errorf("parsed %d lines, want each of %d once", f.lines, len(lines))
			}
			// Guards the fixture: the cuts above only mean something if these appear.
			last, usage := f.chat(), f.usage()
			wantRecords := 0
			if newShape(version) {
				wantRecords = 3
			}
			if len(last.Records) != wantRecords || len(last.InFlight) == 0 || last.Turns != 1 || len(last.Messages) < 4 || usage.Compactions != 1 {
				t.Errorf("fixture: chat = %s, usage = %s", asJSON(t, last), asJSON(t, usage))
			}
		})
	}
}

func TestFollow_VersionChangeThatFlipsTheShape(t *testing.T) {
	t.Parallel()
	for _, versions := range [][2]string{{"0.144.0", "0.166.0"}, {"0.166.0", "0.144.0"}} {
		t.Run(versions[0]+" to "+versions[1], func(t *testing.T) {
			t.Parallel()
			f := newFollowers(t)
			appendTo(t, f.path, strings.Join(followLines(versions[0]), "\n")+"\n")
			f.check("first version")
			appendTo(t, f.path, followMetaLine(versions[1])+"\n")
			f.check("second version")
		})
	}
}

func TestFollow_ShrunkAndReplacedRollout(t *testing.T) {
	t.Parallel()
	f := newFollowers(t)
	lines := followLines("0.166.0")
	appendTo(t, f.path, strings.Join(lines, "\n")+"\n")
	f.check("whole")
	if err := os.WriteFile(f.path, []byte(strings.Join(lines[:6], "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.check("shrunk")
	next := f.path + ".new"
	appendTo(t, next, strings.Join(followLines("0.144.0"), "\n")+"\n")
	if err := os.Rename(next, f.path); err != nil {
		t.Fatal(err)
	}
	f.check("replaced")
}
