// This file holds the data of the Small tasks group: tasks from today to 6 days
// ago, with none 5 days ago.
package statspage

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/spendstore"
)

// smallTask is one ended run that lasted an hour.
type smallTask struct {
	ago     int
	stopped bool
	// agent is in minutes; nil stands for a run whose agent time is unknown.
	agent     any
	questions int
	steps     []string
	spend     []smallTaskSpend
}

// smallTaskSpend is one response, minute minutes after its run started.
type smallTaskSpend struct {
	minute   int
	dollars  float64
	subagent string
}

// Each step takes this long from the run's start, in the order listed.
const smallTaskStep = 10 * time.Minute

func smallTasks() []smallTask {
	main := func(minute int, dollars float64) smallTaskSpend {
		return smallTaskSpend{minute, dollars, spendstore.SubagentNo}
	}
	sub := func(minute int, dollars float64) smallTaskSpend {
		return smallTaskSpend{minute, dollars, spendstore.SubagentYes}
	}
	short := []string{spendstore.SmallTaskStepGrilling, spendstore.SmallTaskStepBuild, spendstore.SmallTaskStepCheck}
	return []smallTask{
		{ago: 6, agent: 11, questions: 2, steps: short},
		{ago: 4, stopped: true, agent: 6, questions: 4, steps: short},
		{ago: 3, agent: 15, questions: 3, steps: short},
		{ago: 3, questions: 1, steps: short},
		{
			ago: 2, agent: 34, questions: 5,
			steps: []string{
				spendstore.SmallTaskStepGrilling, spendstore.SmallTaskStepWorktree, spendstore.SmallTaskStepPlan,
				spendstore.SmallTaskStepBuild, spendstore.SmallTaskStepCheck, spendstore.SmallTaskStepMerge,
			},
			spend: []smallTaskSpend{
				main(5, 0.4), main(15, 0.1), main(25, 0.5), main(35, 0.9),
				sub(38, 1.6), main(45, 0.4), main(55, 0.2),
			},
		},
		// With no step, its cost counts in No step.
		{ago: 1, agent: 10, questions: 2, spend: []smallTaskSpend{main(30, 0.8)}},
		{ago: 0, agent: 9, questions: 1, steps: short},
	}
}

// seedSmallTasks writes the runs, their step stretches and their spend records.
func (b Builder) seedSmallTasks(stateDir string) error {
	tasks := smallTasks()
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return err
	}
	st, err := spendstore.Open(filepath.Join(stateDir, spendstore.FileName))
	if err != nil {
		return err
	}
	defer st.Close()
	for i, t := range tasks {
		if err := b.addSmallTask(st, smallTaskID(i), t); err != nil {
			return err
		}
	}
	return nil
}

func smallTaskID(i int) string { return fmt.Sprintf("small-task-%d", i) }

// addSmallTask stores the run as measured, and its spend records.
func (b Builder) addSmallTask(st *spendstore.Store, id string, t smallTask) error {
	end := b.time(t.ago)
	start := end.Add(-time.Hour)
	questions := int64(t.questions)
	run := spendstore.SmallTaskRun{
		ID: id, Project: project, Harness: spendstore.HarnessCodex, Delivery: spendstore.SmallTaskDeliveryMerge,
		Start: start, End: end, Outcome: spendstore.SmallTaskMerged, Questions: &questions,
	}
	if t.stopped {
		run.Outcome = spendstore.SmallTaskStopped
	}
	if minutes, ok := t.agent.(int); ok {
		seconds := int64(minutes * 60)
		run.AgentSeconds = &seconds
	}
	var stretches []spendstore.SmallTaskStretch
	for n, step := range t.steps {
		from := start.Add(time.Duration(n) * smallTaskStep)
		to := end
		if n+1 < len(t.steps) {
			to = from.Add(smallTaskStep)
		}
		stretches = append(stretches, spendstore.SmallTaskStretch{Step: step, From: from, To: to})
	}
	if _, err := spendstore.SmallTasksOf(st).AddFilledSmallTaskRun(run, stretches, []string{id}); err != nil {
		return err
	}
	for n, s := range t.spend {
		at := start.Add(time.Duration(s.minute) * time.Minute)
		if err := st.Upsert(spendstore.Record{
			// Codex, because the Claude seed has days that must stay without usage,
			// and which days they are moves with the weekday.
			ID: fmt.Sprintf("%s/%d", id, n), Harness: spendstore.HarnessCodex,
			At: at, Day: at.In(time.Local).Format(time.DateOnly),
			Root: id, Project: project, Group: "Chat", Subagent: s.subagent,
			Output: int64(s.dollars * 10_000), Dollars: s.dollars,
		}); err != nil {
			return err
		}
	}
	return nil
}
