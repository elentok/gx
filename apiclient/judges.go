package apiclient

import (
	"context"
	"net/url"

	"github.com/elentok/gx/server/wire/judges"
)

// Judges makes a Judge's reads.
type Judges struct{ t *transport }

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
