package servertest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/runnerbuild"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/tickets/schema"
)

// The PTY runner's timings in a harness, short so a test waits milliseconds.
const (
	ptyPollInterval = 20 * time.Millisecond
	ptyStartTimeout = 10 * time.Second
	ptyPromptGrace  = 5 * time.Second
	ptyStopGrace    = 2 * time.Second
)

// launchGraceEnv carries WithLaunchGrace to buildPty through the server env.
const launchGraceEnv = "GX_SERVERTEST_LAUNCH_GRACE"

// WithLaunchGrace shortens how long the PTY runner resends a launch prompt the
// transcript does not show, for a test whose fake never takes it.
func WithLaunchGrace(d time.Duration) func(*server.Config) {
	return WithEnv(launchGraceEnv + "=" + d.String())
}

// launchCaps is the launch proof's caps for env: a set WithLaunchGrace shortens
// the grace and the resend interval with it.
func launchCaps(env []string) deliver.LaunchTimings {
	for _, kv := range slices.Backward(env) {
		if v, ok := strings.CutPrefix(kv, launchGraceEnv+"="); ok {
			d, err := time.ParseDuration(v)
			if err != nil {
				return deliver.LaunchTimings{}
			}
			return deliver.LaunchTimings{Grace: d, Window: d, RetypeEvery: d / 4}
		}
	}
	return deliver.LaunchTimings{}
}

// ptyRunner is a nativerunner.Pty whose prompts run the harness's OnTurn hook.
// It embeds the Pty so its optional interfaces (Reattach, Nudger) still promote.
type ptyRunner struct {
	*nativerunner.Pty
	h *ptyHooks

	mu     sync.Mutex
	agents map[string]agentInfo // label -> how the agent started
}

type agentInfo struct{ cwd, kind string }

func (r *ptyRunner) agent(label string) agentInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.agents[label]
}

func (r *ptyRunner) Start(opts agentrunner.StartOptions) (agentrunner.Session, error) {
	if failed := r.h.failStart.Swap(nil); failed != nil {
		return agentrunner.Session{}, *failed
	}
	s, err := r.Pty.Start(opts)
	if err == nil {
		r.mu.Lock()
		r.agents[s.Label] = agentInfo{cwd: opts.Cwd, kind: string(opts.Kind)}
		r.mu.Unlock()
		r.h.recordStart(AgentStart{Label: s.Label, Cwd: opts.Cwd, Kind: string(opts.Kind)})
	}
	return s, err
}

// Stop counts the stop, then waits out a BlockStops gate before stopping.
func (r *ptyRunner) Stop(s agentrunner.Session) error {
	r.h.stops.Add(1)
	if gate := r.h.stopGate.Load(); gate != nil {
		<-*gate
	}
	return r.Pty.Stop(s)
}

func (r *ptyRunner) Prompt(s agentrunner.Session, text string) error {
	if err := r.h.takeFailedPrompt(); err != nil {
		return err
	}
	return r.PromptNudged(s, text, nil)
}

// PromptNudged runs the turn hook, then arms the TUI fake's next turn to start
// and end at once, which the typed prompt then runs. A turn control keeps the
// turn open instead, and its follow-up goes in once the prompt is.
func (r *ptyRunner) PromptNudged(s agentrunner.Session, text string, onNudge func(string)) error {
	return r.promptWith(s, text, onNudge, r.Pty.PromptNudged)
}

// PromptLaunch is PromptNudged for a launch prompt. With no OnTurn hook, a
// Claude launch prompt still arms a fast turn, so the launch sees a real turn
// instead of the pid watcher's startup count. A hook (Turn.Stall) or the fake's
// hang env keeps a test's stall.
func (r *ptyRunner) PromptLaunch(ctx context.Context, s agentrunner.Session, text string, onNudge func(string)) error {
	if r.h.turn.Load() == nil && r.agent(s.Label).kind == "claude" {
		if err := agentfake.SendTUIControl(r.h.getenv("HOME"), s.SessionID, agentfake.Control{Action: agentfake.ActionFast}); err != nil {
			return err
		}
	}
	return r.promptWith(s, text, onNudge, func(s agentrunner.Session, text string, onNudge func(string)) error {
		return r.Pty.PromptLaunch(ctx, s, text, onNudge)
	})
}

