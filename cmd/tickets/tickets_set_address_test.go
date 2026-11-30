package tickets

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// showTicketFixture is the text cmdtest.SetupShowProject writes for epic/06.
const showTicketFixture = "---\nid: \"06\"\nstatus: open\ntype: implement\n---\n\n# 06 — Hello\n\nbody text\n"

func TestExecute_TicketsSet_AddressWritesSameFileAsPath(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	path := filepath.Join(project, "epic", "issues", "06-hello.md")

	out, err := runIn(t, repo, "tickets", "set", "mine:epic/06", "--status", "draft")
	if err != nil {
		t.Fatalf("set by address: %v", err)
	}
	if want := "mine:epic/06: updated (status=draft)\n"; out != want {
		t.Errorf("set by address printed %q, want %q", out, want)
	}
	byAddr, _ := os.ReadFile(path)

	if err := os.WriteFile(path, []byte(showTicketFixture), 0644); err != nil {
		t.Fatal(err)
	}
	out, err = runIn(t, repo, "tickets", "set", path, "--status", "draft")
	if err != nil {
		t.Fatalf("set by path: %v", err)
	}
	if want := "mine:epic/06: updated (status=draft)\n"; out != want {
		t.Errorf("set by path printed %q, want %q", out, want)
	}
	byPath, _ := os.ReadFile(path)
	if string(byAddr) != string(byPath) {
		t.Errorf("address write differs from path write:\n%s\n---\n%s", byAddr, byPath)
	}
}

func TestExecute_TicketsSet_UnpaddedIDResolvesPaddedTicket(t *testing.T) {
	repo, _ := cmdtest.SetupShowProject(t)

	out, err := runIn(t, repo, "tickets", "set", "mine:epic/6", "--status", "draft")
	if err != nil {
		t.Fatalf("set unpadded: %v", err)
	}
	if want := "mine:epic/06: updated (status=draft)\n"; out != want {
		t.Errorf("set printed %q, want %q", out, want)
	}
}

func TestExecute_TicketsSet_UnknownAddressRefused(t *testing.T) {
	repo, _ := cmdtest.SetupShowProject(t)

	_, err := runIn(t, repo, "tickets", "set", "mine:epic/99", "--status", "draft")
	if err == nil || !strings.Contains(err.Error(), "unknown-ticket") {
		t.Errorf("err = %v, want unknown-ticket", err)
	}
}

func TestExecute_TicketsSet_BareEpicSlug(t *testing.T) {
	for name, occupy := range map[string]func(t *testing.T, repo string){
		"nothing in cwd":                  func(*testing.T, string) {},
		"directory in cwd with that name": func(t *testing.T, repo string) { testutil.Mkdir(t, filepath.Join(repo, "epic")) },
	} {
		t.Run(name, func(t *testing.T) {
			repo, project := cmdtest.SetupShowProject(t)
			occupy(t, repo)

			out, err := runIn(t, repo, "tickets", "set", "epic", "--status", "draft")
			if err != nil {
				t.Fatalf("set by slug: %v", err)
			}
			if want := "mine:epic: updated (status=draft)\n"; out != want {
				t.Errorf("set printed %q, want %q", out, want)
			}
			if got, _ := os.ReadFile(filepath.Join(project, "epic", "ticket.md")); !strings.Contains(string(got), "status: draft") {
				t.Errorf("epic ticket.md not updated:\n%s", got)
			}
		})
	}
}

