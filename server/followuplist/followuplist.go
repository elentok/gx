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
	// Pace returns the Judge pace's asker for one List call.
	Pace func() judgepace.Asker
	Log  *slog.Logger
}

// List returns the page q selects. A project that cannot be read is left out.
func (l *Lister) List(q wirelist.FollowUpQuery) (wirelist.FollowUpList, error) {
	return l.build(q, true)
}

// Open returns only the open groups and the Ready epic counts, built by the
// same code as List, for every project. It looks at no archived or backlog ticket.
func (l *Lister) Open() (wirelist.FollowUpList, error) {
	return l.build(wirelist.FollowUpQuery{}, false)
}

func (l *Lister) build(q wirelist.FollowUpQuery, withResults bool) (wirelist.FollowUpList, error) {
	dirs, err := l.ProjectCache.Dirs()
	if err != nil {
		return wirelist.FollowUpList{}, err
	}
	out := wirelist.FollowUpList{
		Asking: []wirelist.FollowUpRow{}, Failed: []wirelist.FollowUpRow{},
		Judging: []wirelist.FollowUpRow{}, Waiting: []wirelist.FollowUpRow{},
		Results: []wirelist.FollowUpResult{}, Projects: []string{}, ReadyEpics: []wirelist.ReadyEpicCount{},
	}
	var results []pendingResult
	text := strings.ToLower(strings.TrimSpace(q.Text))
	pace := l.Pace()
	for _, dir := range dirs {
		project := l.ProjectCache.Name(dir)
		epics, err := l.Projects.Epics(project)
		if err != nil {
			if l.Log != nil {
				l.Log.Warn("follow-ups list: read project", "project", project, "err", err)
			}
			continue
		}
		open, closed := l.read(project, epics, pace, withResults)
		if len(open) > 0 || len(closed) > 0 {
			out.Projects = append(out.Projects, project)
		}
		if len(q.Projects) > 0 && !slices.Contains(q.Projects, project) {
			continue
		}
		for _, r := range open {
			// Counted before the text filter, which does not narrow the counts.
			var group *[]wirelist.FollowUpRow
			switch r.State {
			case wirelist.FollowUpStateAsking:
				group = &out.Asking
				out.Questions++
			case wirelist.FollowUpStateFailed:
				group = &out.Failed
				out.Failures++
			case wirelist.FollowUpStateJudging:
				group = &out.Judging
				out.InProgress++
			case wirelist.FollowUpStateWaiting:
				group = &out.Waiting
				out.InProgress++
			}
			if matchesText(text, r.Title, r.Address) {
				*group = append(*group, r)
			}
		}
		for _, p := range closed {
			if matchesText(text, p.Title, p.Address) {
				results = append(results, p)
			}
		}
		out.ReadyEpics = append(out.ReadyEpics, readyCounts(project, epics)...)
	}
	slices.Sort(out.Projects)
	for _, g := range [][]wirelist.FollowUpRow{out.Asking, out.Failed, out.Judging} {
		slices.SortFunc(g, oldestFirst)
	}
	// Waiting is the order Judges start in, so the urgent ones lead it.
	slices.SortFunc(out.Waiting, func(a, b wirelist.FollowUpRow) int {
		return cmp.Or(urgentFirst(a, b), oldestFirst(a, b))
	})
	slices.SortFunc(results, func(a, b pendingResult) int {
		return cmp.Or(b.At.Compare(a.At), cmp.Compare(a.Address, b.Address))
	})
	out.ResultTotal = len(results)
	// Only the kept results get their log read and Ready ticket lookup.
	for _, p := range results[:min(len(results), cmp.Or(q.Limit, wirelist.FollowUpDefaultLimit))] {
		out.Results = append(out.Results, p.fill())
	}
	return out, nil
}

func oldestFirst(a, b wirelist.FollowUpRow) int {
	return cmp.Or(a.Since.Compare(b.Since), cmp.Compare(a.Address, b.Address))
}

func urgentFirst(a, b wirelist.FollowUpRow) int {
	switch {
	case a.Urgent == b.Urgent:
		return 0
	case a.Urgent:
		return -1
	}
	return 1
}

