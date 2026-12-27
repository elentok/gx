// Package urgenttest_test tests the urgent mark verbs of `gx tickets follow-up`.
package urgenttest_test

import (
	"bytes"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	ticketscmd "github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/cmd/ticketsflow"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

const followUpSections = "## Source\n\ns\n\n## Problem\n\nIt breaks on empty input.\n\n## Suggested fix\n\nGuard it.\n"

func TestMain(m *testing.M) { cmdtest.Main(m) }

// run runs `gx tickets <args>` in repo, with cl as the server when not nil.
func run(t *testing.T, repo string, cl *apiclient.Client, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	env := cmdbase.Env{Stdout: &out, Stderr: &bytes.Buffer{}, Getwd: func() (string, error) { return repo, nil }, Env: cmdtest.EnvFor(t)}
	if cl != nil {
		env.NewClient = func() (*apiclient.Client, error) { return cl, nil }
	}
	verbs := ticketsflow.Commands(ticketsflow.Deps{Env: env, CommandTree: cmdtest.FakeTree})
	err := cmdtest.Run(t, env, append([]string{"tickets"}, args...), ticketscmd.New(ticketscmd.Deps{Env: env}, verbs...))
	return out.String(), err
}

func runIn(t *testing.T, repo string, args ...string) (string, error) {
	t.Helper()
	return run(t, repo, nil, args[1:]...)
}

type oneProject string

func (p oneProject) Dir(string) (string, error)                     { return string(p), nil }
func (p oneProject) ProjectFile(string) (config.ProjectFile, error) { return config.ProjectFile{}, nil }
func (p oneProject) Epics(name string) ([]tickets.Epic, error) {
	return tickets.LoadResolved(name, string(p))
}

// urgentServer serves the judge routes over the project, so the verbs run the
// server's own mark rules.
func urgentServer(t *testing.T, project string) *apiclient.Client {
	t.Helper()
	j := judges.New(judges.Deps{
		StateDir: t.TempDir(),
		Log:      slog.New(slog.DiscardHandler),
		Projects: oneProject(project),
	})
	mux := http.NewServeMux()
	for _, r := range judges.Routes(func() *judges.Judges { return j }) {
		mux.Handle(r.Pattern, r.Handler)
	}
	// A unix socket path must stay short, so t.TempDir is too long on macOS.
	dir, err := os.MkdirTemp("", "gxu")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	ln, err := net.Listen("unix", filepath.Join(dir, "s"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(mux)
	srv.Listener = ln
	srv.Start()
	t.Cleanup(srv.Close)
	return apiclient.New(filepath.Join(dir, "s"))
}

func runWithServer(t *testing.T, repo string, cl *apiclient.Client, args ...string) (string, error) {
	t.Helper()
	return run(t, repo, cl, append([]string{"follow-up"}, args...)...)
}

// addBug files a bug follow-up and returns its address and file.
func addBug(t *testing.T, repo, project, title string, extra ...string) (string, string) {
	t.Helper()
	body := "---\ncategory: bug\n---\n\n# " + title + "\n\n" + followUpSections + "\n## Evidence\n\ne\n"
	out, err := runIn(t, repo, append([]string{"tickets", "follow-up", "add", "mine:follow-ups", "--body", body}, extra...)...)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out), filedPath(t, project, out)
}

func filedPath(t *testing.T, project, out string) string {
	t.Helper()
	return cmdtest.AddedPath(t, filepath.Join(project, "follow-ups"), out)
}

func markOf(t *testing.T, path string) schema.UrgentMark {
	t.Helper()
	tk, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatal(err)
	}
	return tk.UrgentMark
}

func TestExecute_TicketsFollowUpAdd_Urgent(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)

	_, path := addBug(t, repo, project, "urgent bug", "--urgent", "--reason", "the build is red")
	if got, want := markOf(t, path), schema.AgentUrgentMark("the build is red"); got != want {
		t.Errorf("mark = %+v, want %+v", got, want)
	}
	_, path = addBug(t, repo, project, "plain bug")
	if got := markOf(t, path); got != (schema.UrgentMark{}) {
		t.Errorf("mark without --urgent = %+v, want never marked", got)
	}

	out, err := runIn(t, repo, "tickets", "follow-up", "add", "mine:follow-ups", "--body",
		"---\ncategory: idea\n---\n\n# an idea\n\n"+followUpSections, "--urgent", "--reason", "asked for")
	if err != nil {
		t.Fatal(err)
	}
	if got := markOf(t, filedPath(t, project, out)); got != schema.AgentUrgentMark("asked for") {
		t.Errorf("idea mark = %+v, want the agent's", got)
	}
}

func TestExecute_TicketsFollowUpAdd_UrgentWithoutReasonFilesNothing(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)

	_, err := runIn(t, repo, "tickets", "follow-up", "add", "mine:follow-ups", "--urgent", "--reason", "  ",
		"--body", "---\ncategory: idea\n---\n\n"+followUpSections)

	var ae *tickets.AddressError
	if !errors.As(err, &ae) || ae.Code != string(judges.UrgentRefusedNoReason) {
		t.Errorf("err = %v, want code %s", err, judges.UrgentRefusedNoReason)
	}
	if _, statErr := os.Stat(filepath.Join(project, "follow-ups")); !os.IsNotExist(statErr) {
		t.Errorf("follow-ups was created: %v", statErr)
	}
}

