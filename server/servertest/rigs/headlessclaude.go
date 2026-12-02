package rigs

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
)

// HeadlessTurnFunc is a headless agent's turn: the Control it returns ends it.
type HeadlessTurnFunc func(p *servertest.Turn, sessionID string) agentfake.Control

// HeadlessClaude is the real headless runner with this test binary as claude, so
// the package's TestMain must call agentfake.Claude when ClaudeEnv is set.
type HeadlessClaude struct {
	// Headless is replaced by Restart.
	*nativerunner.Headless

	t     testing.TB
	root  string
	exe   string
	env   []string
	turns HeadlessTurnFunc

	mu   sync.Mutex
	cwds map[string]string // by label
}

// NewHeadlessClaude runs turn for every prompt claude started a turn on. env
// reaches the agents, which get no server.Config.Env.
func NewHeadlessClaude(t testing.TB, env []string, turn HeadlessTurnFunc) *HeadlessClaude {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h := &HeadlessClaude{
		t: t, root: t.TempDir(), exe: exe, turns: turn, cwds: map[string]string{},
		env: append(slices.Clone(env), agentfake.ClaudeEnv+"=1"),
	}
	h.Headless = h.newRunner()
	return h
}

func (h *HeadlessClaude) newRunner() *nativerunner.Headless {
	return &nativerunner.Headless{
		Root: h.root, Claude: h.exe, N: 300 * time.Millisecond,
		PollInterval: 20 * time.Millisecond, StopGrace: 2 * time.Second, InterruptGrace: 2 * time.Second,
	}
}

// Restart restarts server with a runner that holds no session, so it reads each
// agent's output again, as a new server process does.
func (h *HeadlessClaude) Restart(t *testing.T, server *servertest.Harness) {
	t.Helper()
	server.RestartAfter(t, func() { h.Headless = h.newRunner() })
}

func (h *HeadlessClaude) Start(opts agentrunner.StartOptions) (agentrunner.Session, error) {
	opts.Env = append(slices.Clone(opts.Env), h.env...)
	h.mu.Lock()
	h.cwds[opts.Label] = opts.Cwd
	h.mu.Unlock()
	return h.Headless.Start(opts)
}

func (h *HeadlessClaude) Prompt(s agentrunner.Session, text string) error {
	if err := h.Headless.Prompt(s, text); err != nil {
		return err
	}
	return h.takeTurn(s, text)
}

func (h *HeadlessClaude) PromptLaunch(ctx context.Context, s agentrunner.Session, text string, onNudge func(string)) error {
	if err := h.Headless.PromptLaunch(ctx, s, text, onNudge); err != nil {
		return err
	}
	return h.takeTurn(s, text)
}

func (h *HeadlessClaude) takeTurn(s agentrunner.Session, text string) error {
	h.mu.Lock()
	cwd := h.cwds[s.Label]
	h.mu.Unlock()
	// The ticket a skill prompt names is its first argument.
	_, rest, _ := strings.Cut(text, " ")
	addr, _, _ := strings.Cut(rest, "\n")
	control := h.turns(&servertest.Turn{Address: addr, Cwd: cwd, Text: text}, s.SessionID)
	err := agentfake.SendControl(filepath.Join(h.root, s.Label, nativerunner.StdinFile), control)
	if err != nil {
		h.t.Errorf("rigs: end the turn of %s: %v", s.Label, err)
	}
	return err
}
