// Package rebasepanel builds the steps panel of a rebase onto main. The run log
// is the record, so the panel outlives the run and a restart.
package rebasepanel

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/tickets"
)

// Input is what the panel of one epic is built from.
type Input struct {
	Epic   string
	Events []runlog.Event
	// Live is the progress of the running rebase; zero when none runs.
	Live rebaseprogress.RebaseProgress
	// Push is the epic's rebase_push field.
	Push string
	// Open are the ids of the unfinished tickets.
	Open []string
	// OldBase are the ids of the tickets still on the old base.
	OldBase []string
	// Titles are the ticket titles by id.
	Titles map[string]string
	// Paused and Blocked are the ids of the tickets whose own state says more
	// than a rebase label would.
	Paused, Blocked []string
}

// The order of the four steps.
const (
	stop = iota
	feature
	ticketBranches
	resume
)

// AgentsStopped prefixes the reason of the rebase-step event that counts the
// agents the stop step stopped.
const AgentsStopped = "agents stopped: "

// The run-log words the merger writes and this package reads. Old logs hold
// them, so their values never change.
const (
	StepStop    = "stop"
	StepFeature = "feature"
	StepTickets = "tickets"
	StepResume  = "resume"
	PushedAgain = "pushed again"
	// NotRestored starts the reason of the rebase-step event that names a branch
	// a failed rebase could not put back.
	NotRestored = "not restored: "
)

// stepNames are the run-log names of the steps, in order.
var stepNames = []string{StepStop, StepFeature, StepTickets, StepResume}

// todoTitles are the titles of the steps not done yet, in order.
var todoTitles = []string{"Stop agents and save their edits", "Rebase the feature branch", "Rebase ticket branches", "Resume agents"}

// run is what the log says about the last rebase.
type run struct {
	// step is the last step begun; -1 before the first.
	step, failedAt              int
	rebased, stragglers         int
	agents                      int
	finished, failed, abandoned bool
	pushedAgain                 bool
	conflict                    string
	// failure is why the rebase failed: one line, as a git error has many.
	failure string
	// lost are the branches not put back, each with its old tip.
	lost []string
}

func read(log []runlog.Event) (r run, ok bool) {
	for _, e := range log {
		switch events.Type(e.Type) {
		case events.RebaseStarted:
			r, ok = run{step: -1}, true
		case events.RebaseStep:
			switch {
			case e.Ticket != "":
				r.rebased++
			case e.Reason == PushedAgain:
				r.pushedAgain = true
			case strings.HasPrefix(e.Reason, AgentsStopped):
				r.agents, _ = strconv.Atoi(strings.TrimPrefix(e.Reason, AgentsStopped))
			case strings.HasPrefix(e.Reason, NotRestored):
				// A restart recovery that runs twice logs a branch twice.
				if b := strings.TrimPrefix(e.Reason, NotRestored); !slices.Contains(r.lost, b) {
					r.lost = append(r.lost, b)
				}
			default:
				r.step = max(r.step, slices.Index(stepNames, e.Reason))
			}
		case events.RebaseConflict:
			r.conflict = ""
			if e.Outcome == "" {
				_, r.conflict, _ = strings.Cut(e.Reason, ": ")
			}
		case events.RebaseTicketOldBase:
			r.stragglers++
		case events.RebaseFinished:
			r.finished = true
		case events.RebaseFailed:
			name, cause, _ := strings.Cut(e.Reason, ":")
			r.failure, _, _ = strings.Cut(strings.TrimSpace(cause), "\n")
			r.failed, r.failedAt = true, slices.Index(stepNames, name)
			if r.failedAt < 0 {
				r.failedAt = max(r.step, stop)
			}
		case events.RebaseAbandoned:
			r.abandoned = true
		}
	}
	return r, ok
}

// Build is nil for an epic that never started a rebase.
func Build(in Input) *rebaseprogress.RebasePanel {
	r, ok := read(in.Events)
	switch {
	case !ok:
		return nil
	case r.failed:
		return failed(r, in)
	case r.finished:
		return finished(r, in)
	}
	return running(r, in)
}

func step(title, state string) rebaseprogress.RebasePanelStep {
	return rebaseprogress.RebasePanelStep{Title: title, State: state}
}

func running(r run, in Input) *rebaseprogress.RebasePanel {
	now := max(r.step, stop)
	done := doneTitles(r, in.Epic)
	steps := make([]rebaseprogress.RebasePanelStep, len(todoTitles))
	for i, title := range todoTitles {
		switch {
		case i < now:
			steps[i] = step(done[i], rebaseprogress.StepDone)
		case i == now:
			steps[i] = step(activeTitle(i, in.Epic), rebaseprogress.StepRunning)
		default:
			steps[i] = step(title, rebaseprogress.StepPending)
		}
	}
	live := in.Live
	if live.WaitingForMerge {
		steps[stop].SubLine = "Waiting for a ticket merge to finish"
	}
	if r.conflict != "" {
		steps[now].SubLine = "A conflict agent is fixing a conflict"
	}
	if now == ticketBranches {
		steps[now].Title += fmt.Sprintf(" · %d of %d", live.TicketsDone, live.TicketsTotal)
		if live.CurrentTicket != "" && r.conflict == "" {
			steps[now].SubLine = in.name(live.CurrentTicket)
		}
	}
	labels := map[string]string{}
	for _, id := range live.Branches {
		switch {
		case slices.Contains(in.Paused, id):
			// It does not resume after, so only the work on its branch shows.
			if id == live.CurrentTicket {
				labels[id] = "rebasing"
			}
		case slices.Contains(in.OldBase, id):
			labels[id] = "running · old base"
		case slices.Contains(live.Rebased, id):
			labels[id] = "rebased · resumes after"
		case id == live.CurrentTicket:
			labels[id] = "rebasing"
		default:
			labels[id] = "stopped"
		}
	}
	return &rebaseprogress.RebasePanel{
		State:  rebaseprogress.PanelRunning,
		Status: fmt.Sprintf("Rebasing on main · step %d of %d", now+1, len(steps)),
		Steps:  steps, TicketLabels: labels,
	}
}

