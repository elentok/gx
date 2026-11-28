package supervise

import (
	"fmt"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
)

// ContextCapMargin is how far below the smart zone a capped session is
// interrupted, leaving room for it to write its results or commit and fork.
const ContextCapMargin = 20_000

// ContextCapState is the iteration-wide "cap already fired" state, shared by
// every wait of one iteration so a later wait (the corrective retry) does not
// stop the session a second time.
type ContextCapState struct {
	Fired bool
}

// ContextCap interrupts a verify or implement session once, when its context
// occupancy first passes the smart zone minus ContextCapMargin. It sends a
// wrap-up prompt and never compacts.
type ContextCap struct {
	limit int
	event events.Type
	name  string
	// prompt has one %d verb, for the limit.
	prompt string
	state  *ContextCapState
}

// NewContextCap returns nil when p's pane gets no cap: a pane the launch did not
// opt in by giving it a state (only the main iteration launch does; the
// conflict-resolution pane shares the ticket's params but is not that session),
// a ticket that is neither verify nor implement, or a smart zone of
// ContextCapMargin or less.
func NewContextCap(p LaunchParams, smartZone int) *ContextCap {
	if p.ContextCap == nil || smartZone <= ContextCapMargin {
		return nil
	}
	c := &ContextCap{limit: smartZone - ContextCapMargin, state: p.ContextCap}
	switch {
	case p.TicketData.IsVerify():
		c.event, c.name = events.VerifyCapStopped, "verify cap"
		c.prompt = "I stopped you because you exceeded %d tokens in the context window, the verify token cap. " +
			"Follow the cap-stop step in the `" + agent.VerifySkill + "` skill for your role (part, collect or lone) and finish up now."
	case IsImplementTicket(p):
		c.event, c.name = events.ForkGuardFired, "fork guard"
		c.prompt = "I stopped you because you passed %d tokens in the context window. Do not compact. " +
			"Commit what passes and fork the rest into child tickets, as in \"Forking when the ticket outgrows budget\" " +
			"in the `gx-implement` skill, then finish."
	default:
		return nil
	}
	return c
}

// Tick, the first time the occupancy of the session sessionID passes the cap,
// interrupts the pane and sends the wrap-up prompt. stopped reports whether it
// did, so the caller can reset its elapsed-poll-time counter. A nil receiver
// never stops anything.
func (c *ContextCap) Tick(d deps.Deps, p LaunchParams, sessionID string) (stopped bool, err error) {
	if c == nil || c.state.Fired {
		return false, nil
	}
	occupancy, _, decidable, occErr := smartZoneOccupancy(d, p.Agent, p.SessionCwd, sessionID)
	if occErr != nil || !decidable || occupancy <= c.limit {
		return false, nil
	}
	if retry, err := interruptOrRetry(d, p, c.name); retry || err != nil {
		return false, err
	}
	// Set before the prompt is sent on purpose: a failed send is logged, not retried.
	c.state.Fired = true

	reason := fmt.Sprintf("context occupancy %d exceeds the %s %d", occupancy, c.name, c.limit)
	if err := p.LogAgentEvent(string(c.event), sessionID, reason); err != nil {
		return true, err
	}
	if c.event == events.VerifyCapStopped {
		p.EventSink().VerifyCapStopped(p.Ticket)
	}

	if err := d.Runner.Prompt(p.SessionOrDefault(), fmt.Sprintf(c.prompt, c.limit)); err != nil {
		if lerr := p.LogAgentEvent(string(c.event), sessionID, fmt.Sprintf("sending the %s prompt to %s: %v", c.name, p.Label, err)); lerr != nil {
			return true, lerr
		}
	}
	return true, nil
}
