package mockrun_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/mockrun"
	"github.com/elentok/gx/tickets/ticketlog"
)

const mockHTML = `<section data-mock-state="down" data-mock-width="390" data-mock-scenario="s">
  <b data-mock-part="pill"></b><i data-mock-part="strip"></i>
</section>
<section data-mock-state="up" data-mock-width="390" data-mock-scenario="s"><b data-mock-part="pill"></b></section>`

type project struct {
	repo, epic, mock, ticket string
	stopped                  *int
}

func newProject(t *testing.T) project {
	t.Helper()
	p := project{repo: testutil.TempRepo(t), stopped: new(int)}
	testutil.WriteFile(t, p.repo, "webui/src/a.ts", "a")
	testutil.WriteFile(t, p.repo, "testutil/gxfixture/f.go", "package gxfixture")
	testutil.GitOutput(t, p.repo, "add", ".")
	testutil.GitOutput(t, p.repo, "commit", "-m", "web")

	dir := t.TempDir()
	testutil.WriteFile(t, dir, "project.json", fmt.Sprintf(`{"repo": %q}`, p.repo))
	testutil.WriteFile(t, dir, "demo/mocks/01.html", mockHTML)
	p.epic = filepath.Join(dir, "demo")
	p.mock = filepath.Join(p.epic, "mocks", "01.html")
	check := "## Mock check\n\n- " + p.mock + ", down, 390px, parts: pill, strip\n- " + p.mock + ", up, 390px, parts: pill\n"
	testutil.WriteFile(t, p.epic, "issues/02-t.md", "---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n\n# T\n\n"+check)
	p.ticket = filepath.Join(p.epic, "issues", "02-t.md")
	return p
}

func (p project) projectDir() string { return filepath.Dir(p.epic) }

// deps fakes the slow parts: compare answers per state name.
func (p project) deps(compare func(state string) (mockcapture.Compared, error)) mockrun.Deps {
	return mockrun.Deps{
		Prepare: func(context.Context, string) error { return nil },
		Start: func(context.Context, string, []string, string) (mockcapture.Fixture, error) {
			return mockcapture.Fixture{WebURL: "https://x", Stop: func() error { *p.stopped++; return nil }}, nil
		},
		Compare: func(_ context.Context, _ mockcapture.Browser, req mockcapture.CompareRequest) (mockcapture.Compared, error) {
			return compare(req.State.Name)
		},
	}
}

func (p project) run(ctx context.Context, ticket string, d mockrun.Deps) (string, error) {
	var out bytes.Buffer
	err := mockrun.Run(ctx, mockrun.Options{
		TicketPath: ticket, ProjectDir: filepath.Dir(p.epic),
		Browser: mockcapture.Browser{Dir: p.repo}, Out: &out,
	}, d)
	return out.String(), err
}

func TestRun_VerifyTicketNamesButDoesNotRunAStateHandedToTheReview(t *testing.T) {
	p := newProject(t)
	testutil.WriteFile(t, p.epic, "issues/02-t.md", read(t, p.ticket)+"\n## Mock results\n\n- handed to mock-review | "+p.mock+" | down\n")
	for _, typ := range []string{"verify", "mock-review"} {
		testutil.WriteFile(t, p.epic, "issues/"+typ+".md", "---\nid: \"09\"\nstatus: claimed\ntype: "+typ+"\n---\n\n# T\n")
	}
	var compared []string
	d := p.deps(func(state string) (mockcapture.Compared, error) {
		compared = append(compared, state)
		return passing(state)
	})

	out, err := p.run(context.Background(), filepath.Join(p.epic, "issues", "verify.md"), d)
	if err != nil {
		t.Fatalf("Run on the verify ticket: %v", err)
	}
	if want := "01.html down 390: skipped: handed to the mock review"; !strings.Contains(out, want) {
		t.Errorf("out lacks %q:\n%s", want, out)
	}
	if !slices.Equal(compared, []string{"up"}) {
		t.Errorf("the verify ticket compared %q, want only up", compared)
	}

	compared = nil
	if _, err := p.run(context.Background(), filepath.Join(p.epic, "issues", "mock-review.md"), d); err != nil {
		t.Fatalf("Run on the mock-review ticket: %v", err)
	}
	if !slices.Equal(compared, []string{"down", "up"}) {
		t.Errorf("the mock-review ticket compared %q, want down and up", compared)
	}
}

