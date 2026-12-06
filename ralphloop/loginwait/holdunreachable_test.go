package loginwait

import (
	"fmt"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/testutil/runnerfake"
)

// promptThenUnreachable delivers the prompt but reports the holder as gone, as
// a send that dies after the agent took its text.
type promptThenUnreachable struct {
	*runnerfake.Runner
}

func (p promptThenUnreachable) Prompt(s agentrunner.Session, text string) error {
	if err := p.Runner.Prompt(s, text); err != nil || text != "continue" {
		return err
	}
	return fmt.Errorf("prompt: %w", holder.ErrHolderUnreachable)
}

func TestClaudeLoginHoldDoesNotResendAContinueTheTurnStartedFor(t *testing.T) {
	t.Parallel()
	r := newHeldRig(t, "")
	r.d.Runner = promptThenUnreachable{r.runner}
	r.start()
	r.waitHeld(t)
	r.login.set(claudeauth.Snapshot{Releases: 1})
	r.waitContinued(t)
	if h := receive(t, r.holds, "end of the hold"); h != nil {
		t.Fatalf("hold = %+v, want it ended", h)
	}
	if err := receive(t, r.result, "end of the wait"); err != nil {
		t.Fatalf("WaitIterationFinished: %v", err)
	}
	// The one continue is the hold's; the rest are stall nudges after it.
	if got := r.runner.Prompts("iter-01"); len(got) < 1 || got[0] != "continue" {
		t.Errorf("prompts = %q, want the hold's continue first", got)
	}
}
