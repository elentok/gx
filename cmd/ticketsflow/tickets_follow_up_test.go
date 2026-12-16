package ticketsflow

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
)

const followUpSections = "## Source\n\nsession x\n\n## Problem\n\nThe thing breaks on empty input.\n\n## Suggested fix\n\nGuard it.\n"

func TestExecute_TicketsFollowUpAdd_FilesDraftResearch(t *testing.T) {
	repo, project := setupShowProject(t)
	theirs := addProject(t, filepath.Dir(project), "theirs", testutil.TempRepo(t))

	bug := "---\ncategory: bug\n---\n\n" + followUpSections + "\n## Evidence\n\nlog line\n"
	out, err := runIn(t, repo, "tickets", "follow-up", "add", "mine:follow-ups", "--body", bug)
	if err != nil {
		t.Fatalf("bug: %v", err)
	}
	if got := strings.TrimSpace(out); got != "mine:follow-ups/01" {
		t.Errorf("printed %q, want mine:follow-ups/01", got)
	}
	tk, err := schema.ParseTicket(cmdtest.AddedPath(t, filepath.Join(project, "follow-ups"), out))
	if err != nil {
		t.Fatal(err)
	}
	if tk.Status != schema.StatusDraft || tk.Type != schema.TypeResearch || tk.Category != schema.CategoryBug {
		t.Errorf("status/type/category = %s/%s/%s, want draft/research/bug", tk.Status, tk.Type, tk.Category)
	}
	if tk.OriginalAddress.String() != "mine:follow-ups/01" || tk.CreatedAt.IsZero() {
		t.Errorf("created_at/original_address = %v/%q, want set/mine:follow-ups/01", tk.CreatedAt, tk.OriginalAddress)
	}

	// An idea needs no Evidence, and may name another project.
	idea := "---\ncategory: idea\nstatus: draft\ntype: research\n---\n\n" + followUpSections
	out, err = runIn(t, repo, "tickets", "follow-up", "add", "theirs:follow-ups", "--body", idea, "--json")
	if err != nil {
		t.Fatalf("idea: %v", err)
	}
	if !strings.Contains(out, "theirs:follow-ups/01") {
		t.Errorf("json output %q lacks the address", out)
	}
	tk, err = schema.ParseTicket(cmdtest.AddedPath(t, filepath.Join(theirs, "follow-ups"), "theirs:follow-ups/01"))
	if err != nil {
		t.Fatal(err)
	}
	if tk.Status != schema.StatusDraft || tk.Type != schema.TypeResearch || tk.Category != schema.CategoryIdea {
		t.Errorf("status/type/category = %s/%s/%s, want draft/research/idea", tk.Status, tk.Type, tk.Category)
	}
}

func TestExecute_TicketsFollowUpAdd_CategoryFlag(t *testing.T) {
	repo, project := setupShowProject(t)

	out, err := runIn(t, repo, "tickets", "follow-up", "add", "mine:follow-ups", "--category", "idea", "--body", followUpSections)
	if err != nil {
		t.Fatal(err)
	}
	tk, err := schema.ParseTicket(cmdtest.AddedPath(t, filepath.Join(project, "follow-ups"), out))
	if err != nil {
		t.Fatal(err)
	}
	if tk.Category != schema.CategoryIdea {
		t.Errorf("category = %s, want idea", tk.Category)
	}

	both := "---\ncategory: idea\n---\n\n" + followUpSections
	_, err = runIn(t, repo, "tickets", "follow-up", "add", "mine:follow-ups", "--category", "idea", "--body", both)
	var ae *tickets.AddressError
	if !errors.As(err, &ae) || ae.Code != tickets.CodeCategoryConflict {
		t.Fatalf("err = %v, want code %s", err, tickets.CodeCategoryConflict)
	}

	if _, err = runIn(t, repo, "tickets", "follow-up", "add", "mine:follow-ups", "--category", "nope", "--body", followUpSections); err == nil {
		t.Error("invalid --category was accepted")
	}
}

func TestExecute_TicketsFollowUpAdd_PrintsAddressWhenPingMovesTheFile(t *testing.T) {
	repo, project := setupShowProject(t)
	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), func() (string, error) { return repo, nil })
	// The ping starts the judge, which can archive the new file at once.
	d.NewClient = func() (*apiclient.Client, error) {
		files, err := filepath.Glob(filepath.Join(project, "follow-ups", "issues", "*.md"))
		if err != nil || len(files) != 1 {
			t.Errorf("follow-up files = %v, %v; want one", files, err)
		}
		for _, f := range files {
			if err := os.Rename(f, f+".moved"); err != nil {
				t.Error(err)
			}
		}
		return nil, errors.New("no server")
	}

	if err := execute(t, []string{"tickets", "follow-up", "add", "mine:follow-ups", "--category", "idea", "--body", followUpSections}, d); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "mine:follow-ups/01" {
		t.Errorf("printed %q, want mine:follow-ups/01", got)
	}
}

