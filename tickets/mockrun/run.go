// Package mockrun runs the screen check of a ticket's listed web states and
// records what it finds.
package mockrun

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/tickets/mocklater"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
)

// Options are one run of the check.
type Options struct {
	TicketPath, ProjectDir string
	// Browser.Dir is the root of the ticket's worktree; its Env is also the env
	// of the fixture and the build.
	Browser mockcapture.Browser
	// Approved is as mockresults.AddOptions.Approved.
	Approved mockresults.ApprovedFunc
	Out      io.Writer
	// Units, when set, are checked instead of the ticket's own states.
	Units []mockmisses.Unit
	// Report, when set, is filled with what Run found.
	Report *Report
}

// Report tells a caller apart a check that found problems from one that could
// not run, which Run's error alone does not.
type Report struct {
	// Complete says every state was looked at and its outcome recorded.
	Complete bool
	// Unchecked are the states with a part that was not compared.
	Unchecked []mockmisses.Unit
	// Unshowable are the parts the mock cannot show, by screen. A screen in
	// Unchecked with none was not measured.
	Unshowable map[mockreview.Screen][]string
	// Skipped are the states that are not run, whose old records stay.
	Skipped []mockmisses.Unit
	// FixtureErr is a fixture that did not start.
	FixtureErr error
	// CompareErr is set when the compare of every state that ran failed with an
	// error that says nothing about the state, such as a browser that crashed.
	CompareErr error
}

// compareError is a compare that failed other than with a
// *mockcapture.StateFailure.
type compareError struct{ error }

// Error drops color codes: the text is shown as the cause of a paused review.
func (e compareError) Error() string { return ansi.Strip(e.error.Error()) }

func (e compareError) Unwrap() error { return e.error }

// Deps are the slow parts of a run.
type Deps struct {
	// Prepare installs and builds the web app of the worktree at root.
	Prepare func(ctx context.Context, root string) error
	Start   mockcapture.FixtureStarter
	Compare func(context.Context, mockcapture.Browser, mockcapture.CompareRequest) (mockcapture.Compared, error)
	// Repair is nil for mockcapture.Repair.
	Repair func(context.Context, mockcapture.Browser, mockcapture.RepairRequest, io.Writer) error
}

