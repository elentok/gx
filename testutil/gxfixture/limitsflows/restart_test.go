package limitsflows

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

func (r *running) setRestart(t *testing.T, name, value string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(r.RestartDir, name), []byte(value+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// restartCheck is the server's restart-check route answer, through the CLI.
func (r *running) restartCheck(t *testing.T) ops.RestartCheckReport {
	t.Helper()
	var rep ops.RestartCheckReport
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "restart-check", "--json")), &rep); err != nil {
		t.Fatal(err)
	}
	return rep
}

func TestRestartScenarios_TheFakeBinaryAnswersTheCheck(t *testing.T) {
	cases := []struct {
		scenario string
		wantBin  string // suffix of the reported binary
		failing  []string
	}{
		{"restart-agents", "/restart/bin/gx", nil},
		{"restart-projects", "/restart/bin/gx", []string{"broken"}},
		{"restart-launchd", "/launchd/bin/gx", nil},
	}
	for _, tc := range cases {
		t.Run(tc.scenario, func(t *testing.T) {
			r := start(t, tc.scenario)
			defer r.Stop(t)
			rep := r.restartCheck(t)
			if rep.Status != ops.RestartCheckOK || rep.NewVersion != spec.DefaultNewVersion || !rep.Config.OK {
				t.Fatalf("report = %+v, want ok with version %s", rep, spec.DefaultNewVersion)
			}
			if !strings.HasSuffix(rep.Binary, tc.wantBin) {
				t.Errorf("binary = %s, want suffix %s", rep.Binary, tc.wantBin)
			}
			var failing []string
			for _, p := range rep.Projects {
				if !p.OK {
					failing = append(failing, p.Name)
				}
			}
			if strings.Join(failing, ",") != strings.Join(tc.failing, ",") {
				t.Errorf("failing projects = %v, want %v", failing, tc.failing)
			}
		})
	}
}

func TestRestartAgents_CountsTheRunningAgent(t *testing.T) {
	r := start(t, "restart-agents")
	defer r.Stop(t)
	deadline := time.Now().Add(15 * time.Second)
	for r.restartCheck(t).Agents < 1 {
		if time.Now().After(deadline) {
			t.Fatal("no agent was counted running")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestRestartProjects_ReportsTheMigrationError(t *testing.T) {
	r := start(t, "restart-projects")
	defer r.Stop(t)
	var broken *ops.RestartCheckProject
	rep := r.restartCheck(t)
	for i, p := range rep.Projects {
		if p.Name == "broken" {
			broken = &rep.Projects[i]
		}
	}
	if broken == nil || broken.OK || broken.Error != "fixture migration failed" {
		t.Errorf("broken project = %+v, want the fixture error", broken)
	}
	if broken != nil && broken.Pending != 2 {
		t.Errorf("broken pending = %d, want 2", broken.Pending)
	}
	if len(rep.Projects) != 2 {
		t.Errorf("projects = %+v, want demo and broken", rep.Projects)
	}
}

func TestRestartScenarios_ControlFilesSteerTheFake(t *testing.T) {
	r := start(t, "restart-agents")
	defer r.Stop(t)

	r.setRestart(t, "check.json", `{"version":"v9","config":{"ok":false,"error":"bad config"},"projects":[]}`)
	rep := r.restartCheck(t)
	if rep.NewVersion != "v9" || rep.Config.OK || rep.Config.Error != "bad config" {
		t.Errorf("report = %+v, want v9 with a failed config", rep)
	}

	r.setRestart(t, "old", "")
	if rep := r.restartCheck(t); rep.Status != ops.RestartCheckTooOld {
		t.Errorf("status = %q, want %q", rep.Status, ops.RestartCheckTooOld)
	}
}

func TestRestartMissing_TheBinaryIsUnreadable(t *testing.T) {
	r := start(t, "restart-missing")
	defer r.Stop(t)
	if rep := r.restartCheck(t); rep.Status != ops.RestartCheckUnreadable {
		t.Errorf("status = %q, want %q", rep.Status, ops.RestartCheckUnreadable)
	}
}

// Large: a restart could run the old binary instead of the build the fixture's gx file names; only a real exec shows it.
func TestRestartFake_GxFileNamesTheBuildTheRestartRuns(t *testing.T) {
	r := start(t, "restart-projects")
	defer r.Stop(t)
	next := filepath.Join(t.TempDir(), "next-gx")
	if err := os.WriteFile(next, []byte("#!/bin/sh\necho next build \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.setRestart(t, "start", "up")
	r.setRestart(t, "gx", next)
	out, err := exec.Command(r.restartCheck(t).Binary, "server", "restart", "--continue").CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "next build server restart --continue" {
		t.Errorf("restart: err=%v out=%q, want the next build to run", err, out)
	}
}

func TestRestartFake_StartFollowsTheStartFile(t *testing.T) {
	r := start(t, "restart-projects") // startsUp is false
	defer r.Stop(t)
	bin := r.restartCheck(t).Binary
	out, err := exec.Command(bin, "server", "restart", "--continue").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "start refused") {
		t.Errorf("start with no start file: err=%v out=%q, want a refusal", err, out)
	}
}
