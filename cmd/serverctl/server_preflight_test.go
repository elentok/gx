package serverctl

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
)

func TestPreflightAgentRunnerWarnsOnceWhenDeprecated(t *testing.T) {
	found := func(string) (string, error) { return "/bin/x", nil }
	logPath := filepath.Join(t.TempDir(), "state", "server.log")
	if _, err := preflightAgentRunner("auto", true, "", nil, agentrunner.Probe{LookPath: found}, logPath); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), agentrunner.HerdrRemovedWarning); n != 1 {
		t.Fatalf("warning logged %d times, want 1: %s", n, data)
	}
}

func TestPreflightAgentRunner(t *testing.T) {
	found := func(string) (string, error) { return "/bin/x", nil }
	missing := func(string) (string, error) { return "", errors.New("not found") }
	up := func(time.Duration) error { return nil }
	down := func(time.Duration) error { return errors.New("connection refused") }

	tests := []struct {
		name      string
		setting   string
		harness   string
		probe     agentrunner.Probe
		wantErr   string
		wantLevel string
	}{
		{"bad value", "tmux", "", agentrunner.Probe{LookPath: found, PingHerdr: up}, `invalid agent-runner "tmux"`, "ERROR"},
		{"herdr reads as auto even with herdr down", "herdr", "", agentrunner.Probe{LookPath: found, PingHerdr: down}, "", "INFO"},
		{"headless without claude", "headless", "", agentrunner.Probe{LookPath: missing, PingHerdr: up}, "claude is not on PATH", "ERROR"},
		{"auto picks pty", "auto", "", agentrunner.Probe{LookPath: found, PingHerdr: up}, "", "INFO"},
		{"auto without claude", "auto", "", agentrunner.Probe{LookPath: missing, PingHerdr: up}, "claude is not on PATH", "ERROR"},
		{"codex default without codex", "auto", "codex", agentrunner.Probe{LookPath: missing, PingHerdr: up},
			`the default harness "codex" is not on PATH. Install codex or set the default to claude in ~/.config/gx/config.json.`, "ERROR"},
		{"codex-only machine starts", "auto", "codex", agentrunner.Probe{LookPath: func(f string) (string, error) {
			if f == "codex" {
				return "/bin/codex", nil
			}
			return "", errors.New("not found")
		}, PingHerdr: up}, "", "INFO"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logPath := filepath.Join(t.TempDir(), "state", "server.log")
			_, err := preflightAgentRunner(tt.setting, false, tt.harness, nil, tt.probe, logPath)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want containing %q", err, tt.wantErr)
			}

			data, rerr := os.ReadFile(logPath)
			if rerr != nil {
				t.Fatal(rerr)
			}
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(lines) != 1 {
				t.Fatalf("log lines = %d, want 1: %s", len(lines), data)
			}
			var rec map[string]any
			if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
				t.Fatalf("log line not JSON: %v", err)
			}
			if rec["level"] != tt.wantLevel || rec["setting"] != tt.setting {
				t.Errorf("log = %s, want level %s setting %s", lines[0], tt.wantLevel, tt.setting)
			}
			if tt.wantErr != "" && !strings.Contains(rec["err"].(string), tt.wantErr) {
				t.Errorf("log err = %v, want containing %q", rec["err"], tt.wantErr)
			}
			if tt.name == "auto picks pty" && rec["runner"] != "pty" {
				t.Errorf("log = %s, want runner=pty", lines[0])
			}
		})
	}
}

func TestPreflightAgentRunner_FindsProgramsOnTheGlobalListPath(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"claude", "codex"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	missing := func(string) (string, error) { return "", errors.New("not found") }
	vars := []string{"PATH=" + dir}
	tests := []struct{ name, setting, harness string }{
		{"auto", "auto", ""},
		{"headless", "headless", ""},
		{"codex default", "auto", "codex"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logPath := filepath.Join(t.TempDir(), "state", "server.log")
			if _, err := preflightAgentRunner(tt.setting, false, tt.harness, vars, agentrunner.Probe{LookPath: missing}, logPath); err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
		})
	}
	t.Run("a PATH row that hides the program", func(t *testing.T) {
		logPath := filepath.Join(t.TempDir(), "state", "server.log")
		found := func(string) (string, error) { return "/bin/x", nil }
		_, err := preflightAgentRunner("headless", false, "", []string{"PATH=" + t.TempDir()}, agentrunner.Probe{LookPath: found}, logPath)
		if err == nil || !strings.Contains(err.Error(), "claude is not on PATH") {
			t.Fatalf("err = %v, want claude is not on PATH", err)
		}
	})
}
