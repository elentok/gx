package epics

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	wirelist "github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/tickets"
)

// PillNeedsYou marks a Follow-ups card whose project has a question or a failed judge.
const PillNeedsYou = "Needs you"

// FollowUps is the Follow-ups page's read. The card counts its questions and
// failures from it, so the page and the card never disagree. May be nil.
type FollowUps interface {
	List(q wirelist.FollowUpQuery) (wirelist.FollowUpList, error)
}

// followUpNeeds is what one project's follow-ups ask of the person.
type followUpNeeds struct {
	questions, failures int
	// since is the start of the oldest question or failure.
	since time.Time
}

// followUpState reads, per project, the open questions and failures, and per
// Ready epic address the follow-ups it holds.
func (s *Epics) followUpState() (map[string]followUpNeeds, map[string]int) {
	needs, ready := map[string]followUpNeeds{}, map[string]int{}
	if s.FollowUps == nil {
		return needs, ready
	}
	// The open groups are never cut, so a one-result page is enough.
	l, err := s.FollowUps.List(wirelist.FollowUpQuery{Limit: 1})
	if err != nil {
		s.Log.Warn("follow-ups card: read follow-ups", "err", err)
		return needs, ready
	}
	add := func(rows []wirelist.FollowUpRow, count func(*followUpNeeds)) {
		for _, r := range rows {
			n := needs[r.Project]
			count(&n)
			if n.since.IsZero() || (!r.Since.IsZero() && r.Since.Before(n.since)) {
				n.since = r.Since
			}
			needs[r.Project] = n
		}
	}
	add(l.Asking, func(n *followUpNeeds) { n.questions++ })
	add(l.Failed, func(n *followUpNeeds) { n.failures++ })
	for _, r := range l.ReadyEpics {
		ready[r.Address] = r.FollowUps
	}
	return needs, ready
}

// followUpsCard is the one card of a project's follow-ups epic, absent when it
// has no open follow-up. The epic itself never gets a plain card.
func followUpsCard(project string, e tickets.Epic, n followUpNeeds) (wire.EpicListRow, bool) {
	bugs, ideas, other := splitFollowUps(e)
	if bugs+ideas+other == 0 {
		return wire.EpicListRow{}, false
	}
	address := queue.RootRef{Project: project, Epic: followUpsEpicName}.String()
	row := wire.EpicListRow{
		Address: address, Project: project, Name: followUpsEpicName, Kind: wire.EpicKindLoop,
		State: wire.EpicListFollowUps, Addresses: []string{address}, CardKind: wire.CardKindFollowUps,
		Section: wire.SectionReadyToDesign, StatusWords: followUpWords(bugs, ideas, other),
		Actions: []wire.CardAction{{
			Kind: wire.CardActionOpen, Label: "Follow-ups", Target: project,
			Link: "#/follow-ups?project=" + url.QueryEscape(project),
		}},
	}
	if n.questions+n.failures > 0 {
		row.Section, row.StatePill, row.StepLine, row.WaitingSince = wire.SectionNeedsYou, PillNeedsYou, needsLine(n), n.since
	}
	return row, true
}

// needsLine reads "2 questions · 1 failed", with only the non-zero parts.
func needsLine(n followUpNeeds) string {
	var parts []string
	if n.questions > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", n.questions, plural(n.questions, "question", "questions")))
	}
	if n.failures > 0 {
		parts = append(parts, fmt.Sprintf("%d failed", n.failures))
	}
	return strings.Join(parts, " · ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// readyFollowUpsLine reads "6 follow-ups" on the open Ready epic's card.
func readyFollowUpsLine(n int) string {
	return fmt.Sprintf("%d %s", n, plural(n, "follow-up", "follow-ups"))
}
