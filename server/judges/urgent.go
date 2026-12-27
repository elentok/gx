package judges

import (
	"errors"
	"strings"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// UrgentChange asks to change the urgent mark of one follow-up. An agent that
// removes a mark acts as the Person, so the removal sticks.
type UrgentChange struct {
	Address string
	By      schema.UrgentSetter
	Urgent  bool
	// Reason is required for an agent's mark and ignored otherwise.
	Reason string
}

// UrgentRefusal is why a change was refused, empty when it was not. It is also
// the reason string of the web route.
type UrgentRefusal string

const (
	UrgentRefusedInvalidAddress UrgentRefusal = wire.ReasonInvalidAddress
	UrgentRefusedUnknownTicket  UrgentRefusal = wire.ReasonUnknownTicket
	UrgentRefusedNotFollowUp    UrgentRefusal = "not-follow-up"
	UrgentRefusedClosed         UrgentRefusal = "closed"
	UrgentRefusedJudging        UrgentRefusal = "judging"
	UrgentRefusedNoReason       UrgentRefusal = "reason-required"
	UrgentRefusedTurnedOff      UrgentRefusal = "turned-off-by-person"
)

// UrgentOutcome is a changed, unchanged or refused UrgentChange.
type UrgentOutcome struct {
	Changed bool
	// Kept says why an unrefused change left the mark as it is.
	Kept    string
	Refused UrgentRefusal
	Message string
}

func refuseUrgent(why UrgentRefusal, message string) UrgentOutcome {
	return UrgentOutcome{Refused: why, Message: message}
}

// SetUrgent is the one place that changes a follow-up's urgent mark.
func (f *FollowUps) SetUrgent(c UrgentChange) (UrgentOutcome, error) {
	addr, err := tickets.ParseAddress(c.Address, tickets.AddressContext{})
	if err != nil {
		return refuseUrgent(UrgentRefusedInvalidAddress, err.Error()), nil
	}
	// Held from the check to the write, so a Judge cannot start in between.
	f.scanMu.Lock()
	defer f.scanMu.Unlock()
	look := newLookup(f.d.Projects)
	loc, err := look.locate(addr)
	if _, unresolved := errors.AsType[*tickets.AddressError](err); unresolved {
		return refuseUrgent(UrgentRefusedUnknownTicket, "no ticket "+addr.String()), nil
	}
	if err != nil {
		return UrgentOutcome{}, err
	}
	closed := refuseUrgent(UrgentRefusedClosed, "This follow-up is closed. Reload the page.")
	if loc.Epic.Name != tickets.FollowUpsEpic {
		// A follow-up that was archived or moved on is closed to its old address.
		if addr.Epic == tickets.FollowUpsEpic || addr.Epic == tickets.ArchivedFollowUpsEpic ||
			loc.Epic.Name == tickets.ArchivedFollowUpsEpic {
			return closed, nil
		}
		return refuseUrgent(UrgentRefusedNotFollowUp, addr.String()+" is not a follow-up"), nil
	}
	path := loc.Ticket.FilePath()
	tk, err := schema.ParseTicket(path)
	if err != nil {
		return UrgentOutcome{}, err
	}
	asking := tk.CurrentJudge != "" && tk.JudgeState == schema.JudgeStateAsking &&
		tk.JudgeResult == schema.JudgeResultQuestion
	open := tk.Status == schema.StatusDraft || tk.Status == schema.StatusOpen
	if !open || (!asking && !awaitsResult(loc.Epic.Name, tk)) {
		return closed, nil
	}
	if !asking {
		judging, err := f.judgeRunning(look, loc.Addr.Project, tk.CurrentJudge)
		if err != nil {
			return UrgentOutcome{}, err
		}
		if judging {
			return refuseUrgent(UrgentRefusedJudging, "This follow-up's Judge is already running. Reload the page."), nil
		}
	}

	var mark schema.UrgentMark
	switch reason := strings.TrimSpace(c.Reason); {
	case !c.Urgent:
		mark = schema.PersonOffMark()
	case c.By != schema.UrgentByAgent:
		mark = schema.PersonUrgentMark()
	case reason == "":
		return refuseUrgent(UrgentRefusedNoReason, "an urgent mark needs a reason"), nil
	case tk.UrgentOffByPerson():
		return refuseUrgent(UrgentRefusedTurnedOff, "the Person turned the urgent mark off"), nil
	case tk.Urgent():
		return UrgentOutcome{Kept: "already urgent"}, nil
	default:
		mark = schema.AgentUrgentMark(reason)
	}
	if err := schema.UpdateTicket(path, func(t *schema.Ticket) { t.UrgentMark = mark }); err != nil {
		return UrgentOutcome{}, err
	}
	return UrgentOutcome{Changed: true}, nil
}

// judgeRunning splits the follow-ups with a judge as the Follow-ups page does:
// a judge that waits to be claimed, or that failed, is not running.
func (f *FollowUps) judgeRunning(look *lookup, project, currentJudge string) (bool, error) {
	if currentJudge == "" {
		return false, nil
	}
	p, err := look.project(project)
	if err != nil {
		return false, err
	}
	// The page lists a judge it cannot read as Judging, so neither error leaves.
	if _, failed, err := f.Failure(currentJudge, p.live); err == nil && failed {
		return false, nil
	}
	addr, err := tickets.ParseAddress(currentJudge, tickets.AddressContext{})
	if err != nil {
		return true, nil
	}
	judge, err := tickets.Locate(project, p.dir, p.live, addr)
	if err != nil {
		return true, nil
	}
	status := schema.Status(judge.Ticket.Status)
	return status != schema.StatusOpen && status != schema.StatusDraft, nil
}

// UrgentJudges returns the judges whose follow-up is urgent. The claim loop
// asks on every tick, so it loads nothing and reports nothing: a judge it cannot
// read counts as normal.
func (f *FollowUps) UrgentJudges(judges []tickets.Address) map[tickets.Address]bool {
	paths := map[string]string{}
	for dir, epics := range f.d.Loaded() {
		project := tickets.ProjectName(dir)
		for _, e := range epics {
			if e.Name != tickets.FollowUpsEpic {
				continue
			}
			for _, t := range e.Tickets {
				paths[tickets.Address{Project: project, Epic: e.Name, ID: t.DisplayNumber()}.String()] = t.FilePath()
			}
		}
	}
	urgent := map[tickets.Address]bool{}
	for _, judge := range judges {
		followUp, err := f.records.FollowUp(judge)
		if err != nil {
			continue
		}
		path, ok := paths[followUp]
		if !ok {
			continue
		}
		// The loaded epics may be older than the last change of the mark.
		if tk, err := schema.ParseTicket(path); err == nil && tk.Urgent() {
			urgent[judge] = true
		}
	}
	return urgent
}

// setUrgent is SetUrgent for the Person's web route and the agents' one. The
// note is the agent's reason.
func (f *FollowUps) setUrgent(by schema.UrgentSetter, req wire.QueueRequest) (wire.QueueResult, error) {
	if req.Urgent == nil {
		return queue.Refusal("urgent-required", "the request does not say whether to mark or unmark"), nil
	}
	out, err := f.SetUrgent(UrgentChange{Address: req.Address, By: by, Urgent: *req.Urgent, Reason: req.Note})
	if err != nil || out.Refused == "" {
		return wire.QueueResult{Message: out.Kept}, err
	}
	return queue.Refusal(string(out.Refused), out.Message), nil
}