// fileFollowUpAs files a follow-up in mine:follow-ups as the agent whose
// session ticket is sessionTicket, and returns the parsed ticket and its body.
func fileFollowUpAs(t *testing.T, repo, project, sessionTicket string) schema.Ticket {
	t.Helper()
	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), func() (string, error) { return repo, nil })
	if sessionTicket != "" {
		d.Getenv = func(k string) string {
			if k == holder.AgentSessionEnv {
				return "s1"
			}
			return ""
		}
		d.ReadSession = func(string) (wire.SessionInfo, error) { return wire.SessionInfo{Ticket: sessionTicket}, nil }
	}
	body := "---\ncategory: idea\n---\n\n" + followUpSections
	if err := execute(t, []string{"tickets", "follow-up", "add", "mine:follow-ups", "--body", body}, d); err != nil {
		t.Fatal(err)
	}
	tk, err := schema.ParseTicket(cmdtest.AddedPath(t, filepath.Join(project, "follow-ups"), stdout.String()))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cmdtest.AddedPath(t, filepath.Join(project, "follow-ups"), stdout.String()))
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ = strings.Cut(strings.TrimPrefix(string(raw), "---\n"), "\n---\n")
	if want := strings.TrimSpace(followUpSections); strings.TrimSpace(body) != want {
		t.Errorf("body = %q, want only the filed sections %q", body, want)
	}
	return tk
}

func TestExecute_TicketsFollowUpAdd_RecordsTheCallersEpic(t *testing.T) {
	repo, project := setupShowProject(t)
	oneOffs := filepath.Join(project, tickets.OneOffsEpic)
	writeEpicTicket(t, project, tickets.OneOffsEpic, "01-retro.md", ticketFrontmatter("01", "unique: \""+oneoff.RetroKey("mine", "reviewed")+"\"\n"))
	testutil.EnsureEpicTicketMD(t, oneOffs)
	writeEpicTicket(t, project, tickets.OneOffsEpic, "02-item.md", ticketFrontmatter("02", ""))
	backlog := filepath.Join(project, "later")
	testutil.Mkdir(t, backlog)
	testutil.WriteFile(t, backlog, "ticket.md", "---\nkind: backlog\n---\n")

	for _, tc := range []struct {
		name, session, branch string
		want                  []string
	}{
		{"a ticket agent", "mine:epic/06", "", []string{"mine:epic"}},
		{"a Retro stands for the epic it reviews", "mine:one-offs/01", "", []string{"mine:reviewed"}},
		{"no agent facts", "", "", nil},
		{"a follow-ups ticket", "mine:follow-ups/01", "", nil},
		{"a Backlog ticket", "mine:later/01", "", nil},
		{"a one-off that is no Retro", "mine:one-offs/02", "ralph-loop/one-offs-item-02", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.branch != "" {
				testutil.MustGitExported(t, repo, "checkout", "-b", tc.branch)
			}
			tk := fileFollowUpAs(t, repo, project, tc.session)
			if !slices.Equal(tk.SourceEpics, tc.want) {
				t.Errorf("source_epics = %q, want %q", tk.SourceEpics, tc.want)
			}
		})
	}
}

func TestExecute_TicketsShow_PrintsTheSourceEpics(t *testing.T) {
	repo, project := setupShowProject(t)
	tk := fileFollowUpAs(t, repo, project, "mine:epic/06")
	out, err := runIn(t, repo, "tickets", "show", "mine:follow-ups/"+string(tk.ID))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "source_epics: mine:epic\n") {
		t.Errorf("show lacks the source epics:\n%s", out)
	}
}

