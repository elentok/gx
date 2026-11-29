package epics

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/triage"
)

// oneOffCards lists the cards of e's one-off tickets, none when e holds none. A
// done one-off gets a Finished card; capFinishedOneOffs trims those.
func (s *Epics) oneOffCards(project string, e tickets.Epic, qidx queueIndex) []wire.EpicListRow {
	if !oneoff.IsOneOffEpic(e) {
		return nil
	}
	var rows []wire.EpicListRow
	for _, f := range finishedOneOffs(project, e) {
		row := oneOffRow(f.Address, f.Name, project)
		row.State, row.Section, row.CompletedAt = wire.EpicListFinished, wire.SectionFinished, f.CompletedAt
		setCardTime(&row, cardTimeSources{})
		rows = append(rows, row)
	}
	if filepath.Base(e.Path) == queue.OneOffsArchivedEpic {
		return rows
	}
	root := queue.RootRef{Project: project, Epic: e.Name}
	for _, t := range e.Tickets {
		if t.IsTerminal() {
			continue // a finished ticket can still hold a queue slot
		}
		addr := tickets.Address{Project: project, Epic: e.Name, ID: t.DisplayNumber()}
		row := oneOffRow(addr.String(), t.Title, project)
		if n, ok := s.ticketWaitOf(root, e, t); ok {
			row.State, row.Section = wire.EpicListPaused, wire.SectionNeedsYou
			row.StatePill, row.Reason, row.Actions = n.Pill, n.Reason, []wire.CardAction{n.Action}
			row.WaitingSince = cmp.Or(n.Since, t.ClaimedAt, lastActivity(e))
		} else if e.RenderedStatus(t) == tickets.StatusClaimed {
			row.State, row.Section = wire.EpicListRunning, wire.SectionImplementing
			// Words stay "One-off"; the client's ring spins on the flag alone.
			row.Working = true
		} else if slot := qidx.slot(addr.String()); slot > 0 {
			row.State, row.Section = wire.EpicListQueued, wire.SectionImplementing
			row.QueueSlot, row.StatusWords = slot, fmt.Sprintf("Queued #%d", slot)
		} else {
			continue
		}
		setCardTime(&row, cardTimeSources{startedAt: t.ClaimedAt, enqueuedAt: qidx.enqueuedAt(addr.String())})
		rows = append(rows, row)
	}
	return rows
}

func oneOffRow(address, title, project string) wire.EpicListRow {
	return wire.EpicListRow{
		Address: address, Project: project, Name: title, Kind: wire.EpicKindLoop,
		Addresses: []string{address}, CardKind: wire.CardKindOneOff,
		StatusWords: "One-off", Actions: []wire.CardAction{},
	}
}

// capFinishedOneOffs drops the Finished one-off cards that are not among the
// newest limit Finished cards. Done epics always stay.
func capFinishedOneOffs(rows []wire.EpicListRow, limit int) []wire.EpicListRow {
	var finished []wire.EpicListRow
	for _, r := range rows {
		if r.Section == wire.SectionFinished {
			finished = append(finished, r)
		}
	}
	slices.SortStableFunc(finished, func(a, b wire.EpicListRow) int { return finishedAt(b).Compare(finishedAt(a)) })
	if len(finished) > limit {
		cut := map[string]bool{}
		for _, r := range finished[limit:] {
			cut[r.Address] = true
		}
		return slices.DeleteFunc(rows, func(r wire.EpicListRow) bool {
			return r.CardKind == wire.CardKindOneOff && r.Section == wire.SectionFinished && cut[r.Address]
		})
	}
	return rows
}

