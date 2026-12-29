// Package judgeseed builds the judge fixture scenario: the Follow-ups page, its
// Judges and the Ready epic. It lives outside the spec package to keep that
// package under its sizeguard limit.
package judgeseed

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// Shapes are the --shape names of the judge scenario; the first is the default.
var Shapes = []string{"board", "empty", "queued", "run", "batch", "source", "upgrade"}

// Names the judge flows look at.
const (
	Project      = "gx"
	OtherProject = "dotfiles"
	// ReadyEpic is the Ready epic of Project; WebPerf is the working epic two
	// waiting follow-ups come from.
	ReadyEpic = "ready-follow-ups"
	WebPerf   = "web-perf"
	Backlog   = "ideas"
	// ResearchTitle is the done research One-off.
	ResearchTitle = "Why does the TUI redraw while idle?"
)

const followUps, archived, oneOffs = "follow-ups", "follow-ups-archived", "one-offs"

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// followUp is one follow-up file, before it is placed in an epic.
type followUp struct {
	id, title, problem string
	opts               servertest.TicketOpts
}

func (f followUp) ticket() spec.Ticket {
	opts := f.opts
	opts.Title = f.title
	opts.Sections = "## Problem\n\n" + f.problem + "\n" + opts.Sections
	return spec.Ticket{ID: f.id, Slug: "f" + f.id, Opts: opts}
}