func TestExecute_TicketsFollowUpAdd_Refusals(t *testing.T) {
	repo, project := setupShowProject(t)
	epic := filepath.Join(project, "follow-ups")

	for _, tc := range []struct {
		name, target, body, code, mentions string
	}{
		{"no category", "mine:follow-ups", followUpSections, tickets.CodeCategoryRequired, "category"},
		{"no source", "mine:follow-ups", "---\ncategory: idea\n---\n\n## Problem\n\np\n\n## Suggested fix\n\nf\n", tickets.CodeSectionRequired, "## Source"},
		{"no problem", "mine:follow-ups", "---\ncategory: idea\n---\n\n## Source\n\ns\n\n## Suggested fix\n\nf\n", tickets.CodeSectionRequired, "## Problem"},
		{"no fix", "mine:follow-ups", "---\ncategory: idea\n---\n\n## Source\n\ns\n\n## Problem\n\np\n", tickets.CodeSectionRequired, "## Suggested fix"},
		{"bug without evidence", "mine:follow-ups", "---\ncategory: bug\n---\n\n" + followUpSections, tickets.CodeSectionRequired, "## Evidence"},
		{"other epic", "mine:epic", "---\ncategory: idea\n---\n\n" + followUpSections, tickets.CodeNotFollowUpsEpic, tickets.FollowUpsEpic},
		{"status", "mine:follow-ups", "---\ncategory: idea\nstatus: open\n---\n\n" + followUpSections, tickets.CodeStatusOverride, "open"},
		{"type", "mine:follow-ups", "---\ncategory: idea\ntype: implement\n---\n\n" + followUpSections, tickets.CodeTypeOverride, "implement"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := issueNames(t, project, "epic")
			_, err := runIn(t, repo, "tickets", "follow-up", "add", tc.target, "--body", tc.body)
			var ae *tickets.AddressError
			if !errors.As(err, &ae) || ae.Code != tc.code {
				t.Fatalf("err = %v, want code %s", err, tc.code)
			}
			if !strings.Contains(ae.Msg, tc.mentions) {
				t.Errorf("message %q does not name %q", ae.Msg, tc.mentions)
			}
			if _, statErr := os.Stat(epic); !os.IsNotExist(statErr) {
				t.Errorf("follow-ups was created: %v", statErr)
			}
			if after := issueNames(t, project, "epic"); !slices.Equal(after, before) {
				t.Errorf("epic issues changed: %q -> %q", before, after)
			}
		})
	}
}

func TestExecute_TicketsFollowUpAdd_RefusesAnOpenDuplicateTitle(t *testing.T) {
	repo, project := setupShowProject(t)
	body := "---\ncategory: idea\n---\n\n# TestSizeguard fails\n\n" + followUpSections
	add := func(title string, extra ...string) (string, error) {
		b := strings.Replace(body, "TestSizeguard fails", title, 1)
		return runIn(t, repo, append([]string{"tickets", "follow-up", "add", "mine:follow-ups", "--body", b}, extra...)...)
	}

	first, err := add("TestSizeguard fails")
	if err != nil {
		t.Fatal(err)
	}
	existing := strings.TrimSpace(first)

	_, err = add("  testsizeguard FAILS ")
	var ae *tickets.AddressError
	if !errors.As(err, &ae) || ae.Code != tickets.CodeDuplicateFollowUp {
		t.Fatalf("err = %v, want code %s", err, tickets.CodeDuplicateFollowUp)
	}
	if !strings.Contains(ae.Msg, existing) || !strings.Contains(ae.Msg, "--force") {
		t.Errorf("message %q does not name %s and --force", ae.Msg, existing)
	}

	// A different title is not a duplicate.
	if _, err := add("TestOther fails"); err != nil {
		t.Fatalf("different title: %v", err)
	}

	// --force files the duplicate.
	out, err := add("TestSizeguard fails", "--force")
	if err != nil {
		t.Fatalf("--force: %v", err)
	}
	if got := strings.TrimSpace(out); got == existing {
		t.Errorf("--force printed the existing address %s", got)
	}

	// A done or cancelled follow-up does not block the title.
	for _, status := range []string{"done", "cancelled"} {
		title := "TestClosed " + status
		out, err := add(title)
		if err != nil {
			t.Fatal(err)
		}
		p := cmdtest.AddedPath(t, filepath.Join(project, "follow-ups"), out)
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.Replace(string(data), "status: draft", "status: "+status, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := add(title); err != nil {
			t.Errorf("%s follow-up blocked the title: %v", status, err)
		}
	}
}

func TestExecute_TicketsFollowUpAdd_ReportsEveryMissingSection(t *testing.T) {
	repo, _ := setupShowProject(t)
	_, err := runIn(t, repo, "tickets", "follow-up", "add", "mine:follow-ups", "--body", "---\ncategory: bug\n---\n\n## Problem\n\np\n")
	var ae *tickets.AddressError
	if !errors.As(err, &ae) || ae.Code != tickets.CodeSectionRequired {
		t.Fatalf("err = %v, want code %s", err, tickets.CodeSectionRequired)
	}
	for _, h := range []string{"## Source", "## Suggested fix", "## Evidence"} {
		if !strings.Contains(ae.Msg, h) {
			t.Errorf("message %q does not name %q", ae.Msg, h)
		}
	}
	if strings.Contains(ae.Msg, "## Problem") {
		t.Errorf("message %q names the present ## Problem section", ae.Msg)
	}
}

// followUpSearchProject returns a repo whose follow-ups epic holds one draft
// per (id, title, problem) given, and the project dir.
func followUpSearchProject(t *testing.T, drafts ...[3]string) (repo, project string) {
	t.Helper()
	repo = testutil.TempRepo(t)
	project = addProject(t, isolateTicketStore(t), "mine", repo)
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, tickets.FollowUpsEpic))
	issues := filepath.Join(project, tickets.FollowUpsEpic, "issues")
	if err := os.MkdirAll(issues, 0755); err != nil {
		t.Fatal(err)
	}
	for _, d := range drafts {
		testutil.WriteFile(t, issues, d[0]+"-x.md", fmt.Sprintf("---\nid: %q\nstatus: draft\ntype: research\n---\n\n# %s — %s\n\n## Problem\n\n%s\n", d[0], d[0], d[1], d[2]))
	}
	return repo, project
}

