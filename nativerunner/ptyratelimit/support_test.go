// Package ptyratelimit tests how the pty runner handles claude's usage limit
// menu. It lives apart from nativerunner so neither package's tests outgrow the
// size guard; the helpers below are the few it shares in spirit with that package.
package ptyratelimit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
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
	p := ptyOn(root, exe)
	p.Env = ptyTestEnv(t.TempDir(), holder.HolderEnv+"=1", agentfake.TUIEnv+"=1", agentfake.TUIPlainScreenEnv+"=1")
	return p
}

// ptyTestEnv is the env a test pty gives its holder: claude's home and no
// config dir, plus the marker entries.
func ptyTestEnv(home string, markers ...string) []string {
	env := []string{"HOME=" + home, "CLAUDE_CONFIG_DIR=", holder.HolderOwnerEnv + "=" + strconv.Itoa(os.Getpid())}
	return append(env, markers...)
}

func ptyOn(root, exe string) *nativerunner.Pty {
	return &nativerunner.Pty{
		Root:         root,
		Holder:       []string{exe},
		Claude:       exe,
		PollInterval: 10 * time.Millisecond,
		StartTimeout: 10 * time.Second,
		// Long: a delivered prompt never waits for it.
		PromptGrace: 10 * time.Second,
		N:           300 * time.Millisecond,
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

func startClaudePty(t *testing.T) (*nativerunner.Pty, agentrunner.Session) {
	t.Helper()
	p := newPty(t)
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Stop(s) })
	return p, s
}

// ptyControl sends c to the TUI fake behind s.
func ptyControl(t *testing.T, p *nativerunner.Pty, s agentrunner.Session, c agentfake.Control) {
	t.Helper()
	home := ""
	for _, kv := range p.Env {
		if v, ok := strings.CutPrefix(kv, "HOME="); ok {
			home = v
		}
	}
	if err := agentfake.SendTUIControl(home, s.SessionID, c); err != nil {
		t.Fatalf("control %s: %v", c.Action, err)
	}
}

func screenRows(t *testing.T, p *nativerunner.Pty, s agentrunner.Session) []string {
	t.Helper()
	c, err := holder.DialHolder(filepath.Join(p.Root, s.Label))
	if err != nil {
		t.Fatal(err)
	}
	rows, _, err := c.Screen(0)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func screenHas(t *testing.T, p *nativerunner.Pty, s agentrunner.Session, row string) bool {
	t.Helper()
	return slices.ContainsFunc(screenRows(t, p, s), func(r string) bool { return strings.Contains(r, strings.TrimSpace(row)) })
}

// ptyLastPrompt reads the prompt off the TUI fake's working screen.
func ptyLastPrompt(t *testing.T, p *nativerunner.Pty, s agentrunner.Session) string {
	t.Helper()
	for _, row := range screenRows(t, p, s) {
		if prompt, ok := strings.CutPrefix(row, "> "); ok {
			return strings.TrimSpace(prompt)
		}
	}
	return ""
}

func waitRateLimit(t *testing.T, p *nativerunner.Pty, s agentrunner.Session, limited bool) {
	t.Helper()
	if !testutil.Poll(10*time.Second, 50*time.Millisecond, func() bool {
		_, got, err := p.RateLimit(s)
		if err != nil {
			t.Fatal(err)
		}
		return got == limited
	}) {
		t.Fatalf("RateLimit limited = %v; want %v", !limited, limited)
	}
}
