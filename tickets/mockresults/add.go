package mockresults

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil/mockcheck"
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
	// Approved reports whether a backed approval covers one difference of a
	// fail. A verify ticket reads it to settle a row; nil approves nothing.
	Approved func(body, file, state, part, property string) bool
}

// Add checks o and writes its result line into the ticket's "## Mock results"
// section, replacing the line of the same unit.
func Add(o AddOptions) error {
	exempt, err := NoFixture(o.ProjectDir)
	if err != nil {
		return err
	}
	if exempt {
		return errors.New("no gx fixture: this project's trunk tree has no testutil/gxfixture, so the mock check does not apply")
	}
	var werr error
	err = schema.UpdateTicketWithBody(o.TicketPath, func(t *schema.Ticket, body *string) {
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

// check validates o against the ticket body and builds its result.
func (o AddOptions) check(body string, verify bool) (Result, error) {
	r := Result{File: resolve(o.ProjectDir, o.Mock), State: o.State, Width: mockmisses.NormalizeWidth(o.Width), Part: o.Part, Verdict: o.Verdict}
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
	r.Binding, r.MockHash, r.Note = binding(o.Terminal, ids), MockHash(r.File), o.Note
	return r, nil
}

// checkListed refuses a unit the ticket's "## Mock check" does not list, or a
// part the mock's state does not hold.
func (o AddOptions) checkListed(body string, r Result) error {
	units := mockmisses.Units(o.ProjectDir, body)
	if len(units) == 0 {
		return errors.New("the ticket has no ## Mock check units to record against")
	}
	units = slices.DeleteFunc(units, func(u mockmisses.Unit) bool { return u.File != r.File })
	if len(units) == 0 {
		return fmt.Errorf("## Mock check does not list mock %s", r.File)
	}
	units = slices.DeleteFunc(units, func(u mockmisses.Unit) bool { return u.State != r.State })
	if len(units) == 0 {
		return fmt.Errorf("## Mock check does not list state %q of mock %s", r.State, r.File)
	}
	units = slices.DeleteFunc(units, func(u mockmisses.Unit) bool { return u.Width != r.Width })
	if len(units) == 0 {
		return fmt.Errorf("## Mock check does not list width %s for state %q of mock %s", r.Width, r.State, r.File)
	}
	if !slices.ContainsFunc(units, func(u mockmisses.Unit) bool { return slices.Contains(u.Parts, r.Part) }) {
		return fmt.Errorf("## Mock check does not list part %q for state %q at width %s", r.Part, r.State, r.Width)
	}
	parts, err := mockmisses.StateParts(r.File, r.State)
	if err != nil {
		return err
	}
	if !slices.Contains(parts, r.Part) {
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
	if o.Terminal {
		return nil
	}
	root, err := git.Toplevel(o.WorktreeDir)
	if err != nil {
		return err
	}
	if problem := mockcheck.StaleBuild(filepath.Join(root, "webui")); problem != "" {
		return errors.New(problem)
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