// promptWith runs the harness's turn hook, if any, then sends the prompt.
func (r *ptyRunner) promptWith(s agentrunner.Session, text string, onNudge func(string), send func(agentrunner.Session, string, func(string)) error) (err error) {
	home := r.h.getenv("HOME")
	if turn := r.h.turn.Load(); turn != nil {
		t := newTurn(r.h, text, r.agent(s.Label).cwd, s.SessionID)
		t.status = func() (agentrunner.Status, error) { return r.Status(s) }
		(*turn)(t)
		if held := t.control.held; held != nil {
			// A send can return before the fake has read the Enter, and a finish
			// that beats it leaves a turn nothing ends.
			claude := r.agent(s.Label).kind == "claude"
			defer func() {
				failed := err
				if failed == nil && claude {
					failed = waitTUIBusy(r.h, s.SessionID)
				}
				held.settle(failed)
			}()
		}
		arm := agentfake.ActionFast
		if t.control.busy {
			arm = agentfake.ActionBusy
		}
		// Only the Claude fake reads this channel. A Codex turn stays open until
		// the test finishes it; a control that needs a busy turn fails here, loudly.
		if r.agent(s.Label).kind == "claude" || t.control.busy {
			if err := agentfake.SendTUIControl(home, s.SessionID, agentfake.Control{Action: arm}); err != nil {
				return err
			}
		}
		if after := t.control.after; after != nil {
			defer func() {
				if err == nil {
					err = agentfake.SendTUIControl(home, s.SessionID, *after)
				}
			}()
		}
	}
	return send(s, text, onNudge)
}

// buildPty builds the harness's runners the way production does, over the
// test binary as holder and as the TUI fake. serve calls it on every start, so
// a Restart gets fresh runners that reattach to the live holders.
func (h *Harness) buildPty() {
	requireSessionProcesses()
	exe := os.Args[0]
	// The fake gives the launch record by default; a test's own env in cfg.Env
	// still wins.
	env := append(h.cfg.Env[:len(h.cfg.Env):len(h.cfg.Env)], agentfake.TUIEnv+"=1")
	h.cfg.Runner, h.cfg.RunnerFor = runnerbuild.New("pty", env, h.StateDir, h.cfg.RunnerWait, runnerbuild.Options{}, &runnerbuild.PtyOverride{
		Holder:        []string{exe, holderArg},
		Claude:        exe,
		Procs:         NewProcessTable(),
		PollInterval:  ptyPollInterval,
		StartTimeout:  ptyStartTimeout,
		PromptGrace:   ptyPromptGrace,
		StopGrace:     ptyStopGrace,
		LaunchTimings: launchCaps(env),
		Wrap: func(p *nativerunner.Pty) agentrunner.Runner {
			return &ptyRunner{Pty: p, h: h.pty, agents: map[string]agentInfo{}}
		},
	})
}

// KillAgents ends every live agent of tg's epic without counting a Stop, so
// the runner no longer finds them. PTY only, like the hooks in turn.go.
func (h *Harness) KillAgents(t *testing.T, tg Target) {
	t.Helper()
	if !h.ptyOnly("KillAgents") {
		return
	}
	p := h.cfg.RunnerFor("pty", tg.Project).(*ptyRunner).Pty
	live, err := p.List(tg.Epic)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range live {
		if err := p.Stop(s); err != nil {
			t.Fatal(err)
		}
	}
}

// LiveAgents is the number of live agents of tg's epic. PTY only.
func (h *Harness) LiveAgents(t *testing.T, tg Target) int {
	t.Helper()
	if !h.ptyOnly("LiveAgents") {
		return 0
	}
	live, err := h.cfg.RunnerFor("pty", tg.Project).(*ptyRunner).Pty.List(tg.Epic)
	if err != nil {
		t.Fatal(err)
	}
	return len(live)
}

// WaitDoneAndStopped waits until the ticket at ticketPath is done and no agent
// of tg's epic is live. PTY only.
func (h *Harness) WaitDoneAndStopped(t *testing.T, tg Target, ticketPath string) {
	t.Helper()
	if !h.ptyOnly("WaitDoneAndStopped") {
		return
	}
	p := h.cfg.RunnerFor("pty", tg.Project).(*ptyRunner).Pty
	WaitState(t, 20*time.Second, "a done ticket with no live agent", func() (bool, string) {
		tk, err := schema.ParseTicket(ticketPath)
		live, lerr := p.List(tg.Epic)
		return err == nil && lerr == nil && tk.Status == schema.StatusDone && len(live) == 0,
			fmt.Sprintf("status %q (err %v), live agents %+v (err %v)\nserver log:\n%s", tk.Status, err, live, lerr, h.LogTail(20))
	})
}

// stopAgents stops every holder under the state dir's agents roots.
func (h *Harness) stopAgents() {
	roots, _ := os.ReadDir(filepath.Join(h.StateDir, "agents"))
	for _, e := range roots {
		stopSessionHolders(filepath.Join(h.StateDir, "agents", e.Name()))
	}
}
