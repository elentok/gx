package mockresults

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets/mocklater"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/schema"
)

// Measured is what the screen check found for one part of a state.
type Measured struct {
	Part, Verdict string
	Differences   []Difference // of a fail
	Reason        string       // of an unchecked part
}

// MeasuredOptions are the measured results of one mock file, state and width.
type MeasuredOptions struct {
	TicketPath  string
	WorktreeDir string
	ProjectDir  string
	Mock        string
	State       string
	Width       string
	Results     []Measured
	// Listed, when set, are the screen's listed parts: the line of any other part
	// is dropped unless Results holds it again. A stale one would count the part
	// as checked and could block `gx tickets mock repair`.
	Listed []string
	// Approved is as AddOptions.Approved.
	Approved ApprovedFunc
}

// AddMeasured writes the results of one screen into the ticket, all or none.
// Unlike Add it takes no pictures: the check keeps those itself.
func AddMeasured(o MeasuredOptions) error {
	if err := refuseNoFixture(o.ProjectDir); err != nil {
		return err
	}
	if len(o.Results) == 0 {
		return errors.New("no measured results to write")
	}
	ids, err := CurrentIDs(o.WorktreeDir)
	if err != nil {
		return err
	}
	if ids.Web == "" {
		return errors.New("the worktree has no webui/src to bind the result to")
	}
	file := Resolve(o.ProjectDir, o.Mock)
	later, err := mocklater.ForPath(o.TicketPath)
	if err != nil {
		return err
	}
	hash := Hashes{}.Of(file, o.State, false, later[mockmisses.StateKey{File: file, State: o.State}])
	var results []Result
	for _, m := range o.Results {
		note, err := m.note()
		if err != nil {
			return fmt.Errorf("part %q: %w", m.Part, err)
		}
		results = append(results, Result{
			File: file, State: o.State, Width: mockmisses.NormalizeWidth(o.Width), Part: m.Part,
			Verdict: m.Verdict, Binding: binding(false, ids), MockHash: hash, Note: note,
		})
	}

	row := AddOptions{
		TicketPath: o.TicketPath, WorktreeDir: o.WorktreeDir, ProjectDir: o.ProjectDir, Approved: o.Approved,
	}
	var werr error
	err = schema.UpdateTicketWithBody(o.TicketPath, func(t *schema.Ticket, body *string) {
		verify := t.Type == schema.TypeVerify
		if verify {
			var allowed []string
			if allowed, werr = row.allowedParts(results[0]); werr != nil {
				return
			}
			for _, r := range results {
				if werr = schema.CheckMockPart(allowed, r.Part); werr != nil {
					return
				}
			}
		}
		section := schema.Section(*body, Heading)
		if o.Listed != nil {
			section = dropUnlisted(section, results[0], o.Listed)
		}
		for _, r := range results {
			section = replaceLine(section, r)
		}
		next := schema.SetSection(*body, Heading, section)
		if verify {
			if next, werr = row.settleRow(next, results[0]); werr != nil {
				return
			}
		}
		*body = next
	})
	if err != nil {
		return err
	}
	return werr
}