func TestExecute_TicketsFollowUpSearch_MatchesOpenAndArchivedWithReason(t *testing.T) {
	repo, project := followUpSearchProject(t, [3]string{"05", "Cleanup", "The Disk fills up."})
	fu := filepath.Join(project, tickets.FollowUpsEpic, "issues")
	testutil.WriteFile(t, fu, "06-menu.md", "---\nid: \"06\"\nstatus: open\ntype: research\n---\n\n# 06 — Menu\n\n## Problem\n\nEscape misbehaves.\n\n## Suggested fix\n\nguard\n")
	if _, err := runIn(t, repo, "tickets", "close", "follow-ups/06", "--reason", "obsolete"); err != nil {
		t.Fatal(err)
	}

	out, err := runIn(t, repo, "tickets", "follow-up", "search", "disk", "escape")
	if err != nil {
		t.Fatal(err)
	}
	// follow-ups and follow-ups-archived share one number space, so closing 06
	// archives it as 07 (the next free number), not 01.
	want := "mine:follow-ups/05  draft  Cleanup\nmine:follow-ups-archived/07  cancelled  Menu  (obsolete)\n"
	if out != want {
		t.Errorf("search = %q, want %q", out, want)
	}

	// A word only in a non-Problem section matches too.
	out, err = runIn(t, repo, "tickets", "follow-up", "search", "--project", "mine", "guard")
	if err != nil || out != "mine:follow-ups-archived/07  cancelled  Menu  (obsolete)\n" {
		t.Errorf("search guard = %q, %v; want the archived hit", out, err)
	}
}

func TestExecute_TicketsFollowUpSearch_RepeatedQueryNamesEachMiss(t *testing.T) {
	repo, _ := followUpSearchProject(t, [3]string{"05", "Cleanup", "The Disk fills up."})

	out, err := runIn(t, repo, "tickets", "follow-up", "search", "--query", "disk", "--query", "nothing-like-this", "--query", "also-absent")
	if err != nil {
		t.Fatal(err)
	}
	want := "mine:follow-ups/05  draft  Cleanup\nno matches: nothing-like-this\nno matches: also-absent\n"
	if out != want {
		t.Errorf("search = %q, want %q", out, want)
	}
}

func TestExecute_TicketsFollowUpSearch_CapsArchivedHits(t *testing.T) {
	repo, project := followUpSearchProject(t, [3]string{"01", "Open one", "widget broke."})
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, tickets.ArchivedFollowUpsEpic))
	arch := filepath.Join(project, tickets.ArchivedFollowUpsEpic, "issues")
	if err := os.MkdirAll(arch, 0755); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 12; i++ {
		id := fmt.Sprintf("%02d", i)
		testutil.WriteFile(t, arch, id+"-a.md", fmt.Sprintf("---\nid: %q\nstatus: cancelled\ntype: research\n---\n\n# %s — Old %s\n\n## Problem\n\nwidget broke.\n", id, id, id))
	}

	out, err := runIn(t, repo, "tickets", "follow-up", "search", "widget")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 12 {
		t.Fatalf("got %d lines, want open + 10 archived + more line:\n%s", len(lines), out)
	}
	if !strings.Contains(lines[0], "follow-ups/01") {
		t.Errorf("first line = %q, want the open hit", lines[0])
	}
	if !strings.Contains(lines[1], "follow-ups-archived/12") || !strings.Contains(lines[10], "follow-ups-archived/03") {
		t.Errorf("archived hits not newest first, capped at 10:\n%s", out)
	}
	if last := lines[11]; !strings.Contains(last, "2 more") || !strings.Contains(last, "--all") {
		t.Errorf("last line = %q, want it to count 2 left out and name --all", last)
	}

	out, err = runIn(t, repo, "tickets", "follow-up", "search", "--all", "widget")
	if err != nil {
		t.Fatal(err)
	}
	lines = strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 13 || strings.Contains(out, "more archived") {
		t.Errorf("--all printed %d lines, want open + 12 archived and no more line:\n%s", len(lines), out)
	}
}

