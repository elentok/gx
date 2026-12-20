package tuiclaude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	. "github.com/elentok/gx/testutil/agentfake"
)

// Large: a worker could start while the refuse file exists, which needs the real fake TUI process.
func TestTUIClaude_RateLimitWorkerRefusesAgainWhileTheRefuseFileExists(t *testing.T) {
	dir := t.TempDir()
	promptLog, refuse := filepath.Join(dir, "prompts.jsonl"), filepath.Join(dir, "refuse")
	f := startTUIFake(t, tuiLaunchArgs, TUIPromptLogEnv+"="+promptLog, TUIRefuseFileEnv+"="+refuse)
	hold := filepath.Join(dir, "hold")
	f.writeWorkerConfig(WorkerConfig{Hold: hold, Behaviour: map[string]string{"p:e/01": BehaviourRateLimit}})
	limits := func() int {
		n := 0
		for _, l := range f.transcriptLines() {
			if strings.Contains(l, "You've hit your limit") {
				n++
			}
		}
		return n
	}
	prompts := func() int {
		b, _ := os.ReadFile(promptLog)
		return strings.Count(string(b), "\n")
	}

	f.typeLine("/gx-implement p:e/01")
	f.waitFor("first rate-limit error", func() bool { return limits() == 1 })
	f.waitStatus(StatusIdle, "")

	if err := os.WriteFile(refuse, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f.typeLine("continue")
	f.waitFor("second rate-limit error", func() bool { return limits() == 2 })
	f.waitStatus(StatusIdle, "")
	if FileExists(hold + StartedSuffix) {
		t.Fatal("the worker started its work while the refuse file existed")
	}

	if err := os.Remove(refuse); err != nil {
		t.Fatal(err)
	}
	f.typeLine("continue")
	f.waitFor("worker started", func() bool { return FileExists(hold + StartedSuffix) })
	f.waitStatus(StatusIdle, "")
	if n := prompts(); n != 3 {
		t.Errorf("prompt log has %d lines, want 3", n)
	}
	recs, err := ReadPromptLog(promptLog)
	if err != nil || len(recs) != 3 {
		t.Fatalf("ReadPromptLog = %+v, %v; want 3 records", recs, err)
	}
	if want := (PromptRecord{Cwd: recs[0].Cwd, Text: "/gx-implement p:e/01", Session: "sess-1"}); recs[0] != want {
		t.Errorf("first prompt = %+v, want %+v", recs[0], want)
	}
	b, _ := os.ReadFile(promptLog)
	if got := strings.Count(string(b), `"text":"continue"`); got != 2 {
		t.Errorf("continue logged %d times, want 2:\n%s", got, b)
	}
}
