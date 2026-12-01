package judges

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
	"github.com/elentok/gx/tickets/followupclose"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// errNotCurrent stops a save on a follow-up that has another current judge.
var errNotCurrent = errors.New("not the current judge")

// apply saves the result of rec's judge on its follow-up: the whole result in
// the ticket log, then the judge fields on the ticket. CurrentJudge stays set,
// as the asking list reads it. A result that closes the follow-up also archives
// it, and then nothing is saved unless the close succeeds. The caller holds mu.
func (j *Judges) apply(rec record, result wirejudges.Result) (wirejudges.Submit, error) {
	var none wirejudges.Submit
	notCurrent := none.Refuse(wirejudges.ReasonNotCurrent,
		fmt.Sprintf("%s is not the current judge of %s", rec.Judge, rec.FollowUp))
	loc, ticket, err := j.followUpTicket(rec)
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
	if reasons := refusals(rec, result); len(reasons) > 0 {
		return none.Refuse(wirejudges.ReasonBadResult, strings.Join(reasons, "\n")), nil
	}
	state, kind := judgeFields(result)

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
		}); err != nil {
			return err
		}
		if !current {
			return errNotCurrent
		}
		return nil
	}
	if closesNow(result) {
		err = j.close(rec, loc, result, save)
	} else {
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

// closesNow reports whether gx closes the follow-up as it takes result.
func closesNow(result wirejudges.Result) bool {
	return result.Result == wirejudges.ResultClose
}

// close closes the follow-up at loc with the Judge's reason and evidence, saving
// its result in the same step, and for a duplicate noting it on the kept ticket.
func (j *Judges) close(rec record, loc tickets.Location, result wirejudges.Result, save func(path string) error) error {
	// One line, so the evidence cannot open a section of its own.
	note := strings.Join(strings.Fields(result.Evidence), " ")
	edits := []followupclose.Edit{{Path: loc.Ticket.FilePath(), Apply: save}}
	if result.CloseReason == wirejudges.CloseDuplicate {
		seen, err := j.seenAgain(rec, loc.Addr, result)
		if err != nil {
			return err
		}
		note = result.DuplicateOf + " " + note
		edits = append(edits, seen)
	}
	if _, err := followupclose.Close(followupclose.Request{
		Dirs: j.d.Dirs, Address: loc.Addr, Ticket: loc.Ticket, Refuse: j.d.RefuseActive,
		Reason: string(result.CloseReason), Note: note, Edits: edits,
	}); err != nil {
		return err
	}
	// The record remembers the close, as the follow-up's address can be reused.
	rec.Closed = true
	return j.save(rec)
}

// seenAgainRunes cuts the evidence on a kept ticket; the closed follow-up's
// resolution holds all of it.
const seenAgainRunes = 1000

// seenAgain is the edit that notes a duplicate of closed on the ticket the Judge
// keeps. A kept ticket that left the lists, and a note that cannot be written,
// are each a *tickets.AddressError, so the submit is refused.
func (j *Judges) seenAgain(rec record, closed tickets.Address, result wirejudges.Result) (followupclose.Edit, error) {
	var none followupclose.Edit
	found, err := j.survey(closed)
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
	return followupclose.Edit{Path: found.duplicates[i].NotePath, Apply: func(path string) error {
		err := schema.UpdateTicketWithBody(path, func(_ *schema.Ticket, body *string) {
			*body = schema.AppendSection(*body, "Evidence", line)
		})
		if err != nil {
			return &tickets.AddressError{Msg: fmt.Sprintf("the seen again note on %s failed: %v", kept, err)}
		}
		return nil
	}}, nil
}

// followUpTicket reads the ticket now at the address of rec's follow-up, or the
// archived one once that address is free. A gone one is a *tickets.AddressError.
func (j *Judges) followUpTicket(rec record) (tickets.Location, schema.Ticket, error) {
	var none schema.Ticket
	followUp, err := tickets.ParseAddress(rec.FollowUp, tickets.AddressContext{})
	if err != nil {
		return tickets.Location{}, none, err
	}
	loc, err := j.locate(followUp)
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
