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

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/mockrun"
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