// Scenario is the judge scenario in the given shape.
func Scenario(shape string) (spec.Scenario, bool) {
	if !slices.Contains(Shapes, shape) {
		return spec.Scenario{}, false
	}
	switch shape {
	case "run":
		return runScenario(), true
	case "batch":
		return batchScenario(), true
	case "source":
		return sourceScenario(), true
	case "upgrade":
		return upgradeScenario(), true
	}
	now := time.Now()
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	sc := spec.Scenario{
		Hold: true, Projects: []string{Project, OtherProject},
		EpicMeta: map[string]string{}, EpicBody: map[string]string{}, TicketLogs: map[string][]ticketlog.LogEvent{},
		Queue: []string{Project + ":" + WebPerf},
	}
	sc.Epics = []spec.Epic{webPerf(ago)}
	sc.EpicMeta[Project+":"+WebPerf] = "status: open\nkind: loop\n"
	if shape == "empty" {
		return sc, true
	}

	// Judges. The two running ones are the oldest open judge tickets: the judge
	// limit claims oldest first, so the newest stays queued.
	ask := func(judge, id string, at time.Time, text string) {
		raw, _ := json.Marshal(wirejudges.Result{
			Result:   wirejudges.ResultReadyQuestion,
			Question: &wirejudges.Question{Text: text, Options: []string{"Count them, and say so under the total", "Leave them out everywhere", "Show them as a separate line"}, Recommended: "Count them, and say so under the total"},
		})
		sc.TicketLogs[Project+":"+followUps+"/"+id] = []ticketlog.LogEvent{{Type: ticketlog.EventJudgeResult, By: judge, TS: at, Result: raw}}
	}
	judgeTicket := func(id, followUpID string, opts servertest.TicketOpts) spec.Ticket {
		opts.Type = "judge"
		return spec.Ticket{ID: id, Slug: "judge-" + followUpID, Opts: opts}
	}
	doneJudge := func(id, followUpID string, created time.Time) spec.Ticket {
		return judgeTicket(id, followUpID, servertest.TicketOpts{Status: "done", Commitless: true, CreatedAt: stamp(created), ClaimedAt: stamp(created), DoneAt: stamp(created.Add(3 * time.Minute))})
	}
	openJudge := func(id, followUpID string, created time.Time) spec.Ticket {
		return judgeTicket(id, followUpID, servertest.TicketOpts{CreatedAt: stamp(created)})
	}
	gxJudge := func(n string) string { return Project + ":" + oneOffs + "/" + n }
	gxOneOffs := []spec.Ticket{
		{ID: "01", Slug: "tui-redraw", Opts: servertest.TicketOpts{Type: "research", Title: ResearchTitle, Status: "done", Commitless: true, CreatedAt: stamp(ago(5 * time.Hour)), ClaimedAt: stamp(ago(5 * time.Hour)), DoneAt: stamp(ago(4 * time.Hour))}},
		doneJudge("02", "1052", ago(12*time.Minute)),
		doneJudge("03", "1053", ago(8*time.Minute)),
		judgeTicket("04", "1054", servertest.TicketOpts{PauseReason: "retry-exhausted", CreatedAt: stamp(ago(25 * time.Minute))}),
		openJudge("05", "1055", ago(10*time.Minute)),
		openJudge("07", "1056", ago(5*time.Minute)),
		openJudge("08", "1059", ago(90*time.Second)),
		openJudge("09", "1060", ago(30*time.Second)),
	}
	sc.Judges = []spec.JudgeSeed{
		{Judge: gxJudge("02"), FollowUp: Project + ":" + followUps + "/1052"},
		{Judge: gxJudge("03"), FollowUp: Project + ":" + followUps + "/1053"},
		{Judge: gxJudge("04"), FollowUp: Project + ":" + followUps + "/1054"},
		{Judge: gxJudge("05"), FollowUp: Project + ":" + followUps + "/1055"},
		{Judge: gxJudge("07"), FollowUp: Project + ":" + followUps + "/1056"},
		{Judge: gxJudge("08"), FollowUp: Project + ":" + followUps + "/1059"},
		{Judge: gxJudge("09"), FollowUp: Project + ":" + followUps + "/1060"},
		{Judge: OtherProject + ":" + oneOffs + "/01", FollowUp: OtherProject + ":" + followUps + "/2001"},
	}
	record := func(name string) string { return spec.RootToken + "/judge-" + name + ".jsonl" }
	sc.Judge = &judgeplay.Config{Scripts: map[string]judgeplay.Script{
		gxJudge("05"):                        {Hold: true, Record: record("1055")},
		OtherProject + ":" + oneOffs + "/01": {Hold: true, Record: record("2001")},
	}}
	// Judges of urgent follow-ups start first, older first inside each class, so
	// gx 05 and the dotfiles judge get the two slots only while the dotfiles
	// follow-up is urgent too.
	sc.Queue = append(sc.Queue, OtherProject+":"+oneOffs, Project+":"+oneOffs)

	sc.Epics = append(sc.Epics,
		spec.Epic{Project: Project, Name: oneOffs, Tickets: gxOneOffs},
		spec.Epic{Project: OtherProject, Name: oneOffs, Tickets: []spec.Ticket{
			judgeTicket("01", "2001", servertest.TicketOpts{CreatedAt: stamp(ago(9 * time.Minute))}),
		}},
	)
	asking := func(id, title, problem, judge string) followUp {
		return followUp{id, title, problem, servertest.TicketOpts{CurrentJudge: judge, JudgeState: "asking", JudgeResult: "question", CreatedAt: stamp(ago(time.Hour))}}
	}
	waiting := func(id, title, problem string, filed time.Duration, from ...string) followUp {
		return followUp{id, title, problem, servertest.TicketOpts{SourceEpics: from, CreatedAt: stamp(ago(filed))}}
	}
	judging := func(id, title, problem, judge string) followUp {
		return followUp{id, title, problem, servertest.TicketOpts{CurrentJudge: judge, CreatedAt: stamp(ago(30 * time.Minute))}}
	}
	gxUps := []followUp{
		asking("1052", "Stats page counts cancelled tickets in the cost",
			"The Stats totals include the cost of cancelled tickets. The epic page leaves them out, so the two numbers differ.", gxJudge("02")),
		asking("1053", "A Waiting epic hides the name of its blocker",
			"The epic page says Waiting but not which epic it waits on.", gxJudge("03")),
		judging("1054", "Archive page loses its filter on Back", "Going Back from an epic resets the Archive filter.", gxJudge("04")),
		judging("1055", "Question card loses its note after a reconnect", "A note typed into a question card is gone after the page reconnects.", gxJudge("05")),
		waiting("1056", "Sidebar swipe fights the diff page scroll", "On a phone, a swipe on the diff page opens the sidebar instead of scrolling.", 4*time.Minute),
		waiting("1057", "Retry on a Schedule run does nothing", "The Retry button of a failed Schedule run has no effect.", 2*time.Minute, Project+":"+WebPerf),
		waiting("1058", "Disk strip stays after cleanup frees space", "The disk strip keeps showing after a cleanup freed space.", time.Minute, Project+":"+WebPerf),
		waiting("1059", "Log view drops the last line of a finished run", "The last line of a finished run is missing from its log view.", 90*time.Second),
		waiting("1060", "Search box opens with the last query still in it", "Opening search again shows the old query instead of an empty box.", 30*time.Second),
	}
	// The failed judge ticket is paused, so the follow-up reads as failed; the
	// queued judge's follow-up has no current judge yet, so it waits.
	var gxTickets []spec.Ticket
	for _, f := range gxUps {
		f.opts.UrgentMark = storedMark(urgentMarks[f.id])
		gxTickets = append(gxTickets, f.ticket())
	}
	ask(gxJudge("02"), "1052", ago(6*time.Minute), "Should the Stats totals count cancelled tickets?")
	ask(gxJudge("03"), "1053", ago(2*time.Minute), "Should the epic page name the blocker?")
	backup := judging("2001", "Backup script skips files with spaces in the name", "The backup script drops any file whose name holds a space.", OtherProject+":"+oneOffs+"/01")
	backup.opts.UrgentMark = storedMark(schema.PersonUrgentMark())
	sc.Epics = append(sc.Epics,
		spec.Epic{Project: Project, Name: followUps, Tickets: gxTickets},
		spec.Epic{Project: OtherProject, Name: followUps, Tickets: []spec.Ticket{backup.ticket()}},
	)
	addResults(&sc, ago)
	addReadyEpic(&sc, shape, now)
	if shape == "queued" {
		// Two judges fill both slots, so the queued Ready epic waits for one.
		sc.Config = []string{"execution-queue.max-agents=2"}
		sc.Queue = append(sc.Queue, Project+":"+ReadyEpic)
	}
	return sc, true
}
