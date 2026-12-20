package mockapprovals

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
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
		if !ok || slices.ContainsFunc(out, func(o Approval) bool { return o.Key() == a.Key() }) {
			continue
		}
		for _, ev := range events {
			id := fmt.Sprintf("%s#%d", ev.SourceTicket, ev.SourceSeq)
			if ev.Type != ticketlog.EventMockCopy || ev.Summary != a.Key() || ev.Note != a.Citation || used[id] {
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
		if (ev.Type == ticketlog.EventMockApproval || ev.Type == ticketlog.EventMockCopy) && ev.Summary == a.Key() && ev.Note == a.Citation {
			return ev.Seq
		}
	}
	return 0
}

// Copy adds a's line to the ticket at ticketPath, backed by a mock.copy event
// that names the event seq of ticket src. It is the one writer of a copied line.
func Copy(ticketPath string, a Approval, src string, seq int) error {
	ev := ticketlog.LogEvent{Type: ticketlog.EventMockCopy, By: ticketlog.SourceGx, Source: ticketlog.SourceGx,
		Summary: a.Key(), Note: a.Citation, SourceTicket: src, SourceSeq: seq}
	return put(ticketPath, a, ev)
}

// unsettledStates lists the states of body that are not settled: a state is
// settled when each listed part has a fresh pass, or a fresh fail whose every
// named difference is approved, or when the state is handed to another ticket.
func unsettledStates(projectDir, addr, body string, ids mockresults.IDs, hashes map[string]string, approved []Approval) []mockState {
	handed := mockresults.HandedStates(body)
	var out []mockState
	for _, s := range mockresults.Statuses(projectDir, addr, body, ids, hashes) {
		st := mockState{s.File, s.State}
		if handed[s.File+"|"+s.State] || slices.Contains(out, st) {
			continue
		}
		if !mockresults.PartSettled(s, body, approvedIn(approved)) {
			out = append(out, st)
		}
	}
	return out
}

// approvedIn is the hook form of a list of approvals.
func approvedIn(approved []Approval) mockresults.ApprovedFunc {
	return func(_, file, state, part, property string) bool {
		key := Approval{Mock: file, State: state, Part: part, Property: property}.Key()
		return slices.ContainsFunc(approved, func(a Approval) bool { return a.Key() == key })
	}
}

// Fork copies the unsettled states of the ticket at origPath into the ticket at
// childPath: their "## Mock check" lines, their recorded results as they are
// (tree id and mock hash unchanged, so staleness is judged by the binding), and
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
	keys := make([]string, len(states))
	for i, s := range states {
		keys[i] = s.File + "|" + s.State
	}
	return keys, err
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
	hashes := map[string]string{}
	for _, u := range units {
		hashes[u.File] = mockresults.MockHash(u.File)
	}
	approved = Accepted(body, events, read)
	states = unsettledStates(projectDir, addr, body, ids, hashes, approved)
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
