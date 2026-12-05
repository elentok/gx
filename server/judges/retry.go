package judges

import (
	"errors"
	"fmt"

	"github.com/elentok/gx/repair"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// retryTarget is a failed follow-up, with the judge that failed it.
type retryTarget struct {
	candidate
	judge     string
	cancelled bool
	note      string
}

// Retry cancels the judge at req.Address and starts a new one for its follow-up,
// with the same note. A paused judge counts as failed whatever paused it: Retry
// is its only recovery.
func (f *FollowUps) Retry(req wire.QueueRequest) (wire.QueueResult, error) {
	f.retryMu.Lock()
	defer f.retryMu.Unlock()
	target, refusal, err := f.retryable(req.Address)
	if err != nil || refusal != "" {
		return retryRefusal(refusal), err
	}
	// Without scanMu: the cancel rescans the store before it returns, and Scan
	// takes that lock.
	if !target.cancelled {
		res, err := f.d.Cancel(wire.QueueRequest{Address: target.judge, Stop: true, Source: req.Source})
		if err != nil || res.Refused {
			return res, err
		}
	}
	f.scanMu.Lock()
	defer f.scanMu.Unlock()
	// A result may have been saved while the judge was being cancelled.
	target, refusal, err = f.retryable(req.Address)
	if err != nil || refusal != "" {
		return retryRefusal(refusal), err
	}
	target.skipPace = true
	return wire.QueueResult{}, f.start(target.candidate, target.note, target.judge)
}

// RetryFollowUp is Retry asked for the failed follow-up at req.Address.
func (f *FollowUps) RetryFollowUp(req wire.QueueRequest) (wire.QueueResult, error) {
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
	tk, err := schema.ParseTicket(loc.Ticket.FilePath())
	if err != nil {
		return wire.QueueResult{}, err
	}
	if tk.CurrentJudge == "" {
		return retryRefusal(address + " has no judge to retry"), nil
	}
	// Retry checks that this judge still holds the follow-up, under its lock.
	req.Address = tk.CurrentJudge
	return f.Retry(req)
}

// retryRefusal is the zero result for an empty message.
func retryRefusal(message string) wire.QueueResult {
	if message == "" {
		return wire.QueueResult{}
	}
	return wire.QueueResult{Refused: true, Reason: repair.ReasonStatusRefused, Message: message}
}

// Retryable reports whether Retry would accept the judge at address.
func (f *FollowUps) Retryable(address string) (bool, error) {
	_, refusal, err := f.retryable(address)
	return err == nil && refusal == "", err
}

// retryable reads the follow-up that the judge at address failed. A refusal says
// why there is nothing to retry.
func (f *FollowUps) retryable(address string) (target retryTarget, refusal string, err error) {
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return target, "", err
	}
	judge, err := locate(f.d.Projects, addr)
	if err != nil {
		return target, "", err
	}
	// An archived judge's record and follow-up still name its earlier address.
	rec, ok, err := f.records.first(append([]string{addr.String()}, tickets.NamedAddresses(judge.Ticket)...))
	if err != nil || !ok {
		return target, unknownJudge(address), err
	}
	tk, err := schema.ParseTicket(judge.Ticket.FilePath())
	if err != nil {
		return target, "", err
	}
	cancelled := tk.Status == schema.StatusCancelled
	if !cancelled && tk.PausedClass() == "" {
		return target, fmt.Sprintf("%s has not failed: it is %s", address, tk.Status), nil
	}
	followUp, err := tickets.ParseAddress(rec.FollowUp, tickets.AddressContext{})
	if err != nil {
		return target, "", err
	}
	gone := rec.FollowUp + " no longer waits for the result of " + rec.Judge
	loc, err := locate(f.d.Projects, followUp)
	if _, unresolved := errors.AsType[*tickets.AddressError](err); unresolved {
		return target, gone, nil
	}
	if err != nil {
		return target, "", err
	}
	path := loc.Ticket.FilePath()
	ftk, err := schema.ParseTicket(path)
	if err != nil {
		return target, "", err
	}
	if ftk.CurrentJudge != rec.Judge || !awaitsResult(loc.Epic.Name, ftk) {
		return target, gone, nil
	}
	return retryTarget{
		candidate: candidate{address: loc.Addr, path: path, project: loc.Addr.Project},
		judge:     rec.Judge, cancelled: cancelled, note: rec.Note,
	}, "", nil
}

// FollowUpOf is the address of the follow-up the judge at address judges, where
// the follow-up moved to if it moved. Empty when the judge has no record.
func (f *FollowUps) FollowUpOf(address string) string { return f.records.followUpNow(address) }