func TestExecute_TicketsFollowUpSearch_CountsRepeatedQueryWords(t *testing.T) {
	repo, _ := followUpSearchProject(t,
		[3]string{"05", "A", "gadget"},
		[3]string{"06", "B", "widget"})

	out, err := runIn(t, repo, "tickets", "follow-up", "search", "widget", "gadget", "Gadget")
	if err != nil {
		t.Fatal(err)
	}
	want := "mine:follow-ups/05  draft  A\nmine:follow-ups/06  draft  B\n"
	if out != want {
		t.Errorf("search = %q, want %q", out, want)
	}
}

// archivedFollowUps writes one cancelled follow-up per (id, title, problem).
func archivedFollowUps(t *testing.T, project string, drafts ...[3]string) {
	t.Helper()
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, tickets.ArchivedFollowUpsEpic))
	arch := filepath.Join(project, tickets.ArchivedFollowUpsEpic, "issues")
	if err := os.MkdirAll(arch, 0755); err != nil {
		t.Fatal(err)
	}
	for _, d := range drafts {
		testutil.WriteFile(t, arch, d[0]+"-a.md", fmt.Sprintf("---\nid: %q\nstatus: cancelled\ntype: research\n---\n\n# %s — %s\n\n## Problem\n\n%s\n\n## Resolution\n\n- reason: obsolete\n", d[0], d[0], d[1], d[2]))
	}
}

func TestExecute_TicketsFollowUpSearch_RanksRareWordsFirst(t *testing.T) {
	repo, project := followUpSearchProject(t)
	drafts := [][3]string{{"01", "Rare", "the zeppelin mooring snaps"}}
	for i := 2; i <= 13; i++ {
		drafts = append(drafts, [3]string{fmt.Sprintf("%02d", i), "Common", "the test is slow"})
	}
	archivedFollowUps(t, project, drafts...)

	out, err := runIn(t, repo, "tickets", "follow-up", "search", "the", "test", "is", "slow", "zeppelin", "mooring")
	if err != nil {
		t.Fatal(err)
	}
	if first, _, _ := strings.Cut(out, "\n"); first != "mine:follow-ups-archived/01  cancelled  Rare  (obsolete)" {
		t.Errorf("first = %q, want the old rare-word ticket:\n%s", first, out)
	}
}

func TestExecute_TicketsFollowUpSearch_WritesCandidates(t *testing.T) {
	var drafts [][3]string
	for i := 1; i <= 12; i++ {
		drafts = append(drafts, [3]string{fmt.Sprintf("%02d", i), "W", "\nwidget broke.\nsecond line."})
	}
	repo, project := followUpSearchProject(t, drafts...)
	archivedFollowUps(t, project, [3]string{"01", "Gadget", "gadget leaks."})
	dir := t.TempDir()
	queries, outFile := filepath.Join(dir, "q.txt"), filepath.Join(dir, "out.md")
	testutil.WriteFile(t, dir, "q.txt", "\n=== b\nThe gadget\nand the widget\n=== a\ngadget\n=== none\nzzz\n")

	stdout, err := runIn(t, repo, "tickets", "follow-up", "search", "--queries-file", queries, "--out", outFile)
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "wrote "+outFile+"\n" {
		t.Errorf("stdout = %q", stdout)
	}
	got, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	gadget := "mine:follow-ups-archived/01  cancelled  Gadget  (obsolete)\nProblem: gadget leaks.\n"
	want := "### b\n" + gadget
	for i := 12; i >= 4; i-- {
		want += fmt.Sprintf("mine:follow-ups/%02d  draft  W\nProblem: widget broke.\n", i)
	}
	want += "### a\n" + gadget + "### none\nno matches\n"
	if string(got) != want {
		t.Errorf("candidates = %q, want %q", got, want)
	}
}

func TestExecute_TicketsFollowUpSearch_CandidatesKeepGoTestOutputInOneQuery(t *testing.T) {
	repo, _ := followUpSearchProject(t, [3]string{"01", "Gizmo", "gizmo breaks."})
	dir := t.TempDir()
	outFile := filepath.Join(dir, "out.md")
	testutil.WriteFile(t, dir, "q.txt", "=== a\nfailed:\n=== RUN   TestX\n=== RUN   TestY\ngizmo\n")

	if _, err := runIn(t, repo, "tickets", "follow-up", "search", "--queries-file", filepath.Join(dir, "q.txt"), "--out", outFile); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if want := "### a\nmine:follow-ups/01  draft  Gizmo\nProblem: gizmo breaks.\n"; string(got) != want {
		t.Errorf("candidates = %q, want %q", got, want)
	}
}