// Run checks every listed state and writes each one's results as soon as it is
// done. It fails when a state was not measured, or the check could not start.
func Run(ctx context.Context, o Options, d Deps) error {
	if err := mockresults.CheckFixture(o.ProjectDir); err != nil {
		return err
	}
	if o.Report == nil {
		o.Report = &Report{}
	}
	// The caller's Units are run as they are: the mock review also measures a
	// removed part that the stored mock still has.
	units := o.Units
	var unbuiltErr error
	switch {
	case units == nil:
		var err error
		if units, unbuiltErr, err = o.ownUnits(); err != nil {
			return err
		}
		if len(units) == 0 {
			o.Report.Complete = true
			return unbuiltErr
		}
	case len(units) == 0:
		return errNoStates
	}
	if err := d.Prepare(ctx, o.Browser.Dir); err != nil {
		return fmt.Errorf("the check could not start: %w", err)
	}
	later, err := mocklater.ForPath(o.TicketPath)
	if err != nil {
		return err
	}
	// The update of a mock after its review keeps every marked part, listed or not,
	// so only the review's check looks for the unlisted ones.
	ticket, err := schema.ParseTicket(o.TicketPath)
	if err != nil {
		return err
	}
	review := ticket.Type == schema.TypeMockReview
	var removals mockapprovals.Removals
	if review {
		if removals, err = mockapprovals.RemovalsFor(o.TicketPath); err != nil {
			return err
		}
	}
	errs := []error{unbuiltErr}
	failed, ran := 0, 0
	flagged := false
	var broken []error
	for _, u := range units {
		if ctx.Err() != nil {
			break
		}
		name := unitName(u)
		terminal, err := o.recordedAsTerminal(u)
		if err != nil {
			return err
		}
		if terminal {
			fmt.Fprintf(o.Out, "%s: skipped: a terminal mock, use `gx tickets mock add --terminal`\n", name)
			o.Report.Skipped = append(o.Report.Skipped, u)
			continue
		}
		leftOut := later[u.Key()]
		if mockmisses.Unreachable(u.File, u.State, leftOut) {
			fmt.Fprintf(o.Out, "%s: skipped: only the later part(s) %s can reach this state\n", name, strings.Join(leftOut, ", "))
			o.Report.Skipped = append(o.Report.Skipped, u)
			continue
		}
		got, stopErr, checkErr := o.check(ctx, d, u, leftOut, review)
		errs = append(errs, stopErr)
		// A cancelled state says nothing about the build.
		if ctx.Err() != nil {
			break
		}
		ran++
		if errors.As(checkErr, new(compareError)) {
			broken = append(broken, checkErr)
		}
		// An unlisted part that a Person's answer removes is expected to be absent.
		screen := mockreview.Screen{File: u.File, State: u.State, Width: u.Width}
		got.Parts = slices.DeleteFunc(got.Parts, func(p mockcapture.ComparedPart) bool {
			return p.Unlisted && removals.Part(screen, p.Name) && !removals.NotYetInMock(screen, p.Name)
		})
		line, details, measured, err := o.record(u, got, checkErr, review)
		if err != nil {
			return errors.Join(append(errs, fmt.Errorf("%s: %w", name, err))...)
		}
		if !measured {
			failed++
		}
		if !measured || slices.ContainsFunc(got.Parts, func(p mockcapture.ComparedPart) bool { return p.InvalidMock != "" }) {
			o.Report.Unchecked = append(o.Report.Unchecked, u)
		}
		for _, p := range got.Parts {
			if p.InvalidMock == "" {
				continue
			}
			if o.Report.Unshowable == nil {
				o.Report.Unshowable = map[mockreview.Screen][]string{}
			}
			o.Report.Unshowable[screen] = append(o.Report.Unshowable[screen], p.Name)
		}
		fmt.Fprintf(o.Out, "%s: %s\n", name, line)
		for _, detail := range details {
			fmt.Fprintf(o.Out, "  %s\n", detail)
		}
		flagged = flagged || !measured || len(details) > 0
	}
	if flagged {
		fmt.Fprintln(o.Out, "Read the pictures of each state listed above. The results are recorded in the ticket's ## "+mockresults.Heading+".")
	}
	o.Report.Complete = ctx.Err() == nil
	if ran > 0 && len(broken) == ran {
		o.Report.CompareErr = broken[0]
	}
	if failed > 0 {
		errs = append(errs, fmt.Errorf("%d state(s) not measured", failed))
	}
	return errors.Join(append(errs, ctx.Err())...)
}

var errNoStates = errors.New("no ## Mock check states to run")

// ownUnits are the ticket's states to run, without what the Person removed.
// unbuiltErr names the listed states that cannot run, and does not stop the rest.
func (o Options) ownUnits() (units []mockmisses.Unit, unbuiltErr, err error) {
	units, unbuilt, err := mockresults.CheckUnits(o.TicketPath, o.ProjectDir)
	if err != nil {
		return nil, nil, err
	}
	if len(units) == 0 && len(unbuilt) == 0 {
		return nil, nil, errNoStates
	}
	removals, err := mockapprovals.RemovalsFor(o.TicketPath)
	if err != nil {
		return nil, nil, err
	}
	units, removed := removals.Standing(units, nil)
	for _, u := range removed {
		fmt.Fprintf(o.Out, "%s: skipped: the Person removed it\n", unitName(u))
	}
	o.Report.Skipped = append(o.Report.Skipped, removed...)
	handed, err := mockresults.ReviewHandedForVerify(o.TicketPath)
	if err != nil {
		return nil, nil, err
	}
	units = slices.DeleteFunc(units, func(u mockmisses.Unit) bool {
		if !handed[u.Key()] {
			return false
		}
		fmt.Fprintf(o.Out, "%s: skipped: handed to the mock review\n", unitName(u))
		o.Report.Skipped = append(o.Report.Skipped, u)
		return true
	})
	var missing []string
	for _, state := range unbuilt {
		if removals.State(state) {
			fmt.Fprintf(o.Out, "%s: skipped: the Person removed it\n", state)
			continue
		}
		fmt.Fprintf(o.Out, "%s: no implement ticket builds it\n", state)
		missing = append(missing, state)
	}
	if len(missing) > 0 {
		unbuiltErr = fmt.Errorf("listed state(s) that no implement ticket builds: %s", strings.Join(missing, ", "))
	}
	return units, unbuiltErr, nil
}

