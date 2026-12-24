package rebasepanel

import (
	"maps"
	"slices"
	"testing"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/wire/rebaseprogress"
)

func ev(typ events.Type, ticket, reason string) runlog.Event {
	return runlog.Event{Type: string(typ), Ticket: ticket, Reason: reason}
}

// started is a rebase that reached the tickets step, followed by more.
func started(more ...runlog.Event) []runlog.Event {
	return append([]runlog.Event{
		ev(events.RebaseStarted, "", ""),
		ev(events.RebaseStep, "", "stop"),
		ev(events.RebaseStep, "", "feature"),
		ev(events.RebaseStep, "", "tickets"),
	}, more...)
}

func build(t *testing.T, in Input) *rebaseprogress.RebasePanel {
	t.Helper()
	p := Build(in)
	if p == nil {
		t.Fatal("Build = nil, want a panel")
	}
	return p
}

func stepLines(p *rebaseprogress.RebasePanel) (out []string) {
	for _, s := range p.Steps {
		out = append(out, s.Title+" ["+s.State+"]")
	}
	return out
}

func equal[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %+v, want %+v", what, got, want)
	}
}

func equalLabels(t *testing.T, got, want map[string]string) {
	t.Helper()
	if !maps.Equal(got, want) {
		t.Errorf("labels = %v, want %v", got, want)
	}
}

func TestBuild_NoRebase(t *testing.T) {
	if p := Build(Input{}); p != nil {
		t.Errorf("Build = %+v, want nil", p)
	}
}

func TestBuild_Running(t *testing.T) {
	p := build(t, Input{
		Epic:   "slow-tests",
		Events: started(ev(events.RebaseStep, "", "agents stopped: 2")),
		Live: rebaseprogress.RebaseProgress{
			Step: "tickets", TicketsDone: 1, TicketsTotal: 3,
			CurrentTicket: "02", Branches: []string{"01", "02", "03"}, Rebased: []string{"01"},
		},
		Titles: map[string]string{"02": "Add soak run"},
	})
	equal(t, "state", p.State, rebaseprogress.PanelRunning)
	equal(t, "status", p.Status, "Rebasing on main · step 3 of 4")
	equal(t, "tickets step", p.Steps[2], rebaseprogress.RebasePanelStep{
		Title: "Rebasing ticket branches · 1 of 3", State: "running", SubLine: "02 Add soak run",
	})
	want := []string{"Stopped 2 agents, saved their edits [done]", "Rebased slow-tests on main [done]"}
	if got := stepLines(p)[:2]; !slices.Equal(got, want) {
		t.Errorf("done steps = %q, want %q", got, want)
	}
	equal(t, "resume state", p.Steps[3].State, "pending")
	equalLabels(t, p.TicketLabels, map[string]string{"01": "rebased · resumes after", "02": "rebasing", "03": "stopped"})
}

func TestBuild_WaitingForMerge(t *testing.T) {
	p := build(t, Input{
		Events: started()[:2],
		Live:   rebaseprogress.RebaseProgress{Step: "stop", WaitingForMerge: true},
	})
	equal(t, "sub-line", p.Steps[0].SubLine, "Waiting for a ticket merge to finish")
}

func TestBuild_Conflict(t *testing.T) {
	p := build(t, Input{Epic: "slow-tests", Events: append(started()[:3], ev(events.RebaseConflict, "", "feature: a.go"))})
	equal(t, "title", p.Steps[1].Title, "Rebasing slow-tests on main")
	equal(t, "sub-line", p.Steps[1].SubLine, "A conflict agent is fixing a conflict")
}

func TestBuild_Failed(t *testing.T) {
	for name, reason := range map[string]string{
		"names the step": "feature: boom",
		// A restart recovery names no step, so the last one logged failed.
		"restart": "restart: the server stopped",
	} {
		t.Run(name, func(t *testing.T) {
			p := build(t, Input{
				Epic:   "slow-tests",
				Events: append(started()[:3], ev(events.RebaseFailed, "", reason)),
				Open:   []string{"01"},
			})
			equal(t, "state", p.State, rebaseprogress.PanelFailed)
			equal(t, "status", p.Status, "Rebase on main failed")
			want := []string{
				"Stopped the agents and saved their edits [done]",
				"Rebasing slow-tests on main [failed]",
				"Rebase ticket branches [not_started]",
				"Resume agents [not_started]",
				"Restored every branch [done]",
			}
			if got := stepLines(p); !slices.Equal(got, want) {
				t.Errorf("steps = %q, want %q", got, want)
			}
			equalLabels(t, p.TicketLabels, map[string]string{"01": "stopped"})
		})
	}
}