// dropUnlisted returns section without the web lines of screen's file, state and
// width whose part is not listed.
func dropUnlisted(section string, screen Result, listed []string) string {
	var out []string
	for line := range strings.Lines(section) {
		line = strings.TrimRight(line, "\n")
		old, ok := ParseLine(line)
		if ok && !old.Terminal() && old.File == screen.File && old.State == screen.State &&
			old.Width == screen.Width && !slices.Contains(listed, old.Part) {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// note is what m's result line says after the hash.
func (m Measured) note() (string, error) {
	switch m.Verdict {
	case "pass":
		return "", nil
	case "fail":
		lines := make([]string, len(m.Differences))
		for i, d := range m.Differences {
			lines[i] = d.Part + " " + d.Property
		}
		note := strings.Join(lines, "\n")
		return note, checkDifferences(note)
	case "unchecked":
		if strings.TrimSpace(m.Reason) == "" {
			return "", errors.New("unchecked needs a reason")
		}
		return m.Reason, nil
	}
	return "", fmt.Errorf("verdict %q: want pass, fail or unchecked", m.Verdict)
}

// CheckFixture refuses a project the mock check does not apply to.
func CheckFixture(projectDir string) error { return refuseNoFixture(projectDir) }

// CheckUnits lists the units the screen check of this ticket runs: VerifyUnits
// on a mock review ticket and on a verify ticket, cut to its "Mock states:"
// lines when it has "## Stories", else the ticket's own, each screen once.
// unbuilt are the listed states that no implement ticket builds.
func CheckUnits(ticketPath, projectDir string) (units []mockmisses.Unit, unbuilt []string, err error) {
	raw, err := os.ReadFile(ticketPath)
	if err != nil {
		return nil, nil, err
	}
	t, err := schema.ParseTicketFromRaw(string(raw), ticketPath)
	if err != nil {
		return nil, nil, err
	}
	if t.Type == schema.TypeVerify || t.Type == schema.TypeMockReview {
		units, err = VerifyUnits(ticketPath, projectDir)
		body := schema.ParseBody(string(raw))
		if err != nil || t.Type != schema.TypeVerify || !schema.HasSection(body, schema.StoriesHeading) {
			return units, nil, err
		}
		return listedUnits(units, schema.ParseStories(body))
	}
	return MergeUnits(mockmisses.Units(projectDir, schema.ParseBody(string(raw)))), nil, nil
}

// listedUnits keeps the units of the states that the "Mock states:" keys name.
func listedUnits(units []mockmisses.Unit, keys []string) (listed []mockmisses.Unit, unbuilt []string, err error) {
	prefix := schema.MockStatesKey("")
	var states []string
	for _, key := range keys {
		if state, ok := strings.CutPrefix(key, prefix); ok {
			states = append(states, state)
		}
	}
	if len(states) == 0 {
		return nil, nil, errors.New("## Stories lists no Mock states")
	}
	for _, state := range states {
		if !slices.ContainsFunc(units, func(u mockmisses.Unit) bool { return u.State == state }) {
			unbuilt = append(unbuilt, state)
		}
	}
	listed = slices.DeleteFunc(units, func(u mockmisses.Unit) bool { return !slices.Contains(states, u.State) })
	return listed, unbuilt, nil
}

// VerifyUnits lists the units a verify ticket checks: each mock, state and width
// that an implement ticket of its epic lists in "## Mock check", with the parts
// of all of them. Another epic's tickets and the verify ticket itself never count.
func VerifyUnits(ticketPath, projectDir string) ([]mockmisses.Unit, error) {
	bodies, err := implementBodies(ticketPath)
	if err != nil {
		return nil, err
	}
	var units []mockmisses.Unit
	for _, body := range bodies {
		units = append(units, mockmisses.Units(projectDir, body)...)
	}
	return MergeUnits(units), nil
}

// ReviewHandedForVerify is the set of states that the screen check of a verify
// ticket leaves to the mock review. It is empty for any other ticket: the mock
// review runs those states.
func ReviewHandedForVerify(ticketPath string) (map[mockmisses.StateKey]bool, error) {
	raw, err := os.ReadFile(ticketPath)
	if err != nil {
		return nil, err
	}
	t, err := schema.ParseTicketFromRaw(string(raw), ticketPath)
	if err != nil || t.Type != schema.TypeVerify {
		return nil, err
	}
	bodies, err := implementBodies(ticketPath)
	if err != nil {
		return nil, err
	}
	out := map[mockmisses.StateKey]bool{}
	for _, body := range bodies {
		maps.Copy(out, HandedToReview(body))
	}
	return out, nil
}

// implementBodies are the bodies of the implement tickets beside ticketPath.
func implementBodies(ticketPath string) ([]string, error) {
	issues := filepath.Dir(ticketPath)
	entries, err := os.ReadDir(issues)
	if err != nil {
		return nil, err
	}
	var bodies []string
	for _, e := range entries {
		path := filepath.Join(issues, e.Name())
		if e.IsDir() || filepath.Ext(path) != ".md" || path == ticketPath {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if t, err := schema.ParseTicketFromRaw(string(raw), path); err != nil || t.Type != schema.TypeImplement {
			continue
		}
		bodies = append(bodies, schema.ParseBody(string(raw)))
	}
	return bodies, nil
}

// MergeUnits sorts units and joins the parts of the same screen.
func MergeUnits(units []mockmisses.Unit) []mockmisses.Unit {
	slices.SortStableFunc(units, compareUnits)
	var out []mockmisses.Unit
	for _, u := range units {
		if n := len(out); n > 0 && compareUnits(out[n-1], u) == 0 {
			out[n-1].Parts = append(out[n-1].Parts, u.Parts...)
			continue
		}
		u.Parts = slices.Clone(u.Parts)
		out = append(out, u)
	}
	for i := range out {
		slices.Sort(out[i].Parts)
		out[i].Parts = slices.Compact(out[i].Parts)
	}
	return out
}

func compareUnits(a, b mockmisses.Unit) int {
	return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.State, b.State), cmp.Compare(a.Width, b.Width))
}
