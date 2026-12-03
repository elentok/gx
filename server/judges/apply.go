package judges

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/elentok/gx/conversations"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
	"github.com/elentok/gx/tickets/followupclose"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/tickets/ticketmove"
	"github.com/elentok/gx/tickets/ticketspec"
)

// errNotCurrent stops a save on a follow-up that has another current judge.
var errNotCurrent = errors.New("not the current judge")

// publisher applies a saved result to the ticket store.
type publisher struct {
	d       Deps
	records *Records
	// blockersChanged is set when a publish changed an epic blocker without a
	// rescan, as its caller held a lock; the caller rescans once it is free.
	blockersChanged atomic.Bool
}

// apply saves the result of rec's judge on its follow-up: the whole result in
// the ticket log, then the judge fields on the ticket. CurrentJudge stays set,
// as the asking list reads it. A result that closes the follow-up or sends it to
// a Backlog also moves it, and then nothing is saved unless the move succeeds.
// The caller holds the record lock.
func (p *publisher) apply(rec record, result wirejudges.Result) (wirejudges.Submit, error) {
	var none wirejudges.Submit
	notCurrent := none.Refuse(wirejudges.ReasonNotCurrent,
		fmt.Sprintf("%s is not the current judge of %s", rec.Judge, rec.FollowUp))
	loc, ticket, err := followUpTicket(p.d.Projects, rec)
	var unresolved *tickets.AddressError
	if errors.As(err, &unresolved) {
		return notCurrent, nil
	}
	if err != nil {
		return none, err
	}
	// A closed follow-up's address can go to another ticket, which this covers.
	if ticket.CurrentJudge != rec.Judge {
		return notCurrent, nil
	}
	if ticket.JudgeResult != "" {
		return none.Refuse(wirejudges.ReasonAlreadySubmitted, rec.FollowUp+" already has a result"), nil
	}
	s, err := p.submissionOf(rec, loc.Addr.Project, result)
	if err != nil {
		return none, err
	}
	events, err := ticketlog.ReadLog(loc.Ticket.FilePath())
	if err != nil {
		return none, err
	}
	_, s.asked = LastQuestion(events)
	if reasons := refusals(s, result); len(reasons) > 0 {
		return none.Refuse(wirejudges.ReasonBadResult, refusalText(reasons)), nil
	}
	state, kind := judgeFields(result)
	// One ratio for the saved size and the published windows, so they agree.
	harness := p.d.harnessOf(rec, loc.Addr.Project)
	ratio := p.d.ratio(harness)

	full, err := json.Marshal(result)
	if err != nil {
		return none, err
	}
	save := func(path string) error {
		// The log goes first, so a follow-up with a result always has its full text.
		if _, err := ticketlog.AppendLog(path, ticketlog.LogEvent{
			Type: ticketlog.EventJudgeResult, By: rec.Judge, Result: full,
		}); err != nil {
			return err
		}
		current := false
		if err := schema.UpdateTicket(path, func(tk *schema.Ticket) {
			if current = tk.CurrentJudge == rec.Judge; !current {
				return
			}
			tk.JudgeState, tk.JudgeResult = state, kind
			tk.PlainEstimate, tk.Files = totals(result.Parts)
			tk.ConvertedSize = 0
			for _, p := range result.Parts {
				tk.ConvertedSize += ticketspec.RealWork(p.Estimate, ratio)
			}
		}); err != nil {
			return err
		}
		if !current {
			return errNotCurrent
		}
		return nil
	}
	switch result.Result {
	case wirejudges.ResultClose:
		err = p.close(rec, loc, result, save)
	case wirejudges.ResultBacklog:
		err = p.toBacklog(rec, loc, result, save)
	case wirejudges.ResultReady:
		err = p.ready(rec, loc, ticket.JudgeCommit, harness, ratio, result, save)
	default:
		err = save(loc.Ticket.FilePath())
	}
	var refused *tickets.AddressError
	switch {
	case errors.Is(err, errNotCurrent):
		return notCurrent, nil
	case errors.As(err, &refused):
		return none.Refuse(wirejudges.ReasonBadResult, refused.Msg), nil
	}
	return none, err
}

