package recovery

import (
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
)

func TestCountGxEvents_RoutineEventsStayOutOfWentWrong(t *testing.T) {
	since := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	nudge := func(reason string) runlog.Event {
		return runlog.Event{Type: string(events.PromptNudged), Reason: reason}
	}
	paused := func(kind events.Kind) runlog.Event {
		return runlog.Event{Type: string(events.Paused), Kind: string(kind)}
	}
	started := func(path string) runlog.Event {
		return runlog.Event{Type: string(events.IterationStarted), Path: path}
	}
	retry := runlog.Event{Type: string(events.HumanRelaunch)}
	before := func(ev runlog.Event) runlog.Event {
		ev.Time = since.Add(-time.Hour)
		return ev
	}
	const none = "launched the agent and settled the run"
	tests := []struct {
		name              string
		evs               []runlog.Event
		did, wantWentWrng string
	}{
		{"enter nudges", []runlog.Event{nudge(string(claudeui.NudgeEnter)), nudge(string(claudeui.NudgeEnter))},
			"2 prompt resends", noneRecorded},
		{"another nudge reason", []runlog.Event{nudge(string(claudeui.NudgeEnter)), nudge("stall nudge hung: boom")},
			"2 prompt resends", "1 prompt resend"},
		{"answer relaunch", []runlog.Event{paused(events.SelfReported), started("resumed")},
			"1 relaunch", noneRecorded},
		{"resumed start after a fault pause", []runlog.Event{paused(events.IterationError), started("resumed")},
			"1 relaunch", "1 relaunch"},
		{"fault pause after an answer pause", []runlog.Event{paused(events.SelfReported), paused(events.IterationError), started("resumed")},
			"1 relaunch", "1 relaunch"},
		{"resumed start with no pause", []runlog.Event{started("resumed")},
			"1 relaunch", "1 relaunch"},
		{"second resumed start after one answer", []runlog.Event{paused(events.SelfReported), started("resumed"), started("resumed")},
			"2 relaunches", "1 relaunch"},
		{"cold start uses up the pause", []runlog.Event{paused(events.SelfReported), started("cold-start"), started("resumed")},
			"1 relaunch", "1 relaunch"},
		{"pause before since", []runlog.Event{before(paused(events.SelfReported)), started("resumed")},
			"1 relaunch", noneRecorded},
		{"human retry with resumed start", []runlog.Event{paused(events.IterationError), retry, started("resumed")},
			"1 relaunch", "1 relaunch"},
		{"human retry of a question", []runlog.Event{paused(events.SelfReported), retry, started("resumed")},
			"1 relaunch", "1 relaunch"},
		{"human retry before since with resumed start", []runlog.Event{before(retry), started("resumed")},
			none, noneRecorded},
		{"human retry with cold start", []runlog.Event{retry, started("cold-start")},
			"1 relaunch", "1 relaunch"},
		{"resumed start after a retried cold start", []runlog.Event{retry, started("cold-start"), started("resumed")},
			"2 relaunches", "2 relaunches"},
		{"start-over drops the retry", []runlog.Event{retry, {Type: string(events.TicketStartedOver)}, started("resumed")},
			"1 relaunch", "1 relaunch"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for i := range tt.evs {
				tt.evs[i].Ticket = "01"
				if tt.evs[i].Time.IsZero() {
					tt.evs[i].Time = since.Add(time.Hour)
				}
			}
			c := countGxEvents(tt.evs, "01", since)
			if got := gxDid(c); got != tt.did {
				t.Errorf("gxDid = %q, want %q", got, tt.did)
			}
			if got := gxWentWrong(c); got != tt.wantWentWrng {
				t.Errorf("gxWentWrong = %q, want %q", got, tt.wantWentWrng)
			}
		})
	}
}

func TestGxDid_Wording(t *testing.T) {
	tests := []struct {
		name string
		c    gxCounts
		want string
	}{
		{"none", gxCounts{}, "launched the agent and settled the run"},
		{"all one", gxCounts{resends: 1, nudges: 1, relaunches: 1, holders: 1},
			"1 prompt resend, 1 nudge, 1 relaunch, 1 holder re-adoption or closure"},
		{"all two", gxCounts{resends: 2, nudges: 2, relaunches: 2, holders: 2},
			"2 prompt resends, 2 nudges, 2 relaunches, 2 holder re-adoptions or closures"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gxDid(tt.c); got != tt.want {
				t.Errorf("gxDid = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGxWentWrong_Wording(t *testing.T) {
	tests := []struct {
		name string
		c    gxCounts
		want string
	}{
		{"none", gxCounts{}, "none recorded"},
		{"all one", gxCounts{resends: 1, relaunches: 1, launchFailures: 1, escalations: 1, finishBlocks: 1, refreshes: 1, retries: 1},
			"1 prompt resend, 1 relaunch, 1 launch failure, 1 recovery escalation, 1 finish block, 1 skill refresh, 1 skill retry"},
		{"all two", gxCounts{resends: 2, relaunches: 2, launchFailures: 2, escalations: 2, finishBlocks: 2, refreshes: 2, retries: 2},
			"2 prompt resends, 2 relaunches, 2 launch failures, 2 recovery escalations, 2 finish blocks, 2 skill refreshes, 2 skill retries"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gxWentWrong(tt.c); got != tt.want {
				t.Errorf("gxWentWrong = %q, want %q", got, tt.want)
			}
		})
	}
}