func TestExecute_TicketsSet_RegularFileBeatsEpicSlug(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	testutil.WriteFile(t, repo, "epic", showTicketFixture)
	epicMD := filepath.Join(project, "epic", "ticket.md")
	before, _ := os.ReadFile(epicMD)
	t.Chdir(repo)

	if _, err := runIn(t, repo, "tickets", "set", "epic", "--status", "draft"); err != nil {
		t.Fatalf("set: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(repo, "epic")); !strings.Contains(string(got), "status: draft") {
		t.Errorf("file not updated:\n%s", got)
	}
	if after, _ := os.ReadFile(epicMD); string(after) != string(before) {
		t.Errorf("epic ticket.md changed:\n%s", after)
	}
}

func TestExecute_TicketsSet_UnknownEpicSlugRefused(t *testing.T) {
	repo, _ := cmdtest.SetupShowProject(t)

	_, err := runIn(t, repo, "tickets", "set", "nope", "--status", "draft")
	var ae *tickets.AddressError
	if !errors.As(err, &ae) || ae.Code != tickets.CodeUnknownEpic || !strings.Contains(err.Error(), `no epic "nope" in project "mine"`) {
		t.Errorf("err = %v, want no epic in project", err)
	}
}

// setupOtherProject registers a second project "theirs" holding theirs:epic/03.
func setupOtherProject(t *testing.T, project string) string {
	t.Helper()
	theirs := cmdtest.AddProject(t, filepath.Dir(project), "theirs", testutil.TempRepo(t))
	issues := filepath.Join(theirs, "epic", "issues")
	if err := os.MkdirAll(issues, 0755); err != nil {
		t.Fatal(err)
	}
	testutil.EnsureEpicTicketMD(t, filepath.Join(theirs, "epic"))
	testutil.WriteFile(t, issues, "03-remote.md",
		"---\nid: \"03\"\nstatus: open\ntype: implement\n---\n\n# 03 — Remote\n\nremote body\n")
	return filepath.Join(issues, "03-remote.md")
}

func TestExecute_TicketsSet_CrossProject(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	path := setupOtherProject(t, project)

	out, err := runIn(t, repo, "tickets", "set", "theirs:epic/03", "--status", "draft")
	if err != nil {
		t.Fatalf("set: %v", err)
	}
	if want := "theirs:epic/03: updated (status=draft)\n"; out != want {
		t.Errorf("set printed %q, want %q", out, want)
	}
	if got, _ := os.ReadFile(path); !strings.Contains(string(got), "status: draft") {
		t.Errorf("remote ticket not updated:\n%s", got)
	}
}

func TestExecute_TicketsSection_CrossProject(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	path := setupOtherProject(t, project)

	if _, err := runIn(t, repo, "tickets", "section", "theirs:epic/03", "Notes", "seen again"); err != nil {
		t.Fatalf("section: %v", err)
	}
	if got, _ := os.ReadFile(path); !strings.Contains(string(got), "## Notes\n\nseen again") {
		t.Errorf("remote ticket has no section:\n%s", got)
	}
}

func TestExecute_TicketsSection_ContentStartingWithDash(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	path := setupOtherProject(t, project)

	if _, err := runIn(t, repo, "tickets", "section", "theirs:epic/03", "Notes", "- first\n- second"); err != nil {
		t.Fatalf("section: %v", err)
	}
	if got, _ := os.ReadFile(path); !strings.Contains(string(got), "## Notes\n\n- first\n- second") {
		t.Errorf("list content not written:\n%s", got)
	}
}

func TestExecute_TicketsSetAndSection_UnknownProjectRefusedWritesNothing(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	path := setupOtherProject(t, project)
	before, _ := os.ReadFile(path)

	for _, args := range [][]string{
		{"tickets", "set", "nope:epic/03", "--status", "draft"},
		{"tickets", "section", "nope:epic/03", "Notes", "x"},
	} {
		_, err := runIn(t, repo, args...)
		var ae *tickets.AddressError
		if !errors.As(err, &ae) || ae.Code != tickets.CodeUnknownProject {
			t.Errorf("%v err = %v, want %s", args[1], err, tickets.CodeUnknownProject)
		}
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("refused command wrote:\n%s", after)
	}
}

// writeAgedOut registers project "theirs", files an aged-out
// theirs:one-offs/07 and returns its path and content.
func writeAgedOut(t *testing.T, project string) (theirs, path, content string) {
	t.Helper()
	theirs = filepath.Dir(filepath.Dir(filepath.Dir(setupOtherProject(t, project))))
	path = tickets.AgedOutPath(theirs, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), tickets.OneOffsEpic, "07-old.md")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	content = "---\nid: \"07\"\nstatus: done\ntype: implement\n---\n\n# 07 — Old\n\nold body\n"
	testutil.WriteFile(t, filepath.Dir(path), filepath.Base(path), content)
	return theirs, path, content
}

func assertOneOffFinished(t *testing.T, repo string, args ...string) {
	t.Helper()
	_, err := runIn(t, repo, args...)
	var ae *tickets.AddressError
	if !errors.As(err, &ae) || ae.Code != tickets.CodeOneOffFinished {
		t.Errorf("%q err = %v, want %s", args, err, tickets.CodeOneOffFinished)
	}
}

