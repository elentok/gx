package mockapprovals

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// ReadSource reads the log of the ticket at an address.
type ReadSource func(addr string) ([]ticketlog.LogEvent, error)

// currentIDs is swapped by tests, which have no git tree to read.
var currentIDs = mockresults.CurrentIDs

// Accepted returns the approval lines of body that an event backs: an
// approval event of its own, or a copy event whose source event exists in the
// source ticket's log. A source event backs one line only.
func Accepted(body string, events []ticketlog.LogEvent, read ReadSource) []Approval {
	out := Backed(body, events)
	used := map[string]bool{}
	for line := range strings.Lines(schema.Section(body, Heading)) {
		a, ok := parseLine(line)
		if !ok || slices.ContainsFunc(out, a.same) {
			continue
		}
		for _, ev := range events {
			id := fmt.Sprintf("%s#%d", ev.SourceTicket, ev.SourceSeq)
			if ev.Type != ticketlog.EventMockCopy || !a.backedBy(ev) || used[id] {
				continue
			}
			if src, err := read(ev.SourceTicket); err == nil && sourceSeq(src, a) == ev.SourceSeq {
				used[id] = true
				out = append(out, a)
				break
			}
		}
	}
	return out
}

// sourceSeq is the seq of the event in events that backs a, or 0.
func sourceSeq(events []ticketlog.LogEvent, a Approval) int {
	for _, ev := range events {
		if (ev.Type == ticketlog.EventMockApproval || ev.Type == ticketlog.EventMockCopy) && a.backedBy(ev) {
			return ev.Seq
		}
	}
	return 0
}

// unsettledStates lists the states of body that still need a check: those with
// a reachable part that is not checked and that are not handed to another ticket.
func unsettledStates(projectDir, addr, body string, ids mockresults.IDs, approved []Approval, removals Removals) []mockmisses.StateKey {
	handed := mockresults.HandedStates(body)
	var out []mockmisses.StateKey
	for _, s := range mockresults.Statuses(projectDir, addr, body, ids) {
		st := s.Key()
		if handed[st] || s.Unreachable || slices.Contains(out, st) ||
			removals.Part(mockreview.Screen{File: s.File, State: s.State, Width: s.Width}, s.Part) {
			continue
		}
		if !mockresults.PartChecked(s, body, approverOf(approved)) {
			out = append(out, st)
		}
	}
	return out
}

// openStates lists the listed states of body, not handed to another ticket, with
// a fail result holding a difference that neither an approval of the ticket nor
// the epic's review data covers. A stale fail counts too: nothing says the
// difference is gone. path is the ticket's file.
func openStates(path, body string, units []mockmisses.Unit, approved []Approval) ([]mockmisses.StateKey, error) {
	removals, err := RemovalsFor(path)
	if err != nil {
		return nil, err
	}
	review := removals.review
	handed := mockresults.HandedStates(body)
	var out []mockmisses.StateKey
	for line := range strings.Lines(schema.Section(body, mockresults.Heading)) {
		r, ok := mockresults.ParseLine(line)
		if !ok || r.Verdict != "fail" {
			continue
		}
		st := mockmisses.StateKey{File: r.File, State: r.State}
		listed := slices.ContainsFunc(units, func(u mockmisses.Unit) bool { return u.Key() == st })
		if !listed || handed[st] || slices.Contains(out, st) {
			continue
		}
		diffs, err := mockresults.RecordedDifferences(path, r)
		if err != nil {
			return nil, err
		}
		screen := mockreview.Screen{File: r.File, State: r.State, Width: r.Width}
		uncovered := func(d mockreview.Difference) bool {
			return !removals.Part(screen, d.Part) && !Kept(review, screen, d) && !slices.ContainsFunc(approved, func(a Approval) bool { return a.Covers(r.File, r.State, d) })
		}
		if slices.ContainsFunc(diffs, uncovered) {
			out = append(out, st)
		}
	}
	return out, nil
}

