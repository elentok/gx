package judges

import (
	"cmp"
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
func (j *Judges) Retry(req wire.QueueRequest) (wire.QueueResult, error) {
	j.retryMu.Lock()
	defer j.retryMu.Unlock()
	target, refusal, err := j.retryable(req.Address)
	if err != nil || refusal != "" {
		return retryRefusal(refusal), err
	}
	// Without scanMu: the cancel rescans the store before it returns, and Scan
	// takes that lock.
	if !target.cancelled {
		res, err := j.d.Cancel(wire.QueueRequest{Address: target.judge, Stop: true, Source: req.Source})
		if err != nil || res.Refused {
			return res, err
		}
	}
	j.scanMu.Lock()
	defer j.scanMu.Unlock()
	// A result may have been saved while the judge was being cancelled.
	target, refusal, err = j.retryable(req.Address)
	if err != nil || refusal != "" {
		return retryRefusal(refusal), err
	}
	return wire.QueueResult{}, j.start(target.candidate, target.note, target.judge)
}

// RetryFollowUp is Retry asked for the failed follow-up at req.Address.
func (j *Judges) RetryFollowUp(req wire.QueueRequest) (wire.QueueResult, error) {
	address, bad := queue.Canonical(req.Address)
	if bad != nil {
		return *bad, nil
	}
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return wire.QueueResult{}, err
	}
	loc, err := j.locate(addr)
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
	return j.Retry(req)
}

// retryRefusal is the zero result for an empty message.
func retryRefusal(message string) wire.QueueResult {
	if message == "" {
		return wire.QueueResult{}
	}
	return wire.QueueResult{Refused: true, Reason: repair.ReasonStatusRefused, Message: message}
}

// Retryable reports whether Retry would accept the judge at address.
func (j *Judges) Retryable(address string) (bool, error) {
	_, refusal, err := j.retryable(address)
	return err == nil && refusal == "", err
}

// retryable reads the follow-up that the judge at address failed. A refusal says
// why there is nothing to retry.
func (j *Judges) retryable(address string) (target retryTarget, refusal string, err error) {
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return target, "", err
	}
	judge, err := j.locate(addr)
	if err != nil {
		return target, "", err
	}
	// An archived judge's record and follow-up still name its earlier address.
	rec, ok, err := firstRecord(j, append([]string{addr.String()}, tickets.NamedAddresses(judge.Ticket)...))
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
	loc, err := j.locate(followUp)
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
func FollowUpOf(j *Judges, address string) string {
	rec, ok, err := firstRecord(j, []string{address})
	if err != nil || !ok {
		return ""
	}
	return cmp.Or(rec.MovedTo, rec.FollowUp)
}

func firstRecord(j *Judges, addresses []string) (record, bool, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, a := range addresses {
		if rec, ok, err := j.load(a); err != nil || ok {
			return rec, ok, err
		}
	}
	return record{}, false, nil
}