// matchesText reports whether the title or the follow-up number, the last
// segment of address, contains text, which is lower case. "" matches all.
func matchesText(text, title, address string) bool {
	number := address[strings.LastIndex(address, "/")+1:]
	return strings.Contains(strings.ToLower(title), text) || strings.Contains(strings.ToLower(number), text)
}

// read lists a project's open follow-ups, and its results: the archived
// follow-ups a judge decided and the ones a judge moved to a backlog.
// With withResults false it skips the archived and backlog tickets.
func (l *Lister) read(project string, epics []tickets.Epic, pace judgepace.Asker, withResults bool) (open []wirelist.FollowUpRow, results []pendingResult) {
	for _, e := range epics {
		if !withResults && e.Name != tickets.FollowUpsEpic {
			continue
		}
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
func (l *Lister) openRow(addr tickets.Address, t tickets.Ticket, epics []tickets.Epic, pace judgepace.Asker) (wirelist.FollowUpRow, bool) {
	tk, err := parsed.parse(t.FilePath())
	if err != nil || (tk.Status != schema.StatusDraft && tk.Status != schema.StatusOpen) {
		return wirelist.FollowUpRow{}, false
	}
	row := wirelist.FollowUpRow{Address: addr.String(), Project: addr.Project, Title: t.Title, Problem: firstParagraph(schema.Section(t.Body, "Problem")), Judge: tk.CurrentJudge}
	row.Urgent, row.UrgentBy, row.UrgentReason = tk.Urgent(), wirelist.FollowUpUrgentBy(tk.UrgentSetBy()), tk.UrgentReason()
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
func archivedResult(addr tickets.Address, t tickets.Ticket, epics []tickets.Epic) (pendingResult, bool) {
	if t.JudgeResult == "" {
		return pendingResult{}, false
	}
	p := pendingResult{
		FollowUpResult: wirelist.FollowUpResult{
			Address: addr.String(), Project: addr.Project, Title: t.Title,
			At: cmp.Or(t.FinishedAt(), t.CreatedAt),
		},
		addr: addr, t: t, epics: epics,
	}
	res := schema.ParseResolution(t.Body)
	if outcome, ok := outcomes[res.Reason]; ok {
		p.Outcome = outcome
		p.Reopenable = outcome != wirelist.FollowUpOutcomeNotWorthIt
		p.Detail = res.Note
		return p, true
	}
	if res.Reason != "promoted" || t.JudgeResult != schema.JudgeResultReady {
		return pendingResult{}, false
	}
	p.Outcome, p.ready = wirelist.FollowUpOutcomeReady, true
	return p, true
}

// backlogResult is a follow-up a judge moved to a backlog, kept with its judge fields.
func backlogResult(addr tickets.Address, t tickets.Ticket) (pendingResult, bool) {
	if t.JudgeResult == "" {
		return pendingResult{}, false
	}
	return pendingResult{FollowUpResult: wirelist.FollowUpResult{
		Address: addr.String(), Project: addr.Project, Title: t.Title, Outcome: wirelist.FollowUpOutcomeBacklog,
		At: cmp.Or(t.FinishedAt(), t.CreatedAt), Detail: addr.String(), Ticket: addr.String(),
	}}, true
}

// pendingResult is a result whose outcome and time are decided, so it can be
// sorted and counted before the work that only a shown result needs.
type pendingResult struct {
	wirelist.FollowUpResult
	addr  tickets.Address
	t     tickets.Ticket
	epics []tickets.Epic
	// ready marks a promoted follow-up whose Ready ticket is still to be found.
	ready bool
}

// fill adds what only a shown result needs: the Ready ticket of a promoted
// follow-up, or the last evidence of a close with no note.
func (p pendingResult) fill() wirelist.FollowUpResult {
	r := p.FollowUpResult
	switch {
	case p.ready:
		r.Ticket, r.DecidedByAgent = readyTicketOf(p.addr, p.t, p.epics)
		r.Detail = r.Ticket
	case r.Detail == "" && r.Outcome != wirelist.FollowUpOutcomeBacklog:
		r.Detail = lastEvidence(p.t.FilePath())
	}
	return r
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