// followUpsCard is the one card of a project's follow-ups epic, absent when it
// has no open follow-up and no live Triage. The epic itself never gets a plain
// card. rec is the project's live Triage record (nil for none).
func followUpsCard(project string, e tickets.Epic, rec, done *triage.Record, ready int, sessionLive bool) (wire.EpicListRow, bool) {
	bugs, ideas, other := splitFollowUps(e)
	live := rec != nil && rec.State == triage.StateLive
	if bugs+ideas+other == 0 && !live && ready == 0 {
		return wire.EpicListRow{}, false
	}
	words := followUpWords(bugs, ideas, other)
	if words == "" {
		words = "0 left"
	}
	p := PlaceTriage(project, rec, sessionLive)
	if !live && ready > 0 {
		p = donePlacement(done.ReadyEpic, ready)
	}
	address := queue.RootRef{Project: project, Epic: followUpsEpicName}.String()
	actions := []wire.CardAction{p.Action}
	if p.RetryFailed > 0 {
		retry := wire.CardAction{
			Kind: wire.CardActionOpen, Label: fmt.Sprintf("Retry failed (%d)", p.RetryFailed),
			Target: project, Link: "#/triage/" + project,
		}
		actions = []wire.CardAction{retry, p.Action}
	}
	row := wire.EpicListRow{
		Address: address, Project: project, Name: followUpsEpicName, Kind: wire.EpicKindLoop,
		State: wire.EpicListFollowUps, Addresses: []string{address}, CardKind: wire.CardKindFollowUps,
		Section: p.Section, StatePill: p.Pill, StatusWords: words,
		Actions: actions, StepLine: p.Line, RetryFailed: p.RetryFailed,
	}
	if live {
		row.RingProgress = triagePercent(rec)
	} else if p.Pill == "Done" {
		row.RingProgress = 100
	}
	return row, true
}

// splitFollowUps counts the draft and open tickets of a follow-ups epic by
// category; one with no category is "other".
func splitFollowUps(e tickets.Epic) (bugs, ideas, other int) {
	for _, t := range e.Tickets {
		if t.Status != string(schema.StatusDraft) && t.Status != string(schema.StatusOpen) {
			continue
		}
		switch t.Category {
		case string(schema.CategoryBug):
			bugs++
		case string(schema.CategoryIdea):
			ideas++
		default:
			other++
		}
	}
	return bugs, ideas, other
}

// followUpCount is the sidebar entry of a project's follow-ups epic, absent when
// it has no open follow-up and no live Triage. Workspaces are filled by the caller.
func followUpCount(project string, e tickets.Epic, rec *triage.Record, sessionLive bool) (wire.FollowUpCount, bool) {
	bugs, ideas, other := splitFollowUps(e)
	live := rec != nil && rec.State == triage.StateLive
	if bugs+ideas+other == 0 && !live {
		return wire.FollowUpCount{}, false
	}
	c := wire.FollowUpCount{Project: project, Open: bugs + ideas + other, Bugs: bugs, Ideas: ideas, Other: other, Triage: wire.FollowUpTriageNone}
	if !live {
		return c, true
	}
	switch p := PlaceTriage(project, rec, sessionLive); {
	case p.Section == wire.SectionNeedsYou:
		c.Triage = wire.FollowUpTriageWaiting
	case p.Stopped:
		c.Triage = wire.FollowUpTriageStopped
	default:
		c.Triage = wire.FollowUpTriageRunning
	}
	open := map[string]bool{}
	for _, t := range e.Tickets {
		if t.Status == string(schema.StatusDraft) || t.Status == string(schema.StatusOpen) {
			open[project+":"+followUpsEpicName+"/"+t.Identifier] = true
		}
	}
	for _, r := range rec.Rows {
		if open[r.Address] {
			c.Left++
		}
	}
	return c, true
}

// followUpWords reads "5 bugs, 2 ideas"; follow-ups with no category count as "other".
func followUpWords(bugs, ideas, other int) string {
	var parts []string
	for _, c := range []struct {
		n         int
		one, many string
	}{{bugs, "bug", "bugs"}, {ideas, "idea", "ideas"}, {other, "other", "other"}} {
		if c.n == 1 {
			parts = append(parts, fmt.Sprintf("1 %s", c.one))
		} else if c.n > 1 {
			parts = append(parts, fmt.Sprintf("%d %s", c.n, c.many))
		}
	}
	return strings.Join(parts, ", ")
}
