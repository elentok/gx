// Package followuplist builds the Follow-ups page: each project's open
// follow-ups by where their judge stands, and the follow-ups a judge decided.
package followuplist

import (
	"cmp"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/server/judgepace"
	"github.com/elentok/gx/server/judges"
	wirelist "github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// Projects reads a project's loaded epics.
type Projects interface {
	Epics(project string) ([]tickets.Epic, error)
}

// Judges answers what only the judges package knows.
type Judges interface {
	// Failure reports whether the follow-up with this current judge failed, and why,
	// reading the judge from its project's loaded epics.
	Failure(currentJudge string, epics []tickets.Epic) (reason string, failed bool, err error)
}

// Lister reads the Follow-ups page. A nil Log drops the warnings.
type Lister struct {
	ProjectCache *tickets.ProjectCache
	Projects     Projects
	Judges       Judges
	// WaitingOn lists the source epics that still hold a judge back.
	WaitingOn func(sources []string) []string
	// Pace returns the Judge pace's asker for one List call. Nil means no pace.
	Pace func() func(judge tickets.Address, t tickets.Ticket) judgepace.Answer
	Log  *slog.Logger
}

// List returns the page q selects. A project that cannot be read is left out.
func (l *Lister) List(q wirelist.FollowUpQuery) (wirelist.FollowUpList, error) {
	dirs, err := l.ProjectCache.Dirs()
	if err != nil {
		return wirelist.FollowUpList{}, err
	}
	out := wirelist.FollowUpList{
		Asking: []wirelist.FollowUpRow{}, Failed: []wirelist.FollowUpRow{},
		Judging: []wirelist.FollowUpRow{}, Waiting: []wirelist.FollowUpRow{},
		Results: []wirelist.FollowUpResult{}, Projects: []string{}, ReadyEpics: []wirelist.ReadyEpicCount{},
	}
	var results []wirelist.FollowUpResult
	pace := func(tickets.Address, tickets.Ticket) judgepace.Answer { return judgepace.Answer{} }
	if l.Pace != nil {
		pace = l.Pace()
	}
	for _, dir := range dirs {
		project := l.ProjectCache.Name(dir)
		epics, err := l.Projects.Epics(project)
		if err != nil {
			if l.Log != nil {
				l.Log.Warn("follow-ups list: read project", "project", project, "err", err)
			}
			continue
		}
		open, closed := l.read(project, epics, pace)
		if len(open) > 0 || len(closed) > 0 {
			out.Projects = append(out.Projects, project)
		}
		if len(q.Projects) > 0 && !slices.Contains(q.Projects, project) {
			continue
		}
		for _, r := range open {
			switch r.State {
			case wirelist.FollowUpStateAsking:
				out.Asking = append(out.Asking, r)
			case wirelist.FollowUpStateFailed:
				out.Failed = append(out.Failed, r)
			case wirelist.FollowUpStateJudging:
				out.Judging = append(out.Judging, r)
			case wirelist.FollowUpStateWaiting:
				out.Waiting = append(out.Waiting, r)
			}
		}
		results = append(results, closed...)
		out.ReadyEpics = append(out.ReadyEpics, readyCounts(project, epics)...)
	}
	slices.Sort(out.Projects)
	for _, g := range [][]wirelist.FollowUpRow{out.Asking, out.Failed, out.Judging, out.Waiting} {
		slices.SortFunc(g, func(a, b wirelist.FollowUpRow) int {
			return cmp.Or(a.Since.Compare(b.Since), cmp.Compare(a.Address, b.Address))
		})
	}
	slices.SortFunc(results, func(a, b wirelist.FollowUpResult) int {
		return cmp.Or(b.At.Compare(a.At), cmp.Compare(a.Address, b.Address))
	})
	out.ResultTotal = len(results)
	// Appended, not sliced: a nil `results` sliced stays nil and encodes as null.
	out.Results = append(out.Results, results[:min(len(results), cmp.Or(q.Limit, wirelist.FollowUpDefaultLimit))]...)
	out.Questions, out.Failures = len(out.Asking), len(out.Failed)
	out.InProgress = len(out.Judging) + len(out.Waiting)
	return out, nil
}

// read lists a project's open follow-ups, and its results: the archived
// follow-ups a judge decided and the ones a judge moved to a backlog.
func (l *Lister) read(project string, epics []tickets.Epic, pace func(tickets.Address, tickets.Ticket) judgepace.Answer) (open []wirelist.FollowUpRow, results []wirelist.FollowUpResult) {
	for _, e := range epics {
		for _, t := range e.Tickets {
			addr := tickets.Address{Project: project, Epic: e.Name, ID: t.DisplayNumber()}
			switch {
			case e.Name == tickets.FollowUpsEpic:
				if row, ok := l.openRow(addr, t, epics, pace); ok {
					open = append(open, row)
				}
			case e.Name == tickets.ArchivedFollowUpsEpic:
				if r, ok := archivedResult(addr, t, epics); ok {
					results = append(results, r)
				}
			case e.IsBacklog:
				if r, ok := backlogResult(addr, t); ok {
					results = append(results, r)
				}
			}
		}
	}
	return open, results
}

// openRow is the row of an open follow-up, ok false for one that is claimed, that
// a judge already decided, or whose file cannot be read. The file is read again:
// the loaded epics may be older than the last judge's write.
func (l *Lister) openRow(addr tickets.Address, t tickets.Ticket, epics []tickets.Epic, pace func(tickets.Address, tickets.Ticket) judgepace.Answer) (wirelist.FollowUpRow, bool) {
	tk, err := schema.ParseTicket(t.FilePath())
	if err != nil || (tk.Status != schema.StatusDraft && tk.Status != schema.StatusOpen) {
		return wirelist.FollowUpRow{}, false
	}
	row := wirelist.FollowUpRow{Address: addr.String(), Project: addr.Project, Title: t.Title, Problem: firstParagraph(schema.Section(t.Body, "Problem")), Judge: tk.CurrentJudge}
	switch {
	case tk.CurrentJudge != "" && tk.JudgeState == schema.JudgeStateAsking && tk.JudgeResult == schema.JudgeResultQuestion:
		events, err := ticketlog.ReadLog(t.FilePath())
		if err != nil {
			return wirelist.FollowUpRow{}, false
		}
		asked, ok := judges.LastQuestion(events)
		if !ok {
			return wirelist.FollowUpRow{}, false
		}
		row.State = wirelist.FollowUpStateAsking
		row.Since = lastResultTime(events)
		row.Question = &wirelist.FollowUpQuestion{
			Text: asked.Question.Text, Options: append([]string{}, asked.Question.Options...), Recommended: asked.Question.Recommended,
		}
	case tk.CurrentJudge != "" && tk.JudgeResult == "":
		reason, failed, err := l.Judges.Failure(tk.CurrentJudge, epics)
		judge := findJudge(tk.CurrentJudge, epics)
		row.State, row.Since = wirelist.FollowUpStateJudging, judgeTime(judge)
		// The scan writes current_judge when it creates the judge, before the
		// judge limit lets it be claimed, so an unclaimed judge is queued.
		if s := schema.Status(judge.Status); s == schema.StatusOpen || s == schema.StatusDraft {
			row.State, row.Since = wirelist.FollowUpStateWaiting, tk.CreatedAt
		}
		if err == nil && failed {
			row.State, row.Reason = wirelist.FollowUpStateFailed, reason
		}
		if row.State == wirelist.FollowUpStateWaiting {
			if judgeAddr, err := tickets.ParseAddress(tk.CurrentJudge, tickets.AddressContext{}); err == nil {
				if a := pace(judgeAddr, judge); a.Held {
					row.PaceCause, row.NextStart = a.Cause, a.Next
				}
			}
		}
	case tk.CurrentJudge == "" && tk.JudgeResult == "":
		row.State, row.Since = wirelist.FollowUpStateWaiting, tk.CreatedAt
		row.WaitingOn = l.WaitingOn(tk.SourceEpics)
	default:
		return wirelist.FollowUpRow{}, false
	}
	return row, true
}

func firstParagraph(text string) string {
	para, _, _ := strings.Cut(text, "\n\n")
	return strings.Join(strings.Fields(para), " ")
}

func lastResultTime(events []ticketlog.LogEvent) time.Time {
	for _, ev := range slices.Backward(events) {
		if ev.Type == ticketlog.EventJudgeResult {
			return ev.TS
		}
	}
	return time.Time{}
}

// findJudge locates the judge one-off at address among epics, zero when it is gone.
func findJudge(address string, epics []tickets.Epic) tickets.Ticket {
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return tickets.Ticket{}
	}
	for _, e := range epics {
		if e.Name != tickets.OneOffsEpic {
			continue
		}
		for _, t := range e.Tickets {
			if t.DisplayNumber() == addr.ID {
				return t
			}
		}
	}
	return tickets.Ticket{}
}

