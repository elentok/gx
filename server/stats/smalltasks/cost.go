package smalltasks

import (
	"time"

	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/spendstore"
)

// costOf sums the records of the run's conversations from its start to its end,
// at the price each was stored with.
func costOf(st *spendstore.Store, r spendstore.SmallTaskRun) (statspage.StatsSmallTaskCost, error) {
	var out statspage.StatsSmallTaskCost
	tasks := spendstore.SmallTasksOf(st)
	stretches, err := tasks.SmallTaskStretches(r.ID)
	if err != nil {
		return out, err
	}
	conversations, err := tasks.SmallTaskConversations(r.ID)
	if err != nil {
		return out, err
	}
	for _, c := range conversations {
		records, err := st.RootRecords(c)
		if err != nil {
			return out, err
		}
		for _, rec := range records {
			if rec.At.Before(r.Start) || rec.At.After(r.End) {
				continue
			}
			*stepOf(&out.CostByStep, stretches, rec.At) += rec.Dollars
			out.TotalCost += rec.Dollars
			if rec.Subagent == spendstore.SubagentYes {
				out.SubagentCost += rec.Dollars
			}
		}
	}
	return out, nil
}

// stepOf is the sum a record at at goes to. The first step also takes the time
// before it and the last step the time after it, so only a gap between two
// stretches, or a run with none, has no step.
func stepOf(c *statspage.StatsSmallTaskStepCost, stretches []spendstore.SmallTaskStretch, at time.Time) *float64 {
	if len(stretches) == 0 {
		return &c.NoStep
	}
	first, last := stretches[0], stretches[len(stretches)-1]
	switch {
	case at.Before(first.From):
		return stepField(c, first.Step)
	case !at.Before(last.From):
		return stepField(c, last.Step)
	}
	for _, s := range stretches {
		if !at.Before(s.From) && at.Before(s.To) {
			return stepField(c, s.Step)
		}
	}
	return &c.NoStep
}

// stepField maps a step name to its sum. Another name has no step.
func stepField(c *statspage.StatsSmallTaskStepCost, step string) *float64 {
	switch step {
	case spendstore.SmallTaskStepGrilling:
		return &c.Grilling
	case spendstore.SmallTaskStepWorktree:
		return &c.Worktree
	case spendstore.SmallTaskStepPlan:
		return &c.Plan
	case spendstore.SmallTaskStepBuild:
		return &c.Build
	case spendstore.SmallTaskStepCheck:
		return &c.Check
	case spendstore.SmallTaskStepMerge, spendstore.SmallTaskStepOpenPR:
		return &c.Deliver
	}
	return &c.NoStep
}

func addCost(to *statspage.StatsSmallTaskCost, c statspage.StatsSmallTaskCost) {
	to.CostByStep.Grilling += c.CostByStep.Grilling
	to.CostByStep.Worktree += c.CostByStep.Worktree
	to.CostByStep.Plan += c.CostByStep.Plan
	to.CostByStep.Build += c.CostByStep.Build
	to.CostByStep.Check += c.CostByStep.Check
	to.CostByStep.Deliver += c.CostByStep.Deliver
	to.CostByStep.NoStep += c.CostByStep.NoStep
	to.TotalCost += c.TotalCost
	to.SubagentCost += c.SubagentCost
}
