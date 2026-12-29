// Package repairtest_test drives `gx tickets mock repair` through its Execute path.
package repairtest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	ticketscmd "github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/ticketlog"
)

const repairProofKey = "down | pill | border-radius"

func TestMain(m *testing.M) { cmdtest.Main(m) }

// repairFixture is a ticket with a recorded fail of state "down" and a pass of
// state "up", a worktree that is the checked build, and one commit for each
// proof rule.
type repairFixture struct {
	project, wt, mock, ticket string
	// proof passes every rule; the others each break one.
	proof, offMain, noWeb, unbuilt, stored, ofEpic string
	captureFails                                   bool
	// captured is the page the browser fake returns for the state.
	captured  string
	shotFails bool
	// open holds the browser fake's open sessions.
	open map[string]bool
	// differences are what the compare finds, each on a part it was asked for.
	differences []mockreview.Difference
	compareErr  error
	// midRun runs while the state is compared.
	midRun func()
	// written is the mock as midRun left it, which a refused repair keeps.
	written string
	// invalid says why the mock cannot show a part.
	invalid map[string]string
	// startErr and stopErr fail the fixture number failFixture: 1 is the
	// compare's, 2 the new picture's.
	startErr, stopErr     error
	failFixture, fixtures int
	// buildErr fails the web build, which builds counts.
	buildErr error
	builds   int
}

func (f *repairFixture) startFixture(context.Context, string, []string, string) (mockcapture.Fixture, error) {
	f.fixtures++
	var startErr, stopErr error
	if f.fixtures == f.failFixture {
		startErr, stopErr = f.startErr, f.stopErr
	}
	return mockcapture.Fixture{Stop: func() error { return stopErr }}, startErr
}

func (f *repairFixture) prepareWeb(context.Context, string) error {
	f.builds++
	return f.buildErr
}

func (f *repairFixture) compare(_ context.Context, _ mockcapture.Browser, req mockcapture.CompareRequest) (mockcapture.Compared, error) {
	if f.midRun != nil {
		f.midRun()
	}
	var got mockcapture.Compared
	for _, name := range req.Parts {
		part := mockcapture.ComparedPart{Name: name, InvalidMock: f.invalid[name]}
		for _, d := range f.differences {
			if d.Part == name {
				part.Differences = append(part.Differences, d)
			}
		}
		got.Parts = append(got.Parts, part)
	}
	return got, f.compareErr
}

func newRepairFixture(t *testing.T) *repairFixture {
	t.Helper()
	repo, project := cmdtest.SetupShowProject(t)
	// A trunk tree with testutil/gxfixture, or the finish gate exempts the project.
	testutil.WriteFile(t, repo, "testutil/gxfixture/f.go", "package gxfixture\n")
	testutil.CommitAll(t, repo, "add gxfixture")
	// A short root outside the project, as a mock path goes into log summaries.
	root := cmdtest.ShortTempDir(t)
	f := &repairFixture{
		captured: `<b data-mock-part="pill">new</b><i data-mock-part="strip"></i>`,
		open:     map[string]bool{},
		differences: []mockreview.Difference{
			{Part: "pill", Property: "border-radius", MockValue: "4px", BuiltValue: "8px"},
		},

		project: project,
		mock:    filepath.Join(root, "01.html"),
		ticket:  filepath.Join(project, "epic", "issues", "02-orig.md"),
	}
	commit := func(dir, path, content, message string) string {
		testutil.WriteFile(t, dir, path, content)
		testutil.CommitAll(t, dir, message)
		return strings.TrimSpace(testutil.GitOutput(t, dir, "rev-parse", "HEAD"))
	}
	f.stored = commit(repo, "webui/src/a.ts", "a", "add web")
	f.proof = commit(repo, "webui/src/a.ts", "b", "round the pill")
	f.noWeb = commit(repo, "README.md", "x", "docs")
	f.ofEpic = commit(repo, "webui/src/c.ts", "c", "widen\n\nRalph-Loop-Ticket: mine:epic/09")
	f.wt = filepath.Join(t.TempDir(), "wt")
	testutil.GitOutput(t, repo, "worktree", "add", "-b", "ralph-loop/epic-item-02", f.wt)
	f.offMain = commit(f.wt, "webui/src/d.ts", "d", "branch only")
	f.unbuilt = commit(repo, "webui/src/e.ts", "e", "after the branch")
	testutil.WriteFile(t, f.wt, "webui/dist/index.html", "built")

	section := func(name string) string {
		return `<section data-mock-state="` + name + `" data-mock-width="390" data-mock-height="844" data-mock-scenario="s" data-mock-commit="` + f.stored + `">` +
			"\n  <iframe srcdoc='<b data-mock-part=\"pill\">old</b><i data-mock-part=\"strip\"></i>'></iframe>\n</section>\n"
	}
	testutil.WriteFile(t, root, "01.html", "<body>\n"+section("down")+section("up")+"</body>\n")

	ids, err := mockresults.CurrentIDs(f.wt)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, r := range []mockresults.Result{
		{State: "down", Part: "pill", Verdict: "fail", Note: "pill border-radius"},
		{State: "down", Part: "strip", Verdict: "pass"},
		{State: "up", Part: "pill", Verdict: "pass"},
	} {
		r.File, r.Width, r.Binding = f.mock, "390", "web:"+ids.Web
		r.MockHash = mockresults.Hashes{}.Of(f.mock, r.State, false, nil)
		lines = append(lines, r.Line())
	}
	cmdtest.WriteTicketFile(t, f.ticket, "---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n# T\n\n## Mock check\n\n- `"+f.mock+
		"`, down, 390px, parts: pill, strip\n- `"+f.mock+"`, up, 390px, parts: pill\n\n## Mock results\n\n"+strings.Join(lines, "\n")+"\n")
	return f
}

