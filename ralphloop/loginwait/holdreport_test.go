package loginwait

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/supervise"
)

// report writes an agent report into the ticket the held agent works on.
func (r *heldRig) report1(t *testing.T, ticketPath, status string) {
	t.Helper()
	raw, err := os.ReadFile(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Replace(string(raw), "type: implement\n", "type: implement\niteration_status: "+status+"\n", 1)
	if err := os.WriteFile(ticketPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeLoginHoldEndsOnAReportSentDuringTheWait(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"finished", "asking", "blocked"} {
		t.Run(status, func(t *testing.T) {
			t.Parallel()
			r := newHeldRig(t, "")
			r.start()
			r.waitHeld(t)
			r.report1(t, r.one.Ticket.Path, status)

			if h := receive(t, r.holds, "end of the hold"); h != nil {
				t.Fatalf("hold = %+v, want it ended", h)
			}
			if err := receive(t, r.result, "end of the wait"); err != nil {
				t.Fatalf("WaitIterationFinished: %v", err)
			}
			r.assertPrompts(t)
			log, _, err := runlog.ReadEvents(r.dir, "epic")
			if err != nil {
				t.Fatal(err)
			}
			var types []string
			for _, e := range log {
				if e.Type == "login-held" || e.Type == "resumed" {
					types = append(types, e.Type)
				}
			}
			if want := []string{"login-held", "resumed"}; !slices.Equal(types, want) {
				t.Errorf("run log = %q, want %q", types, want)
			}
		})
	}
}

// A report beats spent tries: no LoginRetriesError and no further "continue".
func TestClaudeLoginHoldReportAfterSpentTriesEndsWithoutRetriesError(t *testing.T) {
	t.Parallel()
	r := newRetryRig(t, claudeauth.Snapshot{State: claudeauth.StateLoggedOut, Blocking: true})
	ticket := r.one.Ticket.Path
	r.p.ReportPath = ticket
	r.start()
	r.waitHeld(t)
	r.release(t)
	r.succeed(t)
	first := r.delay(t, 60e9)
	r.nextTurnFails()
	close(first.due)
	r.waitContinued(t)
	r.waitHeld(t)
	r.failedTry(t, 120e9)
	r.failedTry(t, 240e9)

	r.report1(t, ticket, "finished")
	r.succeed(t)
	if err := receive(t, r.result, "end of the hold"); err != nil {
		t.Fatalf("err = %v, want none", err)
	}
	r.assertPrompts(t, continues(4)...)
}

// The report is sent mid-turn: a live agent is held until its turn settles.
func TestClaudeLoginHoldReportOfALiveAgentKeepsTheCallerWaiting(t *testing.T) {
	t.Parallel()
	r := newRetryRig(t, claudeauth.Snapshot{State: claudeauth.StateLoggedOut, Blocking: true})
	r.p.ReportPath = r.one.Ticket.Path
	r.runner.PromptState = agentrunner.StateWorking
	var heldResults []bool
	r.run = func() error {
		sessionID := "sess-1"
		held, err := supervise.HoldClaudeLogin(r.d, r.p, &sessionID, nil)
		heldResults = append(heldResults, held)
		return err
	}
	r.start()
	r.waitHeld(t)
	r.report1(t, r.one.Ticket.Path, "finished")
	if err := receive(t, r.result, "end of the hold"); err != nil {
		t.Fatalf("err = %v, want none", err)
	}
	if !slices.Equal(heldResults, []bool{true}) {
		t.Errorf("held = %v, want true for a live agent", heldResults)
	}
	r.assertPrompts(t)
}