func (in Input) name(id string) string {
	return strings.TrimSpace(id + " " + in.Titles[id])
}

// failed is the panel of a failed rebase, abandoned or still waiting on the
// Person.
func failed(r run, in Input) *rebaseprogress.RebasePanel {
	done := doneTitles(r, in.Epic)
	var steps []rebaseprogress.RebasePanelStep
	for i := range stepNames {
		switch {
		case i < r.failedAt:
			steps = append(steps, step(done[i], rebaseprogress.StepDone))
		case i == r.failedAt:
			s := step(activeTitle(i, in.Epic), rebaseprogress.StepFailed)
			s.SubLine = r.failure
			steps = append(steps, s)
		default:
			s := step(todoTitles[i], rebaseprogress.StepNotStarted)
			s.SubLine = "Not started"
			steps = append(steps, s)
		}
	}
	end := step("Restored every branch", rebaseprogress.StepDone)
	end.SubLine = "The epic stays paused until you try again or resume without rebasing"
	if len(r.lost) > 0 {
		end = step("Could not restore every branch", rebaseprogress.StepFailed)
		end.SubLine = "Not restored: " + strings.Join(r.lost, ", ")
	}
	if r.abandoned {
		// The old tips must stay visible after the Person abandons the rebase.
		if len(r.lost) > 0 {
			steps = append(steps, end)
		}
		steps = append(steps, step("Not rebased: the epic kept the old code", rebaseprogress.StepNotStarted))
		return &rebaseprogress.RebasePanel{State: rebaseprogress.PanelAbandoned, Title: lastTitle, Steps: steps}
	}
	labels := map[string]string{}
	for _, id := range in.Open {
		if !slices.Contains(in.Paused, id) && !slices.Contains(in.Blocked, id) {
			labels[id] = "stopped"
		}
	}
	return &rebaseprogress.RebasePanel{
		State: rebaseprogress.PanelFailed, Status: "Rebase on main failed",
		Steps: append(steps, end), TicketLabels: labels,
	}
}

const lastTitle = "Last rebase on main"

// stoppedTitle names no count for zero, which is also what an older log reads as.
func stoppedTitle(agents int) string {
	switch agents {
	case 0:
		return "Stopped the agents and saved their edits"
	case 1:
		return "Stopped 1 agent, saved its edits"
	}
	return fmt.Sprintf("Stopped %d agents, saved their edits", agents)
}

// activeTitle is the title of a step that is running or failed.
func activeTitle(i int, epic string) string {
	switch i {
	case feature:
		return "Rebasing " + epic + " on main"
	case ticketBranches:
		return "Rebasing ticket branches"
	}
	return todoTitles[i]
}

// doneTitles are the titles of the steps done, in order.
func doneTitles(r run, epic string) []string {
	return []string{
		stoppedTitle(r.agents),
		"Rebased " + epic + " on main",
		fmt.Sprintf("Rebased ticket branches · %d of %d", r.rebased, r.rebased+r.stragglers),
		"Resumed agents",
	}
}

func finished(r run, in Input) *rebaseprogress.RebasePanel {
	done := doneTitles(r, in.Epic)
	branches := step(done[ticketBranches], rebaseprogress.StepDone)
	labels := map[string]string{}
	var old []string
	for _, id := range in.OldBase {
		if !slices.Contains(in.Paused, id) {
			labels[id] = "running · old base"
		}
		old = append(old, in.name(id)+" is still on the old base")
	}
	branches.SubLine = strings.Join(old, ", ")
	p := &rebaseprogress.RebasePanel{
		State: rebaseprogress.PanelFinished, Title: lastTitle, TicketLabels: labels,
		Steps: []rebaseprogress.RebasePanelStep{
			step(done[stop], rebaseprogress.StepDone),
			step(done[feature], rebaseprogress.StepDone),
			branches,
			step(done[resume], rebaseprogress.StepDone),
		},
	}
	switch {
	case in.Push == tickets.RebasePushRefused:
		p.Steps = append(p.Steps, step("Not pushed: someone pushed to the branch", rebaseprogress.StepFailed))
		p.PushAgain = true
	case r.pushedAgain:
		p.Steps = append(p.Steps, step("Pushed", rebaseprogress.StepDone))
	}
	return p
}
