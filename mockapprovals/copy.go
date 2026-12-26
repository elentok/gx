package mockapprovals

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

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

// mockState names one mock state of one mock file.
type mockState struct{ File, State string }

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

// Copy adds a's line to the ticket at ticketPath, backed by a mock.copy event
// that names the event seq of ticket src. It is the one writer of a copied line.
func Copy(ticketPath string, a Approval, src string, seq int) error {
	ev := ticketlog.LogEvent{Type: ticketlog.EventMockCopy, By: ticketlog.SourceGx, Source: ticketlog.SourceGx,
		Summary: a.Key(), Note: a.Citation, MockValue: a.MockValue, BuiltValue: a.BuiltValue, SourceTicket: src, SourceSeq: seq}
	return put(ticketPath, a, ev)
}

// unsettledStates lists the states of body that still need a check: those with
// a reachable part that is not checked and that are not handed to another ticket.
func unsettledStates(projectDir, addr, body string, ids mockresults.IDs, approved []Approval, removals Removals) []mockState {
	handed := mockresults.HandedStates(body)
	var out []mockState
	for _, s := range mockresults.Statuses(projectDir, addr, body, ids) {
		st := mockState{s.File, s.State}
		if handed[s.File+"|"+s.State] || s.Unreachable || slices.Contains(out, st) ||
			removals.Part(mockreview.Screen{File: s.File, State: s.State, Width: s.Width}, s.Part) {
			continue
		}
		if !mockresults.PartChecked(s, body, approverOf(approved)) {
			out = append(out, st)
		}
	}
	return out
}

// Fork copies the unsettled states of the ticket at origPath into the ticket at
// childPath: their "## Mock check" lines, their recorded results as they are
// (tree id and state hash unchanged, so staleness is judged by the binding), and
// their approval lines, each with a copy event. The original then marks each
// copied state "handed to <childAddr>", which its finish check counts as settled.
// worktree is the original's working tree, whose tree id decides what is fresh.
func Fork(projectDir, worktree, origAddr, origPath, childAddr, childPath string, read ReadSource) error {
	body, units, events, approved, states, err := unsettledOf(projectDir, worktree, origAddr, origPath, read)
	if err != nil || len(states) == 0 {
		return err
	}
	return moveStates(body, units, events, approved, states, origAddr, origPath, childAddr, childPath)
}

// ForkOpenDifferences is Fork for the states with an open difference.
func ForkOpenDifferences(projectDir, worktree, origAddr, origPath, childAddr, childPath string, read ReadSource) error {
	body, units, events, approved, _, err := unsettledOf(projectDir, worktree, origAddr, origPath, read)
	if err != nil {
		return err
	}
	states, err := openStates(origPath, body, units, approved)
	if err != nil || len(states) == 0 {
		return err
	}
	return moveStates(body, units, events, approved, states, origAddr, origPath, childAddr, childPath)
}

// OpenDifferenceKeys lists the "<file>|<state>" keys of the states that
// ForkOpenDifferences would move.
func OpenDifferenceKeys(projectDir, worktree, addr, path string, read ReadSource) ([]string, error) {
	body, units, _, approved, _, err := unsettledOf(projectDir, worktree, addr, path, read)
	if err != nil {
		return nil, err
	}
	states, err := openStates(path, body, units, approved)
	return stateKeys(states), err
}

