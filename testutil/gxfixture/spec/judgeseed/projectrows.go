package judgeseed

import (
	"encoding/json"
	"time"

	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets/ticketlog"
)

// QuestionTitle is the title of the asking follow-up AddProjectRows seeds.
const QuestionTitle = "add a retry limit to the poller after a rate limit error"

// AddProjectRows seeds the judge rows of one project, in the Follow-ups list:
// a question, a failure, a judging row and three follow-ups waiting on the
// project's ready-follow-ups epic, which the caller seeds. The project's
// one-offs epic is put on the queue, so its running judge is claimed.
// Unlike Scenario, it adds to sc and leaves the rest of it alone.
func AddProjectRows(sc *spec.Scenario, project string) {
	now := time.Now()
	ago := func(d time.Duration) string { return stamp(now.Add(-d)) }
	judgeAddr := func(id string) string { return project + ":" + oneOffs + "/" + id }
	followAddr := func(id string) string { return project + ":" + followUps + "/" + id }
	judge := func(id, followUpID string, opts servertest.TicketOpts) spec.Ticket {
		opts.Type = "judge"
		return spec.Ticket{ID: id, Slug: "judge-" + followUpID, Opts: opts}
	}
	asking := func(id, title, judgeID string) followUp {
		return followUp{id, title, "The poller retries a rate-limited call forever.",
			servertest.TicketOpts{CurrentJudge: judgeAddr(judgeID), JudgeState: "asking", JudgeResult: "question", CreatedAt: ago(time.Hour)}}
	}
	judging := func(id, title, judgeID string, created time.Duration) followUp {
		return followUp{id, title, "The follow-up is being judged.", servertest.TicketOpts{CurrentJudge: judgeAddr(judgeID), CreatedAt: ago(created)}}
	}
	waiting := func(id, title string, filed time.Duration) followUp {
		return followUp{id, title, "The follow-up waits for the ready epic.",
			servertest.TicketOpts{SourceEpics: []string{project + ":" + ReadyEpic}, CreatedAt: ago(filed)}}
	}
	ups := []followUp{
		asking("2001", QuestionTitle, "01"),
		judging("2002", "Stats page shows the cost twice", "02", 40*time.Minute),
		judging("2003", "Archive filter resets on Back", "03", 30*time.Minute),
		waiting("2004", "Sidebar swipe fights the diff scroll", 4*time.Minute),
		waiting("2005", "Retry on a Schedule run does nothing", 3*time.Minute),
		waiting("2006", "Disk strip stays after cleanup", 2*time.Minute),
	}
	var tickets []spec.Ticket
	for _, f := range ups {
		tickets = append(tickets, f.ticket())
	}
	raw, _ := json.Marshal(wirejudges.Result{
		Result: wirejudges.ResultReadyQuestion,
		Question: &wirejudges.Question{
			Text:        "Should the poller stop after a fixed number of retries?",
			Options:     []string{"Stop after five retries", "Retry until the limit resets"},
			Recommended: "Stop after five retries",
		},
	})
	if sc.TicketLogs == nil {
		sc.TicketLogs = map[string][]ticketlog.LogEvent{}
	}
	sc.TicketLogs[followAddr("2001")] = []ticketlog.LogEvent{{Type: ticketlog.EventJudgeResult, By: judgeAddr("01"), TS: now.Add(-5 * time.Minute), Result: raw}}
	sc.Epics = append(sc.Epics,
		spec.Epic{Project: project, Name: followUps, Tickets: tickets},
		spec.Epic{Project: project, Name: oneOffs, Tickets: []spec.Ticket{
			judge("01", "2001", servertest.TicketOpts{Status: "done", Commitless: true, CreatedAt: ago(10 * time.Minute), ClaimedAt: ago(10 * time.Minute), DoneAt: ago(7 * time.Minute)}),
			judge("02", "2002", servertest.TicketOpts{PauseReason: "retry-exhausted", CreatedAt: ago(25 * time.Minute)}),
			judge("03", "2003", servertest.TicketOpts{CreatedAt: ago(9 * time.Minute)}),
		}},
	)
	sc.Judges = append(sc.Judges,
		spec.JudgeSeed{Judge: judgeAddr("01"), FollowUp: followAddr("2001")},
		spec.JudgeSeed{Judge: judgeAddr("02"), FollowUp: followAddr("2002")},
		spec.JudgeSeed{Judge: judgeAddr("03"), FollowUp: followAddr("2003")},
	)
	if sc.Judge == nil {
		sc.Judge = &judgeplay.Config{Scripts: map[string]judgeplay.Script{}}
	}
	sc.Judge.Scripts[judgeAddr("03")] = judgeplay.Script{Hold: true, Record: spec.RootToken + "/judge-" + project + "-2003.jsonl"}
	sc.Queue = append(sc.Queue, project+":"+oneOffs)
}
