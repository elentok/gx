package mockresults

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/testutil/mockcheck"
	"github.com/elentok/gx/tickets/mocklater"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/schema"
)

// AddOptions are the inputs of one `gx tickets mock add`.
type AddOptions struct {
	TicketPath  string
	WorktreeDir string
	ProjectDir  string
	Mock        string
	State       string
	Width       string
	Part        string
	Verdict     string
	Note        string
	PNGs        []string // a pass: the mock shot, then the built shot
	Terminal    bool
	// Unshowable marks an unchecked terminal result as one the mock cannot show.
	Unshowable bool
	// Approved reports whether a backed approval covers one difference of a
	// fail. A verify ticket reads it to settle a row; nil approves nothing.
	Approved ApprovedFunc
}

// Add checks o and writes its result line into the ticket's "## Mock results"
// section, replacing the line of the same unit.
func Add(o AddOptions) error {
	if err := refuseNoFixture(o.ProjectDir); err != nil {
		return err
	}
	var werr error
	err := schema.UpdateTicketWithBody(o.TicketPath, func(t *schema.Ticket, body *string) {
		verify := t.Type == schema.TypeVerify
		var r Result
		if r, werr = o.check(*body, verify); werr != nil {
			return
		}
		*body = schema.SetSection(*body, Heading, replaceLine(schema.Section(*body, Heading), r))
		if verify {
			*body, werr = o.settleRow(*body, r)
		}
	})
	if err != nil {
		return err
	}
	return werr
}

func refuseNoFixture(projectDir string) error {
	exempt, err := NoFixture(projectDir)
	if err != nil {
		return err
	}
	if exempt {
		return errors.New("no gx fixture: this project's trunk tree has no testutil/gxfixture, so the mock check does not apply")
	}
	return nil
}

// check validates o against the ticket body and builds its result.
func (o AddOptions) check(body string, verify bool) (Result, error) {
	r := Result{File: Resolve(o.ProjectDir, o.Mock), State: o.State, Width: mockmisses.NormalizeWidth(o.Width), Part: o.Part, Verdict: o.Verdict}
	if verify {
		allowed, err := o.allowedParts(r)
		if err == nil {
			err = schema.CheckMockPart(allowed, r.Part)
		}
		if err != nil {
			return r, err
		}
	} else if err := o.checkListed(body, r); err != nil {
		return r, err
	}
	if !o.Terminal && (o.Verdict == "pass" || o.Verdict == "fail") {
		return r, fmt.Errorf("only gx records a %s for a web mock: run `gx tickets mock check` (a terminal mock needs --terminal)", o.Verdict)
	}
	if o.Terminal && mockmisses.HoldsWebStates(r.File) {
		return r, fmt.Errorf("--terminal is refused: mock %s holds web states, so run `gx tickets mock check`", r.File)
	}
	if err := o.checkMark(); err != nil {
		return r, err
	}
	switch o.Verdict {
	case "pass":
		if err := o.checkPass(); err != nil {
			return r, err
		}
	case "fail":
		if err := checkDifferences(o.Note); err != nil {
			return r, err
		}
	case "unchecked":
		if strings.TrimSpace(o.Note) == "" {
			return r, errors.New("unchecked needs --note with the reason")
		}
	default:
		return r, fmt.Errorf("--verdict %q: want pass, fail or unchecked", o.Verdict)
	}
	ids, err := CurrentIDs(o.WorktreeDir)
	if err != nil {
		return r, err
	}
	if !o.Terminal && ids.Web == "" {
		return r, errors.New("the worktree has no webui/src to bind the result to (a terminal mock needs --terminal)")
	}
	later, err := mocklater.ForPath(o.TicketPath)
	if err != nil {
		return r, err
	}
	leftOut := later[mockmisses.StateKey{File: r.File, State: r.State}]
	r.Binding, r.MockHash, r.Note = binding(o.Terminal, ids), Hashes{}.Of(r.File, r.State, o.Terminal, leftOut), o.Note
	if o.Unshowable {
		r.Note = UnshowableMark + strings.TrimSpace(o.Note)
	}
	return r, nil
}

