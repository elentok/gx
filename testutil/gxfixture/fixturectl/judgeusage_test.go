package fixturectl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/output"
)

func TestSetJudgeUsage_ReplacesOnlyTheNamedSource(t *testing.T) {
	state := t.TempDir()
	codex := filepath.Join(state, "usage-sample-codex.json")
	if err := os.WriteFile(codex, []byte("kept"), 0o644); err != nil {
		t.Fatal(err)
	}
	info := output.Output{StateDir: state, MigrateDir: "/gxf/migrate"}

	var out strings.Builder
	for _, value := range []string{"claude-sample:5h=11", "claude-sample:weekly=22"} {
		if err := setJudgeUsage(info, []string{value}, time.Now(), &out); err != nil {
			t.Fatal(err)
		}
	}

	claude, err := os.ReadFile(filepath.Join(state, "usage-sample.json"))
	if err != nil {
		t.Error(err)
	}
	if !strings.Contains(string(claude), `"used_percentage":22`) || strings.Contains(string(claude), "five_hour") {
		t.Errorf("claude sample = %s, want only the weekly 22%%", claude)
	}
	if got, err := os.ReadFile(codex); err != nil || string(got) != "kept" {
		t.Errorf("codex sample = %q, %v, want it unchanged", got, err)
	}
	if want := "/gxf/migrate/server kill && /gxf/migrate/server start"; !strings.Contains(out.String(), want) {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
}

func TestSetJudgeUsage_WithoutAServerScriptAsksForTheRunShape(t *testing.T) {
	var out strings.Builder
	if err := setJudgeUsage(output.Output{StateDir: t.TempDir()}, []string{"claude-sample:5h=1"}, time.Now(), &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"restart", "--shape run"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output = %q, want %q", out.String(), want)
		}
	}
}
