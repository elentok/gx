package nativerunner_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/testutil/agentfake"
)

// An interrupt that outlives its idle wait says the key went out, and the clear
// it still owes goes out once, after idle and ahead of the next prompt.
func TestPty_InterruptNotIdleInTimeOwesOneClear(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop(s)
	received := func() string {
		data, err := os.ReadFile(agentfake.TUIInputPath(ptyHome(p), s.SessionID))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if err := p.Prompt(s, "do it"); err != nil {
		t.Fatal(err)
	}
	// A stalled agent ignores the key and starts no later turn, so short waits
	// cost no false nudge.
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionStall})
	p.PromptGrace = 300 * time.Millisecond
	p.N = 300 * time.Millisecond
	before := received()

	if err := p.Interrupt(s); !errors.Is(err, agentrunner.ErrInterruptSent) || !errors.Is(err, agentrunner.ErrNotReady) {
		t.Fatalf("Interrupt = %v; want ErrInterruptSent wrapping ErrNotReady", err)
	}
	if err := p.Prompt(s, "while busy"); !errors.Is(err, agentrunner.ErrNotReady) {
		t.Fatalf("Prompt while busy = %v; want ErrNotReady", err)
	}
	if got := strings.TrimPrefix(received(), before); got != "\x03" {
		t.Fatalf("busy agent received %q, want only the interrupt's Ctrl+C", got)
	}

	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionFinish})
	if _, err := p.Wait(s, []agentrunner.State{agentrunner.StateIdle}, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	// The stalled agent takes neither prompt, so only the keys matter here. A
	// slash command is never retyped, which keeps both short.
	for range 2 {
		_ = p.Prompt(s, "/cost")
	}
	got := strings.TrimPrefix(received(), before)
	if !strings.HasPrefix(got, "\x03\x03/cost") || strings.Count(got, "\x03") != 2 {
		t.Fatalf("agent received %q, want one clear after idle and before the prompt", got)
	}
}
