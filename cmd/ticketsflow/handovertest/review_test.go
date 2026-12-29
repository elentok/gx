// Package handovertest_test drives the mock review commands of `gx tickets mock`
// through their Execute path.
package handovertest_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	ticketscmd "github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/cmd/ticketsflow"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/forkprogress"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/schema"

	"github.com/spf13/cobra"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

// reviewFixture is project mine with epic "epic": claimed ticket 02 lists the
// unchecked mock states "down" and "up", open ticket 03 is blocked by it and
// ticket 04 is a verify ticket.
type reviewFixture struct {
	cwd, mock, orig, target, verify string
}

func newReviewFixture(t *testing.T) reviewFixture {
	t.Helper()
	repo, project := cmdtest.SetupShowProject(t)
	// A trunk tree with testutil/gxfixture, or the finish gate exempts the project.
	testutil.WriteFile(t, repo, "testutil/gxfixture/f.go", "package gxfixture\n")
	testutil.CommitAll(t, repo, "add gxfixture")
	issues := filepath.Join(project, "epic", "issues")
	f := reviewFixture{cwd: repo,
		mock:   filepath.Join(cmdtest.ShortTempDir(t), "01.html"),
		orig:   filepath.Join(issues, "02-orig.md"),
		target: filepath.Join(issues, "03-target.md"),
		verify: filepath.Join(issues, "04-verify.md")}
	testutil.WriteFile(t, filepath.Dir(f.mock), filepath.Base(f.mock),
		`<div data-mock-state="down"><b data-mock-part="pill"></b></div><div data-mock-state="up"><b data-mock-part="pill"></b></div>`)
	cmdtest.WriteTicketFile(t, f.orig, "---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n# T\n\n## Mock check\n\n"+
		"- `"+f.mock+"`, down, 390px, parts: pill\n- `"+f.mock+"`, up, 390px, parts: pill\n")
	cmdtest.WriteTicketFile(t, f.target, "---\nid: \"03\"\nstatus: open\ntype: implement\nblocked_by: [\"02\"]\n---\n# Target\n")
	cmdtest.WriteTicketFile(t, f.verify, "---\nid: \"04\"\nstatus: open\ntype: verify\nblocked_by: [\"02\"]\n---\n# Verify\n")
	return f
}

func (f reviewFixture) run(t *testing.T, args ...string) error {
	t.Helper()
	env := cmdbase.Env{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, Env: cmdtest.EnvFor(t),
		Getwd: func() (string, error) { return f.cwd, nil }}
	flow := ticketsflow.Commands(ticketsflow.Deps{Env: env, CommandTree: func() *cobra.Command { return &cobra.Command{Use: "gx"} }})
	return cmdtest.Run(t, env, append([]string{"tickets"}, args...), ticketscmd.New(ticketscmd.Deps{Env: env}, flow...))
}

func (f reviewFixture) handOver(t *testing.T, to string, flags ...string) error {
	t.Helper()
	return f.run(t, append([]string{"mock", "hand-over", "mine:epic/02", to}, flags...)...)
}