// browser answers the capture of a state and its render check. Like
// playwright-cli, it runs code only in a session that was opened.
func (f *repairFixture) browser(_ string, args ...string) ([]byte, []byte, error) {
	session, _ := strings.CutPrefix(args[0], "-s=")
	switch {
	case slices.Contains(args, "open"):
		f.open[session] = true
		return nil, nil, nil
	case slices.Contains(args, "close"):
		delete(f.open, session)
		return nil, nil, nil
	case !f.open[session]:
		return []byte("The browser is not open, please run open first"), nil, errors.New("exit status 1")
	}
	code := args[len(args)-1]
	if file, ok := strings.CutPrefix(code, "--filename="); ok {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, nil, err
		}
		code = string(data)
	}
	var result any = true
	switch {
	case strings.Contains(code, "newContext"):
		if f.captureFails {
			return nil, nil, errors.New("the browser died")
		}
		result = map[string]any{"value": map[string]any{"doc": f.captured}}
	case strings.Contains(code, ".screenshot("):
		if f.shotFails {
			return nil, nil, errors.New("the screenshot failed")
		}
		box, err := fakeShot(code)
		if err != nil {
			return nil, nil, err
		}
		result = map[string]any{"hidden": []string{}, "boxes": map[string]any{"pill": box}}
	}
	inner, err := json.Marshal(result)
	if err != nil {
		return nil, nil, err
	}
	out, err := json.Marshal(map[string]any{"result": string(inner)})
	return out, nil, err
}

// fakeShot writes the state image of a shoot job: "new" if its page is the
// built one, else "old". The box it returns is wider on the built page.
func fakeShot(code string) (mockreview.Box, error) {
	_, rest, _ := strings.Cut(code, "const job = ")
	var job struct{ File, Image string }
	box := mockreview.Box{Width: 10, Height: 10}
	if err := json.NewDecoder(strings.NewReader(rest)).Decode(&job); err != nil {
		return box, err
	}
	page, err := os.ReadFile(job.File)
	if err != nil {
		return box, err
	}
	picture := "old"
	if strings.Contains(string(page), ">new</b>") {
		picture, box.Width = "new", 20
	}
	return box, os.WriteFile(job.Image, []byte(picture), 0o644)
}