// openStates lists the listed states of body, not handed to another ticket, with
// a fail result holding a difference that neither an approval of the ticket nor
// the epic's review data covers. A stale fail counts too: nothing says the
// difference is gone. path is the ticket's file.
func openStates(path, body string, units []mockmisses.Unit, approved []Approval) ([]mockState, error) {
	removals, err := RemovalsFor(path)
	if err != nil {
		return nil, err
	}
	review := removals.review
	handed := mockresults.HandedStates(body)
	var out []mockState
	for line := range strings.Lines(schema.Section(body, mockresults.Heading)) {
		r, ok := mockresults.ParseLine(line)
		if !ok || r.Verdict != "fail" {
			continue
		}
		st := mockState{r.File, r.State}
		listed := slices.ContainsFunc(units, func(u mockmisses.Unit) bool { return u.File == r.File && u.State == r.State })
		if !listed || handed[r.File+"|"+r.State] || slices.Contains(out, st) {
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

func stateKeys(states []mockState) []string {
	keys := make([]string, len(states))
	for i, s := range states {
		keys[i] = s.File + "|" + s.State
	}
	return keys
}

// HandOver is Fork for the one state (file, state) of the ticket at origPath,
// moved into the ticket at toPath. file is the resolved mock path. The caller
// has checked that the state is listed and unsettled.
func HandOver(projectDir, worktree, origAddr, origPath, toAddr, toPath, file, state string, read ReadSource) error {
	body, units, events, approved, _, err := unsettledOf(projectDir, worktree, origAddr, origPath, read)
	if err != nil {
		return err
	}
	return moveStates(body, units, events, approved, []mockState{{file, state}}, origAddr, origPath, toAddr, toPath)
}

// HandToReview leaves every state of states, of the ticket at path, to the mock
// review: each gets its handed line, and note is kept with the time of the call,
// quoted so that no line of it reads as a heading of the ticket. states are
// UnsettledKeys of the ticket.
func HandToReview(path string, states []string, note string, at time.Time) error {
	var handed, screens []string
	for _, key := range states {
		i := strings.LastIndex(key, "|")
		file, state := key[:i], key[i+1:]
		handed = append(handed, fmt.Sprintf("%s%s | %s | %s", mockresults.HandedPrefix, mockresults.ReviewTarget, file, state))
		screens = append(screens, fmt.Sprintf("- %s | %s", file, state))
	}
	quoted := "> " + strings.ReplaceAll(strings.TrimSpace(note), "\n", "\n> ")
	entry := fmt.Sprintf("### %s\n\n%s\n\n%s", at.UTC().Format(time.RFC3339), strings.Join(screens, "\n"), quoted)
	return schema.UpdateTicketWithBody(path, func(_ *schema.Ticket, b *string) {
		addLines(b, mockresults.Heading, handed)
		notes := schema.Section(*b, mockresults.ReviewNotesHeading)
		*b = schema.SetSection(*b, mockresults.ReviewNotesHeading, strings.TrimSpace(notes+"\n\n"+entry))
	})
}

func moveStates(body string, units []mockmisses.Unit, events []ticketlog.LogEvent, approved []Approval, states []mockState, origAddr, origPath, childAddr, childPath string) error {
	var checkLines, resultLines, handedLines []string
	for _, st := range states {
		for _, u := range units {
			if u.File == st.File && u.State == st.State {
				checkLines = append(checkLines, fmt.Sprintf("- `%s`, %s, %spx, parts: %s", u.File, u.State, u.Width, strings.Join(u.Parts, ", ")))
			}
		}
		for line := range strings.Lines(schema.Section(body, mockresults.Heading)) {
			if r, ok := mockresults.ParseLine(line); ok && r.File == st.File && r.State == st.State {
				resultLines = append(resultLines, strings.TrimSpace(line))
			}
		}
		handedLines = append(handedLines, fmt.Sprintf("%s%s | %s | %s", mockresults.HandedPrefix, childAddr, st.File, st.State))
	}
	err := schema.UpdateTicketWithBody(childPath, func(_ *schema.Ticket, b *string) {
		// A per-state line stops the old form from counting, so convert it first.
		// childPath is <project>/<epic>/issues/<file>.
		*b = schema.SetSection(*b, mockCheckHeading, perStateForm(filepath.Dir(filepath.Dir(filepath.Dir(childPath))), *b))
		addLines(b, mockCheckHeading, checkLines)
		addLines(b, mockresults.Heading, resultLines)
	})
	if err != nil {
		return err
	}
	for _, a := range approved {
		if !slices.Contains(states, mockState{a.Mock, a.State}) {
			continue
		}
		seq := sourceSeq(events, a)
		if err := Copy(childPath, a, origAddr, seq); err != nil && err != ErrDuplicate {
			return fmt.Errorf("copy the approval %q: %w", a.Key(), err)
		}
	}
	return schema.UpdateTicketWithBody(origPath, func(_ *schema.Ticket, b *string) {
		addLines(b, mockresults.Heading, handedLines)
	})
}

// UnsettledKeys lists the "<file>|<state>" keys of the states of the ticket at
// path that a fork would copy, with the same rule as Fork.
func UnsettledKeys(projectDir, worktree, addr, path string, read ReadSource) ([]string, error) {
	_, _, _, _, states, err := unsettledOf(projectDir, worktree, addr, path, read)
	return stateKeys(states), err
}

// unsettledOf reads the ticket at path and returns its body, listed units, log,
// accepted approvals and unsettled states. No units, or a project without the
// fixture, gives no states.
func unsettledOf(projectDir, worktree, addr, path string, read ReadSource) (body string, units []mockmisses.Unit, events []ticketlog.LogEvent, approved []Approval, states []mockState, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	body = string(raw)
	units = mockmisses.Units(projectDir, body)
	if len(units) == 0 {
		return
	}
	if exempt, nerr := mockresults.NoFixture(projectDir); nerr == nil && exempt {
		return
	}
	if events, err = ticketlog.ReadLog(path); err != nil {
		return
	}
	var ids mockresults.IDs
	if worktree != "" {
		if ids, err = currentIDs(worktree); err != nil {
			err = fmt.Errorf("cannot read the tree of %s to judge the mock results: %w", worktree, err)
			return
		}
	}
	approved = Accepted(body, events, read)
	removals, err := RemovalsFor(path)
	if err != nil {
		return
	}
	states = unsettledStates(projectDir, addr, body, ids, approved, removals)
	return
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