// unitName is how the output names a screen.
func unitName(u mockmisses.Unit) string {
	return fmt.Sprintf("%s %s %s", filepath.Base(u.File), u.State, u.Width)
}

// recordedAsTerminal says whether every part of u has a terminal result, which a
// web check must not replace.
func (o Options) recordedAsTerminal(u mockmisses.Unit) (bool, error) {
	raw, err := os.ReadFile(o.TicketPath)
	if err != nil {
		return false, err
	}
	var parts []string
	for line := range strings.Lines(schema.Section(schema.ParseBody(string(raw)), mockresults.Heading)) {
		r, ok := mockresults.ParseLine(line)
		if ok && r.Terminal() && r.File == u.File && r.State == u.State && r.Width == u.Width {
			parts = append(parts, r.Part)
		}
	}
	return len(u.Parts) > 0 && !slices.ContainsFunc(u.Parts, func(p string) bool { return !slices.Contains(parts, p) }), nil
}

// check measures one state on its own fixture. stopErr is a fixture that did not
// stop cleanly, which does not spoil what was measured.
func (o Options) check(ctx context.Context, d Deps, u mockmisses.Unit, leftOut []string, review bool) (got mockcapture.Compared, stopErr, err error) {
	state, err := storedState(u, leftOut)
	if err != nil {
		return got, nil, err
	}
	fixture, err := d.Start(ctx, o.Browser.Dir, o.Browser.Env, state.Scenario)
	if err != nil {
		o.Report.FixtureErr = err
		return got, nil, err
	}
	defer func() { stopErr = fixture.Stop() }()
	address, err := fixture.PageURL(state.Page)
	if err != nil {
		return got, nil, err
	}
	signIn, err := fixture.SignIn()
	if err != nil {
		return got, nil, err
	}
	got, err = d.Compare(ctx, o.Browser, mockcapture.CompareRequest{
		File: u.File, State: state, Parts: u.Parts, Unlisted: review, URL: address, SignIn: signIn,
	})
	if failure := (*mockcapture.StateFailure)(nil); err != nil && !errors.As(err, &failure) {
		err = compareError{err}
	}
	return got, nil, err
}

// storedState is u's state as its mock file stores it: the variant without
// leftOut when there are later parts, never the full state in its place.
func storedState(u mockmisses.Unit, leftOut []string) (mockcapture.State, error) {
	var none mockcapture.State
	src, err := os.ReadFile(u.File)
	if err != nil {
		return none, err
	}
	states, err := mockcapture.Parse(src)
	if err != nil {
		return none, err
	}
	i := slices.IndexFunc(states, func(s mockcapture.State) bool { return s.Name == u.State })
	if i < 0 {
		return none, fmt.Errorf("the mock has no state %q", u.State)
	}
	state := states[i]
	if len(leftOut) > 0 {
		variant, ok, err := mockcapture.StateVariant(src, u.State, leftOut)
		if err != nil {
			return none, err
		}
		if !ok {
			return none, fmt.Errorf("state %q has no variant without %s, which later tickets build: save it with `gx mock save <states.json> --out %s --leave-out %s`",
				u.State, strings.Join(leftOut, ", "), u.File, strings.Join(leftOut, ","))
		}
		state = variant
	}
	switch {
	case state.Scenario == "":
		return none, errors.New("the mock state stores no fixture scenario (a terminal mock is recorded with `gx tickets mock add --terminal`)")
	case strconv.Itoa(state.Width) != u.Width:
		return none, fmt.Errorf("state %q is stored at width %d, and the ticket lists %s", u.State, state.Width, u.Width)
	}
	return state, nil
}

