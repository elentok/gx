package ticketsdraft

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// openDiffFixture is project mine with claimed ticket 02 and three mock states:
// "down" passed, "mid" failed and "up" failed with its difference approved.
type openDiffFixture struct{ cwd, issues, orig string }

// newOpenDiffFixture leaves "mid" passing when open is false, so that no state
// has an open difference.
func newOpenDiffFixture(t *testing.T, open bool) openDiffFixture {
	t.Helper()
	repo, project := cmdtest.SetupShowProject(t)
	// A trunk tree with testutil/gxfixture, or the project is exempt from mocks.
	testutil.WriteFile(t, repo, "testutil/gxfixture/f.go", "package gxfixture\n")
	testutil.CommitAll(t, repo, "add gxfixture")
	// A short root: the approval event summary holds the mock path and is capped.
	root, err := os.MkdirTemp("/tmp", "mk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	mock := filepath.Join(root, "01.html")
	testutil.WriteFile(t, root, "01.html", `<div data-mock-state="down">d</div><div data-mock-state="mid">m</div><div data-mock-state="up">u</div>`)

	checks, results := "", ""
	for _, s := range []struct{ state, verdict, note string }{
		{"down", "pass", ""},
		{"mid", "fail", "pill color"},
		{"up", "fail", "pill border-radius"},
	} {
		if s.state == "mid" && !open {
			s.verdict, s.note = "pass", ""
		}
		checks += "- `" + mock + "`, " + s.state + ", 390px, parts: pill\n"
		results += mockresults.Result{File: mock, State: s.state, Width: "390", Part: "pill", Verdict: s.verdict,
			Binding: "web:", MockHash: mockresults.Hashes{}.Of(mock, s.state, false, nil), Note: s.note}.Line() + "\n"
	}
	issues := filepath.Join(project, "epic", "issues")
	f := openDiffFixture{cwd: repo, issues: issues, orig: filepath.Join(issues, "02-orig.md")}
	cmdtest.WriteTicketFile(t, f.orig, "---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n# T\n\n## Mock check\n\n"+checks+"\n## Mock results\n\n"+results)
	a := mockapprovals.Approval{Mock: mock, State: "up", Part: "pill", Property: "border-radius", Citation: "ticket proj:map/05"}
	if err := mockapprovals.Write(f.orig, a, ticketlog.SourceCLI); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f openDiffFixture) add(t *testing.T, args ...string) error {
	t.Helper()
	d := Deps{Env: cmdbase.Env{
		Stdout: io.Discard, Stderr: io.Discard, Env: cmdtest.EnvFor(t),
		Getwd: func() (string, error) { return f.cwd, nil },
		// The body has no title, so each slug gives its own.
		Stdin: strings.NewReader("Do it.\n"),
	}}
	return execute(t, append([]string{"tickets", "add", "mine:epic", "--expected-context-window", "40000"}, args...), d)
}

func (f openDiffFixture) addOpen(t *testing.T, parent, slug string) error {
	t.Helper()
	return f.add(t, "--parent", parent, "--slug", slug, "--body", "-", "--open-differences")
}

func (f openDiffFixture) tickets(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(f.issues, "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// wantRefused runs add and checks it fails with want and creates no ticket.
func (f openDiffFixture) wantRefused(t *testing.T, add func() error, want string) {
	t.Helper()
	before := len(f.tickets(t))
	if err := add(); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want a refusal holding %q", err, want)
	}
	if got := f.tickets(t); len(got) != before {
		t.Errorf("tickets = %v, want no new one", got)
	}
}

func TestTicketsAddOpenDifferences_MovesOnlyOpenStatesOncePerChain(t *testing.T) {
	f := newOpenDiffFixture(t, true)
	if err := f.addOpen(t, "02", "child"); err != nil {
		t.Fatal(err)
	}
	childPath := filepath.Join(f.issues, "02a-child.md")
	check := schema.Section(readFile(t, childPath), "Mock check")
	if !strings.Contains(check, ", mid,") || strings.Contains(check, ", down,") || strings.Contains(check, ", up,") {
		t.Errorf("child mock check:\n%s", check)
	}
	handed := mockresults.HandedStates(readFile(t, f.orig))
	if len(handed) != 1 {
		t.Errorf("handed states = %v, want only mid", handed)
	}
	if err := f.add(t, "--parent", "02a", "--slug", "grandchild", "--body", "-"); err != nil {
		t.Fatal(err)
	}

	// The chain holds the follow-on below 02, at 02a and above 02a1.
	for _, parent := range []string{"02", "02a", "02a1"} {
		f.wantRefused(t, func() error { return f.addOpen(t, parent, "again") }, "leave the differences for the mock review")
	}

	// A cancelled follow-on does not count.
	if err := schema.UpdateTicket(childPath, func(tk *schema.Ticket) { tk.Status = schema.StatusCancelled }); err != nil {
		t.Fatal(err)
	}
	if err := f.addOpen(t, "02a", "after-cancel"); err != nil {
		t.Errorf("add after the follow-on was cancelled: %v", err)
	}
}

func TestTicketsAddOpenDifferences_Refusals(t *testing.T) {
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"no parent":     {[]string{"--slug", "x", "--body", "-"}, "--open-differences needs --parent"},
		"no body":       {[]string{"--parent", "02", "--slug", "x"}, "--open-differences needs --body"},
		"no mock check": {[]string{"--parent", "02", "--slug", "x", "--body", "-", "--no-mock-check"}, "--open-differences cannot be combined with --no-mock-check"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newOpenDiffFixture(t, true)
			f.wantRefused(t, func() error { return f.add(t, append(c.args, "--open-differences")...) }, c.want)
		})
	}
	t.Run("nothing open", func(t *testing.T) {
		f := newOpenDiffFixture(t, false)
		f.wantRefused(t, func() error { return f.addOpen(t, "02", "x") }, "no mock state with an open difference")
	})
}