func (f *repairFixture) repair(t *testing.T, proofs ...string) error {
	t.Helper()
	args := []string{"mock", "repair", "mine:epic/02", "--mock", f.mock, "--state", "down"}
	for _, p := range proofs {
		args = append(args, "--proof", p)
	}
	var stdout, stderr bytes.Buffer
	deps := ticketscmd.Deps{
		MockBrowser:  f.browser,
		StartFixture: f.startFixture,
		PrepareWeb:   f.prepareWeb,
		CompareMock:  f.compare,
	}
	deps.Env.Stdout, deps.Env.Stderr, deps.Env.Env = &stdout, &stderr, cmdtest.EnvFor(t)
	deps.Env.Getwd = func() (string, error) { return f.wt, nil }
	cmd := ticketscmd.New(deps)
	cmd.SetArgs(args)
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	err := cmd.Execute()
	if len(f.open) > 0 {
		t.Errorf("sessions left open: %v", f.open)
	}
	return err
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// stale lists the state and part of each recorded result that is no longer fresh.
func (f *repairFixture) stale(t *testing.T) []string {
	t.Helper()
	ids, err := mockresults.CurrentIDs(f.wt)
	if err != nil {
		t.Fatal(err)
	}
	var stale []string
	for line := range strings.Lines(readFile(t, f.ticket)) {
		if r, ok := mockresults.ParseLine(line); ok && !r.Fresh(ids, mockresults.Hashes{}, nil) {
			stale = append(stale, r.State+" "+r.Part)
		}
	}
	return stale
}

// refused runs a repair that must fail with want, keep the mock and record no
// repair.
func (f *repairFixture) refused(t *testing.T, want []string, proofs ...string) {
	t.Helper()
	before := readFile(t, f.mock)
	err := f.repair(t, proofs...)
	for _, w := range want {
		if err == nil || !strings.Contains(err.Error(), w) {
			t.Errorf("repair = %v, want it to name %q", err, w)
		}
	}
	if f.written != "" {
		before = f.written
	}
	if readFile(t, f.mock) != before {
		t.Error("the mock changed")
	}
	data, err := mockreview.Load(filepath.Join(f.project, "epic"))
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Repairs) != 0 {
		t.Errorf("repairs = %+v, want none", data.Repairs)
	}
}

// answeredCard logs a question on the ticket and the Person's answer to it, and
// returns the question's seq.
func (f *repairFixture) answeredCard(t *testing.T) string {
	t.Helper()
	q, err := ticketlog.AppendLog(f.ticket, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, Summary: "Round the pill?"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ticketlog.AppendLog(f.ticket, ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, Question: q.Seq, Source: ticketlog.SourceWeb}); err != nil {
		t.Fatal(err)
	}
	return strconv.Itoa(q.Seq)
}

func TestMockRepair_ReplacesOnlyTheProvenState(t *testing.T) {
	f := newRepairFixture(t)
	before := readFile(t, f.mock)

	if err := f.repair(t, repairProofKey+"=commit "+f.proof); err != nil {
		t.Fatal(err)
	}

	after := readFile(t, f.mock)
	up := strings.Index(before, `<section data-mock-state="up"`)
	if !strings.HasSuffix(after, before[up:]) || !strings.HasPrefix(after, "<body>\n<section data-mock-state=\"down\"") {
		t.Errorf("bytes outside state down changed:\n%s", after)
	}
	head := strings.TrimSpace(testutil.GitOutput(t, f.wt, "rev-parse", "HEAD"))
	for _, want := range []string{">new</b>", `data-mock-commit="` + head, `data-mock-branch="ralph-loop/epic-item-02"`, "data-mock-time="} {
		if !strings.Contains(after, want) {
			t.Errorf("mock lacks %q:\n%s", want, after)
		}
	}
	if got := f.stale(t); !slices.Equal(got, []string{"down pill", "down strip"}) {
		t.Errorf("stale results = %v, want only those of state down", got)
	}
}

// listOnlyThePill makes the ticket check one of the two parts of state down,
// with no mock result.
func (f *repairFixture) listOnlyThePill(t *testing.T) {
	t.Helper()
	cmdtest.WriteTicketFile(t, f.ticket, "---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n# T\n\n## Mock check\n\n- `"+f.mock+
		"`, down, 390px, parts: pill\n")
}

func TestMockRepair_RepairsAStateTheTicketListsInPartWithNoResult(t *testing.T) {
	f := newRepairFixture(t)
	f.listOnlyThePill(t)
	f.differences = append(f.differences, mockreview.Difference{Part: "strip", Property: "color", MockValue: "red", BuiltValue: "blue"})

	err := f.repair(t, repairProofKey+"=commit "+f.proof, "down | strip | color=commit "+f.proof)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(readFile(t, f.mock), ">new</b>") {
		t.Error("the state was not taken again")
	}
	if got := readFile(t, f.ticket); strings.Contains(got, "## "+mockresults.Heading) {
		t.Errorf("the ticket got a mock result:\n%s", got)
	}
	epicDir := filepath.Join(f.project, "epic")
	data, err := mockreview.Load(epicDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Measurements) != 0 {
		t.Errorf("measurements = %+v, want none", data.Measurements)
	}
	pictures, err := os.ReadDir(mockreview.PicturesDir(epicDir))
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Repairs) != 1 || len(pictures) != 2 {
		t.Errorf("repairs = %d, pictures = %v, want only the repair's two", len(data.Repairs), pictures)
	}
}

