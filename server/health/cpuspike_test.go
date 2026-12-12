package health_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/cpuwatch"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil"
)

// cpuSpikeServer starts a server whose store has a gx project, with opts on top
// of a cpu-watchdog that is on.
func cpuSpikeServer(t *testing.T, opts ...func(*server.Config)) (*servertest.Harness, string) {
	t.Helper()
	store := t.TempDir()
	if err := os.MkdirAll(filepath.Join(store, projects.OutboxProject), 0o755); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, projects.OutboxProject, testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, func(c *server.Config) {
		c.CPUWatchdog = config.DefaultCPUWatchdogConfig()
		for _, o := range opts {
			o(c)
		}
	})
	return h, store
}

var testSpike = cpuwatch.Spike{Source: "tui", PID: 42, Dir: "/evidence", Samples: []cpuwatch.Sample{
	{At: time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC), Self: 18, Children: 4},
	{At: time.Date(2026, 10, 18, 12, 0, 10, 0, time.UTC), Self: 20, Children: 6},
}}

func TestCPUSpike_MaintainerFilesOneTicketThenCoolsDown(t *testing.T) {
	t.Parallel()
	h, store := cpuSpikeServer(t, rigs.WithEvolve(config.EvolveMaintainer))
	ctx := context.Background()
	res, err := h.Client.Admin.CPUSpike(ctx, testSpike)
	if err != nil || res.Address == "" {
		t.Fatalf("CPUSpike = %+v, %v; want a filed ticket", res, err)
	}
	issues, _ := filepath.Glob(filepath.Join(store, projects.OutboxProject, queue.OneOffsEpic, "issues", "*-cpu-spike-tui-*.md"))
	if len(issues) != 1 {
		t.Fatalf("issues = %v, want one", issues)
	}
	body, _ := os.ReadFile(issues[0])
	for _, want := range []string{"type: diagnose", "gx tui (pid 42)", "19% of a core", "5% lifetime CPU of exited children", "/evidence/cpu.pprof", "20s"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("ticket lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(string(body), "agent:") {
		t.Errorf("diagnose ticket pins an agent:\n%s", body)
	}

	again, err := h.Client.Admin.CPUSpike(ctx, testSpike)
	if err != nil || again.Address != "" || !strings.Contains(again.Message, "cooling down") {
		t.Fatalf("second CPUSpike = %+v, %v; want a cooldown refusal", again, err)
	}
}

func TestCPUSpike_OnlyLoggedOutsideMaintainerMode(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{config.EvolveOff, config.EvolveContributor} {
		t.Run(mode, func(t *testing.T) {
			h, store := cpuSpikeServer(t, rigs.WithEvolve(mode))
			res, err := h.Client.Admin.CPUSpike(context.Background(), testSpike)
			if err != nil || res.Address != "" || res.Message == "" {
				t.Fatalf("CPUSpike = %+v, %v; want no ticket and a reason", res, err)
			}
			if issues, _ := filepath.Glob(filepath.Join(store, projects.OutboxProject, queue.OneOffsEpic, "issues", "*cpu-spike-*")); len(issues) != 0 {
				t.Fatalf("cpu-spike tickets = %v, want none", issues)
			}
		})
	}
}

func TestCPUSpike_MatchingHotFrameSurvivesRestart(t *testing.T) {
	t.Parallel()
	h, store := cpuSpikeServer(t, rigs.WithEvolve(config.EvolveMaintainer))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	first := testSpike
	first.HotFrame = "github.com/elentok/gx/config.read"
	res, err := h.Client.Admin.CPUSpike(ctx, first)
	if err != nil || res.Address == "" {
		t.Fatalf("first spike = %+v, %v; want a filed ticket", res, err)
	}
	if cancelled, err := h.Client.Tickets.Cancel(ctx, res.Address, true); err != nil || cancelled.Refused {
		t.Fatalf("close first ticket = %+v, %v", cancelled, err)
	}

	h.Restart(t)
	repeat := first
	repeat.PID++
	repeat.Build = "different-build"
	repeat.Dir = "/another-capture"
	again, err := h.Client.Admin.CPUSpike(ctx, repeat)
	if err != nil || again.Address != "" || !strings.Contains(again.Message, res.Address) {
		t.Fatalf("repeat spike = %+v, %v; want a match to %s", again, err, res.Address)
	}
	issues, err := filepath.Glob(filepath.Join(store, projects.OutboxProject, queue.OneOffsEpic, "issues", "*-cpu-spike-tui-*.md"))
	if err != nil || len(issues) != 1 {
		t.Fatalf("issues = %v, %v; want one", issues, err)
	}
	// A different profile still passes through to filing after a restart.
	repeat.HotFrame = "github.com/elentok/gx/ralphloop/runlog.ReadEvents"
	other, err := h.Client.Admin.CPUSpike(ctx, repeat)
	if err != nil || other.Address == "" || other.Address == res.Address {
		t.Fatalf("different spike = %+v, %v; want a different ticket", other, err)
	}
}

func TestCPUSpike_OffFilesNothing(t *testing.T) {
	t.Parallel()
	h, _ := cpuSpikeServer(t, rigs.WithEvolve(config.EvolveMaintainer), func(c *server.Config) { c.CPUWatchdog.Enabled = false })
	res, err := h.Client.Admin.CPUSpike(context.Background(), testSpike)
	if err != nil || res.Address != "" || !strings.Contains(res.Message, "off") {
		t.Fatalf("CPUSpike = %+v, %v; want it refused as off", res, err)
	}
}

func TestCPUSpike_RuntimeOnlyFilesNothing(t *testing.T) {
	t.Parallel()
	h, store := cpuSpikeServer(t, rigs.WithEvolve(config.EvolveMaintainer))
	sp := testSpike
	sp.HotFrame = cpuwatch.RuntimeOnlyFrame
	res, err := h.Client.Admin.CPUSpike(context.Background(), sp)
	if err != nil || res.Address != "" || !strings.Contains(res.Message, "known noise") {
		t.Fatalf("CPUSpike = %+v, %v; want known noise, no ticket", res, err)
	}
	issues, _ := filepath.Glob(filepath.Join(store, projects.OutboxProject, queue.OneOffsEpic, "issues", "*-cpu-spike-*.md"))
	if len(issues) != 0 {
		t.Fatalf("issues = %v, want none", issues)
	}
}

func TestCPUSpike_OldDiagnosisNoLongerCoversRepeats(t *testing.T) {
	t.Parallel()
	h, _ := cpuSpikeServer(t, rigs.WithEvolve(config.EvolveMaintainer), func(c *server.Config) { c.CPUWatchdog.Cooldown = 0 })
	ctx := context.Background()
	sp := testSpike
	sp.HotFrame = "github.com/elentok/gx/config.read"
	first, err := h.Client.Admin.CPUSpike(ctx, sp)
	if err != nil || first.Address == "" {
		t.Fatalf("first spike = %+v, %v; want a filed ticket", first, err)
	}
	if cancelled, err := h.Client.Tickets.Cancel(ctx, first.Address, true); err != nil || cancelled.Refused {
		t.Fatalf("close first ticket = %+v, %v", cancelled, err)
	}
	if again, err := h.Client.Admin.CPUSpike(ctx, sp); err != nil || again.Address != "" {
		t.Fatalf("fresh repeat = %+v, %v; want a match, no ticket", again, err)
	}
	receipts, _ := filepath.Glob(filepath.Join(h.StateDir, "cpu-spike-diagnoses", "*"))
	if len(receipts) != 1 {
		t.Fatalf("receipts = %v, want one", receipts)
	}
	old := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(receipts[0], old, old); err != nil {
		t.Fatal(err)
	}
	if again, err := h.Client.Admin.CPUSpike(ctx, sp); err != nil || again.Address == "" || again.Address == first.Address {
		t.Fatalf("repeat after a week = %+v, %v; want a new ticket", again, err)
	}
}

func TestCPUSpikePromptCarriesProfileDigest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, cpuwatch.TopFile), []byte("  80.0%  config.read\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sp := testSpike
	sp.Dir = dir
	h, store := cpuSpikeServer(t, rigs.WithEvolve(config.EvolveMaintainer))
	res, err := h.Client.Admin.CPUSpike(context.Background(), sp)
	if err != nil || res.Address == "" {
		t.Fatalf("CPUSpike = %+v, %v; want a filed ticket", res, err)
	}
	issues, _ := filepath.Glob(filepath.Join(store, projects.OutboxProject, queue.OneOffsEpic, "issues", "*-cpu-spike-tui-*.md"))
	if len(issues) != 1 {
		t.Fatalf("issues = %v, want one", issues)
	}
	body, _ := os.ReadFile(issues[0])
	for _, want := range []string{"80.0%  config.read", "10 tool calls"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("ticket lacks %q:\n%s", want, body)
		}
	}
}