// forked gives ticket 02 the fork marker of a child that got the states in
// inherited.
func (f reviewFixture) forked(t *testing.T, noProgress int, inherited ...string) {
	t.Helper()
	keys := make([]mockmisses.StateKey, len(inherited))
	for i, state := range inherited {
		keys[i] = mockmisses.StateKey{File: f.mock, State: state}
	}
	marker := forkprogress.Section(forkprogress.Marker{Inherited: keys, NoProgress: noProgress})
	cmdtest.WriteTicketFile(t, f.orig, read(t, f.orig)+"\n## "+forkprogress.Heading+"\n\n"+marker)
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestMockHandOver_ReviewFormSettlesEveryStateAndKeepsTheNote(t *testing.T) {
	f := newReviewFixture(t)
	f.forked(t, 1, "down")
	check := schema.Section(read(t, f.orig), "Mock check")

	if err := f.handOver(t, "mock-review", "--note", "scenario s: click Open.\nThe fixture lacks a second model."); err != nil {
		t.Fatal(err)
	}

	body := read(t, f.orig)
	for _, state := range []string{"down", "up"} {
		if want := "- handed to mock-review | " + f.mock + " | " + state; !strings.Contains(schema.Section(body, "Mock results"), want) {
			t.Errorf("results lack %q:\n%s", want, body)
		}
	}
	notes := schema.Section(body, "Notes for the mock review")
	for _, want := range []string{"| down", "| up", "> scenario s: click Open.\n> The fixture lacks a second model."} {
		if !strings.Contains(notes, want) {
			t.Errorf("notes lack %q:\n%s", want, notes)
		}
	}
	stamp, _, _ := strings.Cut(strings.TrimPrefix(notes, "### "), "\n")
	if _, err := time.Parse(time.RFC3339, stamp); err != nil {
		t.Errorf("notes do not start with the time of the hand-over: %v\n%s", err, notes)
	}
	if got := schema.Section(body, "Mock check"); got != check {
		t.Errorf("Mock check changed:\n%s", got)
	}
	if err := f.run(t, "set", "mine:epic/02", "--iteration-status", "finished"); err != nil {
		t.Errorf("finish after the hand-over: %v", err)
	}
}

func TestMockHandOver_ReviewRefusalsChangeNothing(t *testing.T) {
	eligible := func(t *testing.T, f reviewFixture) { f.forked(t, 1, "down") }
	notEligible := []string{"gx tickets mock check", "fork a child ticket"}
	note := []string{"--note", "n"}
	for name, tc := range map[string]struct {
		setup       func(*testing.T, reviewFixture)
		from        string
		flags, want []string
	}{
		"no note":                    {eligible, "02", nil, []string{"--note is required"}},
		"blank note":                 {eligible, "02", []string{"--note", "  \n "}, []string{"--note is required"}},
		"a heading in the note":      {eligible, "02", []string{"--note", "a\n## Results"}, []string{"`## `"}},
		"with --mock":                {eligible, "02", []string{"--note", "n", "--mock", "x"}, []string{"takes no --mock"}},
		"with --state":               {eligible, "02", []string{"--note", "n", "--state", "down"}, []string{"takes no --mock"}},
		"no fork progress":           {func(*testing.T, reviewFixture) {}, "02", note, notEligible},
		"a zero count":               {func(t *testing.T, f reviewFixture) { f.forked(t, 0, "down") }, "02", note, notEligible},
		"an inherited state settled": {func(t *testing.T, f reviewFixture) { f.forked(t, 1, "down", "gone") }, "02", note, notEligible},
		"a verify ticket":            {eligible, "04", note, []string{"verify ticket"}},
		"a second run": {func(t *testing.T, f reviewFixture) {
			eligible(t, f)
			if err := f.handOver(t, "mock-review", note...); err != nil {
				t.Fatal(err)
			}
		}, "02", note, []string{"nothing left to hand over"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newReviewFixture(t)
			tc.setup(t, f)
			before := [2]string{read(t, f.orig), read(t, f.verify)}

			err := f.run(t, append([]string{"mock", "hand-over", "mine:epic/" + tc.from, "mock-review"}, tc.flags...)...)

			if err == nil {
				t.Fatal("hand-over succeeded, want a refusal")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("refusal lacks %q:\n%v", want, err)
				}
			}
			if after := [2]string{read(t, f.orig), read(t, f.verify)}; after != before {
				t.Errorf("a refusal changed a ticket")
			}
		})
	}
}

func TestMockHandOver_TicketFormNeedsMockAndStateAndTakesNoNote(t *testing.T) {
	f := newReviewFixture(t)
	for want, flags := range map[string][]string{
		"needs --mock and --state": nil,
		"--note goes only with":    {"--mock", f.mock, "--state", "down", "--note", "n"},
	} {
		if err := f.handOver(t, "mine:epic/03", flags...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("hand-over %q = %v, want %q", flags, err, want)
		}
	}
}

// add forks a child of parent with body and returns the files of the issues
// directory that the add made.
func (f reviewFixture) add(t *testing.T, parent, slug, body string, flags ...string) ([]string, error) {
	t.Helper()
	pattern := filepath.Join(filepath.Dir(f.orig), "*.md")
	before, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"add", "mine:epic", "--parent", parent, "--slug", slug, "--expected-context-window", "40000", "--body", body}
	runErr := f.run(t, append(args, flags...)...)
	after, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(after, func(p string) bool { return slices.Contains(before, p) }), runErr
}

func TestForkAdd_ChainEndsAtTheHandOver(t *testing.T) {
	f := newReviewFixture(t)
	f.forked(t, 1, "down")
	const body = "# Child\n"

	made, err := f.add(t, "02", "child", body)
	if want := `gx tickets mock hand-over mine:epic/02 mock-review --note "<text>"`; err == nil || !strings.Contains(err.Error(), want) || len(made) != 0 {
		t.Fatalf("add before the hand-over = %v (made %v), want a refusal with %q", err, made, want)
	}

	if err := f.handOver(t, "mock-review", "--note", "n"); err != nil {
		t.Fatal(err)
	}

	listed := "\n\n## Mock check\n\n- `" + f.mock + "`, down, 390px, parts: pill\n"
	for name, flags := range map[string][]string{"plain": nil, "no-mock-check": {"--no-mock-check"}} {
		// A title per case, so the duplicate-title refusal cannot answer for this one.
		made, err := f.add(t, "02", "listed-"+name, "# Listed "+name+listed, flags...)
		if err == nil || !strings.Contains(err.Error(), "handed to the mock review") || len(made) != 0 {
			t.Errorf("%s add of a handed state = %v (made %v), want a refusal and no file", name, err, made)
		}
	}

	made, err = f.add(t, "02", "child", body)
	if err != nil || len(made) != 1 {
		t.Fatalf("add after the hand-over = %v (made %v)", err, made)
	}
	if got := schema.Section(read(t, made[0]), "Mock check"); got != "" {
		t.Errorf("child has mock states:\n%s", got)
	}
}
