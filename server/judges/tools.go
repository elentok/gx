package judges

import (
	"fmt"

	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
)

// Tools lists the gx tools the Judge gets.
func (j *Judges) Tools(judge string) (wirejudges.Tools, error) {
	var none wirejudges.Tools
	_, _, pf, ok, err := j.project(judge)
	if err != nil {
		return none, err
	}
	if !ok {
		return none.Refuse(wirejudges.ReasonUnknownJudge, unknownJudge(judge)), nil
	}
	names := []string{wirejudges.ToolReadAssignment, wirejudges.ToolSubmitResult, wirejudges.ToolOpenTicket}
	if !noGit(pf) {
		names = append(names, wirejudges.ToolGitHistory)
	}
	return wirejudges.Tools{Tools: names}, nil
}

// Ready records that the Judge's gx tools are up.
func (j *Judges) Ready(req wirejudges.ReadyRequest) (wirejudges.Ready, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	var none wirejudges.Ready
	rec, ok, err := j.load(req.Judge)
	if err != nil {
		return none, err
	}
	if !ok {
		return none.Refuse(wirejudges.ReasonUnknownJudge, unknownJudge(req.Judge)), nil
	}
	rec.Ready = true
	return none, j.save(rec)
}

// IsReady reports whether the Judge's gx tools have said they are up.
func (j *Judges) IsReady(judge tickets.Address) (bool, error) {
	rec, _, err := j.saved(judge.String())
	return rec.Ready, err
}

// ClearReady forgets an earlier session's Ready, ahead of a new one.
func (j *Judges) ClearReady(judge tickets.Address) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	rec, ok, err := j.load(judge.String())
	if err != nil || !ok {
		return err
	}
	rec.Ready = false
	return j.save(rec)
}

// Submit checks that the result is for the Judge's own follow-up, then refuses
// it: gx cannot save a result yet.
func (j *Judges) Submit(req wirejudges.SubmitRequest) (wirejudges.Submit, error) {
	var none wirejudges.Submit
	rec, ok, err := j.saved(req.Judge)
	if err != nil {
		return none, err
	}
	if !ok {
		return none.Refuse(wirejudges.ReasonUnknownJudge, unknownJudge(req.Judge)), nil
	}
	if req.FollowUp != rec.FollowUp {
		return none.Refuse(wirejudges.ReasonWrongFollowUp,
			fmt.Sprintf("the judge is bound to %s, not %q", rec.FollowUp, req.FollowUp)), nil
	}
	return none.Refuse(wirejudges.ReasonCannotSave, "gx cannot save results yet"), nil
}
