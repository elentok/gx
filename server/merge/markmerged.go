package merge

import (
	"slices"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// EpicMarkMerged records a merge done outside gx. It refuses an epic with a
// running or queued ticket and one that is not complete, so it cannot hide
// unfinished work; an epic already stamped is a no-op success. In a `pr`
// project Trunk is brought up to origin first and merged_at is stamped only
// once that succeeded; a failure leaves the stored block and comes back as the
// refusal's reason.
func (s *Merger) EpicMarkMerged(req wire.QueueRequest) (wire.QueueResult, error) {
	m, err := s.LoadEpic(req)
	if err != nil {
		return VerbError(err)
	}
	if !tickets.LoadEpicTicketMD(m.Epic.Path).MergedAt.IsZero() {
		return wire.QueueResult{}, nil
	}
	if r := s.markMergedRefusal(m); r != nil {
		return *r, nil
	}
	// A pending fix or Merge ticket is the PR flow's own work; the merge ends it.
	for _, t := range m.Epic.Tickets {
		if isFlowTicket(t) && !m.Epic.RenderedStatus(t).Terminal() {
			if err := ticketops.CancelWithResolution(t.Path, "marked merged by hand"); err != nil {
				return wire.QueueResult{}, err
			}
		}
	}
	pf, _ := config.ReadProjectFile(m.Dir)
	// The entry is what withholds the merged notice from a later Trunk update or
	// hand-merge check, so `pr` delivery needs it with no PR number too.
	if (pf.DeliveryIsPR() || m.Epic.PRNumber != 0) && !hasEntry(m.Epic.Path, prflow.KindMarkedMerged) {
		if err := prflow.Append(m.Epic.Path, prflow.Entry{Kind: prflow.KindMarkedMerged, Detail: m.Epic.PRURL}); err != nil {
			return wire.QueueResult{}, err
		}
	}
	if pf.DeliveryIsPR() {
		if s.syncTrunk(m.Root, false) {
			_ = prflow.AppendTrunkUpdated(m.Epic.Path)
			return wire.QueueResult{}, nil
		}
		fresh := tickets.LoadEpicAt(m.Epic.Path)
		return queue.Refusal(fresh.MergeBlockKind, fresh.MergeBlockReason), nil
	}
	return wire.QueueResult{}, s.stampMarkedMerged(m)
}

// stampMarkedMerged stamps a merge-delivery epic under the Trunk lock and
// dequeues its root. No notice goes out: the person did the merge.
func (s *Merger) stampMarkedMerged(m LoadedEpic) error {
	_, _, target, err := s.EpicRefs(m.Root.Project, m.Epics, m.Root.Epic, m.Repo)
	if err != nil {
		return err
	}
	s.stampAndDequeueMerged(m.Root, m.Epic, m.Repo, target, s.guards.Trunks.Lock(m.Repo, target))
	return nil
}

// markMergedRefusal is why e cannot be marked merged, nil when it can. Live
// work is checked before completeness: a running ticket also makes the epic
// incomplete, and the live reason is the one to act on.
func (s *Merger) markMergedRefusal(m LoadedEpic) *wire.QueueResult {
	queued := map[string]bool{}
	for _, item := range s.queue.List() {
		if a, err := tickets.ParseQueuedAddress(item.Address); err == nil && queue.RootOf(a) == m.Root {
			queued[a.ID] = true
		}
	}
	complete := len(m.Epic.Tickets) > 0
	for _, t := range m.Epic.Tickets {
		st := m.Epic.RenderedStatus(t)
		if st.Terminal() {
			continue
		}
		if st == tickets.StatusClaimed || queued[t.Identifier] {
			r := queue.Refusal(wire.ReasonTicketLive, m.Root.String()+" has a running or queued ticket: "+t.Identifier)
			return &r
		}
		if !isFlowTicket(t) {
			complete = false
		}
	}
	if !complete {
		r := queue.Refusal(wire.ReasonNotComplete, m.Root.String()+" is not complete")
		return &r
	}
	return nil
}

func isFlowTicket(t tickets.Ticket) bool {
	return t.Type == string(schema.TypeCIFix) || t.Type == string(schema.TypeMerge)
}

func hasEntry(dir string, k prflow.Kind) bool {
	entries, err := prflow.Read(dir)
	return err == nil && slices.ContainsFunc(entries, func(e prflow.Entry) bool { return e.Kind == k })
}
