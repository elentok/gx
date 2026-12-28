package apiclient

import (
	"context"
	"net/url"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/server/wire/judges"
)

// Judges makes a Judge's calls.
type Judges struct{ t *transport }

// Tools lists the gx tools the Judge gets.
func (j *Judges) Tools(ctx context.Context, judge string) (judges.Tools, error) {
	var res judges.Tools
	q := url.Values{"judge": {judge}}
	err := j.t.get(ctx, "/v1/judges/tools?"+q.Encode(), &res)
	return res, err
}

// Ready records that the Judge's gx tools are up.
func (j *Judges) Ready(ctx context.Context, judge string) (judges.Ready, error) {
	var res judges.Ready
	err := j.t.post(ctx, "/v1/judges/ready", judges.ReadyRequest{Judge: judge}, &res)
	return res, err
}

// RetryFollowUp cancels the failed judge of the follow-up at address and starts
// a new one with the same note.
func (j *Judges) RetryFollowUp(ctx context.Context, address string) (wire.QueueResult, error) {
	return j.t.queueWriteTo(ctx, "/v1/follow-ups/retry", wire.QueueRequest{Address: address})
}

// SetFollowUpUrgent turns the Person's urgent mark of the follow-up at address
// on or off.
func (j *Judges) SetFollowUpUrgent(ctx context.Context, address string, urgent bool) (wire.QueueResult, error) {
	return j.t.queueWriteTo(ctx, "/v1/follow-ups/urgent", wire.QueueRequest{Address: address, Urgent: &urgent})
}

// SetFollowUpUrgentAsAgent is SetFollowUpUrgent for an agent. A mark needs the
// reason, and turning it off records the Person's off.
func (j *Judges) SetFollowUpUrgentAsAgent(ctx context.Context, address string, urgent bool, reason string) (wire.QueueResult, error) {
	return j.t.queueWriteTo(ctx, "/v1/follow-ups/agent-urgent", wire.QueueRequest{Address: address, Urgent: &urgent, Note: reason})
}

// AnswerFollowUp answers the question of the asking follow-up at address with
// one of its options and an optional note.
func (j *Judges) AnswerFollowUp(ctx context.Context, address, choice, note string) (wire.QueueResult, error) {
	return j.t.queueWriteTo(ctx, "/v1/follow-ups/answer", wire.QueueRequest{Address: address, Choice: choice, Note: note})
}

// CloseFollowUp closes the open follow-up at address. A duplicate names the
// kept ticket's address.
func (j *Judges) CloseFollowUp(ctx context.Context, address, reason, kept, note string) (wire.QueueResult, error) {
	return j.t.queueWriteTo(ctx, "/v1/follow-ups/close", wire.QueueRequest{Address: address, CloseReason: reason, Kept: kept, Note: note})
}

// ReadyCloseFollowUp closes the promoted follow-up at address and takes it out of
// the open Ready epic. A duplicate names the kept ticket's address.
func (j *Judges) ReadyCloseFollowUp(ctx context.Context, address, reason, kept, note string) (wire.QueueResult, error) {
	return j.t.queueWriteTo(ctx, "/v1/follow-ups/ready-close", wire.QueueRequest{Address: address, CloseReason: reason, Kept: kept, Note: note})
}

// ReadyMoveFollowUp takes the promoted follow-up at address out of the open Ready
// epic and moves it to a Backlog (empty: the first, or the default one).
func (j *Judges) ReadyMoveFollowUp(ctx context.Context, address, backlog, note string) (wire.QueueResult, error) {
	return j.t.queueWriteTo(ctx, "/v1/follow-ups/ready-move", wire.QueueRequest{Address: address, Backlog: backlog, Note: note})
}

// BacklogChoices lists the Backlogs the follow-up at address can move to.
func (j *Judges) BacklogChoices(ctx context.Context, address string) (followuplist.BacklogChoices, error) {
	var res followuplist.BacklogChoices
	err := j.t.get(ctx, "/v1/follow-ups/backlogs?"+url.Values{"address": {address}}.Encode(), &res)
	return res, err
}

// KeptTickets lists the tickets a Duplicate close of the follow-up at address can keep.
func (j *Judges) KeptTickets(ctx context.Context, address string) (followuplist.KeptTickets, error) {
	var res followuplist.KeptTickets
	err := j.t.get(ctx, "/v1/follow-ups/kept?"+url.Values{"address": {address}}.Encode(), &res)
	return res, err
}

// ReopenFollowUp returns the closed follow-up at address to follow-ups and
// starts a new judge that holds the optional note. The result has the new address.
func (j *Judges) ReopenFollowUp(ctx context.Context, address, note string) (wire.QueueResult, error) {
	return j.t.queueWriteTo(ctx, "/v1/follow-ups/reopen", wire.QueueRequest{Address: address, Note: note})
}

// Submit hands in the result of the follow-up the Judge is bound to.
func (j *Judges) Submit(ctx context.Context, req judges.SubmitRequest) (judges.Submit, error) {
	var res judges.Submit
	err := j.t.post(ctx, "/v1/judges/submit", req, &res)
	return res, err
}

// Assignment returns one part of a Judge's assignment; the server records it as
// read.
func (j *Judges) Assignment(ctx context.Context, req judges.AssignmentRequest) (judges.Assignment, error) {
	var res judges.Assignment
	err := j.t.post(ctx, "/v1/judges/assignment", req, &res)
	return res, err
}

// History reads the git history behind the commit the Judge's follow-up stores.
func (j *Judges) History(ctx context.Context, req judges.HistoryRequest) (judges.History, error) {
	var res judges.History
	err := j.t.post(ctx, "/v1/judges/history", req, &res)
	return res, err
}

// OpenTicket returns the text of a ticket the Judge's assignment lists.
func (j *Judges) OpenTicket(ctx context.Context, judge, address string) (judges.LinkedTicket, error) {
	var res judges.LinkedTicket
	q := url.Values{"judge": {judge}, "address": {address}}
	err := j.t.get(ctx, "/v1/judges/ticket?"+q.Encode(), &res)
	return res, err
}
