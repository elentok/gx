package runnerbuild

import (
	"reflect"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/nativerunner/proctable"
	"github.com/elentok/gx/proccap"
)

func testEnv(t *testing.T) []string {
	t.Helper()
	return []string{"HOME=" + t.TempDir()}
}

func TestNew_HeadlessAgentDirsLiveUnderTheProjectsAgentsRoot(t *testing.T) {
	state := t.TempDir()
	_, runnerFor := New(agentrunner.ChoiceHeadless, testEnv(t), state, 0, Options{}, nil)
	h, ok := runnerFor("headless", "proj").(*nativerunner.Headless)
	if !ok {
		t.Fatalf("runnerFor(headless, proj) = %T, want *Headless", runnerFor("headless", "proj"))
	}
	if want := nativerunner.AgentsRoot(state, "proj"); h.Root != want {
		t.Errorf("Root = %q, want %q", h.Root, want)
	}
	if runnerFor("headless", "proj") != agentrunner.Runner(h) {
		t.Error("a project must keep one Headless: its live sessions are in memory")
	}
}

func TestNew_EveryRunnerCarriesN(t *testing.T) {
	for _, tc := range []struct {
		n    time.Duration
		want time.Duration
	}{{9 * time.Second, 9 * time.Second}, {0, agentrunner.DefaultN}} {
		_, runnerFor := New(agentrunner.ChoiceHeadless, testEnv(t), t.TempDir(), tc.n, Options{}, nil)
		got := map[string]time.Duration{
			"headless": runnerFor("headless", "p").(*nativerunner.Headless).WaitN(),
			"pty":      runnerFor("pty", "p").(*nativerunner.Pty).WaitN(),
		}
		for name, n := range got {
			if n != tc.want {
				t.Errorf("n=%s: %s WaitN = %s, want %s", tc.n, name, n, tc.want)
			}
		}
	}
}

func TestNew_PtyAgentDirsLiveUnderTheProjectsAgentsRoot(t *testing.T) {
	state := t.TempDir()
	r, runnerFor := New(agentrunner.ChoicePTY, testEnv(t), state, 0, Options{}, nil)
	if r.Name() != "pty" {
		t.Errorf("default runner Name = %q, want pty", r.Name())
	}
	p, ok := runnerFor("pty", "proj").(*nativerunner.Pty)
	if !ok {
		t.Fatalf("runnerFor(pty, proj) = %T, want *Pty", runnerFor("pty", "proj"))
	}
	if want := nativerunner.AgentsRoot(state, "proj"); p.Root != want {
		t.Errorf("Root = %q, want %q", p.Root, want)
	}
	if runnerFor("pty", "proj") != agentrunner.Runner(p) {
		t.Error("a project must keep one Pty: its live sessions are in memory")
	}
}

func TestNew_BuildsAnyRunnerPerPairLazily(t *testing.T) {
	_, runnerFor := New(agentrunner.ChoiceHeadless, testEnv(t), t.TempDir(), 0, Options{}, nil)
	ptyA := runnerFor("pty", "a")
	if ptyA == nil || ptyA.Name() != "pty" {
		t.Fatalf("runnerFor(pty, a) = %v, want a pty runner", ptyA)
	}
	if runnerFor("pty", "a") != ptyA {
		t.Error("a (runner, project) pair must be built once and kept")
	}
	if runnerFor("pty", "b") == ptyA {
		t.Error("each project gets its own runner")
	}
	if runnerFor("headless", "a") == ptyA {
		t.Error("each runner name gets its own runner")
	}
	for _, name := range []string{"tmux", "herdr"} {
		if r := runnerFor(name, "a"); r != nil {
			t.Errorf("runnerFor(%q) = %v, want nil", name, r)
		}
	}
}

func TestNew_HeadlessDefaultRunnerHasARoot(t *testing.T) {
	r, _ := New(agentrunner.ChoiceHeadless, testEnv(t), t.TempDir(), 0, Options{}, nil)
	if h, ok := r.(*nativerunner.Headless); !ok || h.Root == "" {
		t.Errorf("default runner = %#v, want a *Headless with a Root", r)
	}
}

func TestNew_NamesComeFromTheRunners(t *testing.T) {
	if r, _ := New(agentrunner.ChoicePTY, testEnv(t), t.TempDir(), 0, Options{}, nil); r.Name() != "pty" {
		t.Errorf("pty Name = %q", r.Name())
	}
	if r, _ := New(agentrunner.ChoiceHeadless, testEnv(t), t.TempDir(), 0, Options{}, nil); r.Name() != "headless" {
		t.Errorf("headless Name = %q", r.Name())
	}
}