func TestMockRepair_ARunWithNoProofListsEveryDifference(t *testing.T) {
	f := newRepairFixture(t)
	f.listOnlyThePill(t)
	f.differences = append(f.differences, mockreview.Difference{Part: "strip", Property: "color", MockValue: "red", BuiltValue: "blue"})
	mock, ticket := readFile(t, f.mock), readFile(t, f.ticket)

	err := f.repair(t)

	for _, want := range []string{
		"no proof for \"down | pill | border-radius\": mock \"4px\", built \"8px\"\n",
		`no proof for "down | strip | color": mock "red", built "blue"`,
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("repair = %v, want the line %q", err, want)
		}
	}
	if readFile(t, f.mock) != mock || readFile(t, f.ticket) != ticket {
		t.Error("the mock or the ticket changed")
	}
}

func TestMockRepair_AcceptsAWrittenDecisionThatExists(t *testing.T) {
	for _, c := range []struct {
		name  string
		proof func(t *testing.T, f *repairFixture) string
	}{
		{"answered card", func(t *testing.T, f *repairFixture) string { return "question " + f.answeredCard(t) }},
		{"closed map ticket", func(t *testing.T, f *repairFixture) string {
			testutil.WriteFile(t, f.project, "themap/ticket.md", "---\nkind: map\nstatus: open\n---\n# map")
			testutil.WriteFile(t, f.project, "themap/issues/05-pill.md", "---\nid: \"05\"\nstatus: done\ntype: grilling\n---\n# Pill\n")
			return "ticket mine:themap/05"
		}},
		{"spec heading in the worktree", func(t *testing.T, f *repairFixture) string {
			testutil.WriteFile(t, f.wt, "docs/spec.md", "# Spec\n\n## Pill shape\n")
			return "spec docs/spec.md#Pill shape"
		}},
		// An approval cites a spec by its path under the ticket store project.
		{"spec heading an approval cites", func(t *testing.T, f *repairFixture) string {
			testutil.WriteFile(t, f.project, "epic/spec.md", "# Spec\n\n## Pill shape\n")
			return "spec epic/spec.md#Pill shape"
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newRepairFixture(t)
			proof := c.proof(t, f)

			if err := f.repair(t, repairProofKey+"="+proof); err != nil {
				t.Fatalf("repair with %q: %v", proof, err)
			}

			if !strings.Contains(readFile(t, f.mock), ">new</b>") {
				t.Error("the state was not taken again")
			}
		})
	}
}

