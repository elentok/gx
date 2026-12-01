package judges

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// apply saves the result of rec's judge on its follow-up: the whole result in
// the ticket log, then the judge fields on the ticket. CurrentJudge stays set,
// as the asking list reads it. The caller holds mu.
func (j *Judges) apply(rec record, result wirejudges.Result) (wirejudges.Submit, error) {
	var none wirejudges.Submit
	notCurrent := none.Refuse(wirejudges.ReasonNotCurrent,
		fmt.Sprintf("%s is not the current judge of %s", rec.Judge, rec.FollowUp))
	path, ticket, err := j.followUpTicket(rec)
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
	state, kind, problem := judgeFields(result)
	if problem != "" {
		return none.Refuse(wirejudges.ReasonBadResult, problem), nil
	}

	full, err := json.Marshal(result)
	if err != nil {
		return none, err
	}
	// The log goes first, so a follow-up with a result always has its full text.
	if _, err := ticketlog.AppendLog(path, ticketlog.LogEvent{
		Type: ticketlog.EventJudgeResult, By: rec.Judge, Result: full,
	}); err != nil {
		return none, err
	}
	current := false
	if err := schema.UpdateTicket(path, func(tk *schema.Ticket) {
		if current = tk.CurrentJudge == rec.Judge; !current {
			return
		}
		tk.JudgeState, tk.JudgeResult = state, kind
		tk.PlainEstimate, tk.Files = totals(result.Parts)
	}); err != nil {
		return none, err
	}
	if !current {
		return notCurrent, nil
	}
	return none, nil
}

// followUpTicket reads the ticket now at the address of rec's follow-up. A gone
// one is a *tickets.AddressError.
func (j *Judges) followUpTicket(rec record) (string, schema.Ticket, error) {
	var none schema.Ticket
	followUp, err := tickets.ParseAddress(rec.FollowUp, tickets.AddressContext{})
	if err != nil {
		return "", none, err
	}
	loc, err := j.locate(followUp)
	if err != nil {
		return "", none, err
	}
	path := loc.Ticket.FilePath()
	ticket, err := schema.ParseTicket(path)
	return path, ticket, err
}

// judgeFields is what a follow-up holds for result, or why it cannot hold it.
func judgeFields(result wirejudges.Result) (schema.JudgeState, schema.JudgeResult, string) {
	switch result.Result {
	case wirejudges.ResultClose:
		switch result.CloseReason {
		case wirejudges.CloseFixed:
			return schema.JudgeStateResult, schema.JudgeResultClosedFixed, ""
		case wirejudges.CloseObsolete:
			return schema.JudgeStateResult, schema.JudgeResultClosedObsolete, ""
		case wirejudges.CloseDuplicate:
			return schema.JudgeStateResult, schema.JudgeResultClosedDuplicate, ""
		}
		return "", "", fmt.Sprintf("unknown close reason %q", result.CloseReason)
	case wirejudges.ResultReady:
		return schema.JudgeStateResult, schema.JudgeResultReady, ""
	case wirejudges.ResultReadyQuestion:
		return schema.JudgeStateAsking, schema.JudgeResultQuestion, ""
	case wirejudges.ResultBacklog:
		return schema.JudgeStateResult, schema.JudgeResultBacklog, ""
	}
	return "", "", fmt.Sprintf("unknown result %q", result.Result)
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