// checkMark keeps the unshowable mark explicit: only the flag writes it.
func (o AddOptions) checkMark() error {
	switch {
	case !o.Unshowable:
		if strings.HasPrefix(strings.TrimSpace(o.Note), strings.TrimSpace(UnshowableMark)) {
			return fmt.Errorf("--note starts with %q, which only --unshowable writes", UnshowableMark)
		}
	case !o.Terminal:
		return errors.New("--unshowable needs --terminal: `gx tickets mock check` records this for a web mock")
	case o.Verdict != "unchecked":
		return errors.New("--unshowable takes only --verdict unchecked")
	}
	return nil
}

// ListedState keeps the units of one state of a mock file, and refuses a mock or
// a state that none of units lists. It may overwrite units.
func ListedState(units []mockmisses.Unit, file, state string) ([]mockmisses.Unit, error) {
	units = slices.DeleteFunc(units, func(u mockmisses.Unit) bool { return u.File != file })
	if len(units) == 0 {
		return nil, fmt.Errorf("## Mock check does not list mock %s", file)
	}
	units = slices.DeleteFunc(units, func(u mockmisses.Unit) bool { return u.State != state })
	if len(units) == 0 {
		return nil, fmt.Errorf("## Mock check does not list state %q of mock %s", state, file)
	}
	return units, nil
}

// checkListed refuses a unit the ticket's "## Mock check" does not list, or a
// part the mock's state does not hold, unless the result says the mock cannot
// show it.
func (o AddOptions) checkListed(body string, r Result) error {
	units := mockmisses.Units(o.ProjectDir, body)
	if len(units) == 0 {
		return errors.New("the ticket has no ## Mock check units to record against")
	}
	units, err := ListedState(units, r.File, r.State)
	if err != nil {
		return err
	}
	units = slices.DeleteFunc(units, func(u mockmisses.Unit) bool { return u.Width != r.Width })
	if len(units) == 0 {
		return fmt.Errorf("## Mock check does not list width %s for state %q of mock %s", r.Width, r.State, r.File)
	}
	if !slices.ContainsFunc(units, func(u mockmisses.Unit) bool { return slices.Contains(u.Parts, r.Part) }) {
		return fmt.Errorf("## Mock check does not list part %q for state %q at width %s", r.Part, r.State, r.Width)
	}
	// The state is looked up even for an unshowable part: a whole state the mock
	// lacks is a question for the Person.
	parts, err := mockmisses.StateParts(r.File, r.State)
	if err != nil {
		return err
	}
	if !o.Unshowable && !slices.Contains(parts, r.Part) {
		return fmt.Errorf("mock %s does not hold part %q in state %q (parts it holds: %s)", r.File, r.Part, r.State, strings.Join(parts, ", "))
	}
	return nil
}

func (o AddOptions) checkPass() error {
	if len(o.PNGs) != 2 {
		return fmt.Errorf("pass needs --png twice (the mock shot, then the built shot), got %d", len(o.PNGs))
	}
	for _, p := range o.PNGs {
		if _, err := mockcheck.CheckPNG(p); err != nil {
			return fmt.Errorf("pass names an unviewable PNG: %w", err)
		}
	}
	return nil
}

// checkDifferences wants one "<part> <property>" line per difference.
func checkDifferences(note string) error {
	n := 0
	for line := range strings.Lines(note) {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if len(strings.Fields(line)) < 2 {
			return fmt.Errorf("fail note line %q is one word: write each difference as `<part> <property>`", line)
		}
		n++
	}
	if n == 0 {
		return errors.New("fail needs --note with one `<part> <property>` line per difference")
	}
	return nil
}

// replaceLine returns section with r's line in place of the line of its unit,
// or after the last line when there is none. Other lines stay as they are.
func replaceLine(section string, r Result) string {
	var out []string
	replaced := false
	for line := range strings.Lines(section) {
		line = strings.TrimRight(line, "\n")
		if old, ok := ParseLine(line); ok && old.sameUnit(r) {
			if !replaced {
				out = append(out, r.Line())
			}
			replaced = true
			continue
		}
		out = append(out, line)
	}
	if !replaced {
		out = append(out, r.Line())
	}
	return strings.Join(out, "\n")
}