func judgeTime(t tickets.Ticket) time.Time {
	return cmp.Or(t.CancelledAt, t.ClaimedAt, t.CreatedAt)
}

var outcomes = map[string]wirelist.FollowUpOutcome{
	"fixed":        wirelist.FollowUpOutcomeFixed,
	"duplicate":    wirelist.FollowUpOutcomeDuplicate,
	"obsolete":     wirelist.FollowUpOutcomeObsolete,
	"not-worth-it": wirelist.FollowUpOutcomeNotWorthIt,
}

// archivedResult is the result of an archived follow-up a judge decided. One the
// person took over before a result, and one closed with no judge, are not results.
func archivedResult(addr tickets.Address, t tickets.Ticket, epics []tickets.Epic) (wirelist.FollowUpResult, bool) {
	tk, err := schema.ParseTicket(t.FilePath())
	if err != nil || tk.JudgeResult == "" {
		return wirelist.FollowUpResult{}, false
	}
	r := wirelist.FollowUpResult{
		Address: addr.String(), Project: addr.Project, Title: t.Title,
		At: cmp.Or(t.FinishedAt(), t.CreatedAt),
	}
	res := schema.ParseResolution(t.Body)
	reason := res.Reason
	if outcome, ok := outcomes[reason]; ok {
		r.Outcome = outcome
		r.Reopenable = outcome != wirelist.FollowUpOutcomeNotWorthIt
		r.Detail = cmp.Or(res.Note, lastEvidence(t.FilePath()))
		return r, true
	}
	if reason != "promoted" || tk.JudgeResult != schema.JudgeResultReady {
		return wirelist.FollowUpResult{}, false
	}
	r.Outcome = wirelist.FollowUpOutcomeReady
	r.Ticket, r.DecidedByAgent = readyTicketOf(addr, t, epics)
	r.Detail = r.Ticket
	return r, true
}

