// Package smalltasks counts the stored Small task runs for GET /v1/stats.
package smalltasks

import (
	"path/filepath"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tickets/ticketspec"
)

// Read counts the runs of project (of every project when "") that ended in the
// window.
func Read(stateDir string, win limits.StatsWindow, project string) (statspage.StatsSmallTasks, error) {
	st, err := spendstore.Open(filepath.Join(stateDir, spendstore.FileName))
	if err != nil {
		return statspage.StatsSmallTasks{}, err
	}
	defer st.Close()
	runs, err := spendstore.SmallTasksOf(st).SmallTaskRuns()
	if err != nil {
		return statspage.StatsSmallTasks{}, err
	}
	return count(st, runs, win, project)
}

// count takes the runs oldest first. The first start of any project and any
// outcome is where the data begins, so the project filter cannot move it.
func count(st *spendstore.Store, runs []spendstore.SmallTaskRun, win limits.StatsWindow, project string) (statspage.StatsSmallTasks, error) {
	out := statspage.StatsSmallTasks{Days: make([]statspage.StatsSmallTaskDay, len(win.Days))}
	var oldest string
	if len(runs) > 0 {
		oldest = runs[0].Start.In(time.Local).Format(limits.StatsDayLayout)
	}
	for i, day := range win.Labels() {
		out.Days[i].NoData = oldest == "" || day < oldest
	}
	days := make([]samples, len(win.Days))
	var all samples
	for _, r := range runs {
		i := win.Bucket(r.End)
		if i < 0 || (project != "" && r.Project != project) {
			continue
		}
		switch r.Outcome {
		case spendstore.SmallTaskMerged, spendstore.SmallTaskPR:
			out.Days[i].Delivered++
			out.Range.Delivered++
		case spendstore.SmallTaskStopped:
			out.Days[i].Stopped++
			out.Range.Stopped++
		default: // an open run has not ended
			continue
		}
		days[i].add(r)
		all.add(r)
		cost, err := costOf(st, r)
		if err != nil {
			return statspage.StatsSmallTasks{}, err
		}
		addCost(&out.Days[i].StatsSmallTaskCost, cost)
		addCost(&out.Range.StatsSmallTaskCost, cost)
		if r.AgentSeconds == nil {
			out.Days[i].WithoutAgentTime++
		}
	}
	for i, d := range days {
		out.Days[i].StatsSmallTaskValues = d.values()
	}
	out.Range.StatsSmallTaskValues = all.values()
	for _, q := range all.questions {
		out.Range.QuestionsTotal += int64(q)
	}
	if tasks := out.Range.Delivered + out.Range.Stopped; tasks > 0 {
		perTask := out.Range.TotalCost / float64(tasks)
		out.Range.CostPerTask = &perTask
	}
	return out, nil
}

// samples are the values of a set of runs, without the unknown ones.
type samples struct{ elapsed, agent, questions []float64 }

func (s *samples) add(r spendstore.SmallTaskRun) {
	s.elapsed = append(s.elapsed, r.End.Sub(r.Start).Seconds())
	if r.AgentSeconds != nil {
		s.agent = append(s.agent, float64(*r.AgentSeconds))
	}
	if r.Questions != nil {
		s.questions = append(s.questions, float64(*r.Questions))
	}
}

func (s samples) values() statspage.StatsSmallTaskValues {
	return statspage.StatsSmallTaskValues{
		ElapsedSeconds: of(s.elapsed, ticketspec.Median),
		AgentSeconds:   of(s.agent, ticketspec.Median),
		Questions:      of(s.questions, mean),
	}
}

// of is nil for no values, so that it differs from a real 0.
func of(xs []float64, stat func([]float64) float64) *float64 {
	if len(xs) == 0 {
		return nil
	}
	v := stat(xs)
	return &v
}

func mean(xs []float64) float64 {
	var sum float64
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}