func TestRun_AStateWithNoPartsPassesAndTheNextOneRuns(t *testing.T) {
	p := newProject(t)
	testutil.WriteFile(t, p.epic, "issues/02-t.md", strings.Replace(read(t, p.ticket), "parts: pill, strip", "parts: ", 1))

	out, err := p.run(context.Background(), p.ticket, p.deps(func(state string) (mockcapture.Compared, error) {
		if state == "down" {
			return mockcapture.Compared{}, nil
		}
		return passing(state)
	}))

	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, want := range []string{"01.html down 390: pass", "01.html up 390: pass"} {
		if !strings.Contains(out, want) {
			t.Errorf("out lacks %q:\n%s", want, out)
		}
	}
}

// unlistedProject lists only the pill of the down state, so that its strip is
// unlisted, and has a mock review ticket beside the implement one.
func unlistedProject(t *testing.T) (p project, review string) {
	t.Helper()
	p = newProject(t)
	testutil.WriteFile(t, p.epic, "issues/02-t.md", strings.Replace(read(t, p.ticket), "pill, strip", "pill", 1))
	testutil.WriteFile(t, p.epic, "issues/09-r.md", "---\nid: \"09\"\nstatus: claimed\ntype: mock-review\n---\n\n# R\n")
	return p, filepath.Join(p.epic, "issues", "09-r.md")
}

// stripAbsent answers as CompareState does for a build without the unlisted strip.
func (p project) stripAbsent(asked *[]bool) mockrun.Deps {
	d := p.deps(nil)
	d.Compare = func(_ context.Context, _ mockcapture.Browser, req mockcapture.CompareRequest) (mockcapture.Compared, error) {
		*asked = append(*asked, req.Unlisted)
		got := mockcapture.Compared{Parts: []mockcapture.ComparedPart{{Name: "pill"}}}
		if req.Unlisted && req.State.Name == "down" {
			got.Parts = append(got.Parts, mockcapture.ComparedPart{Name: "strip", Unlisted: true, Differences: []mockreview.Difference{
				{Part: "strip", Property: "part", MockValue: "present", BuiltValue: "absent"},
			}})
		}
		return got, nil
	}
	return d
}

func TestRun_OnlyTheMockReviewTicketAsksForUnlistedParts(t *testing.T) {
	p, review := unlistedProject(t)
	var asked []bool
	if _, err := p.run(context.Background(), p.ticket, p.stripAbsent(&asked)); err != nil {
		t.Fatalf("Run on the implement ticket: %v", err)
	}
	if want := []bool{false, false}; !slices.Equal(asked, want) {
		t.Errorf("implement ticket asked = %v, want %v", asked, want)
	}
	asked = nil
	if _, err := p.run(context.Background(), review, p.stripAbsent(&asked)); err != nil {
		t.Fatalf("Run on the mock review ticket: %v", err)
	}
	if want := []bool{true, true}; !slices.Equal(asked, want) {
		t.Errorf("mock review ticket asked = %v, want %v", asked, want)
	}
}

func TestRun_AnUnlistedPartHasAFailLineOnlyUntilItIsFound(t *testing.T) {
	p, review := unlistedProject(t)
	var asked []bool
	if _, err := p.run(context.Background(), review, p.stripAbsent(&asked)); err != nil {
		t.Fatalf("first run: %v", err)
	}
	want := []string{"down pill pass", "down strip fail strip part", "up pill pass"}
	if got := lines(t, review); !slices.Equal(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}

	found := p.deps(func(string) (mockcapture.Compared, error) {
		return mockcapture.Compared{Parts: []mockcapture.ComparedPart{{Name: "pill"}}}, nil
	})
	if _, err := p.run(context.Background(), review, found); err != nil {
		t.Fatalf("second run: %v", err)
	}
	want = []string{"down pill pass", "up pill pass"}
	if got := lines(t, review); !slices.Equal(got, want) {
		t.Errorf("lines after the part is found = %q, want %q", got, want)
	}
}