// backlogResult is a follow-up a judge moved to a backlog, kept with its judge fields.
func backlogResult(addr tickets.Address, t tickets.Ticket) (wirelist.FollowUpResult, bool) {
	tk, err := schema.ParseTicket(t.FilePath())
	if err != nil || tk.JudgeResult == "" {
		return wirelist.FollowUpResult{}, false
	}
	return wirelist.FollowUpResult{
		Address: addr.String(), Project: addr.Project, Title: t.Title, Outcome: wirelist.FollowUpOutcomeBacklog,
		At: cmp.Or(t.FinishedAt(), t.CreatedAt), Detail: addr.String(), Ticket: addr.String(),
	}, true
}

// readyTicketOf finds the ready ticket made from an archived follow-up, and
// whether its judge made decisions alone.
func readyTicketOf(addr tickets.Address, t tickets.Ticket, epics []tickets.Epic) (string, bool) {
	names := append(tickets.NamedAddresses(t), addr.String())
	for _, e := range epics {
		if !e.ReadyFollowUps {
			continue
		}
		for _, rt := range e.Tickets {
			if !slices.ContainsFunc(names, rt.OriginalAddress.Has) {
				continue
			}
			decisions := readyepic.Decisions(rt.Body)
			decided := slices.ContainsFunc(names, func(n string) bool { return len(decisions[n]) > 0 })
			return tickets.Address{Project: addr.Project, Epic: e.Name, ID: rt.DisplayNumber()}.String(), decided
		}
	}
	return "", false
}

// readyCounts lists a project's Ready epic that is not queued yet, with the
// distinct follow-ups its ready tickets came from. A project with none has no entry.
func readyCounts(project string, epics []tickets.Epic) []wirelist.ReadyEpicCount {
	var out []wirelist.ReadyEpicCount
	for _, e := range epics {
		if !e.ReadyFollowUps || !e.QueuedAt.IsZero() {
			continue
		}
		seen := map[string]bool{}
		for _, t := range e.Tickets {
			if t.Type == string(schema.TypeCodeReview) {
				continue
			}
			for _, a := range t.OriginalAddress {
				seen[a] = true
			}
		}
		if len(seen) > 0 {
			out = append(out, wirelist.ReadyEpicCount{Project: project, Address: project + ":" + e.Name, FollowUps: len(seen)})
		}
	}
	return out
}

// lastEvidence is the evidence of the last result a judge logged on the follow-up.
func lastEvidence(path string) string {
	events, err := ticketlog.ReadLog(path)
	if err != nil {
		return ""
	}
	for _, ev := range slices.Backward(events) {
		if ev.Type != ticketlog.EventJudgeResult {
			continue
		}
		var res struct {
			Evidence string `json:"evidence"`
		}
		if json.Unmarshal(ev.Result, &res) == nil {
			return res.Evidence
		}
	}
	return ""
}