func TestMockRepair_DropsTheMeasurementsOfTheRepairedState(t *testing.T) {
	f := newRepairFixture(t)
	epic := filepath.Dir(filepath.Dir(f.ticket))
	down := mockreview.Screen{File: f.mock, State: "down", Width: "390"}
	wide := mockreview.Screen{File: f.mock, State: "down", Width: "1280"}
	up := mockreview.Screen{File: f.mock, State: "up", Width: "390"}
	if err := mockreview.Update(epic, func(d *mockreview.Data) error {
		for _, s := range []mockreview.Screen{down, wide, up} {
			d.SetMeasurement(mockreview.Measurement{GroupScreen: mockreview.GroupScreen{Screen: s, Differences: f.differences}})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	measured := func() []mockreview.Screen {
		data, err := mockreview.Load(epic)
		if err != nil {
			t.Fatal(err)
		}
		var screens []mockreview.Screen
		for _, m := range data.Measurements {
			screens = append(screens, m.Screen)
		}
		return screens
	}

	if err := f.repair(t); err == nil {
		t.Fatal("a repair with no proof was not refused")
	}
	if got, want := measured(), []mockreview.Screen{down, wide, up}; !slices.Equal(got, want) {
		t.Errorf("measured after a refused repair = %v, want %v", got, want)
	}

	if err := f.repair(t, repairProofKey+"=commit "+f.proof); err != nil {
		t.Fatal(err)
	}
	if got, want := measured(), []mockreview.Screen{up}; !slices.Equal(got, want) {
		t.Errorf("measured after the repair = %v, want %v", got, want)
	}
}

func TestMockRepair_RefusalLeavesTheMockUntouched(t *testing.T) {
	f := newRepairFixture(t)
	testutil.WriteFile(t, f.project, "themap/ticket.md", "---\nkind: map\nstatus: open\n---\n# map")
	testutil.WriteFile(t, f.project, "themap/issues/06-open.md", "---\nid: \"06\"\nstatus: open\ntype: grilling\n---\n# Open\n")
	testutil.WriteFile(t, f.project, "epic/issues/07-built.md", "---\nid: \"07\"\nstatus: done\ntype: implement\n---\n# Built\n")
	testutil.WriteFile(t, f.wt, "docs/spec.md", "# Spec\n")
	proof := func(sha string) []string { return []string{repairProofKey + "=commit " + sha} }
	written := func(v string) []string { return []string{repairProofKey + "=" + v} }
	for _, c := range []struct {
		name   string
		proofs []string
		want   []string
	}{
		{"difference with no proof", nil, []string{"no proof for", repairProofKey}},
		{"proof of no difference", append(proof(f.proof), "down | pill | color=commit "+f.proof), []string{"no difference", "color"}},
		{"unknown form", written("because I say so"), []string{"is not", "question <seq>"}},
		{"not on main", proof(f.offMain), []string{f.offMain, "not on main"}},
		{"no web source", proof(f.noWeb), []string{f.noWeb, "webui/src"}},
		{"not in the build", proof(f.unbuilt), []string{f.unbuilt, "not in the checked build"}},
		{"in the stored commit", proof(f.stored), []string{f.stored, "stored commit"}},
		{"of the epic", proof(f.ofEpic), []string{f.ofEpic, "epic being built"}},
		{"no such card", written("question 99"), []string{"question 99", "no card"}},
		{"no such ticket", written("ticket mine:themap/99"), []string{"ticket mine:themap/99", "no ticket 99"}},
		{"open ticket", written("ticket mine:themap/06"), []string{"ticket mine:themap/06", "not closed"}},
		{"ticket of no map", written("ticket mine:epic/07"), []string{"ticket mine:epic/07", "not a map ticket"}},
		{"no such spec file", written("spec docs/gone.md#Spec"), []string{"docs/gone.md", "no such file"}},
		{"no such heading", written("spec docs/spec.md#Nope"), []string{"docs/spec.md", `no heading "Nope"`}},
		{"spec with no heading", written("spec docs/spec.md"), []string{"spec <path>#<heading>"}},
		{"spec outside the worktree", written("spec ../spec.md#Spec"), []string{"../spec.md", "not a path inside"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f.refused(t, c.want, c.proofs...)
		})
	}
}

func TestMockRepair_RefusesABadProofBeforeTheBuild(t *testing.T) {
	f := newRepairFixture(t)
	testutil.WriteFile(t, f.project, "themap/ticket.md", "---\nkind: map\nstatus: open\n---\n# map")
	testutil.WriteFile(t, f.project, "themap/issues/06-open.md", "---\nid: \"06\"\nstatus: open\ntype: grilling\n---\n# Open\n")
	testutil.WriteFile(t, f.project, "epic/issues/07-built.md", "---\nid: \"07\"\nstatus: done\ntype: implement\n---\n# Built\n")
	testutil.WriteFile(t, f.wt, "docs/spec.md", "# Spec\n")
	card := f.answeredCard(t)
	block := []string{"repair refused:", "commit <sha>", "question <seq>", "a closed map ticket", "spec <path>#<heading>", "count as a question proof: " + card}

	for _, c := range []struct{ name, proof, reason string }{
		{"unknown form", "because I say so", "is not"},
		{"ticket of no map", "ticket mine:epic/07", "not a map ticket"},
		{"open ticket", "ticket mine:themap/06", "not closed"},
		{"no such heading", "spec docs/spec.md#Nope", `no heading "Nope"`},
		{"commit not on main", "commit " + f.offMain, "not on main"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f.refused(t, append([]string{c.reason}, block...), repairProofKey+"="+c.proof)
		})
	}
	if f.builds != 0 {
		t.Errorf("web builds = %d, want none", f.builds)
	}

	err := f.repair(t, repairProofKey+"=ticket mine:epic/07", "down | strip | color=ticket mine:epic/07")
	if err == nil || strings.Count(err.Error(), "not a map ticket") != 1 {
		t.Errorf("repair = %v, want the reason once", err)
	}
	f.refused(t, append([]string{"no proof for"}, block...))
}

// approve writes an approval line per property of the pill to a ticket.
func (f *repairFixture) approve(t *testing.T, ticket string, properties ...string) {
	t.Helper()
	content := readFile(t, ticket) + "\n## " + mockapprovals.Heading + "\n\n"
	for _, p := range properties {
		content += mockapprovals.Approval{Mock: f.mock, State: "down", Part: "pill", Property: p, Citation: "spec s.md#H"}.Line() + "\n"
	}
	cmdtest.WriteTicketFile(t, ticket, content)
}

func TestMockRepair_RemovesTheFixedApprovalsAndWritesARecord(t *testing.T) {
	f := newRepairFixture(t)
	epicDir := filepath.Join(f.project, "epic")
	other := filepath.Join(epicDir, "issues", "07-other.md")
	testutil.WriteFile(t, f.project, "epic/issues/07-other.md", "---\nid: \"07\"\nstatus: done\ntype: implement\n---\n# Other\n")
	f.approve(t, f.ticket, "border-radius", "color")
	f.approve(t, other, "border-radius")
	before := readFile(t, f.mock)

	if err := f.repair(t, repairProofKey+"=commit "+f.proof); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{f.ticket, other} {
		if got := readFile(t, path); strings.Contains(got, "pill | border-radius | spec") {
			t.Errorf("%s keeps the fixed approval:\n%s", path, got)
		}
	}
	if got := readFile(t, f.ticket); !strings.Contains(got, "pill | color | spec") {
		t.Errorf("the other approval is gone:\n%s", got)
	}
	data, err := mockreview.Load(epicDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Repairs) != 1 {
		t.Fatalf("repairs = %+v, want one", data.Repairs)
	}
	r := data.Repairs[0]
	if !strings.Contains(before, r.OldSection) || !strings.HasPrefix(r.OldSection, `<section data-mock-state="down"`) || !strings.Contains(r.OldSection, ">old</b>") {
		t.Errorf("old section = %q", r.OldSection)
	}
	wantProofs := []mockreview.Proof{{Part: "pill", Property: "border-radius", Proof: "commit " + f.proof}}
	if !slices.Equal(r.Proofs, wantProofs) {
		t.Errorf("proofs = %+v, want %+v", r.Proofs, wantProofs)
	}
	wantBefore := []mockreview.Box{{Width: 10, Height: 10}}
	wantAfter := []mockreview.Box{{Width: 20, Height: 10}}
	if !slices.Equal(r.BeforeBoxes, wantBefore) || !slices.Equal(r.AfterBoxes, wantAfter) {
		t.Errorf("boxes = %v then %v, want %v then %v", r.BeforeBoxes, r.AfterBoxes, wantBefore, wantAfter)
	}
	head := strings.TrimSpace(testutil.GitOutput(t, f.wt, "rev-parse", "HEAD"))
	if r.Screen != (mockreview.Screen{File: f.mock, State: "down", Width: "390"}) || r.Ticket != "mine:epic/02" || r.Commit != head || r.Time.IsZero() {
		t.Errorf("record = %+v", r)
	}
	for name, want := range map[string]string{r.BeforePicture: "old", r.AfterPicture: "new"} {
		if got := readFile(t, filepath.Join(mockreview.PicturesDir(epicDir), name)); got != want {
			t.Errorf("picture %q = %q, want %q", name, got, want)
		}
	}

	// The stored state now holds the first commit, so a card proves the second.
	if err := f.repair(t, repairProofKey+"=question "+f.answeredCard(t)); err != nil {
		t.Fatal(err)
	}
	data, err = mockreview.Load(epicDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Repairs) != 2 || data.Repairs[0].ID != r.ID || data.Repairs[1].ID == r.ID || data.Repairs[1].BeforePicture == r.BeforePicture {
		t.Errorf("repairs = %+v, want the first kept and a second", data.Repairs)
	}
	if got := readFile(t, filepath.Join(mockreview.PicturesDir(epicDir), r.BeforePicture)); got != "old" {
		t.Errorf("first before picture = %q, want it kept", got)
	}
}

// laterTicket lists a part of state down on a ticket that waits for this one.
func (f *repairFixture) laterTicket(t *testing.T, status string) {
	t.Helper()
	testutil.WriteFile(t, f.project, "epic/issues/03-later.md", "---\nid: \"03\"\nstatus: "+status+"\ntype: implement\nblocked_by: [\"02\"]\n---\n# Later\n\n## Mock check\n\n- `"+f.mock+"`, down, 390px, parts: badge\n")
}

// laterEpic lists a part of state down on an epic after this one in its design.
func (f *repairFixture) laterEpic(t *testing.T, status string) {
	t.Helper()
	testutil.WriteFile(t, f.project, "design/ticket.md", "---\nkind: map\nstatus: open\nslices:\n  - {epic: epic}\n  - {epic: later-impl}\n---\n# map")
	testutil.WriteFile(t, f.project, "later-impl/issues/01-badge.md", "---\nid: \"01\"\nstatus: "+status+"\ntype: implement\n---\n# Badge\n\n## Mock check\n\n- `"+f.mock+"`, down, 390px, parts: badge\n")
}

func (f *repairFixture) editMock(t *testing.T, old, new string) {
	t.Helper()
	testutil.WriteFile(t, filepath.Dir(f.mock), filepath.Base(f.mock), strings.Replace(readFile(t, f.mock), old, new, 1))
}

// askedToRemove logs, on another ticket of the epic, a question that removes
// unit and the Person's yes to it.
func (f *repairFixture) askedToRemove(t *testing.T, unit, choice string) {
	t.Helper()
	other := filepath.Join(f.project, "epic", "issues", "07-ask.md")
	testutil.WriteFile(t, f.project, "epic/issues/07-ask.md", "---\nid: \"07\"\nstatus: done\ntype: implement\n---\n# Ask\n")
	q, err := ticketlog.AppendLog(other, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, Summary: "Remove it?", Block: "type: yes-no\nunit: " + unit + "\n"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ticketlog.AppendLog(other, ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, Question: q.Seq, Source: ticketlog.SourceWeb, Choice: choice}); err != nil {
		t.Fatal(err)
	}
}

// writeDuringRun edits the stored mock while the state is compared.
func (f *repairFixture) writeDuringRun(t *testing.T, old, new string) {
	t.Helper()
	f.midRun = func() {
		f.editMock(t, old, new)
		f.written = readFile(t, f.mock)
	}
}

func TestMockRepair_RefusesAnUnsafeRepair(t *testing.T) {
	const noStrip = `<b data-mock-part="pill">new</b>`
	for _, c := range []struct {
		name  string
		setup func(t *testing.T, f *repairFixture)
		// want is the refusal, or "" for a repair that is allowed.
		want string
	}{
		{"later open ticket's part", func(t *testing.T, f *repairFixture) { f.laterTicket(t, "open") }, "a later open ticket"},
		{"later ticket is done", func(t *testing.T, f *repairFixture) { f.laterTicket(t, "done") }, ""},
		{"later epic's part", func(t *testing.T, f *repairFixture) { f.laterEpic(t, "open") }, "a later unfinished epic"},
		{"later epic is finished", func(t *testing.T, f *repairFixture) { f.laterEpic(t, "done") }, ""},
		{"state changed during the run", func(t *testing.T, f *repairFixture) {
			f.writeDuringRun(t, ">old<", ">older<")
		}, "changed in the stored mock during this run: run the command again"},
		{"part added during the run", func(t *testing.T, f *repairFixture) {
			f.writeDuringRun(t, ">old</b>", `>old</b><u data-mock-part="badge"></u>`)
		}, "changed in the stored mock during this run: run the command again"},
		{"state gone during the run", func(t *testing.T, f *repairFixture) {
			f.writeDuringRun(t, `data-mock-state="down"`, `data-mock-state="gone"`)
		}, "changed in the stored mock during this run: run the command again"},
		{"part dropped", func(_ *testing.T, f *repairFixture) { f.captured = noStrip }, `drops part "strip"`},
		{"part removal declined", func(t *testing.T, f *repairFixture) {
			f.captured = noStrip
			f.askedToRemove(t, "down | strip", "no")
		}, `drops part "strip"`},
		{"part removal answered", func(t *testing.T, f *repairFixture) {
			f.captured = noStrip
			f.askedToRemove(t, "down | strip", "yes")
		}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newRepairFixture(t)
			c.setup(t, f)

			if c.want != "" {
				f.refused(t, []string{c.want}, repairProofKey+"=commit "+f.proof)
				return
			}
			if err := f.repair(t, repairProofKey+"=commit "+f.proof); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(readFile(t, f.mock), ">new</b>") {
				t.Error("the state was not taken again")
			}
		})
	}
}

func TestMockRepair_FailedCompareOrCaptureLeavesTheMockUntouched(t *testing.T) {
	f := newRepairFixture(t)
	check := func(want string) {
		t.Helper()
		f.refused(t, []string{want}, repairProofKey+"=commit "+f.proof)
	}

	f.shotFails = true
	check("the screenshot failed")

	f.captureFails = true
	check("the browser died")

	f.compareErr = errors.New("the compare crashed")
	check("the compare crashed")
}

func TestMockRepair_RefusesAStateItCannotCompare(t *testing.T) {
	onStripOnly := []mockreview.Difference{{Part: "strip", Property: "color", MockValue: "red", BuiltValue: "blue"}}
	for _, c := range []struct {
		name  string
		setup func(t *testing.T, f *repairFixture)
		want  string
		// builds is how often the web app is built before the refusal.
		builds int
	}{
		{"no difference", func(_ *testing.T, f *repairFixture) { f.differences = nil }, "no difference to repair", 1},
		{"difference only on a removed part", func(t *testing.T, f *repairFixture) {
			f.differences = onStripOnly
			f.askedToRemove(t, "down | strip", "yes")
		}, "no difference to repair", 1},
		{"state does not open", func(_ *testing.T, f *repairFixture) {
			f.compareErr = &mockcapture.StateFailure{Kind: "open", Message: "no such page"}
		}, "open failed: no such page", 1},
		{"hidden or doubled part", func(_ *testing.T, f *repairFixture) {
			f.invalid = map[string]string{"strip": "it is hidden"}
		}, `cannot show part "strip" of state "down": it is hidden`, 1},
		{"state the ticket does not check", func(t *testing.T, f *repairFixture) {
			cmdtest.WriteTicketFile(t, f.ticket, "---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n# T\n\n## Mock check\n\n- `"+f.mock+
				"`, up, 390px, parts: pill\n")
		}, "does not run state \"down\"", 0},
		{"later open ticket's part", func(t *testing.T, f *repairFixture) { f.laterTicket(t, "open") }, "a later open ticket", 0},
		{"later epic's part", func(t *testing.T, f *repairFixture) { f.laterEpic(t, "open") }, "a later unfinished epic", 0},
		{"failed web build", func(_ *testing.T, f *repairFixture) { f.buildErr = errors.New("tsc failed") }, "tsc failed", 1},
		{"compare fixture does not start", func(_ *testing.T, f *repairFixture) {
			f.startErr, f.failFixture = errors.New("no fixture"), 1
		}, "no fixture", 1},
		{"compare fixture does not stop", func(_ *testing.T, f *repairFixture) {
			f.stopErr, f.failFixture = errors.New("fixture stays up"), 1
		}, "fixture stays up", 1},
		{"picture fixture does not start", func(_ *testing.T, f *repairFixture) {
			f.startErr, f.failFixture = errors.New("no fixture"), 2
		}, "no fixture", 1},
		{"picture fixture does not stop", func(_ *testing.T, f *repairFixture) {
			f.stopErr, f.failFixture = errors.New("fixture stays up"), 2
		}, "fixture stays up", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newRepairFixture(t)
			c.setup(t, f)

			f.refused(t, []string{c.want}, repairProofKey+"=commit "+f.proof)

			if f.builds != c.builds {
				t.Errorf("web builds = %d, want %d", f.builds, c.builds)
			}
		})
	}
}

func TestMockRepair_ARemovedPartTheMockCannotShowNeedsNoProof(t *testing.T) {
	f := newRepairFixture(t)
	f.invalid = map[string]string{"strip": "it is doubled"}
	f.differences = append(f.differences, mockreview.Difference{Part: "strip", Property: "color", MockValue: "red", BuiltValue: "blue"})
	f.askedToRemove(t, "down | strip", "yes")

	if err := f.repair(t, repairProofKey+"=commit "+f.proof); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(readFile(t, f.mock), ">new</b>") {
		t.Error("the state was not taken again")
	}
}