// record stores one state's outcome. line is what to print and details are the
// lines under it; measured is false when the state could not be checked. A part
// the mock cannot show does not count against it.
func (o Options) record(u mockmisses.Unit, got mockcapture.Compared, checkErr error, review bool) (line string, details []string, measured bool, err error) {
	var results []mockresults.Measured
	var differences []mockreview.Difference
	unchecked := 0
	if checkErr != nil {
		reason := strings.Join(strings.Fields(ansi.Strip(checkErr.Error())), " ")
		for _, part := range u.Parts {
			results = append(results, mockresults.Measured{Part: part, Verdict: "unchecked", Reason: reason})
		}
		line = "unchecked: " + reason
	}
	for _, part := range got.Parts {
		m := mockresults.Measured{Part: part.Name, Verdict: "pass"}
		switch {
		case part.InvalidMock != "":
			m.Verdict, m.Reason = "unchecked", mockresults.InvalidMockReason+part.InvalidMock
			unchecked++
			details = append(details, part.Name+": "+m.Reason)
		case len(part.Differences) > 0:
			m.Verdict = "fail"
			for _, d := range part.Differences {
				m.Differences = append(m.Differences, mockresults.Difference{Part: d.Part, Property: d.Property})
				details = append(details, fmt.Sprintf("%s %s: mock %s, built %s", d.Part, d.Property, shortValue(d.MockValue), shortValue(d.BuiltValue)))
			}
			differences = append(differences, part.Differences...)
		}
		results = append(results, m)
	}
	if checkErr == nil {
		line = "pass"
		if len(differences) > 0 {
			line = fmt.Sprintf("%d difference(s)", len(differences))
		}
		if unchecked > 0 {
			line += fmt.Sprintf(", %d part(s) unchecked in the mock", unchecked)
		}
	}
	pictures, err := o.storeReview(u, got, differences)
	if err != nil {
		return line, details, measured, err
	}
	details = append(details, pictures...)
	measured = checkErr == nil
	// A state listed with no parts is checked by opening it, and has no line to
	// write.
	if len(results) == 0 {
		return line, details, measured, nil
	}
	options := mockresults.MeasuredOptions{
		TicketPath: o.TicketPath, WorktreeDir: o.Browser.Dir, ProjectDir: o.ProjectDir,
		Mock: u.File, State: u.State, Width: u.Width, Results: results, Approved: o.Approved,
	}
	// An unlisted part has a line only while it is absent. A state that did not
	// open says nothing about one.
	if review && measured {
		options.Listed = u.Parts
	}
	return line, details, measured, mockresults.AddMeasured(options)
}

// shortValue keeps a compared value on one line of the output.
func shortValue(v string) string {
	return ansi.Truncate(strings.Join(strings.Fields(v), " "), 80, "…")
}

// storeReview replaces the screen's pictures and measurement, and removes them
// when nothing differs and the mock can show every part. A screen that did not
// open keeps its mock picture, or all of both while the unfinished review round
// holds it, so that the Person's answers on it stay. saved names the pictures
// this call wrote, one output line each.
func (o Options) storeReview(u mockmisses.Unit, got mockcapture.Compared, differences []mockreview.Difference) (saved []string, err error) {
	unit := mockresults.PictureUnit{TicketPath: o.TicketPath, File: u.File, State: u.State, Width: u.Width}
	epic := filepath.Dir(filepath.Dir(o.TicketPath))
	screen := mockreview.Screen{File: u.File, State: u.State, Width: u.Width}
	// No parts: the screen did not open.
	if got.Parts == nil {
		data, err := mockreview.Load(epic)
		if err != nil || data.Holds(screen) {
			return nil, err
		}
	}
	var unshown []mockreview.UnshownPart
	for _, part := range got.Parts {
		if part.InvalidMock != "" {
			unshown = append(unshown, mockreview.UnshownPart{Part: part.Name, Why: part.InvalidMock})
		}
	}
	mock, build := unit.Names()
	dir := mockreview.PicturesDir(epic)
	mockLine, buildLine := "mock: "+filepath.Join(dir, mock), "built: "+filepath.Join(dir, build)
	switch {
	// Only a state that did not open has a mock picture and no parts.
	case got.Parts == nil && got.Mock.PNG != nil:
		saved, err = []string{mockLine}, mockresults.SaveMockPicture(unit, got.Mock.PNG)
	case len(differences) == 0 && len(unshown) == 0:
		err = mockresults.RemovePictures(unit)
	default:
		saved, err = []string{mockLine, buildLine}, mockresults.SavePictures(unit, mockresults.Pictures{Mock: got.Mock.PNG, Build: got.Build.PNG})
		for i := range differences {
			differences[i].MockPicture, differences[i].BuiltPicture = mock, build
		}
	}
	if err != nil {
		return nil, err
	}
	return saved, mockreview.Update(epic, func(data *mockreview.Data) error {
		data.SetMeasurement(mockreview.Measurement{
			GroupScreen: mockreview.GroupScreen{Screen: screen, Differences: differences, Unshown: unshown},
			MockSize:    got.Mock.Size, BuiltSize: got.Build.Size,
		})
		return nil
	})
}
