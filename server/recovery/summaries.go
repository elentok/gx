package recovery

import (
	"cmp"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// GxSummaryLabel marks an Iteration summaries entry gx wrote, as opposed to
// the agent's own.
const GxSummaryLabel = "gx"

// SummariesNote lists a ticket's earlier iteration summaries for a relaunched
// session's prompt. A ticket with none gets no note. Verify tickets get their
// Verified entries from VerifyResumeNote.
func SummariesNote(t tickets.Ticket) string {
	raw, err := os.ReadFile(t.Path)
	if err != nil {
		return ""
	}
	summaries := schema.ParseIterationSummaries(schema.ParseBody(string(raw)))
	if len(summaries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Earlier iterations of this ticket left these summaries (## Iteration summaries):")
	for _, s := range summaries {
		fmt.Fprintf(&b, "\n- %s (%s): did: %s; went wrong: %s; decisions: %s; left: %s",
			s.SessionID, s.Label, s.Did, s.WentWrong, s.Decisions, s.Left)
	}
	return b.String()
}

// RecordGxSummary appends gx's own entry to the ticket's Iteration summaries:
// what gx did since its previous entry (see countGxEvents), read from the
// epic's run log, and a context overrun measured from the session transcript (homes and cwd locate
// it). It never fails an iteration, so the caller may ignore the error.
func RecordGxSummary(scratchDir string, addr tickets.Address, ticketPath string, homes metrics.SessionHomes, cwd, sessionID string, now time.Time) error {
	evs, _, err := runlog.ReadEvents(scratchDir, addr.Epic)
	if err != nil {
		return err
	}
	return schema.UpdateTicketWithBody(ticketPath, func(t *schema.Ticket, body *string) {
		var since time.Time
		for _, s := range schema.ParseIterationSummaries(*body) {
			if s.Label == GxSummaryLabel && s.Time.After(since) {
				since = s.Time
			}
		}
		c := countGxEvents(evs, addr.ID, since)
		wentWrong := gxWentWrong(c)
		if o, over := metrics.LiveOverrun(homes, cwd, t.SessionIDs, t.ExpectedContextWindow); over {
			overrun := "context overrun: " + o.String()
			if wentWrong == noneRecorded {
				wentWrong = overrun
			} else {
				wentWrong += ", " + overrun
			}
		}
		*body = schema.AppendIterationSummary(*body, schema.IterationSummary{
			SessionID: cmp.Or(sessionID, "unknown"),
			Time:      now,
			Label:     GxSummaryLabel,
			Did:       gxDid(c),
			WentWrong: wentWrong,
			Decisions: "none",
			Left:      "none",
		})
	})
}

// gxCounts is how often gx acted on one ticket since a point in time.
// enterResends and answerRelaunches are the routine subsets of resends and
// relaunches: gx did them, but nothing went wrong.
type gxCounts struct {
	resends, nudges, relaunches, holders                          int
	enterResends, answerRelaunches                                int
	launchFailures, escalations, finishBlocks, refreshes, retries int
}

// countGxEvents counts the events of ticket id after since and after its latest
// start-over. evs is in run-log order, so a start-over drops what came before.
func countGxEvents(evs []runlog.Event, id string, since time.Time) gxCounts {
	var c gxCounts
	// What the next start answers to. Tracked from events before since too: a
	// question can be older than the previous gx entry.
	var asked, retried bool
	for _, ev := range evs {
		if ev.Ticket != id {
			continue
		}
		answer, resumed := false, false
		switch events.Type(ev.Type) {
		case events.TicketStartedOver:
			asked, retried = false, false
		case events.Paused:
			asked = events.Kind(ev.Kind).AwaitsAnswer()
		case events.HumanRelaunch:
			retried = true
		case events.IterationStarted:
			// A person's retry is already counted by its human-relaunch.
			resumed = ev.Path == "resumed" && !retried
			answer = resumed && asked
			asked, retried = false, false
		}
		if !ev.Time.After(since) {
			continue
		}
		switch events.Type(ev.Type) {
		case events.TicketStartedOver:
			c = gxCounts{}
		case events.PromptNudged:
			c.resends++
			if ev.Reason == string(claudeui.NudgeEnter) {
				c.enterResends++
			}
		case events.Nudged, events.StallNudged:
			c.nudges++
		case events.HumanRelaunch:
			c.relaunches++
		case events.IterationStarted:
			if resumed {
				c.relaunches++
			}
			if answer {
				c.answerRelaunches++
			}
		case events.Reclaimed, events.StalePaneClosed:
			c.holders++
		case events.LaunchFailed:
			c.launchFailures++
		case events.RecoveryEscalated:
			c.escalations++
		case events.FinishBlocked:
			c.finishBlocks++
		case events.SkillsRefreshed:
			c.refreshes++
		case events.LaunchRetried:
			c.retries++
		}
	}
	return c
}

type countPart struct {
	n         int
	one, many string
}

func joinCounts(parts []countPart, none string) string {
	var out []string
	for _, p := range parts {
		if p.n <= 0 {
			continue
		}
		what := p.many
		if p.n == 1 {
			what = p.one
		}
		out = append(out, fmt.Sprintf("%d %s", p.n, what))
	}
	if len(out) == 0 {
		return none
	}
	return strings.Join(out, ", ")
}

// gxDid describes the gx actions counted in c.
func gxDid(c gxCounts) string {
	return joinCounts([]countPart{
		{c.resends, "prompt resend", "prompt resends"},
		{c.nudges, "nudge", "nudges"},
		{c.relaunches, "relaunch", "relaunches"},
		{c.holders, "holder re-adoption or closure", "holder re-adoptions or closures"},
	}, "launched the agent and settled the run")
}

// gxWentWrong lists how often gx had to step in.
func gxWentWrong(c gxCounts) string {
	return joinCounts([]countPart{
		{c.resends - c.enterResends, "prompt resend", "prompt resends"},
		{c.relaunches - c.answerRelaunches, "relaunch", "relaunches"},
		{c.launchFailures, "launch failure", "launch failures"},
		{c.escalations, "recovery escalation", "recovery escalations"},
		{c.finishBlocks, "finish block", "finish blocks"},
		{c.refreshes, "skill refresh", "skill refreshes"},
		{c.retries, "skill retry", "skill retries"},
	}, noneRecorded)
}

const noneRecorded = "none recorded"