func TestExecute_AgedOut_WritesRefusedReadsWork(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	_, path, content := writeAgedOut(t, project)

	for _, ref := range []string{"theirs:one-offs/07", path} {
		assertOneOffFinished(t, repo, "tickets", "set", ref, "--status", "open")
		assertOneOffFinished(t, repo, "tickets", "section", ref, "Notes", "x")
		assertOneOffFinished(t, repo, "tickets", "section", "--clear", ref, "Notes")
		assertOneOffFinished(t, repo, "tickets", "summary", "add", ref,
			"--did", "x", "--went-wrong", "x", "--decisions", "x", "--left", "x", "--red-first", summaryRedFirst)
	}
	assertOneOffFinished(t, repo, "tickets", "close", "theirs:one-offs/07", "--reason", "obsolete")
	assertOneOffFinished(t, repo, "tickets", "move", "theirs:one-offs/07", "epic")
	if got, err := os.ReadFile(path); err != nil || string(got) != content {
		t.Errorf("aged-out file changed (err %v):\n%s", err, got)
	}

	if out, err := runIn(t, repo, "tickets", "show", "theirs:one-offs/07"); err != nil || !strings.Contains(out, "old body") {
		t.Errorf("show = %q, %v", out, err)
	}
	// `tickets validate` is another package's command; it resolves through this.
	dirs := config.DirsFrom(cmdtest.EnvFor(t))
	got, err := ticketref.ResolveTicketRef(dirs, func() (string, error) { return repo, nil }, "theirs:one-offs/07")
	if err != nil || got != path {
		t.Errorf("resolve for validate = %q, %v", got, err)
	}
}

func TestExecute_TicketsAdd_AgedOutParentRefused(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	theirs, path, content := writeAgedOut(t, project)
	live := filepath.Join(theirs, tickets.OneOffsEpic)
	// A bare epic name means the cwd project, "mine".
	mine := tickets.AgedOutPath(project, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), tickets.OneOffsEpic, "07-old.md")
	if err := os.MkdirAll(filepath.Dir(mine), 0755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, filepath.Dir(mine), filepath.Base(mine), content)
	assertOneOffFinished(t, repo, "tickets", "add", "--slug", "child", tickets.OneOffsEpic, "--parent", "07")

	refuseAll := func() {
		t.Helper()
		for _, args := range [][]string{
			{"theirs:one-offs/07"},
			{filepath.Dir(filepath.Dir(path))},
			{"theirs:one-offs", "--parent", "07"},
			{"theirs:one-offs", "--body", "---\nparent: \"07\"\n---\n\n# Child\n"},
		} {
			assertOneOffFinished(t, repo, append([]string{"tickets", "add", "--slug", "child"}, args...)...)
		}
	}
	// The live folder may be gone once every one-off in it has aged out.
	refuseAll()
	if _, err := os.Stat(live); !os.IsNotExist(err) {
		t.Errorf("refused add created %s (stat err %v)", live, err)
	}

	testutil.EnsureEpicTicketMD(t, live)
	refuseAll()
	assertOneOffFinished(t, repo, "tickets", "add", live, "--slug", "child", "--parent", "7")
	for _, dir := range []string{filepath.Join(live, "issues"), filepath.Dir(path)} {
		files, _ := filepath.Glob(filepath.Join(dir, "*child*"))
		if len(files) > 0 {
			t.Errorf("refused add created %v", files)
		}
	}
}

func TestExecute_TicketsValidate_AcceptsAddressAndPrintsIt(t *testing.T) {
	repo, _ := cmdtest.SetupShowProject(t)

	// `tickets validate` lives in root until the next ticket; resolve the
	// address and apply the per-file schema rule it uses.
	a, tk, err := ticketref.FindTicket(config.DirsFrom(cmdtest.EnvFor(t)), repo, "epic/06")
	if err != nil || a.String() != "mine:epic/06" {
		t.Fatalf("resolve = %q, %v", a, err)
	}
	parsed, err := schema.ParseTicket(tk.FilePath())
	if err != nil {
		t.Fatalf("parse %s: %v", a, err)
	}
	if err := schema.Validate(parsed); err != nil {
		t.Errorf("validate %s: %v", a, err)
	}
}