func TestBuild_FailedNamesTheBranchesNotRestored(t *testing.T) {
	lost := []runlog.Event{
		ev(events.RebaseStep, "", "not restored: epic-a should be at abc"),
		ev(events.RebaseStep, "", "not restored: epic-a-02 should be at def"),
		ev(events.RebaseFailed, "", "tickets: boom"),
	}
	want := "Not restored: epic-a should be at abc, epic-a-02 should be at def"
	for name, more := range map[string][]runlog.Event{
		"failed":    lost,
		"abandoned": append(slices.Clone(lost), ev(events.RebaseAbandoned, "", "")),
	} {
		t.Run(name, func(t *testing.T) {
			p := build(t, Input{Events: started(more...)})
			lines := stepLines(p)
			if slices.Contains(lines, "Restored every branch [done]") {
				t.Errorf("steps = %q, want no full restore", lines)
			}
			i := slices.Index(lines, "Could not restore every branch [failed]")
			if i < 0 {
				t.Fatalf("steps = %q, want a failed restore step", lines)
			}
			equal(t, "sub-line", p.Steps[i].SubLine, want)
		})
	}
}

func TestBuild_FailedStepShowsTheReason(t *testing.T) {
	for name, tc := range map[string]struct {
		events []runlog.Event
		step   int
		want   string
	}{
		"failed": {started(ev(events.RebaseFailed, "", "tickets: boom\nhint: more")), ticketBranches, "boom"},
		"abandoned": {
			started(ev(events.RebaseFailed, "", "tickets: boom"), ev(events.RebaseAbandoned, "", "")),
			ticketBranches, "boom",
		},
		"restart": {started(ev(events.RebaseFailed, "", "restart: the server stopped")), ticketBranches, "the server stopped"},
	} {
		t.Run(name, func(t *testing.T) {
			p := build(t, Input{Events: tc.events})
			equal(t, "failed sub-line", p.Steps[tc.step].SubLine, tc.want)
		})
	}
}

func TestBuild_DoneStepsNameTheAgentsAndTheEpic(t *testing.T) {
	for count, want := range map[string]string{
		"1": "Stopped 1 agent, saved its edits [done]",
		"2": "Stopped 2 agents, saved their edits [done]",
		"0": "Stopped the agents and saved their edits [done]",
	} {
		t.Run(count, func(t *testing.T) {
			p := build(t, Input{
				Epic:   "slow-tests",
				Events: started(ev(events.RebaseStep, "", "agents stopped: "+count), ev(events.RebaseFinished, "", "")),
			})
			got := stepLines(p)[:2]
			if !slices.Equal(got, []string{want, "Rebased slow-tests on main [done]"}) {
				t.Errorf("steps = %q", got)
			}
		})
	}
}

func TestBuild_Finished(t *testing.T) {
	p := build(t, Input{
		Events: started(
			ev(events.RebaseStep, "01", "tickets"),
			ev(events.RebaseTicketOldBase, "06", ""),
			ev(events.RebaseStep, "", "resume"),
			ev(events.RebaseFinished, "", ""),
		),
		OldBase: []string{"06"},
		Titles:  map[string]string{"06": "Add soak run"},
	})
	equal(t, "title", p.Title, "Last rebase on main")
	equal(t, "status", p.Status, "")
	equal(t, "step count", len(p.Steps), 4)
	equal(t, "tickets step", p.Steps[2], rebaseprogress.RebasePanelStep{
		Title: "Rebased ticket branches · 1 of 2", State: "done", SubLine: "06 Add soak run is still on the old base",
	})
	equalLabels(t, p.TicketLabels, map[string]string{"06": "running · old base"})
}

func TestBuild_EndStep(t *testing.T) {
	finished := ev(events.RebaseFinished, "", "")
	for name, tc := range map[string]struct {
		events    []runlog.Event
		push      string
		want      string
		pushAgain bool
		state     string
	}{
		"abandoned": {
			events: started(ev(events.RebaseFailed, "", "tickets: boom"), ev(events.RebaseAbandoned, "", "")),
			want:   "Not rebased: the epic kept the old code [not_started]", state: rebaseprogress.PanelAbandoned,
		},
		"refused": {
			events: started(finished), push: "refused",
			want: "Not pushed: someone pushed to the branch [failed]", pushAgain: true, state: rebaseprogress.PanelFinished,
		},
		"pushed again": {
			events: started(finished, ev(events.RebasePushRefused, "", "x"), ev(events.RebaseStep, "", "pushed again")),
			want:   "Pushed [done]", state: rebaseprogress.PanelFinished,
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := build(t, Input{Events: tc.events, Push: tc.push})
			equal(t, "state", p.State, tc.state)
			equal(t, "title", p.Title, "Last rebase on main")
			equal(t, "end step", stepLines(p)[len(p.Steps)-1], tc.want)
			equal(t, "push again", p.PushAgain, tc.pushAgain)
		})
	}
}
