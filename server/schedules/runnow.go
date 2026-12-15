package schedules

import (
	"time"

	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// runRequest is the submit of one run of the Schedule, timed or Run now.
func (sc *Scheduler) runRequest(s schedrec.Schedule) wire.OneOffRequest {
	return wire.OneOffRequest{
		Prompt:  Prompt(s.Name, s.Prompt),
		Project: s.Project,
		Agent:   s.Harness,
		Tier:    s.Tier,
		Name:    s.Slug,
		Unique:  sc.dedupeKey(Key{Project: s.Project, Slug: s.Slug}),
	}
}

func runNowRefusal(reason, message, attention string) ops.ScheduleRunNowResult {
	return ops.ScheduleRunNowResult{Refused: true, Reason: reason, Message: message, AttentionAddress: attention}
}

// RunNow starts one run now, under the timed rule: a queued never-started
// previous run is replaced, any other live one refuses. A refusal logs no
// skip. It ignores the switch and leaves the baseline alone.
//
// A missing project refuses first, so no queued run is cancelled for nothing.
func (sc *Scheduler) RunNow(s schedrec.Schedule, registered bool) (ops.ScheduleRunNowResult, error) {
	sc.checkMu.Lock()
	defer sc.checkMu.Unlock()
	if !s.Action.IsAgentPrompt() {
		return runNowRefusal(schedrec.ReasonUnsupported, "Run now supports Agent prompt Schedules only", ""), nil
	}
	if !registered {
		return runNowRefusal(ops.ScheduleRunNowReasonUnknownProject, "no project "+s.Project+" in the ticket store", ""), nil
	}
	d, err := sc.settlePrevious(Key{Project: s.Project, Slug: s.Slug})
	if err != nil {
		return ops.ScheduleRunNowResult{}, err
	}
	if d.Action == ActionSkip {
		res := runNowRefusal(d.Reason, "the previous run of "+s.Name+" is live: "+d.Address, "")
		if d.Reason == ReasonPreviousRunNeedsAttention {
			res.AttentionAddress = d.Address
		}
		return res, nil
	}
	out, err := sc.Submit.SubmitScheduled(sc.runRequest(s), time.Time{})
	switch {
	case err != nil:
		return ops.ScheduleRunNowResult{}, err
	case out.Refused:
		return runNowRefusal(out.Reason, out.Message, ""), nil
	}
	return ops.ScheduleRunNowResult{Address: out.Address, Status: out.Status}, nil
}