// HandToReview leaves every state of states, of the ticket at path, to the mock
// review: each gets its handed line, and note is kept with the time of the call,
// quoted so that no line of it reads as a heading of the ticket. states are
// UnsettledKeys of the ticket.
func HandToReview(path string, states []mockmisses.StateKey, note string, at time.Time) error {
	var handed, screens []string
	for _, st := range states {
		handed = append(handed, fmt.Sprintf("%s%s | %s | %s", mockresults.HandedPrefix, mockresults.ReviewTarget, st.File, st.State))
		screens = append(screens, fmt.Sprintf("- %s | %s", st.File, st.State))
	}
	quoted := "> " + strings.ReplaceAll(strings.TrimSpace(note), "\n", "\n> ")
	entry := fmt.Sprintf("### %s\n\n%s\n\n%s", at.UTC().Format(time.RFC3339), strings.Join(screens, "\n"), quoted)
	return schema.UpdateTicketWithBody(path, func(_ *schema.Ticket, b *string) {
		addLines(b, mockresults.Heading, handed)
		notes := schema.Section(*b, mockresults.ReviewNotesHeading)
		*b = schema.SetSection(*b, mockresults.ReviewNotesHeading, strings.TrimSpace(notes+"\n\n"+entry))
	})
}

// States is one ticket's mock states, read and judged once.
type States struct {
	addr, path, body string
	units            []mockmisses.Unit
	events           []ticketlog.LogEvent
	approved         []Approval
	unsettled        []mockmisses.StateKey
}

// Read reads the ticket at path: its body, listed units, log, accepted
// approvals and unsettled states. No units, or a project without the fixture,
// gives no states. worktree is its working tree, whose tree id decides what is
// fresh.
func Read(projectDir, worktree, addr, path string, read ReadSource) (s *States, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	s = &States{addr: addr, path: path, body: string(raw)}
	s.units = mockmisses.Units(projectDir, s.body)
	if len(s.units) == 0 {
		return
	}
	if exempt, nerr := mockresults.NoFixture(projectDir); nerr == nil && exempt {
		return
	}
	if s.events, err = ticketlog.ReadLog(path); err != nil {
		return
	}
	var ids mockresults.IDs
	if worktree != "" {
		if ids, err = currentIDs(worktree); err != nil {
			err = fmt.Errorf("cannot read the tree of %s to judge the mock results: %w", worktree, err)
			return
		}
	}
	s.approved = Accepted(s.body, s.events, read)
	removals, err := RemovalsFor(path)
	if err != nil {
		return
	}
	s.unsettled = unsettledStates(projectDir, addr, s.body, ids, s.approved, removals)
	return
}

// Unsettled lists the states a fork would copy.
func (s *States) Unsettled() []mockmisses.StateKey { return s.unsettled }

// Fork plans the move of the unsettled states.
func (s *States) Fork() Plan { return s.plan(s.unsettled) }

// ForkOpenDifferences is Fork for the states with an open difference.
func (s *States) ForkOpenDifferences() (Plan, error) {
	states, err := openStates(s.path, s.body, s.units, s.approved)
	return s.plan(states), err
}

// HandOver plans the move of the one state (file, state). file is the resolved
// mock path. The caller has checked that the state is listed and unsettled.
func (s *States) HandOver(file, state string) Plan {
	return s.plan([]mockmisses.StateKey{{File: file, State: state}})
}

// Plan is what a move writes, built before any write.
type Plan struct {
	origAddr, origPath      string
	states                  []mockmisses.StateKey
	checkLines, resultLines []string
	approvals               []plannedCopy
}

// plannedCopy is an approval line and the copy event that backs it.
type plannedCopy struct {
	approval Approval
	event    ticketlog.LogEvent
}

// Keys lists the states the plan moves.
func (p Plan) Keys() []mockmisses.StateKey { return p.states }