func TestExecute_TicketsFollowUpSearch_CandidatesKeepTestNameInsideALongerWord(t *testing.T) {
	repo, project := followUpSearchProject(t, [3]string{"01", "Open", "gizmo breaks."})
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, testHealthEpic))
	testutil.WriteFile(t, filepath.Join(project, testHealthEpic, "issues"), "01-h.md",
		"---\nid: \"01\"\nstatus: open\ntype: implement\n---\n\n# Flaky\n\n## Problem\n\nhangs.\n\n## Evidence\n\nTestFooBar fails.\n")
	dir := t.TempDir()
	outFile := filepath.Join(dir, "out.md")
	testutil.WriteFile(t, dir, "q.txt", "=== a\nTestFoo\n=== b\nTestFoo gizmo\n")

	if _, err := runIn(t, repo, "tickets", "follow-up", "search", "--queries-file", filepath.Join(dir, "q.txt"), "--out", outFile); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	want := "### a\nmine:test-health/01  open  Flaky\nProblem: hangs.\n" +
		"### b\nmine:test-health/01  open  Flaky\nProblem: hangs.\nmine:follow-ups/01  draft  Open\nProblem: gizmo breaks.\n"
	if string(got) != want {
		t.Errorf("candidates = %q, want %q", got, want)
	}
}

func TestExecute_TicketsFollowUpSearch_RefusesBadCandidateCalls(t *testing.T) {
	repo, _ := followUpSearchProject(t, [3]string{"05", "A", "widget"})
	dir := t.TempDir()
	good, out := filepath.Join(dir, "good"), filepath.Join(dir, "out")
	testutil.WriteFile(t, dir, "good", "=== a\nwidget\n")
	testutil.WriteFile(t, dir, "empty", "\n")
	testutil.WriteFile(t, dir, "preamble", "hello\n=== a\nwidget\n")
	testutil.WriteFile(t, dir, "blank", "=== a\n  \n=== b\nwidget\n")

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--queries-file", filepath.Join(dir, "empty"), "--out", out}, "no query"},
		{[]string{"--queries-file", filepath.Join(dir, "preamble"), "--out", out}, "text before the first"},
		{[]string{"--queries-file", filepath.Join(dir, "blank"), "--out", out}, `query "a" has no text`},
		{[]string{"--queries-file", good}, "needs --out"},
		{[]string{"--out", out, "widget"}, "needs --queries-file"},
		{[]string{"--queries-file", good, "--out", out, "widget"}, "takes no words"},
		{[]string{"--queries-file", good, "--out", out, "--query", "widget"}, "takes no words"},
		{[]string{"--queries-file", good, "--out", out, "--all"}, "takes no words"},
	} {
		_, err := runIn(t, repo, append([]string{"tickets", "follow-up", "search"}, c.args...)...)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("search %q err = %v, want %q", c.args, err, c.want)
		}
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("a refused call wrote %s (stat err %v)", out, err)
	}
}

func TestExecute_TicketsFollowUpSearch_CapsOpenHitsPerQuery(t *testing.T) {
	var drafts [][3]string
	for i := 1; i <= 23; i++ {
		// 12 is the shortest, so it ranks first for both words.
		problem := "widget filler filler"
		if i > 12 {
			problem = "gadget filler filler"
		}
		if i == 12 {
			problem = "widget gadget"
		}
		drafts = append(drafts, [3]string{fmt.Sprintf("%02d", i), "T", problem})
	}
	repo, _ := followUpSearchProject(t, drafts...)
	ids := func(out string) (ids []string) {
		for line := range strings.Lines(out) {
			if rest, ok := strings.CutPrefix(line, "mine:follow-ups/"); ok {
				id, _, _ := strings.Cut(rest, " ")
				ids = append(ids, id)
			}
		}
		return ids
	}

	out, err := runIn(t, repo, "tickets", "follow-up", "search", "--query", "widget", "--query", "gadget")
	if err != nil {
		t.Fatal(err)
	}
	// 12 is printed for the first query, so it takes no slot of the second.
	want := strings.Fields("12 11 10 09 08 07 06 05 04 03 23 22 21 20 19 18 17 16 15 14")
	if got := ids(out); !slices.Equal(got, want) {
		t.Errorf("open ids = %v, want %v", got, want)
	}
	if !strings.HasSuffix(out, "\n3 more open hits not shown; --all prints them\n") {
		t.Errorf("want a last line counting 01, 02 and 13:\n%s", out)
	}

	out, err = runIn(t, repo, "tickets", "follow-up", "search", "--all", "--query", "widget", "--query", "gadget")
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(out); len(got) != 23 || strings.Contains(out, "more open") {
		t.Errorf("--all printed %d open hits, want 23 and no count line:\n%s", len(got), out)
	}
}

