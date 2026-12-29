package ptyinterrupt

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/testutil/agentfake"
)

// A Ctrl+C that stopped background agents makes the next one quit claude, so no
// second one goes out while the warning shows; the clear follows it.
func TestPty_InterruptHoldsCtrlCWhileTheExitWarningShows(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	s := startClaudePty(t, p)
	received := func() string { return fakeKeysTyped(t, p, s) }
	if err := p.Prompt(s, "do it"); err != nil {
		t.Fatal(err)
	}
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionBackgroundAgent})
	before := received()
	// Shorter than the fake's warning window, so the warning still shows when the
	// screen is checked.
	p.N = 300 * time.Millisecond
	p.DoublePressWindow = time.Millisecond

	if err := p.Interrupt(s); !errors.Is(err, agentrunner.ErrInterruptSent) {
		t.Fatalf("Interrupt = %v; want ErrInterruptSent", err)
	}
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionToolUse})
	if _, err := p.Wait(s, []agentrunner.State{agentrunner.StateWorking}, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := p.Interrupt(s); !errors.Is(err, agentrunner.ErrNotReady) || errors.Is(err, agentrunner.ErrInterruptSent) {
		t.Fatalf("Interrupt under the warning = %v; want ErrNotReady with no key sent", err)
	}
	if got := strings.TrimPrefix(received(), before); got != "\x03" {
		t.Fatalf("agent received %q, want only the first interrupt's Ctrl+C", got)
	}

	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionFinish})
	if _, err := p.Wait(s, []agentrunner.State{agentrunner.StateIdle}, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	// Long enough for the prompt to outwait the warning.
	p.N = 10 * time.Second
	if err := p.Prompt(s, "again"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimPrefix(received(), before); got != "\x03\x03again\r" {
		t.Fatalf("agent received %q, want one clear after the warning and before the prompt", got)
	}
}

// claude may read as idle before it paints the warning, so the clear waits out
// the double-press window before it trusts the screen.
func TestPty_InterruptWaitsForALatePaintedExitWarning(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	s := startClaudePty(t, p)
	received := func() string { return fakeKeysTyped(t, p, s) }
	if err := p.Prompt(s, "do it"); err != nil {
		t.Fatal(err)
	}
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionBackgroundAgent, WarnAfter: 500 * time.Millisecond})
	before := received()

	start := time.Now()
	if err := p.Interrupt(s); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took < 2*time.Second {
		t.Errorf("Interrupt returned after %s, want the double-press window first", took)
	}
	// A new turn starts only in a session that still runs.
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionToolUse})
	if _, err := p.Wait(s, []agentrunner.State{agentrunner.StateWorking}, 5*time.Second); err != nil {
		t.Fatalf("the session did not stay up: %v", err)
	}
	if got := strings.TrimPrefix(received(), before); got != "\x03\x03" {
		t.Errorf("agent received %q, want the interrupt and one clear", got)
	}
}

// An interrupt that outlives its idle wait says the key went out, and the clear
// it still owes goes out once, after idle and ahead of the next prompt.
func TestPty_InterruptNotIdleInTimeOwesOneClear(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	s := startClaudePty(t, p)
	received := func() string { return fakeKeysTyped(t, p, s) }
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
