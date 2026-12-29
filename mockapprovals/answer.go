package mockapprovals

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/forkprogress"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// ApproveOption is the option id of an options question that approves.
const ApproveOption = ticketlog.ApproveOptionID

const mockCheckHeading = "Mock check"

// Refusals of an approval or a unit removal by answer. Each is distinct.
var (
	ErrNoAnswer     = errors.New("no answered question with that sequence number")
	ErrNotApproval  = errors.New("the answer is not an approval (yes, or the approve option; a note alone or Huh? does not count)")
	ErrNoDifference = errors.New("the question names no difference (or no unit, for a removal)")
	ErrUsed         = errors.New("that answer was already used")
	ErrNotPerson    = errors.New("only an answer from the web UI or the TUI counts")
)

// Refusals of an ask whose question carries a key.
var (
	ErrUnknownDifference = errors.New("the key is not a named difference of the recorded mock fail")
	ErrUnknownUnit       = errors.New("the unit is not listed in the ticket's ## Mock check, nor a part of a stored state")
	ErrForkQuestion      = errors.New("the fork-chain question is gone: hand the states to the mock review (`" +
		forkprogress.HandToReviewCommand("<parent>") + "`), then run the same add")
	ErrBothKeys        = errors.New("a question names a difference or a unit, not both")
	ErrDeclined        = errors.New("the Person already answered no to a question for this key: fix the difference instead")
	ErrDifferenceWaits = errors.New("differences wait for the mock review, so leave it recorded and finish")
)

// FindDifference returns the difference key ("state | part | property") names
// in a recorded fail of body's "## Mock results".
func FindDifference(body, key string) (Approval, bool) {
	fails := failsNaming(body, key)
	if len(fails) == 0 {
		return Approval{}, false
	}
	f := strings.Split(key, " | ")
	return Approval{Mock: fails[0].File, State: f[0], Part: f[1], Property: f[2]}, true
}

// failsNaming returns the recorded fails of body's "## Mock results" that name
// the difference key.
func failsNaming(body, key string) []mockresults.Result {
	f := strings.Split(key, " | ")
	if len(f) != 3 {
		return nil
	}
	var fails []mockresults.Result
	for line := range strings.Lines(schema.Section(body, mockresults.Heading)) {
		r, ok := mockresults.ParseLine(line)
		if !ok || r.Verdict != "fail" || r.State != f[0] {
			continue
		}
		for _, d := range mockresults.Differences(r.Note) {
			if d.Part == f[1] && d.Property == f[2] {
				fails = append(fails, r)
				break
			}
		}
	}
	return fails
}

// checkDifference refuses a key that names no recorded fail, and a web fail:
// those are all judged together in the mock review. Terminal mocks and projects
// without the gx fixture have no such review.
func checkDifference(projectDir, body, key string) error {
	fails := failsNaming(body, key)
	if len(fails) == 0 {
		return ErrUnknownDifference
	}
	if !slices.ContainsFunc(fails, func(r mockresults.Result) bool { return !r.Terminal() }) {
		return nil
	}
	exempt, err := mockresults.NoFixture(projectDir)
	if err != nil {
		return err
	}
	if !exempt {
		return ErrDifferenceWaits
	}
	return nil
}

// CheckAsk refuses a question key that names nothing the ticket has, a web
// difference, a key the Person already declined, or a fork-chain question. Any
// other question with no key passes.
func CheckAsk(projectDir, body string, q ticketlog.Question, events []ticketlog.LogEvent) error {
	switch {
	case q.Fork:
		return ErrForkQuestion
	case q.Difference == "" && q.Unit == "":
		return nil
	case q.Difference != "" && q.Unit != "":
		return ErrBothKeys
	case q.Difference != "":
		if err := checkDifference(projectDir, body, q.Difference); err != nil {
			return err
		}
	default:
		state, part, _ := strings.Cut(q.Unit, " | ")
		units := mockmisses.Units(projectDir, body)
		listed := slices.ContainsFunc(units, func(u mockmisses.Unit) bool {
			return u.State == state && (part == "" || slices.Contains(u.Parts, part))
		})
		if !listed && !storedPart(units, state, part) {
			return ErrUnknownUnit
		}
	}
	for _, r := range ticketlog.Rounds(events) {
		old := ticketlog.QuestionOfEvent(r.Question)
		if r.End != nil && r.End.Type == ticketlog.EventPauseAnswer && r.End.Choice == "no" &&
			old.Difference == q.Difference && old.Unit == q.Unit {
			return ErrDeclined
		}
	}
	return nil
}

// answered returns the question seq asked, once the Person approved it with an
// answer nothing has used yet.
func answered(events []ticketlog.LogEvent, seq int) (ticketlog.Question, ticketlog.LogEvent, error) {
	for _, r := range ticketlog.Rounds(events) {
		if r.Question.Seq != seq || r.End == nil || r.End.Type != ticketlog.EventPauseAnswer {
			continue
		}
		q, a := ticketlog.QuestionOfEvent(r.Question), *r.End
		switch {
		case !approves(q, a):
			return q, a, ErrNotApproval
		case !fromPerson(a):
			return q, a, ErrNotPerson
		case Used(events, seq):
			return q, a, ErrUsed
		}
		return q, a, nil
	}
	return ticketlog.Question{}, ticketlog.LogEvent{}, ErrNoAnswer
}

// approves says whether the answer a says yes to q. "Huh?" and a note alone do
// not.
func approves(q ticketlog.Question, a ticketlog.LogEvent) bool {
	return !a.Huh && (a.Choice == "yes" && q.Kind == ticketlog.QuestionYesNo ||
		a.Choice == ApproveOption && q.Kind == ticketlog.QuestionOptions)
}

