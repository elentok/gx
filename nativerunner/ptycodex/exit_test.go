package ptycodex

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	gxharness "github.com/elentok/gx/harness"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/codex"
)

func TestPtyCodex_ExitDuringLaunchReportsTheCodeAndTheScreen(t *testing.T) {
	t.Parallel()
	models, err := json.Marshal(agentfake.ProbeConfig{Models: []agentfake.ProbeModel{
		{Value: "gone", Behaviour: agentfake.ModelExitAtStart},
	}})
	if err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(t.TempDir(), "models.json")
	if err := os.WriteFile(config, models, 0o644); err != nil {
		t.Fatal(err)
	}
	p, _ := codexRunner(t, agentfake.CommandsFileEnv+"="+config)

	_, err = p.Start(agentrunner.StartOptions{
		Label: "e-01", Epic: "e", Cwd: realDir(t), Kind: gxharness.Codex,
		Args: []string{"--model", "gone"}, OwnArgs: true,
	})

	want := `codex exited (code 1): fakecodex: model "gone" exits at start`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Start = %v; want %s", err, want)
	}
}

func TestPtyCodex_ExitDuringAWaitReportsTheCodeAndTheScreen(t *testing.T) {
	t.Parallel()
	p, _ := codexRunner(t, codex.CodexIDEnv+"=thread-exit")
	s := startCodex(t, p, realDir(t))
	if err := agentfake.SendProgramControl("thread-exit", agentfake.Control{Action: agentfake.ActionExit, Code: 3}); err != nil {
		t.Fatal(err)
	}

	_, err := p.Wait(s, []agentrunner.State{agentrunner.StateBlocked}, 5*time.Second)

	// The text after the colon is the fake's screen.
	if !errors.Is(err, agentrunner.ErrSessionDied) || !strings.Contains(err.Error(), "codex exited (code 3): ") {
		t.Fatalf("Wait = %v; want session died with code 3 and the screen", err)
	}
}
