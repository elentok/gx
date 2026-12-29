// Package ptyinterrupt tests how the pty runner interrupts claude. It lives apart
// from nativerunner so neither package's tests outgrow the size guard; the helpers
// below are the few it shares in spirit with that package.
package ptyinterrupt

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/tuiclaude"
)

// The test binary doubles as the pty's holder and as the TUI claude fake.
func TestMain(m *testing.M) {
	agentfake.RegisterHarness()
	// The TUI fake runs the pty's statusline command, which names this binary;
	// without this it would run the whole suite until the fake's timeout.
	if len(os.Args) > 2 && os.Args[1] == "claude" && os.Args[2] == "statusline" {
		return
	}
	if holder.ServeTestBinary() {
		return
	}
	// After the holder check: the holder's env carries the fake's marker.
	if os.Getenv(agentfake.TUIEnv) == "1" {
		tuiclaude.TUIClaude()
	}
	os.Exit(m.Run())
}

// newPty returns a pty runner whose holder is this test binary and whose claude
// is the TUI fake on the plain "> " screen, with claude's home in a temp dir.
func newPty(t *testing.T) *nativerunner.Pty {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := testutil.ShortDir(t)
	t.Cleanup(func() { killAgents(root) })
	return &nativerunner.Pty{
		Root:         root,
		Holder:       []string{exe},
		Claude:       exe,
		PollInterval: 10 * time.Millisecond,
		StartTimeout: 10 * time.Second,
		// Long: a delivered prompt never waits for it.
		PromptGrace: 10 * time.Second,
		N:           300 * time.Millisecond,
		Env: []string{
			"HOME=" + t.TempDir(), "CLAUDE_CONFIG_DIR=", holder.HolderOwnerEnv + "=" + strconv.Itoa(os.Getpid()),
			holder.HolderEnv + "=1", agentfake.TUIEnv + "=1", agentfake.TUIPlainScreenEnv + "=1",
		},
	}
}

func killAgents(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(root, e.Name(), nativerunner.MetaFile))
		if err != nil {
			continue
		}
		var meta nativerunner.Meta
		if json.Unmarshal(data, &meta) != nil {
			continue
		}
		for _, pid := range []int{meta.PID, meta.HolderPID} {
			if pid > 0 {
				_ = syscall.Kill(-pid, syscall.SIGKILL)
			}
		}
	}
}

func startClaudePty(t *testing.T, p *nativerunner.Pty) agentrunner.Session {
	t.Helper()
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Stop(s) })
	return s
}

func ptyHome(p *nativerunner.Pty) string {
	for _, kv := range p.Env {
		if v, ok := strings.CutPrefix(kv, "HOME="); ok {
			return v
		}
	}
	return ""
}

// ptyControl sends c to the TUI fake behind s.
func ptyControl(t *testing.T, p *nativerunner.Pty, s agentrunner.Session, c agentfake.Control) {
	t.Helper()
	if err := agentfake.SendTUIControl(ptyHome(p), s.SessionID, c); err != nil {
		t.Fatalf("control %s: %v", c.Action, err)
	}
}

func fakeKeysTyped(t *testing.T, p *nativerunner.Pty, s agentrunner.Session) string {
	t.Helper()
	in, err := os.ReadFile(agentfake.TUIInputPath(ptyHome(p), s.SessionID))
	if err != nil {
		t.Fatal(err)
	}
	return string(in)
}