func (s *States) plan(states []mockmisses.StateKey) Plan {
	p := Plan{origAddr: s.addr, origPath: s.path, states: states}
	for _, st := range states {
		for _, u := range s.units {
			if u.Key() == st {
				p.checkLines = append(p.checkLines, fmt.Sprintf("- `%s`, %s, %spx, parts: %s", u.File, u.State, u.Width, strings.Join(u.Parts, ", ")))
			}
		}
		for line := range strings.Lines(schema.Section(s.body, mockresults.Heading)) {
			if r, ok := mockresults.ParseLine(line); ok && r.File == st.File && r.State == st.State {
				p.resultLines = append(p.resultLines, strings.TrimSpace(line))
			}
		}
	}
	for _, a := range s.approved {
		if slices.Contains(states, mockmisses.StateKey{File: a.Mock, State: a.State}) {
			p.approvals = append(p.approvals, plannedCopy{a, ticketlog.LogEvent{Type: ticketlog.EventMockCopy, By: ticketlog.SourceGx,
				Source: ticketlog.SourceGx, Summary: a.Key(), Note: a.Citation, MockValue: a.MockValue, BuiltValue: a.BuiltValue,
				SourceTicket: s.addr, SourceSeq: sourceSeq(s.events, a)}})
		}
	}
	return p
}

// Section is a section of the child that a move writes besides its own.
type Section struct{ Heading, Content string }

// Move copies the planned states into the ticket at childPath: their "## Mock
// check" lines, their recorded results as they are (tree id and state hash
// unchanged, so staleness is judged by the binding), and their approval lines,
// each with a copy event. It is the one writer of a copied line. The original
// then marks each state "handed to <childAddr>", which its finish check counts
// as settled. extra sections are set on the child in the same write.
//
// The events go first, since an event with no line backs nothing. A failed
// write of the original puts the child back.
func (p Plan) Move(childAddr, childPath string, extra ...Section) error {
	if len(p.states) == 0 {
		return nil
	}
	for _, c := range p.approvals {
		if err := appendEvent(childPath, c.event); err != nil {
			return fmt.Errorf("copy the approval %q: %w", c.approval.Key(), err)
		}
	}
	var before string
	err := schema.UpdateTicketWithBody(childPath, func(_ *schema.Ticket, b *string) {
		before = *b
		// A per-state line stops the old form from counting, so convert it first.
		*b = schema.SetSection(*b, mockCheckHeading, perStateForm(tickets.ProjectDirOf(childPath), *b))
		addLines(b, mockCheckHeading, p.checkLines)
		addLines(b, mockresults.Heading, p.resultLines)
		for _, c := range p.approvals {
			if _, dup := find(schema.Section(*b, Heading), c.approval); !dup {
				addLines(b, Heading, []string{c.approval.Line()})
			}
		}
		for _, s := range extra {
			*b = schema.SetSection(*b, s.Heading, s.Content)
		}
	})
	if err != nil {
		return err
	}
	var handed []string
	for _, st := range p.states {
		handed = append(handed, fmt.Sprintf("%s%s | %s | %s", mockresults.HandedPrefix, childAddr, st.File, st.State))
	}
	err = schema.UpdateTicketWithBody(p.origPath, func(_ *schema.Ticket, b *string) {
		addLines(b, mockresults.Heading, handed)
	})
	if err == nil {
		return nil
	}
	undoErr := schema.UpdateTicketWithBody(childPath, func(_ *schema.Ticket, b *string) {
		headings := []string{mockCheckHeading, mockresults.Heading, Heading}
		for _, s := range extra {
			headings = append(headings, s.Heading)
		}
		for _, heading := range headings {
			if schema.HasSection(before, heading) {
				*b = schema.SetSection(*b, heading, schema.Section(before, heading))
			} else {
				*b = schema.RemoveSection(*b, heading)
			}
		}
	})
	return errors.Join(err, undoErr)
}

// addLines appends the lines of lines that the section does not hold yet.
func addLines(body *string, heading string, lines []string) {
	section := schema.Section(*body, heading)
	have := map[string]bool{}
	for l := range strings.Lines(section) {
		have[strings.TrimSpace(l)] = true
	}
	for _, l := range lines {
		if !have[l] {
			section = strings.TrimRight(section, "\n") + "\n" + l
		}
	}
	*body = schema.SetSection(*body, heading, strings.TrimLeft(section, "\n"))
}