// submissionOf is what the checks of result need, from rec and its project.
func (p *publisher) submissionOf(rec record, project string, result wirejudges.Result) (submission, error) {
	// The claim lint reads the server's working folder when it gets no checkout.
	if hasParts(result) && rec.Checkout == "" {
		return submission{}, fmt.Errorf("judge %s has no saved checkout: retry the follow-up to start a new judge", rec.Judge)
	}
	dir, err := p.d.Projects.Dir(project)
	if err != nil {
		return submission{}, err
	}
	return submission{record: rec, epicPath: filepath.Join(dir, tickets.ReadyFollowUpsEpic), command: p.d.CheckCommand}, nil
}

// LastQuestion is the result of the latest judge.result of events that asked a
// question.
func LastQuestion(events []ticketlog.LogEvent) (wirejudges.Result, bool) {
	for _, ev := range slices.Backward(events) {
		var result wirejudges.Result
		if ev.Type == ticketlog.EventJudgeResult && json.Unmarshal(ev.Result, &result) == nil &&
			result.Result == wirejudges.ResultReadyQuestion && result.Question != nil {
			return result, true
		}
	}
	return wirejudges.Result{}, false
}

// movesNow reports whether gx moves the follow-up as it takes result.
func movesNow(result wirejudges.Result) bool {
	return result.Result == wirejudges.ResultClose || result.Result == wirejudges.ResultBacklog
}

// oneLine keeps a Judge's text from opening a section of its own.
func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// toBacklog moves the follow-up at loc to a Backlog as a ticket that holds the
// Judge's open questions, saving its result in the same step.
func (p *publisher) toBacklog(rec record, loc tickets.Location, result wirejudges.Result, save func(path string) error) error {
	from := loc.Addr
	if from.Epic != tickets.FollowUpsEpic {
		return &tickets.AddressError{Code: tickets.CodeNotFollowUpsEpic, Msg: fmt.Sprintf("only a ticket in %s moves to a Backlog, not %s", tickets.FollowUpsEpic, from)}
	}
	// Asked before EnsureBacklog, so a refusal creates no Backlog.
	if err := p.d.RefuseActive(from); err != nil {
		return err
	}
	root, err := p.d.Projects.Dir(from.Project)
	if err != nil {
		return err
	}
	conversationsDir, err := conversations.DirIn(p.d.Dirs)
	if err != nil {
		return err
	}
	backlog, err := ticketmove.EnsureBacklog(conversationsDir, root, result.Backlog)
	if err != nil {
		return err
	}
	questions := make([]string, len(result.OpenQuestions))
	for i, q := range result.OpenQuestions {
		questions[i] = "- " + oneLine(q)
	}
	edit := followupclose.Edit{Path: loc.Ticket.FilePath(), Apply: func(path string) error {
		if err := save(path); err != nil {
			return err
		}
		return schema.UpdateTicketWithBody(path, func(tk *schema.Ticket, body *string) {
			tk.Type = schema.TicketType(result.BacklogType)
			// Any other status stays, so the move refuses it.
			if tk.Status == schema.StatusDraft {
				tk.Status = schema.StatusOpen
			}
			if len(tk.OriginalAddress) == 0 {
				tk.OriginalAddress = schema.OriginalAddresses{from.String()}
			}
			*body = schema.AppendSection(*body, "Question", strings.Join(questions, "\n"))
		})
	}}
	moved, err := followupclose.Move(root, from, loc.Ticket, backlog, ticketmove.MoveOpts{}, edit)
	if err != nil {
		return err
	}
	// The record remembers the move, as the follow-up's address can be reused.
	rec.MovedTo = moved.To.String()
	return p.records.save(rec)
}

// close closes the follow-up at loc with the Judge's reason and evidence, saving
// its result in the same step, and for a duplicate noting it on the kept ticket.
func (p *publisher) close(rec record, loc tickets.Location, result wirejudges.Result, save func(path string) error) error {
	note := oneLine(result.Evidence)
	edits := []followupclose.Edit{{Path: loc.Ticket.FilePath(), Apply: save}}
	if result.CloseReason == wirejudges.CloseDuplicate {
		seen, err := p.seenAgain(rec, loc.Addr, result)
		if err != nil {
			return err
		}
		note = result.DuplicateOf + " " + note
		edits = append(edits, seen)
	}
	if _, err := followupclose.Close(followupclose.Request{
		Dirs: p.d.Dirs, Address: loc.Addr, Ticket: loc.Ticket, Refuse: p.d.RefuseActive,
		Reason: string(result.CloseReason), Note: note, Edits: edits,
	}); err != nil {
		return err
	}
	// The record remembers the close, as the follow-up's address can be reused.
	rec.Closed = true
	return p.records.save(rec)
}

