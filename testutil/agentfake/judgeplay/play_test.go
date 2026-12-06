package judgeplay

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const startJudge = "demo:judges/01"

func startConfig(t *testing.T, behaviour string) (Config, string) {
	t.Helper()
	record := filepath.Join(t.TempDir(), "record.jsonl")
	return Config{Scripts: map[string]Script{startJudge: {Behaviour: behaviour, Record: record}}}, record
}

// wantFailedEnd starts a play that must fail, then checks that its record holds
// one end line with the returned error.
func wantFailedEnd(t *testing.T, cfg Config, command, record, inError string) {
	t.Helper()
	_, err := Start(context.Background(), cfg, Server{Command: command, Args: []string{"--judge", startJudge}})
	if err == nil || !strings.Contains(err.Error(), inError) {
		t.Fatalf("Start error = %v, want one holding %q", err, inError)
	}
	raw, readErr := os.ReadFile(record)
	if readErr != nil {
		t.Fatal(readErr)
	}
	var ends []Event
	var last Event
	for line := range strings.Lines(string(raw)) {
		last = Event{}
		if err := json.Unmarshal([]byte(line), &last); err != nil {
			t.Fatalf("line %q: %v", line, err)
		}
		if last.Name == EventEnd {
			ends = append(ends, last)
		}
	}
	if len(ends) != 1 || last.Name != EventEnd {
		t.Fatalf("record = %s, want one end line, last", raw)
	}
	// The returned error may add how the server process ended.
	if !last.IsError || !strings.Contains(last.Reply, inError) || !strings.HasPrefix(err.Error(), last.Reply) {
		t.Errorf("end = %+v, want is_error with the text of %q", last, err)
	}
}

func TestStart_DialFailureEndsTheRecordWithTheError(t *testing.T) {
	cfg, record := startConfig(t, "")
	missing := filepath.Join(t.TempDir(), "missing")
	wantFailedEnd(t, cfg, missing, record, "missing")
}

func TestStart_FailedFirstRequestEndsTheRecordWithTheError(t *testing.T) {
	cfg, record := startConfig(t, "")
	wantFailedEnd(t, cfg, "false", record, "initialize")
}

func TestStart_ScriptWithoutRecordIsAnError(t *testing.T) {
	cfg := Config{Scripts: map[string]Script{startJudge: {}}}
	p, err := Start(context.Background(), cfg, Server{Command: "false", Args: []string{"--judge", startJudge}})
	if p != nil || err == nil || !strings.Contains(err.Error(), "no record") {
		t.Fatalf("Start = %v, %v, want a nil play and an error naming the missing record", p, err)
	}
}

func TestStart_UnknownBehaviourEndsTheRecordWithTheError(t *testing.T) {
	cfg, record := startConfig(t, "made-up")
	wantFailedEnd(t, cfg, "false", record, `unknown behaviour "made-up"`)
}

func TestStart_UnknownHookModeEndsTheRecordWithTheError(t *testing.T) {
	dir := t.TempDir()
	hooks := filepath.Join(dir, "hooks")
	if err := os.WriteFile(hooks, []byte(startJudge+" made-up\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Text: &TextScripts{RecordDir: dir, HookFile: hooks}}
	wantFailedEnd(t, cfg, "false", filepath.Join(dir, "demo_judges_01.jsonl"), `unknown mode "made-up"`)
}