func TestExecute_TicketsFollowUpSearch_NamesPromotedTargets(t *testing.T) {
	repo, project := followUpSearchProject(t)
	fu := filepath.Join(project, tickets.FollowUpsEpic, "issues")
	ticket := func(epic, name, id, status, extra string) {
		testutil.EnsureEpicTicketMD(t, filepath.Join(project, epic))
		testutil.WriteFile(t, filepath.Join(project, epic, "issues"), name, fmt.Sprintf("---\nid: %q\nstatus: %s\ntype: implement\n%s---\n\n# T\n", id, status, extra))
	}
	ticket("work", "01-a.md", "01", "open", "")
	ticket("work", "02-b.md", "02", "done", "")
	ticket("newer", "03-c.md", "03", "claimed", "original_address:\n  - mine:older/07\n")
	for i, c := range []struct{ word, note string }{
		{"alpha", "promoted to mine:work/01"},
		{"bravo", "promoted to mine:work/01, mine:work/02"},
		{"charlie", "promoted to mine:older/07"},
		{"delta", "promoted to mine:work/99"},
		{"echo", "fixed elsewhere"},
	} {
		id := fmt.Sprintf("%02d", i+1)
		testutil.WriteFile(t, fu, id+"-f.md", fmt.Sprintf("---\nid: %q\nstatus: open\ntype: research\n---\n\n# F\n\n## Problem\n\n%s\n", id, c.word))
		if _, err := runIn(t, repo, "tickets", "close", "follow-ups/"+id, "--reason", "promoted", "--note", c.note); err != nil {
			t.Fatal(err)
		}
	}

	out, err := runIn(t, repo, "tickets", "follow-up", "search", "alpha", "bravo", "charlie", "delta", "echo")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"  (promoted to mine:work/01 (open))\n",
		"  (promoted to mine:work/01 (open), mine:work/02 (done))\n",
		"  (promoted to mine:newer/03 (claimed))\n",
		"  (promoted to mine:work/99 (not found))\n",
		"  (promoted)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("search output lacks %q:\n%s", want, out)
		}
	}
}

