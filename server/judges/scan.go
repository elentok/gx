package judges

import (
	"cmp"
	"errors"
	"slices"
	"time"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// retryAfter is how long Scan leaves a follow-up whose judge failed to start.
// The written and removed judge ticket wakes the watcher, so an immediate retry
// of a lasting failure would loop.
const retryAfter = time.Minute

type candidate struct {
	address       tickets.Address
	path, project string
	createdAt     time.Time
	// onStart edits the follow-up in the step that stores its new judge.
	onStart func(*schema.Ticket)
	// noClose makes the new judge's submit refuse a close.
	noClose bool
	// skipPace is set when the person's own action starts the judge.
	skipPace bool
}

// awaitsResult reports whether a ticket of epic is a follow-up with no judge
// result yet. The archive is another epic, and a claimed follow-up is neither
// draft nor open.
func awaitsResult(epic string, tk schema.Ticket) bool {
	return epic == tickets.FollowUpsEpic &&
		(tk.Status == schema.StatusDraft || tk.Status == schema.StatusOpen) &&
		tk.JudgeResult == ""
}

// needsJudge reports whether a ticket of epic is a follow-up that needs a judge.
func needsJudge(epic string, tk schema.Ticket) bool {
	return awaitsResult(epic, tk) && tk.CurrentJudge == ""
}

// Scan starts a judge for each follow-up that needs one, oldest first.
func (f *FollowUps) Scan() {
	f.takeOver()
	f.scanMu.Lock()
	defer f.scanMu.Unlock()
	for _, c := range f.candidates() {
		if failed, ok := f.failed[c.address]; ok && time.Since(failed) < retryAfter {
			continue
		}
		if err := f.start(c, "", ""); err != nil {
			f.d.Log.Warn("start judge", "follow-up", c.address.String(), "err", err)
			if f.failed == nil {
				f.failed = map[tickets.Address]time.Time{}
			}
			f.failed[c.address] = time.Now()
		}
	}
}

// candidates reads each follow-up's file again: the loaded epics may be older
// than the last judge's write.
func (f *FollowUps) candidates() []candidate {
	var out []candidate
	loaded := f.d.Loaded()
	for dir, epics := range loaded {
		project := tickets.ProjectName(dir)
		for _, e := range epics {
			if e.Name != tickets.FollowUpsEpic {
				continue
			}
			for _, t := range e.Tickets {
				tk, err := schema.ParseTicket(t.FilePath())
				if err != nil || !needsJudge(e.Name, tk) || waitsOnSource(f.d.Projects, loaded, tk.SourceEpics) {
					continue
				}
				out = append(out, candidate{
					address: tickets.Address{Project: project, Epic: e.Name, ID: t.DisplayNumber()},
					path:    t.FilePath(), project: project, createdAt: tk.CreatedAt,
				})
			}
		}
	}
	slices.SortFunc(out, func(a, b candidate) int {
		return cmp.Or(a.createdAt.Compare(b.createdAt), cmp.Compare(a.address.String(), b.address.String()))
	})
	return out
}

// start creates the judge of c and stores its address on the follow-up. A failed
// start leaves the follow-up with its previous judge, "" for none. The caller
// holds scanMu.
func (f *FollowUps) start(c candidate, note, previous string) error {
	stored := false
	// Read once, so the judge ticket's agent and its record agree.
	harness := f.d.harness(c.project)
	res, err := f.d.Submit(c.project, tickets.TicketTitle(c.path), harness, c.skipPace, func(judge tickets.Address) error {
		rec := f.d.newRecord(judge, c.address, note, harness)
		rec.NoClose = c.noClose
		if err := f.records.create(rec); err != nil {
			return err
		}
		err := schema.UpdateTicket(c.path, func(tk *schema.Ticket) {
			tk.CurrentJudge = judge.String()
			if c.onStart != nil {
				c.onStart(tk)
			}
		})
		stored = err == nil
		return err
	})
	if err == nil && res.Refused {
		err = errors.New(res.Reason + ": " + res.Message)
	}
	if err != nil && stored {
		err = errors.Join(err, schema.UpdateTicket(c.path, func(tk *schema.Ticket) { tk.CurrentJudge = previous }))
	}
	return err
}