func TestRun_AnUnlistedPartThePersonRemovedIsNotReported(t *testing.T) {
	p, review := unlistedProject(t)
	if err := mockreview.Update(p.epic, func(d *mockreview.Data) error {
		d.Approve(mockreview.Approval{
			Screen: mockreview.Screen{File: p.mock, State: "down", Width: "390"},
			Part:   "strip", Property: "part", MockValue: "present", BuiltValue: "absent",
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var asked []bool
	if _, err := p.run(context.Background(), review, p.stripAbsent(&asked)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []string{"down pill pass", "up pill pass"}
	if got := lines(t, review); !slices.Equal(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
	if m := p.measurements(t); slices.ContainsFunc(m, func(m mockreview.Measurement) bool { return len(m.Differences) > 0 }) {
		t.Errorf("measurements = %+v, want no difference", m)
	}
}

// lines are the ticket's results as "state part verdict note".
func lines(t *testing.T, ticket string) []string {
	t.Helper()
	var out []string
	for line := range strings.Lines(read(t, ticket)) {
		if r, ok := mockresults.ParseLine(line); ok {
			out = append(out, strings.TrimSpace(r.State+" "+r.Part+" "+r.Verdict+" "+r.Note))
		}
	}
	return out
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func passing(state string) (mockcapture.Compared, error) {
	parts := []mockcapture.ComparedPart{{Name: "pill"}}
	if state == "down" {
		parts = append(parts, mockcapture.ComparedPart{Name: "strip"})
	}
	return mockcapture.Compared{Parts: parts}, nil
}

func differing(state string) (mockcapture.Compared, error) {
	got, err := passing(state)
	got.Mock = mockcapture.Picture{PNG: []byte("m"), Size: mockreview.Size{Width: 3, Height: 4}}
	got.Build = mockcapture.Picture{PNG: []byte("b"), Size: mockreview.Size{Width: 5, Height: 6}}
	got.Parts[0].Differences = []mockreview.Difference{{
		Part: "pill", Property: "color", MockValue: "red", BuiltValue: "blue",
		MockBox: mockreview.Box{Width: 1}, BuiltBox: mockreview.Box{Width: 2},
	}}
	return got, err
}

func (p project) measurements(t *testing.T) []mockreview.Measurement {
	t.Helper()
	data, err := mockreview.Load(p.epic)
	if err != nil {
		t.Fatal(err)
	}
	return data.Measurements
}

func (p project) pictures(t *testing.T) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(mockreview.PicturesDir(p.epic), "*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestRun_DifferencesAreStoredAndASecondRunReplacesThem(t *testing.T) {
	p := newProject(t)
	out, err := p.run(context.Background(), p.ticket, p.deps(differing))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []string{"down pill fail pill color", "down strip pass", "up pill fail pill color"}
	if got := lines(t, p.ticket); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("lines = %q, want %q", got, want)
	}
	if !strings.Contains(out, "01.html down 390: 1 difference(s)") {
		t.Errorf("out = %q", out)
	}
	m := p.measurements(t)
	if len(m) != 2 || m[0].BuiltSize.Height != 6 || m[0].Differences[0].BuiltBox.Width != 2 {
		t.Fatalf("measurements = %+v", m)
	}
	if d := m[0].Differences[0]; read(t, filepath.Join(mockreview.PicturesDir(p.epic), d.BuiltPicture)) != "b" {
		t.Errorf("build picture %q is not the built one", d.BuiltPicture)
	}

	if _, err := p.run(context.Background(), p.ticket, p.deps(passing)); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	want = []string{"down pill pass", "down strip pass", "up pill pass"}
	if got := lines(t, p.ticket); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("lines = %q, want %q", got, want)
	}
	if m, pics := p.measurements(t), p.pictures(t); len(m) != 0 || len(pics) != 0 {
		t.Errorf("after a pass: measurements %+v, pictures %v", m, pics)
	}
}

func TestRun_StateThatFailsToOpenIsUncheckedAndTheOthersAreRecorded(t *testing.T) {
	p := newProject(t)
	out, err := p.run(context.Background(), p.ticket, p.deps(func(state string) (mockcapture.Compared, error) {
		if state == "down" {
			return mockcapture.Compared{}, &mockcapture.StateFailure{Kind: "click", Click: "#go", Message: "gone"}
		}
		return passing(state)
	}))
	if err == nil || !strings.Contains(err.Error(), "1 state(s) not measured") {
		t.Errorf("err = %v", err)
	}
	reason := `click "#go" failed: gone`
	want := []string{"down pill unchecked " + reason, "down strip unchecked " + reason, "up pill pass"}
	if got := lines(t, p.ticket); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("lines = %q, want %q (out %q)", got, want, out)
	}
	if *p.stopped != 2 {
		t.Errorf("stopped %d fixtures, want 2", *p.stopped)
	}
}

func TestRun_PartsTheMockCannotShowDoNotFailTheRun(t *testing.T) {
	p := newProject(t)
	out, err := p.run(context.Background(), p.ticket, p.deps(func(state string) (mockcapture.Compared, error) {
		got, err := passing(state)
		if state == "down" {
			got.Parts[0].InvalidMock, got.Parts[1].InvalidMock = "missing", "hidden"
		}
		return got, err
	}))
	if err != nil {
		t.Errorf("Run: %v (out %q)", err, out)
	}
	want := []string{"down pill unchecked the mock part is missing", "down strip unchecked the mock part is hidden", "up pill pass"}
	if got := lines(t, p.ticket); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

func TestRun_PartsTheMockCannotShowKeepThePicturesAndSizes(t *testing.T) {
	p := newProject(t)
	// down has only unshowable parts, up is clean.
	compare := func(state string) (mockcapture.Compared, error) {
		got, err := differing(state)
		got.Parts[0].Differences = nil
		if state == "down" {
			got.Parts[0].InvalidMock, got.Parts[1].InvalidMock = "missing", "hidden"
		}
		return got, err
	}
	if _, err := p.run(context.Background(), p.ticket, p.deps(compare)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if pics := p.pictures(t); len(pics) != 2 {
		t.Errorf("pictures = %v, want both of down", pics)
	}
	m := p.measurements(t)
	if len(m) != 1 || m[0].Screen.State != "down" || len(m[0].Differences) != 0 ||
		m[0].MockSize != (mockreview.Size{Width: 3, Height: 4}) || m[0].BuiltSize != (mockreview.Size{Width: 5, Height: 6}) {
		t.Fatalf("measurements = %+v, want down with its sizes and no differences", m)
	}

	// A review round holds the unshowable screen, so a failed open keeps its pictures.
	err := mockreview.Update(p.epic, func(data *mockreview.Data) error {
		data.Rounds = []mockreview.Round{{Number: 1, Groups: []mockreview.Group{{ID: "g1", Screens: []mockreview.GroupScreen{{
			Screen: m[0].Screen, Unshown: []mockreview.UnshownPart{{Part: "pill", Why: "missing"}},
		}}}}}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.run(context.Background(), p.ticket, p.deps(func(state string) (mockcapture.Compared, error) {
		if state == "down" {
			return mockcapture.Compared{Mock: mockcapture.Picture{PNG: []byte("new")}},
				&mockcapture.StateFailure{Kind: "click", Click: "#go", Message: "gone"}
		}
		return passing(state)
	}))
	if err == nil {
		t.Fatal("want the state not measured")
	}
	if pics := p.pictures(t); len(pics) != 2 {
		t.Errorf("pictures after a failed open = %v, want both of down kept", pics)
	}
}

func TestRun_RecordedReasonHoldsNoANSICodes(t *testing.T) {
	p := newProject(t)
	out, _ := p.run(context.Background(), p.ticket, p.deps(func(state string) (mockcapture.Compared, error) {
		return mockcapture.Compared{}, &mockcapture.StateFailure{
			Kind: "click", Click: "#go", Message: "Timeout\n\x1b[2m  waiting for #go\x1b[22m",
		}
	}))
	want := `click "#go" failed: Timeout waiting for #go`
	if got := lines(t, p.ticket); len(got) == 0 || got[0] != "down pill unchecked "+want {
		t.Errorf("lines = %q, want the reason %q", got, want)
	}
	if strings.Contains(out, "\x1b") {
		t.Errorf("out holds ANSI codes: %q", out)
	}
}

func TestRun_CompareErrHoldsNoANSICodes(t *testing.T) {
	p := newProject(t)
	var report mockrun.Report
	_ = mockrun.Run(context.Background(), mockrun.Options{
		TicketPath: p.ticket, ProjectDir: p.projectDir(),
		Browser: mockcapture.Browser{Dir: p.repo}, Out: io.Discard, Report: &report,
	}, p.deps(func(string) (mockcapture.Compared, error) {
		return mockcapture.Compared{}, errors.New("\x1b[31mbrowser crashed\x1b[39m")
	}))
	if report.CompareErr == nil || report.CompareErr.Error() != "browser crashed" {
		t.Errorf("CompareErr = %q, want %q", report.CompareErr, "browser crashed")
	}
}

const readHint = "Read the pictures of each state listed above. The results are recorded in the ticket's ## Mock results.\n"

// pictureLines are the output lines that name the pictures of a 390 wide state.
func (p project) pictureLines(state string) (mock, built string) {
	unit := mockresults.PictureUnit{TicketPath: p.ticket, File: p.mock, State: state, Width: "390"}
	mockName, builtName := unit.Names()
	dir := mockreview.PicturesDir(p.epic)
	return "  mock: " + filepath.Join(dir, mockName) + "\n", "  built: " + filepath.Join(dir, builtName) + "\n"
}

func TestRun_OutputListsEachDifferenceAndItsPictures(t *testing.T) {
	p := newProject(t)
	out, err := p.run(context.Background(), p.ticket, p.deps(func(state string) (mockcapture.Compared, error) {
		if state == "up" {
			return passing(state)
		}
		got, err := differing(state)
		got.Parts[0].Differences = append(got.Parts[0].Differences, mockreview.Difference{
			Part: "pill", Property: "font-family", MockValue: strings.Repeat("a", 100), BuiltValue: "x\n  y",
		})
		return got, err
	}))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	mock, built := p.pictureLines("down")
	want := "01.html down 390: 2 difference(s)\n" +
		"  pill color: mock red, built blue\n" +
		"  pill font-family: mock " + strings.Repeat("a", 79) + "…, built x y\n" +
		mock + built + "01.html up 390: pass\n" + readHint
	if out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
	for _, line := range []string{mock, built} {
		_, path, _ := strings.Cut(strings.TrimSpace(line), ": ")
		if _, err := os.Stat(path); err != nil {
			t.Errorf("printed picture: %v", err)
		}
	}

	out, err = p.run(context.Background(), p.ticket, p.deps(passing))
	if want := "01.html down 390: pass\n01.html up 390: pass\n"; err != nil || out != want {
		t.Errorf("all passing: out = %q, err = %v, want %q", out, err, want)
	}
}

func TestRun_OutputNamesThePartsTheMockCannotShow(t *testing.T) {
	p := newProject(t)
	out, err := p.run(context.Background(), p.ticket, p.deps(func(state string) (mockcapture.Compared, error) {
		got, err := differing(state)
		got.Parts[0].Differences = nil
		if state == "down" {
			got.Parts[0].InvalidMock, got.Parts[1].InvalidMock = "missing", "hidden"
		}
		return got, err
	}))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	mock, built := p.pictureLines("down")
	want := "01.html down 390: pass, 2 part(s) unchecked in the mock\n" +
		"  pill: the mock part is missing\n" +
		"  strip: the mock part is hidden\n" +
		mock + built + "01.html up 390: pass\n" + readHint
	if out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
}

func TestRun_OutputOfAStateThatDidNotOpenNamesOnlyASavedMockPicture(t *testing.T) {
	for name, shot := range map[string][]byte{"with a mock shot": []byte("m"), "without a mock shot": nil} {
		t.Run(name, func(t *testing.T) {
			p := newProject(t)
			out, _ := p.run(context.Background(), p.ticket, p.deps(func(state string) (mockcapture.Compared, error) {
				if state == "up" {
					return passing(state)
				}
				return mockcapture.Compared{Mock: mockcapture.Picture{PNG: shot}},
					&mockcapture.StateFailure{Kind: "click", Click: "#go", Message: "gone"}
			}))
			mock, _ := p.pictureLines("down")
			if shot == nil {
				mock = ""
			}
			want := `01.html down 390: unchecked: click "#go" failed: gone` + "\n" + mock + "01.html up 390: pass\n" + readHint
			if out != want {
				t.Errorf("out = %q, want %q", out, want)
			}
		})
	}
}

func TestRun_StateThatFailsToOpenKeepsOnlyItsMockPicture(t *testing.T) {
	p := newProject(t)
	if _, err := p.run(context.Background(), p.ticket, p.deps(differing)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	_, err := p.run(context.Background(), p.ticket, p.deps(func(state string) (mockcapture.Compared, error) {
		if state == "down" {
			return mockcapture.Compared{Mock: mockcapture.Picture{PNG: []byte("new")}},
				&mockcapture.StateFailure{Kind: "click", Click: "#go", Message: "gone"}
		}
		return passing(state)
	}))
	if err == nil {
		t.Fatal("want the state not measured")
	}
	found := p.pictures(t)
	if len(found) != 1 || filepath.Base(found[0]) != mockresults.MockPictureName(p.epic, p.mock, "down", "390") || read(t, found[0]) != "new" {
		t.Errorf("pictures = %v, want only the mock of down", found)
	}
}

func TestRun_WidthThatDiffersFromTheStoredStateFailsByName(t *testing.T) {
	p := newProject(t)
	testutil.WriteFile(t, p.epic, "mocks/01.html", strings.ReplaceAll(mockHTML, `width="390"`, `width="744"`))
	out, err := p.run(context.Background(), p.ticket, p.deps(passing))
	if err == nil || !strings.Contains(out, `state "up" is stored at width 744`) {
		t.Errorf("err = %v, out = %q", err, out)
	}
}

func TestRun_BuildFailureRecordsNothing(t *testing.T) {
	p := newProject(t)
	before := read(t, p.ticket)
	d := p.deps(passing)
	d.Prepare = func(context.Context, string) error { return errors.New("vite broke") }
	_, err := p.run(context.Background(), p.ticket, d)
	if err == nil || !strings.Contains(err.Error(), "vite broke") {
		t.Errorf("err = %v", err)
	}
	if got := read(t, p.ticket); got != before {
		t.Errorf("ticket changed:\n%s", got)
	}
}

func TestRun_CancelKeepsFinishedStatesAndStopsTheFixture(t *testing.T) {
	p := newProject(t)
	ctx, cancel := context.WithCancel(context.Background())
	_, err := p.run(ctx, p.ticket, p.deps(func(state string) (mockcapture.Compared, error) {
		if state == "up" {
			cancel()
			return mockcapture.Compared{}, context.Canceled
		}
		return passing(state)
	}))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want canceled", err)
	}
	want := []string{"down pill pass", "down strip pass"}
	if got := lines(t, p.ticket); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("lines = %q, want %q", got, want)
	}
	if *p.stopped != 2 {
		t.Errorf("stopped %d fixtures, want 2", *p.stopped)
	}
}

func TestRun_TerminalResultIsNotReplaced(t *testing.T) {
	p := newProject(t)
	line := mockresults.Result{File: p.mock, State: "up", Width: "390", Part: "pill", Verdict: "pass", Binding: "tree:x"}.Line()
	testutil.WriteFile(t, p.epic, "issues/02-t.md", read(t, p.ticket)+"\n## Mock results\n\n"+line+"\n")
	out, err := p.run(context.Background(), p.ticket, p.deps(passing))
	if err != nil || !strings.Contains(out, "mock add --terminal") {
		t.Errorf("err = %v, out = %q", err, out)
	}
	if got := read(t, p.ticket); !strings.Contains(got, "tree:x") {
		t.Errorf("terminal result replaced:\n%s", got)
	}
}

func TestRun_ReportsAFixtureThatDoesNotStartForTheGivenUnits(t *testing.T) {
	p := newProject(t)
	d := p.deps(passing)
	broken := errors.New("no such scenario")
	d.Start = func(context.Context, string, []string, string) (mockcapture.Fixture, error) {
		return mockcapture.Fixture{}, broken
	}
	var report mockrun.Report
	err := mockrun.Run(context.Background(), mockrun.Options{
		TicketPath: p.ticket, ProjectDir: p.projectDir(), Browser: mockcapture.Browser{Dir: p.repo}, Out: io.Discard,
		Units:  []mockmisses.Unit{{File: p.mock, State: "up", Width: "390", Parts: []string{"pill"}}},
		Report: &report,
	}, d)

	if err == nil || err.Error() != "1 state(s) not measured" {
		t.Errorf("err = %v", err)
	}
	if !report.Complete || len(report.Unchecked) != 1 || !errors.Is(report.FixtureErr, broken) {
		t.Errorf("report = %+v", report)
	}
	want := []string{"up pill unchecked no such scenario"}
	if got := lines(t, p.ticket); !slices.Equal(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

func TestRun_VerifyTicketSettlesTheMockRows(t *testing.T) {
	p := newProject(t)
	testutil.WriteFile(t, p.epic, "issues/04-v.md", "---\nid: \"04\"\nstatus: claimed\ntype: verify\n---\n# Verify\n")
	verify := filepath.Join(p.epic, "issues", "04-v.md")
	if _, err := p.run(context.Background(), verify, p.deps(passing)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	body := read(t, verify)
	for _, want := range []string{"## Results", "## Verified"} {
		if !strings.Contains(body, want) {
			t.Errorf("no %q in:\n%s", want, body)
		}
	}
}

// approveRemoval logs the Person's approval to remove unit on another ticket of
// the epic.
func (p project) approveRemoval(t *testing.T, unit string) {
	t.Helper()
	testutil.WriteFile(t, p.epic, "issues/01-o.md", "---\nid: \"01\"\nstatus: done\ntype: implement\n---\n# O\n")
	path := filepath.Join(p.epic, "issues", "01-o.md")
	q, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "agent", Summary: "remove?", Handoff: "h", Block: "type: yes-no\nunit: " + unit + "\n"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, By: ticketlog.SourceWeb, Summary: "answer", Question: q.Seq, Source: ticketlog.SourceWeb, Choice: "yes"})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRun_RemovedPartsAndScreensAreNotCompared(t *testing.T) {
	p := newProject(t)
	p.approveRemoval(t, "down | strip")
	// Kept as missing on "up" only, so the pill of "down" is still compared.
	err := mockreview.Update(p.epic, func(d *mockreview.Data) error {
		d.Approvals = []mockreview.Approval{{
			Screen: mockreview.Screen{File: p.mock, State: "up", Width: "390"},
			Part:   "pill", Property: "part", MockValue: "present", BuiltValue: "absent",
		}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var compared []string
	d := p.deps(passing)
	d.Compare = func(_ context.Context, _ mockcapture.Browser, req mockcapture.CompareRequest) (mockcapture.Compared, error) {
		compared = append(compared, req.State.Name+" "+strings.Join(req.Parts, ","))
		return mockcapture.Compared{Parts: []mockcapture.ComparedPart{{Name: "pill"}}}, nil
	}

	out, err := p.run(context.Background(), p.ticket, d)

	if err != nil || !slices.Equal(compared, []string{"down pill"}) || *p.stopped != 1 {
		t.Errorf("err = %v, compared %q, fixtures %d; want only the pill of down", err, compared, *p.stopped)
	}
	if got := lines(t, p.ticket); !slices.Equal(got, []string{"down pill pass"}) {
		t.Errorf("lines = %q", got)
	}
	if !strings.Contains(out, "01.html up 390: skipped: the Person removed it") {
		t.Errorf("out = %q", out)
	}
}

func TestRun_TicketWithEveryScreenRemovedSucceeds(t *testing.T) {
	p := newProject(t)
	p.approveRemoval(t, "down")
	err := mockreview.Update(p.epic, func(d *mockreview.Data) error {
		d.Approvals = []mockreview.Approval{{
			Screen: mockreview.Screen{File: p.mock, State: "up", Width: "390"},
			Part:   "pill", Property: "part", MockValue: "present", BuiltValue: "absent",
		}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var report mockrun.Report
	var out bytes.Buffer

	d := p.deps(passing)
	built := false
	d.Prepare = func(context.Context, string) error { built = true; return nil }
	err = mockrun.Run(context.Background(), mockrun.Options{
		TicketPath: p.ticket, ProjectDir: p.projectDir(), Browser: mockcapture.Browser{Dir: p.repo},
		Out: &out, Report: &report,
	}, d)

	if err != nil || built || *p.stopped != 0 || !report.Complete || len(report.Skipped) != 2 {
		t.Errorf("err = %v, built = %v, fixtures %d, report = %+v, out = %q", err, built, *p.stopped, report, out.String())
	}
}

// webEnv is a worktree with web dependencies and an env whose tools are fakes;
// pnpm is the shell body of the fake pnpm.
func webEnv(t *testing.T, pnpm string) (root string, env []string) {
	t.Helper()
	root, bin := t.TempDir(), t.TempDir()
	testutil.WriteFile(t, root, "webui/node_modules/x", "")
	for tool, body := range map[string]string{"go": "", "node": "", "pnpm": pnpm, "playwright-cli": "echo '### Browser x'"} {
		if err := os.WriteFile(filepath.Join(bin, tool), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root, []string{"PATH=" + bin + ":/usr/bin:/bin"}
}

func prepare(env []string, dataDir, root string) (string, error) {
	var out bytes.Buffer
	err := mockrun.Logged(env, dataDir, &out).Prepare(context.Background(), root)
	return out.String(), err
}

func buildLogs(t *testing.T, dataDir string) []string {
	t.Helper()
	logs, err := filepath.Glob(filepath.Join(dataDir, "brief", "*.log"))
	if err != nil {
		t.Fatal(err)
	}
	return logs
}

func TestLogged_PrintsOnlyTheLogPathAndKeepsBothStepsInTheLog(t *testing.T) {
	root, env := webEnv(t, `echo "output of $1"`)
	dataDir := t.TempDir()
	testutil.WriteFile(t, dataDir, "brief/old.log", "")
	old := filepath.Join(dataDir, "brief", "old.log")
	long := time.Now().Add(-brief.Retention - time.Hour)
	if err := os.Chtimes(old, long, long); err != nil {
		t.Fatal(err)
	}

	out, err := prepare(env, dataDir, root)
	if err != nil {
		t.Fatal(err)
	}
	logs := buildLogs(t, dataDir)
	if len(logs) != 1 {
		t.Fatalf("logs = %v, want one new log and the old one removed", logs)
	}
	if want := "web build log: " + logs[0] + "\n"; out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
	if got, want := read(t, logs[0]), "output of install\noutput of run\n"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	if _, err := prepare(env, dataDir, root); err != nil {
		t.Fatal(err)
	}
	if logs := buildLogs(t, dataDir); len(logs) != 2 {
		t.Errorf("logs after a second run = %v, want two", logs)
	}
}

func TestLogged_TypeErrorsPrintGroupedWithoutTheInstallOutput(t *testing.T) {
	root, env := webEnv(t, `if [ "$1" = install ]; then echo "install failed to warn"; exit 0; fi
echo "vite preamble"
echo "src/a.ts(1,2): error TS1005: first"
echo "src/a.ts(3,4): error TS1005: second"
exit 2`)

	out, err := prepare(env, t.TempDir(), root)
	if err == nil {
		t.Fatal("err = nil, want a failed build")
	}
	for _, want := range []string{"web build log: ", "src/a.ts", "2 errors", "TS1005: second"} {
		if !strings.Contains(out, want) {
			t.Errorf("out lacks %q:\n%s", want, out)
		}
	}
	for _, not := range []string{"install failed to warn", "vite preamble", "src/a.ts(1,2)"} {
		if strings.Contains(out, not) {
			t.Errorf("out holds %q:\n%s", not, out)
		}
	}
}

func TestLogged_OtherFailurePrintsFromTheFirstErrorLineCutShort(t *testing.T) {
	root, env := webEnv(t, `echo "resolving packages"
echo "ERR_PNPM_OUTDATED_LOCKFILE error: lockfile is out of date"
i=0; while [ $i -lt 200 ]; do echo "detail $i."; i=$((i+1)); done
exit 1`)
	dataDir := t.TempDir()

	out, err := prepare(env, dataDir, root)
	if err == nil {
		t.Fatal("err = nil, want a failed install")
	}
	if !strings.Contains(out, "lockfile is out of date") || strings.Contains(out, "resolving packages") || strings.Contains(out, "detail 100.") {
		t.Errorf("out = %s", out)
	}
	if log := read(t, buildLogs(t, dataDir)[0]); !strings.Contains(log, "resolving packages") || !strings.Contains(log, "detail 199.") {
		t.Errorf("log is not the whole output:\n%s", log)
	}
}

func TestLogged_LogThatCannotBeCreatedRunsNoStep(t *testing.T) {
	ran := filepath.Join(t.TempDir(), "ran")
	root, env := webEnv(t, "touch "+ran+"; echo streamed")
	dataDir := t.TempDir()
	testutil.WriteFile(t, dataDir, "brief", "a file, not a folder")

	out, err := prepare(env, dataDir, root)
	if err == nil || !strings.Contains(err.Error(), "web build log") {
		t.Errorf("err = %v, want the log that cannot be created", err)
	}
	if _, statErr := os.Stat(ran); out != "" || statErr == nil {
		t.Errorf("out = %q, pnpm ran = %v, want neither", out, statErr == nil)
	}
}