func fromPerson(a ticketlog.LogEvent) bool {
	return a.Source == ticketlog.SourceWeb || a.Source == ticketlog.SourceTUI
}

// ApproveAnswer approves the difference question seq names, backed by the
// Person's answer to it: one line and one event, as Write does.
func ApproveAnswer(ticketPath string, seq int) error {
	events, err := ticketlog.ReadLog(ticketPath)
	if err != nil {
		return err
	}
	q, a, err := answered(events, seq)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(ticketPath)
	if err != nil {
		return err
	}
	ap, ok := FindDifference(string(raw), q.Difference)
	if !ok {
		return ErrNoDifference
	}
	ap.Citation, ap.Question = fmt.Sprintf("question %d", seq), seq
	values, err := recordedValues(ticketPath, string(raw), q.Difference)
	if err != nil {
		return err
	}
	written := false
	for _, d := range values {
		ap.MockValue, ap.BuiltValue = d.MockValue, d.BuiltValue
		switch err := Write(ticketPath, ap, a.Source); {
		case err == nil:
			written = true
		case !errors.Is(err, ErrDuplicate):
			return err
		}
	}
	if !written {
		return ErrDuplicate
	}
	return nil
}

// recordedValues are the differences recorded for key ("state | part |
// property") across the fails of its mock that name it, one per value pair.
func recordedValues(ticketPath, body, key string) ([]mockreview.Difference, error) {
	fails := failsNaming(body, key)
	f := strings.Split(key, " | ")
	var out []mockreview.Difference
	for _, r := range fails {
		if r.File != fails[0].File {
			continue
		}
		diffs, err := mockresults.RecordedDifferences(ticketPath, r)
		if err != nil {
			return nil, err
		}
		for _, d := range diffs {
			same := func(o mockreview.Difference) bool {
				return o.MockValue == d.MockValue && o.BuiltValue == d.BuiltValue
			}
			if d.Part == f[1] && d.Property == f[2] && !slices.ContainsFunc(out, same) {
				out = append(out, d)
			}
		}
	}
	return out, nil
}

// RemoveUnit removes the unit question seq names from the ticket's
// "## Mock check", backed by the Person's answer to it. A unit is a state (every
// line of it goes) or a part of a state (it leaves the parts list).
func RemoveUnit(ticketPath string, seq int) error {
	events, err := ticketlog.ReadLog(ticketPath)
	if err != nil {
		return err
	}
	q, a, err := answered(events, seq)
	if err != nil {
		return err
	}
	if q.Unit == "" {
		return ErrNoDifference
	}
	state, part, _ := strings.Cut(q.Unit, " | ")
	removed := false
	err = schema.UpdateTicketWithBody(ticketPath, func(_ *schema.Ticket, body *string) {
		var out []string
		// ticketPath is <project>/<epic>/issues/<file>.
		section := perStateForm(tickets.ProjectDirOf(ticketPath), *body)
		for line := range strings.Lines(section) {
			line = strings.TrimRight(line, "\n")
			kept, hit := dropUnit(line, state, part)
			removed = removed || hit
			if kept != "" || !hit {
				out = append(out, kept)
			}
		}
		if removed {
			*body = schema.SetSection(*body, mockCheckHeading, strings.Join(out, "\n"))
		}
	})
	if err != nil {
		return err
	}
	if !removed {
		return ErrUnknownUnit
	}
	_, err = ticketlog.AppendLog(ticketPath, ticketlog.LogEvent{
		Type: ticketlog.EventMockApproval, By: a.Source, Source: a.Source, Summary: "unit | " + q.Unit, Note: fmt.Sprintf("question %d", seq), Question: seq,
	})
	return err
}

// perStateForm is body's "## Mock check" with the old two-line form ("States:"
// and "Parts this ticket builds:") rewritten into per-state lines, so dropUnit
// can edit it. A section with no old-form lines that count
// (mockmisses.CheckLine.OldForm) comes back as it is.
func perStateForm(projectDir, body string) string {
	section := schema.Section(body, mockCheckHeading)
	var out []string
	states := false
	for _, l := range mockmisses.CheckLines(section) {
		if l.OldForm {
			states = states || strings.HasPrefix(l.Text, "States:")
			continue
		}
		out = append(out, l.Raw)
	}
	if !states {
		return section
	}
	for _, u := range mockmisses.Units(projectDir, body) {
		if len(u.Parts) == 0 {
			continue
		}
		width := u.Width
		if width != "" {
			width += "px"
		}
		out = append(out, fmt.Sprintf("- %s, %s, %s, parts: %s", u.File, u.State, width, strings.Join(u.Parts, ", ")))
	}
	return strings.Join(out, "\n")
}

// dropUnit applies the removal to one per-state line ("<file>, <state>,
// <width>, parts: <parts>"); hit says the line named the unit. A line left with
// no parts is dropped ("").
func dropUnit(line, state, part string) (kept string, hit bool) {
	f := strings.SplitN(line, ",", 4)
	if len(f) != 4 || strings.Trim(strings.TrimSpace(f[1]), "`") != state {
		return line, false
	}
	if part == "" {
		return "", true
	}
	rest, ok := strings.CutPrefix(strings.TrimSpace(f[3]), "parts:")
	if !ok {
		return line, false
	}
	parts := strings.Split(rest, ",")
	left := slices.DeleteFunc(slices.Clone(parts), func(p string) bool { return strings.Trim(strings.TrimSpace(p), "`") == part })
	if len(left) == len(parts) {
		return line, false
	}
	if len(left) == 0 {
		return "", true
	}
	return strings.Join(f[:3], ",") + ", parts:" + strings.Join(left, ","), true
}