// seenAgainRunes cuts the evidence on a kept ticket; the closed follow-up's
// resolution holds all of it.
const seenAgainRunes = 1000

// seenAgain is the edit that notes a duplicate of closed on the ticket the Judge
// keeps. A kept ticket that left the lists, and a note that cannot be written,
// are each a *tickets.AddressError, so the submit is refused.
func (p *publisher) seenAgain(rec record, closed tickets.Address, result wirejudges.Result) (followupclose.Edit, error) {
	var none followupclose.Edit
	found, err := surveyOf(p.d.Projects, closed)
	if err != nil {
		return none, err
	}
	kept := result.DuplicateOf
	// The title too, as a closed follow-up's address goes to another ticket.
	i := slices.IndexFunc(found.duplicates, func(c candidates.Candidate) bool {
		return c.Address.String() == kept && c.Ticket.Title == rec.Listed[kept].Title
	})
	if i < 0 {
		return none, &tickets.AddressError{Msg: kept + " is gone or no longer a ticket this can duplicate"}
	}
	line := schema.OutsideTextLine(
		fmt.Sprintf("Seen again in %s on %s", closed, time.Now().Format(time.DateOnly)), result.Evidence, seenAgainRunes)
	dup := found.duplicates[i]
	return followupclose.Edit{Path: dup.NotePath, Apply: func(path string) error {
		err := schema.UpdateTicketWithBody(path, func(_ *schema.Ticket, body *string) {
			if dup.Kind == candidates.KindUnbuilt {
				// A ticket made from follow-ups keeps each one's Evidence in its own part.
				if out, ok := readyepic.UpdateEvidence(*body, dup.Origin.String(), func(e string) string {
					return strings.TrimSpace(e + "\n\n" + line)
				}); ok {
					*body = out
					return
				}
			}
			*body = schema.AppendSection(*body, "Evidence", line)
		})
		if err != nil {
			return &tickets.AddressError{Msg: fmt.Sprintf("the seen again note on %s failed: %v", kept, err)}
		}
		return nil
	}}, nil
}

// followUpTicket reads rec's follow-up: the ticket its judge moved it to, else
// the one now at its address, or the archived one once that address is free. A
// gone one is a *tickets.AddressError.
func followUpTicket(projects Projects, rec record) (tickets.Location, schema.Ticket, error) {
	var none schema.Ticket
	followUp, err := tickets.ParseAddress(cmp.Or(rec.MovedTo, rec.FollowUp), tickets.AddressContext{})
	if err != nil {
		return tickets.Location{}, none, err
	}
	loc, err := locate(projects, followUp)
	if err != nil {
		return loc, none, err
	}
	ticket, err := schema.ParseTicket(loc.Ticket.FilePath())
	return loc, ticket, err
}

// closedAs is what a follow-up holds for each reason a Judge can close it with.
var closedAs = map[wirejudges.CloseReason]schema.JudgeResult{
	wirejudges.CloseFixed:     schema.JudgeResultClosedFixed,
	wirejudges.CloseObsolete:  schema.JudgeResultClosedObsolete,
	wirejudges.CloseDuplicate: schema.JudgeResultClosedDuplicate,
}

// judgeFields is what a follow-up holds for a result that passed the checks.
func judgeFields(result wirejudges.Result) (schema.JudgeState, schema.JudgeResult) {
	switch result.Result {
	case wirejudges.ResultClose:
		return schema.JudgeStateResult, closedAs[result.CloseReason]
	case wirejudges.ResultReadyQuestion:
		return schema.JudgeStateAsking, schema.JudgeResultQuestion
	case wirejudges.ResultBacklog:
		return schema.JudgeStateResult, schema.JudgeResultBacklog
	}
	return schema.JudgeStateResult, schema.JudgeResultReady
}

// totals sums the parts' estimates and lists each of their files once.
func totals(parts []wirejudges.Part) (estimate int, files []string) {
	for _, p := range parts {
		estimate += p.Estimate
		for _, f := range p.Files {
			if !slices.Contains(files, f) {
				files = append(files, f)
			}
		}
	}
	return estimate, files
}