func TestExecute_TicketsFollowUpUrgentVerbs(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	cl := urgentServer(t, project)
	address, path := addBug(t, repo, project, "a bug")

	if _, err := runWithServer(t, repo, cl, "urgent", address); err == nil || !strings.Contains(err.Error(), "(reason-required)") {
		t.Errorf("urgent with no reason = %v, want reason-required", err)
	}
	if got := markOf(t, path); got != (schema.UrgentMark{}) {
		t.Errorf("mark = %+v, want never marked", got)
	}

	want := schema.AgentUrgentMark("it is red")
	if _, err := runWithServer(t, repo, cl, "urgent", address, "--reason", want.Reason); err != nil {
		t.Fatal(err)
	}
	out, err := runWithServer(t, repo, cl, "urgent", address, "--reason", "another")
	if err != nil || !strings.Contains(out, "already urgent") {
		t.Errorf("second urgent = %q, %v; want it left as it is", out, err)
	}
	if got := markOf(t, path); got != want {
		t.Errorf("mark = %+v, want the first %+v", got, want)
	}

	// Twice, for a mark that is on and one that is already off.
	for range 2 {
		if _, err := runWithServer(t, repo, cl, "not-urgent", address); err != nil {
			t.Fatal(err)
		}
		if got := markOf(t, path); got != schema.PersonOffMark() {
			t.Errorf("mark after not-urgent = %+v, want off", got)
		}
	}
	_, err = runWithServer(t, repo, cl, "urgent", address, "--reason", "again")
	if err == nil || !strings.Contains(err.Error(), "(turned-off-by-person)") {
		t.Errorf("urgent after off = %v, want turned-off-by-person", err)
	}
	if got := markOf(t, path); got != schema.PersonOffMark() {
		t.Errorf("mark = %+v, want still off", got)
	}

	shown, err := runIn(t, repo, "tickets", "show", address)
	if err != nil || !strings.Contains(shown, "urgent: off (turned off by the Person)\n") {
		t.Errorf("show = %q, %v; want the mark off", shown, err)
	}
	marked, _ := addBug(t, repo, project, "shown", "--urgent", "--reason", "down")
	if shown, err = runIn(t, repo, "tickets", "show", marked); err != nil || !strings.Contains(shown, "urgent: yes (set by agent: down)\n") {
		t.Errorf("show = %q, %v; want the agent mark", shown, err)
	}

	never, neverPath := addBug(t, repo, project, "never marked")
	if _, err := runWithServer(t, repo, cl, "not-urgent", never); err != nil {
		t.Fatal(err)
	}
	if got := markOf(t, neverPath); got != schema.PersonOffMark() {
		t.Errorf("mark of a never-marked one = %+v, want off", got)
	}
}

func TestExecute_TicketsFollowUpUrgentVerbs_Refusals(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	cl := urgentServer(t, project)

	closed, closedPath := addBug(t, repo, project, "closed one")
	if err := schema.UpdateTicket(closedPath, func(tk *schema.Ticket) { tk.Status = schema.StatusCancelled }); err != nil {
		t.Fatal(err)
	}
	judged, judgedPath := addBug(t, repo, project, "judged one")
	// A claimed judge is a running one, which the page lists as Judging.
	if err := os.MkdirAll(filepath.Join(project, "one-offs", "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmdtest.WriteTicketFile(t, filepath.Join(project, "one-offs", "ticket.md"), "---\nstatus: open\n---\n")
	cmdtest.WriteTicketFile(t, filepath.Join(project, "one-offs", "issues", "01-judge.md"),
		"---\nid: \"01\"\nstatus: claimed\ntype: research\n---\n\n# judge\n")
	if err := schema.UpdateTicket(judgedPath, func(tk *schema.Ticket) { tk.CurrentJudge = "mine:one-offs/01" }); err != nil {
		t.Fatal(err)
	}

	healthPath := filepath.Join(project, "test-health", "issues", "01-flaky.md")
	if err := os.MkdirAll(filepath.Dir(healthPath), 0o755); err != nil {
		t.Fatal(err)
	}
	cmdtest.WriteTicketFile(t, filepath.Join(project, "test-health", "ticket.md"), "---\nstatus: open\n---\n")
	cmdtest.WriteTicket(t, healthPath, "01", "open", "research")

	for _, tc := range []struct{ name, address, code, path string }{
		{"closed", closed, "(closed)", closedPath},
		{"judging", judged, "(judging)", judgedPath},
		{"outside follow-ups", "mine:test-health/01", "(not-follow-up)", healthPath},
	} {
		for _, args := range [][]string{{"urgent", tc.address, "--reason", "r"}, {"not-urgent", tc.address}} {
			t.Run(tc.name+" "+args[0], func(t *testing.T) {
				_, err := runWithServer(t, repo, cl, args...)
				if err == nil || !strings.Contains(err.Error(), tc.code) {
					t.Errorf("err = %v, want %s", err, tc.code)
				}
				if got := markOf(t, tc.path); got != (schema.UrgentMark{}) {
					t.Errorf("mark = %+v, want unchanged", got)
				}
			})
		}
	}
}