func TestExecute_TicketsFollowUpSearch_ReadsTestHealth(t *testing.T) {
	repo, project := followUpSearchProject(t, [3]string{"01", "Open", "gizmo breaks."})
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, testHealthEpic))
	issues := filepath.Join(project, testHealthEpic, "issues")
	health := func(id, status, title, problem, evidence, extra string) {
		testutil.WriteFile(t, issues, id+"-h.md", fmt.Sprintf("---\nid: %q\nstatus: %s\ntype: implement\n---\n\n# %s\n\n## Problem\n\n%s\n\n## Evidence\n\n%s\n%s", id, status, title, problem, evidence, extra))
	}
	health("01", "open", "Flaky widget", "widget hangs.", "TestSnapshot_HandEdit fails; also the sprocket.", "")
	health("02", "done", "Old gizmo", "gizmo fixed.", "nothing", "")
	health("03", "cancelled", "Dropped", "gone", "nothing", "\n## Resolution\n\n- reason: obsolete\n")

	run := func(args ...string) string {
		t.Helper()
		out, err := runIn(t, repo, append([]string{"tickets", "follow-up", "search"}, args...)...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	if out := run("widget"); out != "mine:test-health/01  open  Flaky widget\n" {
		t.Errorf("title hit = %q", out)
	}
	// A test name also matches inside a longer word; an ordinary word does not.
	if out := run("TestSnapshot_Hand"); out != "mine:test-health/01  open  Flaky widget\n" {
		t.Errorf("test name hit = %q", out)
	}
	if out := run("sprocket"); out != "mine:test-health/01  open  Flaky widget\n" {
		t.Errorf("evidence word = %q", out)
	}
	if out := run("sprock"); out != "no matches\n" {
		t.Errorf("part of a word = %q, want no matches", out)
	}
	// Same id in both epics prints twice, follow-up first; every status shows, with its reason.
	want := "mine:follow-ups/01  draft  Open\nmine:test-health/02  done  Old gizmo\n"
	if out := run("gizmo"); out != want {
		t.Errorf("gizmo = %q, want %q", out, want)
	}
	if out := run("gone"); out != "mine:test-health/03  cancelled  Dropped  (obsolete)\n" {
		t.Errorf("cancelled = %q", out)
	}
	if out := run("--query", "widget", "--query", "absent"); out != "mine:test-health/01  open  Flaky widget\nno matches: absent\n" {
		t.Errorf("queries = %q", out)
	}

	// Cap: 12 newer tickets match "bolt"; the test-name hit still ranks first.
	for i := 10; i < 22; i++ {
		health(fmt.Sprint(i), "open", "Bolt", "bolt", "x", "")
	}
	health("05", "open", "Named", "x", "TestOldName_Deep here", "")
	out := run("bolt", "TestOldName_De")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 11 || !strings.HasPrefix(lines[0], "mine:test-health/05 ") || lines[10] != "3 more test-health hits not shown; --all prints them" {
		t.Errorf("capped = %q", out)
	}
	if out := run("--all", "bolt", "TestOldName_Deep"); strings.Count(out, "\n") != 13 || strings.Contains(out, "more test-health") {
		t.Errorf("--all = %q", out)
	}
}

func TestExecute_TicketsFollowUpSearch_SplitsArgumentsOnWhitespace(t *testing.T) {
	repo, _ := followUpSearchProject(t, [3]string{"05", "Alpha", "The verify step is slow."}, [3]string{"06", "Beta", "Each ticket leaks."})
	want := "mine:follow-ups/06  draft  Beta\nmine:follow-ups/05  draft  Alpha\n"

	for _, args := range [][]string{{"verify ticket"}, {"verify", "ticket"}, {"  ", "verify  ticket"}} {
		out, err := runIn(t, repo, append([]string{"tickets", "follow-up", "search"}, args...)...)
		if err != nil {
			t.Fatal(err)
		}
		if out != want {
			t.Errorf("search %q = %q, want %q", args, out, want)
		}
	}

	if _, err := runIn(t, repo, "tickets", "follow-up", "search", " ", ""); err == nil || !strings.Contains(err.Error(), "needs at least one word") {
		t.Errorf("blank-only query err = %v, want needs at least one word", err)
	}
}

func healthTicket(doc int, status, title string) searchTicket {
	return searchTicket{Ticket: tickets.Ticket{Status: status, Title: title}, epic: testHealthEpic, doc: doc}
}

func docs(ts []searchTicket) []int {
	var out []int
	for _, t := range ts {
		out = append(out, t.doc)
	}
	return out
}

func TestRankHealth(t *testing.T) {
	group := []searchTicket{
		healthTicket(0, "done", "plain"),
		healthTicket(1, "open", "plain"),
		healthTicket(2, "cancelled", "plain"),
		healthTicket(3, "open", "plain"),
		healthTicket(4, "done", "mentions TestFlaky here"),
		healthTicket(5, "open", "no match"),
	}
	scores := []float64{1, 1, 1, 1, 0.5, 0}
	got := docs(rankHealth(group, scores, "TestFlaky"))
	// Name match first despite the lower score, then unfinished before done and
	// cancelled, ties in input order.
	want := []int{4, 1, 3, 0, 2}
	if !slices.Equal(got, want) {
		t.Errorf("rankHealth = %v, want %v", got, want)
	}
	got = docs(rankHealth(group, []float64{1, 2, 1, 1, 1, 0}, "words"))
	want = []int{1, 3, 0, 2, 4}
	if !slices.Equal(got, want) {
		t.Errorf("score over finished state: rankHealth = %v, want %v", got, want)
	}
}

func TestCapPerQuery(t *testing.T) {
	var all []searchTicket
	for i := range maxHits + 3 {
		all = append(all, searchTicket{doc: i})
	}
	picked, left := capPerQuery([][]searchTicket{all}, false)
	if len(picked) != maxHits || left != 3 {
		t.Errorf("capped: picked %d, left %d, want %d and 3", len(picked), left, maxHits)
	}
	picked, left = capPerQuery([][]searchTicket{all}, true)
	if len(picked) != len(all) || left != 0 {
		t.Errorf("--all: picked %d, left %d, want %d and 0", len(picked), left, len(all))
	}
	// The second query repeats the first, so the ten printed use none of its
	// slots and it prints the three the first left out.
	picked, left = capPerQuery([][]searchTicket{all, all}, false)
	if len(picked) != len(all) || left != 0 {
		t.Errorf("two queries: picked %d, left %d, want %d and 0", len(picked), left, len(all))
	}
	if got := docs(picked); !slices.IsSorted(got) {
		t.Errorf("picked = %v, want each ticket once, in order", got)
	}
}
