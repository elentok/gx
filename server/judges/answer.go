package judges

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// Answer takes the person's answer (req.Choice, req.Note) to the question of the
// asking follow-up at req.Address. The recommended option with no note publishes
// the drafted tickets when they still pass the checks against the current code;
// any other answer starts a new judge that holds the answer.
func (f *FollowUps) Answer(req wire.QueueRequest) (wire.QueueResult, error) {
	// Deferred first so it runs after the unlock.
	defer f.pub.rescanBlockers()
	f.scanMu.Lock()
	defer f.scanMu.Unlock()
	req.Note = strings.TrimSpace(req.Note)
	address, bad := queue.Canonical(req.Address)
	if bad != nil {
		return *bad, nil
	}
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return wire.QueueResult{}, err
	}
	loc, err := locate(f.d.Projects, addr)
	if _, unresolved := errors.AsType[*tickets.AddressError](err); unresolved {
		return queue.Refusal(wire.ReasonUnknownTicket, "no ticket "+address), nil
	}
	if err != nil {
		return wire.QueueResult{}, err
	}
	path := loc.Ticket.FilePath()
	tk, err := schema.ParseTicket(path)
	if err != nil {
		return wire.QueueResult{}, err
	}
	if loc.Epic.Name != tickets.FollowUpsEpic || tk.JudgeState != schema.JudgeStateAsking || tk.JudgeResult != schema.JudgeResultQuestion {
		return retryRefusal(address + " is not waiting for an answer"), nil
	}
	events, err := ticketlog.ReadLog(path)
	if err != nil {
		return wire.QueueResult{}, err
	}
	asked, ok := LastQuestion(events)
	if !ok {
		return retryRefusal(address + " has no question in its log"), nil
	}
	question := asked.Question
	if !slices.Contains(question.Options, req.Choice) {
		return retryRefusal(fmt.Sprintf("%q is not one of the options: %s", req.Choice, strings.Join(question.Options, ", "))), nil
	}
	if _, err := ticketlog.AppendLog(path, ticketlog.LogEvent{
		Type: ticketlog.EventJudgeAnswer, By: tk.CurrentJudge, Choice: req.Choice, Note: req.Note,
	}); err != nil {
		return wire.QueueResult{}, err
	}

	if req.Choice == question.Recommended && req.Note == "" {
		published, err := f.pub.publishRecommended(loc, tk, asked)
		if err != nil || published {
			return wire.QueueResult{}, err
		}
	}

	note := fmt.Sprintf("The Judge asked: %s\nThe person answered: %s", oneLine(question.Text), req.Choice)
	if req.Note != "" {
		note += "\nThe person's note: " + oneLine(req.Note)
	}
	c := candidate{address: loc.Addr, path: path, project: loc.Addr.Project, skipPace: true, onStart: func(t *schema.Ticket) {
		t.JudgeState, t.JudgeResult = "", ""
	}}
	if err := f.start(c, note, tk.CurrentJudge); err != nil {
		return wire.QueueResult{}, errors.Join(err, schema.UpdateTicket(path, func(t *schema.Ticket) {
			t.JudgeState, t.JudgeResult = schema.JudgeStateAsking, schema.JudgeResultQuestion
		}))
	}
	return wire.QueueResult{}, nil
}

// publishRecommended publishes the parts of the asked result when they still
// pass the checks against the project's current code. It reports false, with
// nothing published, when they do not. The caller holds scanMu.
func (p *publisher) publishRecommended(loc tickets.Location, tk schema.Ticket, asked wirejudges.Result) (bool, error) {
	project := loc.Addr.Project
	dir, err := p.d.Projects.Dir(project)
	if err != nil {
		return false, err
	}
	result := asked
	result.Result, result.Question = wirejudges.ResultReady, nil
	s, err := p.submissionOf(record{session: session{Checkout: dir}}, project, result)
	if err != nil {
		return false, err
	}
	if len(checkParts(s, result)) > 0 {
		return false, nil
	}
	p.records.mu.Lock()
	defer p.records.mu.Unlock()
	rec, _, err := p.records.load(tk.CurrentJudge)
	if err != nil {
		return false, err
	}
	save := func(path string) error {
		return schema.UpdateTicket(path, func(t *schema.Ticket) {
			t.JudgeState, t.JudgeResult = schema.JudgeStateResult, schema.JudgeResultReady
		})
	}
	harness := p.d.harnessOf(rec, project)
	if err := p.ready(rec, loc, tk.JudgeCommit, harness, p.d.ratio(harness), result, save); err != nil {
		return false, err
	}
	return true, nil
}