func TestNew_PtyServerCanBuildHeadless(t *testing.T) {
	_, runnerFor := New(agentrunner.ChoicePTY, testEnv(t), t.TempDir(), 0, Options{}, nil)
	if _, ok := runnerFor("headless", "proj").(*nativerunner.Headless); !ok {
		t.Error("a pty server must still reach a headless run's runner")
	}
}

func TestNew_ProcHeadroomReachesEveryRunnerWithoutAnOverride(t *testing.T) {
	_, runnerFor := New(agentrunner.ChoiceHeadless, testEnv(t), t.TempDir(), 0, Options{ProcHeadroom: func() int { return 7 }}, nil)
	count := func() (int, error) { return 100, nil }
	hl := runnerFor("headless", "p").(*nativerunner.Headless)
	pty := runnerFor("pty", "p").(*nativerunner.Pty)
	for name, src := range map[string]proccap.Source{"headless": hl.ProcCap, "pty": pty.ProcCap} {
		src.Count = count
		if got := src.Limit(nil); got != 107 {
			t.Errorf("%s cap = %d, want 107", name, got)
		}
	}
}

type fakeProcs struct{ proctable.ProcessTable }

func TestNew_PtyOverrideReachesThePty(t *testing.T) {
	override := &PtyOverride{
		Holder:       []string{"gx", "agent-holder"},
		Claude:       "/bin/fake-claude",
		Codex:        "/bin/fake-codex",
		Procs:        fakeProcs{},
		PollInterval: time.Millisecond,
		StartTimeout: 2 * time.Millisecond,
		PromptGrace:  3 * time.Millisecond,
		StopGrace:    4 * time.Millisecond,
	}
	_, runnerFor := New(agentrunner.ChoicePTY, testEnv(t), t.TempDir(), 0, Options{}, override)
	p := runnerFor("pty", "proj").(*nativerunner.Pty)
	if !reflect.DeepEqual(p.Holder, override.Holder) || p.Claude != override.Claude || p.Codex != override.Codex || p.Procs != override.Procs {
		t.Errorf("holder/claude/codex/procs = %v %q %q %v, want the override's", p.Holder, p.Claude, p.Codex, p.Procs)
	}
	if p.PollInterval != time.Millisecond || p.StartTimeout != 2*time.Millisecond ||
		p.PromptGrace != 3*time.Millisecond || p.StopGrace != 4*time.Millisecond {
		t.Errorf("timings = %v %v %v %v, want 1ms 2ms 3ms 4ms", p.PollInterval, p.StartTimeout, p.PromptGrace, p.StopGrace)
	}
}

type wrappedPty struct{ *nativerunner.Pty }

func TestNew_PtyOverrideWrapRunsOncePerBuiltPty(t *testing.T) {
	var wraps []*nativerunner.Pty
	override := &PtyOverride{Wrap: func(p *nativerunner.Pty) agentrunner.Runner {
		wraps = append(wraps, p)
		return &wrappedPty{p}
	}}
	r, runnerFor := New(agentrunner.ChoicePTY, testEnv(t), t.TempDir(), 0, Options{}, override)

	if _, ok := r.(*wrappedPty); !ok || runnerFor("pty", FallbackProject) != r {
		t.Errorf("default runner = %T, want the one wrapper of the fallback project", r)
	}
	a := runnerFor("pty", "a")
	if _, ok := a.(*wrappedPty); !ok || runnerFor("pty", "a") != a {
		t.Errorf("runnerFor(pty, a) = %T, want one kept wrapper", a)
	}
	if _, ok := runnerFor("headless", "a").(*nativerunner.Headless); !ok {
		t.Error("only a Pty is wrapped")
	}
	if len(wraps) != 2 {
		t.Errorf("Wrap ran %d times, want 2: once per built Pty", len(wraps))
	}
}

func TestNew_NoPtyOverrideLeavesThePtyFieldsEmpty(t *testing.T) {
	_, runnerFor := New(agentrunner.ChoicePTY, testEnv(t), t.TempDir(), 0, Options{}, nil)
	p := runnerFor("pty", "proj").(*nativerunner.Pty)
	if p.Holder != nil || p.Claude != "" || p.Codex != "" || p.Procs != nil ||
		p.PollInterval != 0 || p.StartTimeout != 0 || p.PromptGrace != 0 || p.StopGrace != 0 {
		t.Errorf("pty = %+v, want holder, agent, procs and timings unset", p)
	}
}
