package ptyratelimit

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

var rateLimitMenuRows = []string{
	"❯ /rate-limit-options",
	"",
	"──────────────────────────────────────────────",
	"  What do you want to do?",
	"",
	"  ❯ 1. Stop and wait for limit to reset",
	"    2. Wait here, then continue automatically at Dec 5 at 2pm",
	"    3. Switch to usage credits",
	"    4. Upgrade your plan",
	"",
	"  Enter to confirm · Esc to cancel",
}

// openDialog shows rows as claude's `dialog open` and returns once the screen
// has them, which may trail the pid file.
func openDialog(t *testing.T, p *nativerunner.Pty, s agentrunner.Session, rows []string) {
	t.Helper()
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionBlock, WaitingFor: "dialog open", Dialog: rows})
	if _, err := p.Wait(s, []agentrunner.State{agentrunner.StateBlocked}, 10*time.Second); err != nil {
		t.Fatal(err)
	}
	last := rows[len(rows)-1]
	if !testutil.Poll(10*time.Second, 20*time.Millisecond, func() bool { return screenHas(t, p, s, last) }) {
		t.Fatalf("screen never showed %q", last)
	}
}

func TestPty_RateLimitMenuWithoutTranscriptLineIsLimited(t *testing.T) {
	t.Parallel()
	p, s := startClaudePty(t)
	openDialog(t, p, s, rateLimitMenuRows)
	waitRateLimit(t, p, s, true)
}

func TestPty_PromptClosesTheRateLimitMenu(t *testing.T) {
	t.Parallel()
	p, s := startClaudePty(t)
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionAPIError, Error: "rate_limit", Message: "You've hit your limit · resets 3pm", Stamp: time.Now().Add(72 * time.Hour)})
	waitRateLimit(t, p, s, true)
	openDialog(t, p, s, rateLimitMenuRows)
	waitRateLimit(t, p, s, true)

	if err := p.Prompt(s, "continue"); err != nil {
		t.Fatalf("Prompt with the usage limit menu open: %v", err)
	}
	if got := ptyLastPrompt(t, p, s); got != "continue" {
		t.Errorf("delivered prompt = %q, want %q", got, "continue")
	}
}

func TestPty_PromptClosesTheRateLimitMenuWithBackgroundUpdateLine(t *testing.T) {
	t.Parallel()
	p, s := startClaudePty(t)
	openDialog(t, p, s, append(slices.Clone(rateLimitMenuRows), "  4 background updates waiting while this panel is open"))

	if err := p.Prompt(s, "continue"); err != nil {
		t.Fatalf("Prompt with the usage limit menu open: %v", err)
	}
	if got := ptyLastPrompt(t, p, s); got != "continue" {
		t.Errorf("delivered prompt = %q, want %q", got, "continue")
	}
}

func TestPty_PromptSendsNoKeyToAnotherDialog(t *testing.T) {
	t.Parallel()
	p, s := startClaudePty(t)
	rows := []string{"  What do you want to do?", "  ❯ 1. Something else", "  Esc to cancel"}
	openDialog(t, p, s, rows)

	if err := p.Prompt(s, "continue"); !errors.Is(err, agentrunner.ErrNotReady) {
		t.Fatalf("Prompt = %v, want ErrNotReady", err)
	}
	// An Esc would reach the fake after Prompt returned: give it time to show.
	if testutil.Poll(500*time.Millisecond, 20*time.Millisecond, func() bool { return !screenHas(t, p, s, rows[1]) }) {
		t.Error("the dialog closed: gx sent it a key")
	}
}
