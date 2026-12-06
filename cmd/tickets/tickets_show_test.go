package tickets

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

func TestExecute_TicketsList_IsHiddenAliasOfShow(t *testing.T) {
	repo, _ := cmdtest.SetupShowProject(t)

	for _, addr := range []string{"mine:epic", "mine:epic/06"} {
		want, err := runIn(t, repo, "tickets", "show", addr)
		if err != nil {
			t.Fatalf("show %s: %v", addr, err)
		}
		got, err := runIn(t, repo, "tickets", "list", addr)
		if err != nil {
			t.Fatalf("list %s: %v", addr, err)
		}
		if got != want {
			t.Errorf("list %s printed %q, want show output %q", addr, got, want)
		}
	}

	var help bytes.Buffer
	tk := New(testDeps(t, nil, nil, nil))
	tk.SetOut(&help)
	if err := tk.Help(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(help.String(), "list") {
		t.Errorf("tickets help lists list:\n%s", help.String())
	}
}

func TestExecute_TicketsShow_BriefListsTicketsOnly(t *testing.T) {
	repo, _ := cmdtest.SetupShowProject(t)

	full, err := runIn(t, repo, "tickets", "show", "mine:epic")
	if err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"show", "list"} {
		out, err := runIn(t, repo, "tickets", cmd, "mine:epic", "--brief")
		if err != nil {
			t.Fatalf("%s --brief: %v", cmd, err)
		}
		if strings.Contains(out, "tickets:") || strings.Contains(out, "path:") {
			t.Errorf("%s --brief printed the epic body:\n%s", cmd, out)
		}
		lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		if got, want := len(lines), strings.Count(full[strings.Index(full, "tickets:\n"):], "\n")-1; got != want {
			t.Errorf("%s --brief printed %d lines, want %d:\n%s", cmd, got, want, out)
		}
		if !strings.Contains(out, "mine:epic/06  open  implement  Hello\n") {
			t.Errorf("%s --brief output = %q", cmd, out)
		}
		for _, l := range lines {
			if !strings.HasPrefix(l, "mine:epic/") {
				t.Errorf("non-ticket line %q", l)
			}
		}
	}

	for _, args := range [][]string{
		{"tickets", "show", "mine:epic", "--brief", "--json"},
		{"tickets", "show", "mine:epic", "--brief", "--section", "x"},
		{"tickets", "show", "mine:epic/06", "--brief"},
	} {
		if _, err := runIn(t, repo, args...); err == nil {
			t.Errorf("%v: want an error", args)
		}
	}
}

func TestExecute_TicketsShow_NextIDPrintsHighestIDAndOpenCount(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	issues := filepath.Join(project, "counted", "issues")
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, "counted"))
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	for id, status := range map[string]string{"02": "open", "99": "done", "100": "draft", "100a": "cancelled", "03": "claimed"} {
		testutil.WriteFile(t, issues, id+"-x.md", "---\nid: \""+id+"\"\nstatus: "+status+"\ntype: implement\n---\n\n# "+id+" — T\n")
	}

	for _, cmd := range []string{"show", "list"} {
		out, err := runIn(t, repo, "tickets", cmd, "mine:counted", "--next-id")
		if err != nil {
			t.Fatalf("%s --next-id: %v", cmd, err)
		}
		if want := "highest id: 100a, open: 3\n"; out != want {
			t.Errorf("%s --next-id = %q, want %q", cmd, out, want)
		}
	}

	for _, args := range [][]string{
		{"mine:counted/02", "--next-id"},
		{"mine:no-such-epic", "--next-id"},
		{"mine:counted", "--next-id", "--json"},
		{"mine:counted", "--next-id", "--brief"},
		{"mine:counted", "--next-id", "--section", "x"},
	} {
		if _, err := runIn(t, repo, append([]string{"tickets", "show"}, args...)...); err == nil || strings.Contains(err.Error(), "unknown flag") {
			t.Errorf("%v: err = %v, want a refusal", args, err)
		}
	}
}

func TestExecute_TicketsShow_EndsWithWhatBlockersLeft(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	issues := filepath.Join(project, "epic", "issues")
	testutil.WriteFile(t, issues, "07-left.md", "---\nid: \"07\"\nstatus: done\ntype: implement\n---\n\n# 07 — Left\n\n"+
		"## What to build\n\nplan\n\n## Spec deviations\n\n- used focus()\n\n## Iteration summaries\n\n- Did: it\n")
	testutil.WriteFile(t, issues, "08-bare.md", "---\nid: \"08\"\nstatus: open\ntype: implement\n---\n\n# 08 — Bare\n\nbare body\n")
	entry := func(session, label, did string) string {
		return "### " + session + " — 2026-01-02T03:04:05Z — " + label +
			"\n\n- Did: " + did + "\n- Went wrong: none recorded\n- Decisions: none\n- Left: none"
	}
	emptyGx := entry("s1", "gx", "launched the agent and settled the run")
	actingGx := entry("s2", "gx", "1 relaunch")
	agent := entry("s3", "agent", "built it")
	testutil.WriteFile(t, issues, "10-quiet.md", "---\nid: \"10\"\nstatus: done\ntype: implement\n---\n\n# 10 — Quiet\n\n"+
		"## Iteration summaries\n\n"+emptyGx+"\n\n"+emptyGx+"\n")
	testutil.WriteFile(t, issues, "11-mixed.md", "---\nid: \"11\"\nstatus: done\ntype: implement\n---\n\n# 11 — Mixed\n\n"+
		"## Iteration summaries\n\n"+emptyGx+"\n\n"+actingGx+"\n\n"+agent+"\n")
	testutil.WriteFile(t, issues, "09-next.md",
		"---\nid: \"09\"\nstatus: open\ntype: implement\nblocked_by: [\"08\", \"99\", \"10\", \"11\", \"07\"]\n---\n\n# 09 — Next\n\n## Notes\n\nbody\n")

	out, err := runIn(t, repo, "tickets", "show", "mine:epic/09")
	if err != nil {
		t.Fatal(err)
	}
	_, block, found := strings.Cut(out, "body\n\nBlockers\n")
	lines := strings.SplitN(block, "\n", 3)
	if !found || len(lines) != 3 {
		t.Fatalf("show printed no blockers block:\n%s", out)
	}
	if lines[0] != "mine:epic/08  Bare  open" || !strings.HasPrefix(lines[1], "99: cannot resolve: ") {
		t.Errorf("first blocker lines = %q", lines[:2])
	}
	want := "mine:epic/10  Quiet  done\n" +
		"mine:epic/11  Mixed  done\n## mine:epic/11: Iteration summaries\n\n" + actingGx + "\n\n" + agent + "\n\n" +
		"mine:epic/07  Left  done\n## mine:epic/07: Spec deviations\n\n- used focus()\n\n## mine:epic/07: Iteration summaries\n\n- Did: it\n\n"
	if lines[2] != want {
		t.Errorf("done blocker printed %q, want %q", lines[2], want)
	}

	for _, flag := range [][]string{{"--section", "Notes"}, {"--json"}} {
		out, err := runIn(t, repo, append([]string{"tickets", "show", "mine:epic/09"}, flag...)...)
		if err != nil {
			t.Fatalf("%v: %v", flag, err)
		}
		if strings.Contains(out, "\nBlockers\n") || strings.Contains(out, "used focus") {
			t.Errorf("%v printed the blockers block:\n%s", flag, out)
		}
	}

	out, err = runIn(t, repo, "tickets", "show", "mine:epic/08")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out, "\n\n# 08 — Bare\n\nbare body\n") {
		t.Errorf("unblocked ticket output changed: %q", out)
	}
}

func TestExecute_TicketsShow_ShortBlockersBlockHintsAtSections(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	issues := filepath.Join(project, "epic", "issues")
	write := func(id, kind, extra, body string) {
		testutil.WriteFile(t, issues, id+"-t.md", "---\nid: \""+id+"\"\nstatus: done\ntype: "+kind+"\n"+extra+
			"---\n\n# "+id+" — T"+id+"\n\n"+body)
	}
	write("07", "implement", "", "## Spec deviations\n\n- used focus()\n\n## Iteration summaries\n\n- Did: seven\n")
	write("21a", "implement", "", "## Spec deviations\n\n- lettered\n\n## Iteration summaries\n\n- Did: lettered work\n")
	write("30", "implement", "blocked_by: [\"07\", \"21a\", \"99\", \"07\", \"07\", \"07\"]\n", "body\n")
	write("31", "verify", "blocked_by: [\"07\"]\n", "body\n")
	write("32", "code-review", "blocked_by: [\"07\"]\n", "body\n")
	write("33", "verify", "blocked_by: [\"99\"]\n", "body\n")

	show := func(args ...string) string {
		t.Helper()
		out, err := runIn(t, repo, append([]string{"tickets", "show"}, args...)...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return out
	}
	for id, ids := range map[string]string{"30": "07,21a,07,07,07", "31": "07", "32": "07"} {
		out := show("mine:epic/" + id)
		_, block, found := strings.Cut(out, "\nBlockers\nmine:epic/07  T07  done\n")
		if !found || strings.Contains(out, "used focus") || strings.Contains(out, "- Did:") {
			t.Fatalf("%s did not print the short block:\n%s", id, out)
		}
		if id == "30" {
			if !strings.HasPrefix(block, "mine:epic/21a  T21a  done\n99: cannot resolve: ") {
				t.Errorf("%s blocker lines:\n%s", id, block)
			}
			ids = "07,21a"
		}
		for _, heading := range []string{"Spec deviations", "Iteration summaries"} {
			hint := "gx tickets show mine:epic --section \"" + heading + "\" --tickets " + ids + "\n"
			if strings.Count(block, hint) != 1 {
				t.Errorf("%s lacks one %q:\n%s", id, hint, block)
			}
		}
	}
	for heading, wants := range map[string][]string{
		"Spec deviations":     {"- used focus()", "- lettered"},
		"Iteration summaries": {"- Did: seven", "- Did: lettered work"},
	} {
		out := show("mine:epic", "--section", heading, "--tickets", "07,21a")
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("hinted %q command lacks %q:\n%s", heading, want, out)
			}
		}
	}
	if out := show("mine:epic/33"); !strings.Contains(out, "99: cannot resolve: ") || strings.Contains(out, "--section") {
		t.Errorf("no blocker resolved, want its line and no hint:\n%s", out)
	}
}

func TestExecute_TicketsShow_PrintsAgentWhenSet(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	testutil.WriteFile(t, filepath.Join(project, "epic", "issues"), "07-pinned.md",
		"---\nid: \"07\"\nstatus: open\ntype: implement\nagent: codex\n---\n\n# 07 — Pinned\n\nbody\n")

	out, err := runIn(t, repo, "tickets", "show", "mine:epic/07")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "\nagent: codex\n") {
		t.Errorf("text output has no agent line:\n%s", out)
	}
	out, err = runIn(t, repo, "tickets", "show", "mine:epic/07", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if m := cmdtest.DecodeJSON(t, []byte(out)); m["agent"] != "codex" {
		t.Errorf("json agent = %v, want codex", m["agent"])
	}

	out, err = runIn(t, repo, "tickets", "show", "mine:epic/06")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "agent:") {
		t.Errorf("ticket without agent printed an agent line:\n%s", out)
	}
}

func TestExecute_TicketsShow_PrintsExpectedContextWindowWhenSet(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	testutil.WriteFile(t, filepath.Join(project, "epic", "issues"), "08-budget.md",
		"---\nid: \"08\"\nstatus: open\ntype: implement\nexpected_context_window: 40000\n---\n\n# 08 — Budget\n\nbody\n")

	out, err := runIn(t, repo, "tickets", "show", "mine:epic/08")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "\ntype: implement\nexpected_context_window: 40000\n") {
		t.Errorf("text output has no budget line after type:\n%s", out)
	}
	out, err = runIn(t, repo, "tickets", "show", "mine:epic/08", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if m := cmdtest.DecodeJSON(t, []byte(out)); m["expected_context_window"] != float64(40000) {
		t.Errorf("json expected_context_window = %v, want 40000", m["expected_context_window"])
	}

	out, err = runIn(t, repo, "tickets", "show", "mine:epic/06")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "expected_context_window") {
		t.Errorf("ticket without budget printed a budget line:\n%s", out)
	}
	out, err = runIn(t, repo, "tickets", "show", "mine:epic/06", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if m := cmdtest.DecodeJSON(t, []byte(out)); m["expected_context_window"] != nil {
		t.Errorf("ticket without budget has json key: %v", m["expected_context_window"])
	}
}

func TestExecute_TicketsShow_FullAndShortAddressesPrintCanonical(t *testing.T) {
	repo, _ := cmdtest.SetupShowProject(t)

	if out, err := exec.Command("git", "-C", repo, "checkout", "-q", "-b", "ralph-loop/epic-item-07").CombinedOutput(); err != nil {
		t.Fatalf("checkout: %v\n%s", err, out)
	}

	for _, tc := range []struct{ cwd, addr string }{
		{repo, "mine:epic/06"},
		{repo, "epic/06"},
		{repo, "06"},
	} {
		out, err := runIn(t, tc.cwd, "tickets", "show", tc.addr)
		if err != nil {
			t.Fatalf("show %s: %v", tc.addr, err)
		}
		if !strings.HasPrefix(out, "mine:epic/06  Hello\n") || !strings.Contains(out, "body text") {
			t.Errorf("show %s printed %q", tc.addr, out)
		}
	}

	out, err := runIn(t, repo, "tickets", "show", "epic/06", "--json")
	if err != nil {
		t.Fatalf("show --json: %v", err)
	}
	var got ticketShowJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("bad json %q: %v", out, err)
	}
	if got.Address != "mine:epic/06" || got.Status != "open" || got.Type != "implement" {
		t.Errorf("json = %+v", got)
	}
	if m := cmdtest.DecodeJSON(t, []byte(out)); m["via"] != "direct" || m["actor"] == nil {
		t.Errorf("via/actor = %v/%v, want direct/<actor>", m["via"], m["actor"])
	}
}

func TestExecute_TicketsShow_UnpaddedSubIDResolvesPaddedTicket(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	testutil.WriteFile(t, filepath.Join(project, "epic", "issues"), "06a-sub.md",
		strings.Replace(showTicketFixture, `id: "06"`, `id: "06a"`, 1))

	out, err := runIn(t, repo, "tickets", "show", "epic/6a")
	if err != nil {
		t.Fatalf("show epic/6a: %v", err)
	}
	if !strings.HasPrefix(out, "mine:epic/06a  ") {
		t.Errorf("show epic/6a printed %q", out)
	}
}

func TestExecute_TicketsShow_FollowsArchivedOneOff(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	archived := filepath.Join(project, tickets.ArchivedOneOffsEpic)
	if err := os.MkdirAll(filepath.Join(archived, "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.EnsureEpicTicketMD(t, archived)
	testutil.WriteFile(t, filepath.Join(archived, "issues"), "01-one-off.md",
		"---\nid: \"01\"\nstatus: done\ntype: prompt\n---\n\n# 01 — Moved\n\n## Resolution\n\n- original: mine:one-offs/07\n")

	out, err := runIn(t, repo, "tickets", "show", "mine:one-offs/07")
	if err != nil {
		t.Fatalf("show old address: %v", err)
	}
	if !strings.HasPrefix(out, "mine:one-offs-archived/01  ") {
		t.Errorf("printed %q, want the archived address", out)
	}
}

func TestExecute_TicketsShow_FollowsAgedOutOneOff(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	path := tickets.AgedOutPath(project, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), tickets.ArchivedOneOffsEpic, "01-one-off.md")
	testutil.WriteFile(t, filepath.Dir(path), filepath.Base(path),
		"---\nid: \"01\"\nstatus: done\ntype: prompt\noriginal_address: mine:one-offs/07\n---\n\n# 01 — Aged\n\n## Result\n\nall good\n")

	for _, addr := range []string{"mine:one-offs-archived/01", "mine:one-offs/07"} {
		out, err := runIn(t, repo, "tickets", "show", addr)
		if err != nil {
			t.Fatalf("show %s: %v", addr, err)
		}
		if !strings.HasPrefix(out, "mine:one-offs-archived/01  ") || !strings.Contains(out, "all good") {
			t.Errorf("show %s printed %q, want the current address and the Result", addr, out)
		}
	}
}

func TestExecute_TicketsShow_OldAddressesAreReadOnly(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	write := func(dir, name, content string) string {
		testutil.WriteFile(t, dir, name, content)
		return filepath.Join(dir, name)
	}
	closed := filepath.Join(project, tickets.ArchivedFollowUpsEpic)
	old := filepath.Join(tickets.ArchiveDir(project), "old-2026-01-01")
	for _, dir := range []string{closed, old} {
		if err := os.MkdirAll(filepath.Join(dir, "issues"), 0o755); err != nil {
			t.Fatal(err)
		}
		testutil.EnsureEpicTicketMD(t, dir)
	}
	closedPath := write(filepath.Join(closed, "issues"), "01-closed.md",
		"---\nid: \"01\"\nstatus: done\ntype: implement\noriginal_address: mine:follow-ups/943\n---\n\n# 01 — Closed\n\n## Result\n\nclosed body\n")
	oldPath := write(filepath.Join(old, "issues"), "02-old.md",
		"---\nid: \"02\"\nstatus: done\ntype: implement\noriginal_address: mine:follow-ups/07\n---\n\n# 02 — Old\n\n## Result\n\nold body\n")
	write(filepath.Join(project, "epic", "issues"), "08-live.md",
		"---\nid: \"08\"\nstatus: done\ntype: implement\noriginal_address: mine:follow-ups/07\n---\n\n# 08 — Live\n")

	for _, c := range []struct {
		args       []string
		wantPrefix string
		want       string
	}{
		{[]string{"mine:follow-ups/943"}, "mine:follow-ups-archived/01  ", "closed body"},
		{[]string{"mine:old-2026-01-01/02"}, "mine:old-2026-01-01/02  ", "old body"},
		{[]string{"mine:old-2026-01-01"}, "mine:old-2026-01-01\n", "02  done"},
		{[]string{"mine:old-2026-01-01", "--section", "Result"}, "mine:old-2026-01-01/02  ", "old body"},
		{[]string{"mine:old-2026-01-01", "--next-id"}, "highest id: 02", "open: 0"},
		{[]string{"mine:follow-ups/07"}, "mine:epic/08  ", "mine:old-2026-01-01/02 (in .archive)"},
	} {
		out, err := runIn(t, repo, append([]string{"tickets", "show"}, c.args...)...)
		if err != nil || !strings.HasPrefix(out, c.wantPrefix) || !strings.Contains(out, c.want) {
			t.Errorf("show %v = %q, %v; want prefix %q and %q", c.args, out, err, c.wantPrefix, c.want)
		}
	}

	read := func(path string) string {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	before := read(closedPath) + read(oldPath)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"set", "mine:follow-ups/943", "--status", "open"}, "mine:follow-ups-archived/01"},
		{[]string{"section", "mine:follow-ups/943", "Result", "new"}, "mine:follow-ups-archived/01"},
		{[]string{"close", "mine:follow-ups/943", "--reason", "fixed"}, "mine:follow-ups-archived/01"},
		{[]string{"section", "mine:old-2026-01-01/02", "Result", "new"}, "mine:old-2026-01-01/02"},
		{[]string{"section", "mine:old-2026-01-01", "Result", "new"}, "old-2026-01-01"},
		{[]string{"add", "mine:old-2026-01-01", "--slug", "new"}, "old-2026-01-01"},
		{[]string{"add", "mine:follow-ups/943", "--slug", "new"}, "mine:follow-ups-archived/01"},
		{[]string{"move", "mine:follow-ups/943", "epic"}, "mine:follow-ups-archived/01"},
	} {
		_, err := runIn(t, repo, append([]string{"tickets"}, c.args...)...)
		var ae *tickets.AddressError
		if !errors.As(err, &ae) || ae.Code != tickets.CodeOldAddress || !strings.Contains(ae.Msg, c.want) {
			t.Errorf("%v: err = %v, want %s naming %s", c.args, err, tickets.CodeOldAddress, c.want)
		}
	}
	if after := read(closedPath) + read(oldPath); after != before {
		t.Errorf("a refused write changed a file:\n%s", after)
	}
	for _, dir := range []string{filepath.Join(project, "old-2026-01-01"), filepath.Join(project, tickets.FollowUpsEpic)} {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("a refused write created %s: %v", dir, err)
		}
	}
}

func TestExecute_TicketsShow_PrintsBlockedByAsWritten(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	testutil.WriteFile(t, filepath.Join(project, "epic", "issues"), "07-dep.md",
		"---\nid: \"07\"\nstatus: open\ntype: implement\nblocked_by: [06]\n---\n\n# 07 — Dep\n")

	out, err := runIn(t, repo, "tickets", "show", "mine:epic/07")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "blocked_by: 06\n") {
		t.Errorf("show printed %q", out)
	}
}

func TestExecute_TicketsShow_EpicAddressPrintsEntryAndTickets(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	testutil.WriteFile(t, filepath.Join(project, "epic", "issues"), "07-second.md",
		"---\nid: \"07\"\nstatus: done\ntype: implement\n---\n\n# 07 — Second\n")
	entry, err := os.ReadFile(filepath.Join(project, "epic", "ticket.md"))
	if err != nil {
		t.Fatal(err)
	}

	for _, addr := range []string{"mine:epic", "epic"} {
		out, err := runIn(t, repo, "tickets", "show", addr)
		if err != nil {
			t.Fatalf("show %s: %v", addr, err)
		}
		want := "mine:epic\npath: " + filepath.Join(project, "epic", "ticket.md") + "\n" + string(entry) +
			"\ntickets:\n06  open  Hello\n07  done  Second\n"
		if out != want {
			t.Errorf("show %s printed\n%s\nwant\n%s", addr, out, want)
		}
	}
}

func TestExecute_TicketsShow_SectionPrintsOnlyMatchingSections(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	issues := filepath.Join(project, "epic", "issues")
	testutil.WriteFile(t, issues, "07-second.md",
		"---\nid: \"07\"\nstatus: done\ntype: implement\n---\n\n# 07 — Second\n\n## What to build\n\nSecret.\n\n## Spec deviations\n\n- narrowed X\n\n## Empty\n")

	// An empty section still prints something, which is how --exists sees it.
	if out, err := runIn(t, repo, "tickets", "section", "mine:epic/07", "Empty"); err != nil || out != "\n" {
		t.Errorf("empty section printed %q, err %v; want one newline", out, err)
	}

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"show", "epic", "--section", "Spec deviations"}, "mine:epic/07  Second\n- narrowed X\n\n"},
		{[]string{"show", "mine:epic/07", "--section", "Spec deviations"}, "- narrowed X\n"},
		{[]string{"section", "mine:epic/07", "Spec deviations"}, "- narrowed X\n"},
	} {
		out, err := runIn(t, repo, append([]string{"tickets"}, c.args...)...)
		if err != nil {
			t.Fatalf("%v: %v", c.args, err)
		}
		if out != c.want {
			t.Errorf("%v printed\n%q\nwant\n%q", c.args, out, c.want)
		}
	}

	out, err := runIn(t, repo, "tickets", "show", "mine:epic/06", "--section", "Nope")
	if err == nil || !strings.Contains(err.Error(), "no section Nope in mine:epic/06") || out != "" {
		t.Errorf("ticket without the section printed %q, err %v; want a missing-section error", out, err)
	}
	if _, err := runIn(t, repo, "tickets", "show", "mine:epic/07", "--section", "Spec deviations", "--json"); err == nil {
		t.Error("--section with --json should refuse")
	}
}

func TestExecute_TicketsShow_OptionalSectionMissingPrintsNothing(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	testutil.WriteFile(t, filepath.Join(project, "epic", "issues"), "07-second.md",
		"---\nid: \"07\"\nstatus: done\ntype: implement\n---\n\n# 07 — Second\n\n## Iteration summaries\n\n- did X\n")

	out, err := runIn(t, repo, "tickets", "show", "mine:epic/06", "--section", "Iteration summaries")
	if err != nil || out != "" {
		t.Errorf("missing optional section printed %q, err %v; want nothing and no error", out, err)
	}
	out, err = runIn(t, repo, "tickets", "show", "mine:epic/07", "--section", "Iteration summaries")
	if err != nil || out != "- did X\n" {
		t.Errorf("present optional section printed %q, err %v", out, err)
	}
}

func TestExecute_TicketsShow_SectionReadWritesBackUnchanged(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	testutil.WriteFile(t, filepath.Join(project, "epic", "issues"), "07-second.md",
		"---\nid: \"07\"\nstatus: open\ntype: implement\n---\n\n# 07 — Second\n\n## Notes\n\n- one\n\n- two\n\n## Other\n\nx\n")
	read := func() string {
		out, err := runIn(t, repo, "tickets", "section", "mine:epic/07", "Notes")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	first := read()
	d := testDeps(t, &bytes.Buffer{}, &bytes.Buffer{}, func() (string, error) { return repo, nil })
	d.Stdin = strings.NewReader(first)
	if err := execute(t, []string{"tickets", "section", "mine:epic/07", "Notes", "-"}, d); err != nil {
		t.Fatal(err)
	}
	if second := read(); second != first {
		t.Errorf("after writing the read back, section is\n%q\nwant\n%q", second, first)
	}
}

func TestExecute_TicketsShow_SectionNoteForOldAddressGoesToStderr(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	old := filepath.Join(tickets.ArchiveDir(project), "old-2026-01-01")
	if err := os.MkdirAll(filepath.Join(old, "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.EnsureEpicTicketMD(t, old)
	testutil.WriteFile(t, filepath.Join(old, "issues"), "02-old.md",
		"---\nid: \"02\"\nstatus: done\ntype: implement\noriginal_address: mine:follow-ups/07\n---\n\n# 02 — Old\n")
	testutil.WriteFile(t, filepath.Join(project, "epic", "issues"), "08-live.md",
		"---\nid: \"08\"\nstatus: done\ntype: implement\noriginal_address: mine:follow-ups/07\n---\n\n# 08 — Live\n\n## Result\n\nlive body\n")

	for _, args := range [][]string{
		{"tickets", "show", "mine:follow-ups/07", "--section", "Result"},
		{"tickets", "section", "mine:follow-ups/07", "Result"},
	} {
		var stdout, stderr bytes.Buffer
		d := testDeps(t, &stdout, &stderr, func() (string, error) { return repo, nil })
		if err := execute(t, args, d); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if stdout.String() != "live body\n" {
			t.Errorf("%v stdout = %q, want only the section", args, stdout.String())
		}
		if !strings.Contains(stderr.String(), "note: mine:follow-ups/07 also names mine:old-2026-01-01/02") {
			t.Errorf("%v stderr = %q, want the also-names note", args, stderr.String())
		}
	}
}

func TestExecute_TicketsShow_OptionalEpicSectionsMissingPrintNothing(t *testing.T) {
	repo, _ := cmdtest.SetupShowProject(t)
	for _, section := range []string{"Person-only checks", "Spec deviations", "Results"} {
		for _, args := range [][]string{
			{"mine:epic/06"},
			{"epic"},
			{"epic", "--tickets", "6"},
		} {
			out, err := runIn(t, repo, append([]string{"tickets", "show", "--section", section}, args...)...)
			if err != nil || out != "" {
				t.Errorf("%s %v printed %q, err %v; want nothing and no error", section, args, out, err)
			}
		}
	}
}

func TestExecute_TicketsShowAndSection_EpicOwnSection(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	testutil.WriteFile(t, filepath.Join(project, "epic"), "ticket.md",
		"---\nstatus: open\n---\n\n# Epic\n\n## Deferred\n\n- later\n\n## Other\n\nx\n")
	testutil.WriteFile(t, filepath.Join(project, "epic", "issues"), "07-second.md",
		"---\nid: \"07\"\nstatus: done\ntype: implement\n---\n\n# 07 — Second\n\n## Deferred\n\n- ticket-level\n")

	for _, verb := range [][]string{{"show", "epic", "--section", "Deferred"}, {"section", "epic", "Deferred"}} {
		out, err := runIn(t, repo, append([]string{"tickets"}, verb...)...)
		want := "- later\n\nmine:epic/07  Second\n- ticket-level\n\n"
		if err != nil || out != want {
			t.Errorf("%v printed %q, err %v; want %q", verb, out, err, want)
		}
	}

	for _, verb := range [][]string{{"show", "epic", "--section", "Nope"}, {"section", "epic", "Nope"}} {
		out, err := runIn(t, repo, append([]string{"tickets"}, verb...)...)
		if err == nil || !strings.Contains(err.Error(), "no section Nope in epic epic") || out != "" {
			t.Errorf("%v printed %q, err %v; want a missing-section error", verb, out, err)
		}
	}

	out, err := runIn(t, repo, "tickets", "show", "epic", "--section", "Iteration summaries")
	if err != nil || out != "" {
		t.Errorf("missing optional section printed %q, err %v; want nothing and no error", out, err)
	}
}

func TestExecute_TicketsShow_SectionTicketsFilterNarrowsEpic(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	issues := filepath.Join(project, "epic", "issues")
	for _, id := range []string{"07", "08", "09", "10"} {
		testutil.WriteFile(t, issues, id+"-t"+id+".md",
			"---\nid: \""+id+"\"\nstatus: done\ntype: implement\n---\n\n# "+id+" — T"+id+"\n\n## Spec deviations\n\n- note "+id+"\n")
	}

	out, err := runIn(t, repo, "tickets", "show", "epic", "--section", "Spec deviations", "--tickets", "8-9,10")
	if err != nil {
		t.Fatal(err)
	}
	want := "mine:epic/08  T08\n- note 08\n\nmine:epic/09  T09\n- note 09\n\nmine:epic/10  T10\n- note 10\n\n"
	if out != want {
		t.Errorf("printed\n%q\nwant\n%q", out, want)
	}

	for _, bad := range []string{"x", "9-8", "1-"} {
		if _, err := runIn(t, repo, "tickets", "show", "epic", "--section", "Spec deviations", "--tickets", bad); err == nil {
			t.Errorf("--tickets %q should refuse", bad)
		}
	}
	if _, err := runIn(t, repo, "tickets", "show", "epic", "--tickets", "8"); err == nil {
		t.Error("--tickets without --section should refuse")
	}
}

func TestExecute_TicketsShow_SectionTicketsFilterTakesLetteredIDs(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	issues := filepath.Join(project, "epic", "issues")
	for _, id := range []string{"08", "09", "09a", "09b", "09b1"} {
		testutil.WriteFile(t, issues, id+"-t"+id+".md",
			"---\nid: \""+id+"\"\nstatus: done\ntype: implement\n---\n\n# "+id+" — T"+id+"\n\n## Spec deviations\n\n- note "+id+"\n")
	}
	want := "mine:epic/08  T08\n- note 08\n\nmine:epic/09b  T09b\n- note 09b\n\n"
	for _, c := range []struct {
		filter  string
		want    string
		wantErr string
	}{
		{filter: "8,09b", want: want},
		{filter: "8, 9b", want: want},
		{filter: "9a-9b", wantErr: "lettered ids listed one by one"},
		{filter: "9-9b", wantErr: "lettered ids listed one by one"},
		{filter: "x", wantErr: "bad entry"},
		{filter: "9bc", wantErr: "bad entry"},
	} {
		t.Run(c.filter, func(t *testing.T) {
			out, err := runIn(t, repo, "tickets", "show", "epic", "--section", "Spec deviations", "--tickets", c.filter)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Errorf("error %v, want one containing %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if out != c.want {
				t.Errorf("printed\n%q\nwant\n%q", out, c.want)
			}
		})
	}
}

func TestExecute_TicketsShow_ExistsReportsASectionByExitCode(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	issues := filepath.Join(project, "epic", "issues")
	for _, id := range []string{"07", "08"} {
		testutil.WriteFile(t, issues, id+"-t"+id+".md",
			"---\nid: \""+id+"\"\nstatus: done\ntype: implement\n---\n\n# "+id+" — T"+id+"\n\n## Spec deviations\n\n- note "+id+"\n")
	}

	// exit is the code `gx tickets show` would end with: 0 for nil, the ExitError code, -1 for any other error.
	exit := func(args ...string) (int, string) {
		out, err := runIn(t, repo, append([]string{"tickets", "show"}, args...)...)
		var ee *cmdbase.ExitError
		switch {
		case err == nil:
			return 0, out
		case errors.As(err, &ee):
			return ee.Code, out
		}
		return -1, out
	}
	for _, c := range []struct {
		name string
		args []string
		want int
	}{
		{"ticket with the section", []string{"mine:epic/07", "--section", "Spec deviations", "--exists"}, 0},
		{"ticket without the section", []string{"mine:epic/06", "--section", "Spec deviations", "--exists"}, 1},
		{"epic with the section somewhere", []string{"epic", "--section", "Spec deviations", "--exists"}, 0},
		{"epic without the section anywhere", []string{"epic", "--section", "Nope", "--exists"}, 1},
		{"epic, filter hits a ticket with it", []string{"epic", "--section", "Spec deviations", "--tickets", "8", "--exists"}, 0},
		{"epic, filter misses every ticket with it", []string{"epic", "--section", "Spec deviations", "--tickets", "6", "--exists"}, 1},
		{"no --section", []string{"mine:epic/07", "--exists"}, -1},
		{"with --json", []string{"mine:epic/07", "--section", "Spec deviations", "--exists", "--json"}, -1},
		{"with --brief", []string{"epic", "--section", "Spec deviations", "--exists", "--brief"}, -1},
		{"bad address", []string{"mine:epic/99", "--section", "Spec deviations", "--exists"}, -1},
	} {
		if got, out := exit(c.args...); got != c.want || (c.want >= 0 && out != "") {
			t.Errorf("%s: exit %d, output %q; want exit %d and no output", c.name, got, out, c.want)
		}
	}
}

func TestExecute_TicketsShow_RefusesWithStableCode(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)

	// A ticket.md one level above the epic dirs must stay unreachable via "..".
	testutil.WriteFile(t, filepath.Dir(project), "ticket.md", "escaped\n")
	if err := os.MkdirAll(filepath.Join(project, ".archive"), 0755); err != nil {
		t.Fatal(err)
	}
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, ".archive"))

	for _, tc := range []struct {
		args []string
		code string
	}{
		{[]string{"mine:epic/99"}, tickets.CodeUnknownTicket},
		{[]string{"mine:nope/06"}, tickets.CodeUnknownEpic},
		{[]string{"other:epic/06"}, tickets.CodeUnknownProject},
		{[]string{"06"}, tickets.CodeEpicRequired},
		{[]string{"mine:nope"}, tickets.CodeUnknownEpic},
		{[]string{"nope"}, tickets.CodeUnknownEpic},
		{[]string{"a/b/c"}, tickets.CodeMalformedAddress},
		{[]string{".."}, tickets.CodeUnknownEpic},
		{[]string{".archive"}, tickets.CodeUnknownEpic},
		{[]string{"mine:.archive"}, tickets.CodeUnknownEpic},
		{[]string{"epic", "--json"}, tickets.CodeEpicJSON},
		{[]string{"mine:epic", "--json"}, tickets.CodeEpicJSON},
	} {
		out, err := runIn(t, repo, append([]string{"tickets", "show"}, tc.args...)...)
		var ae *tickets.AddressError
		if !errors.As(err, &ae) || ae.Code != tc.code {
			t.Errorf("show %v err = %v, want code %s", tc.args, err, tc.code)
		}
		if out != "" {
			t.Errorf("show %v stdout = %q, want empty", tc.args, out)
		}
	}
}

func TestExecute_TicketsShow_CrossProject(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	theirs := cmdtest.AddProject(t, filepath.Dir(project), "theirs", testutil.TempRepo(t))
	if err := os.MkdirAll(filepath.Join(theirs, "epic", "issues"), 0755); err != nil {
		t.Fatal(err)
	}
	testutil.EnsureEpicTicketMD(t, filepath.Join(theirs, "epic"))
	testutil.WriteFile(t, filepath.Join(theirs, "epic", "issues"), "03-remote.md",
		"---\nid: \"03\"\nstatus: open\ntype: implement\n---\n\n# 03 — Remote\n\nremote body\n")

	out, err := runIn(t, repo, "tickets", "show", "theirs:epic/03")
	if err != nil {
		t.Fatalf("show: %v", err)
	}
	if !strings.HasPrefix(out, "theirs:epic/03  Remote\n") || !strings.Contains(out, "remote body") {
		t.Errorf("show printed %q", out)
	}

	out, err = runIn(t, repo, "tickets", "show", "theirs:epic")
	if err != nil {
		t.Fatalf("show theirs:epic: %v", err)
	}
	if !strings.HasPrefix(out, "theirs:epic\npath: "+filepath.Join(theirs, "epic", "ticket.md")) ||
		!strings.HasSuffix(out, "\ntickets:\n03  open  Remote\n") {
		t.Errorf("show theirs:epic printed %q", out)
	}

	// A prefix that is a directory of the store but not a project is unknown too.
	if err := os.MkdirAll(filepath.Join(filepath.Dir(project), "plain", "epic", "issues"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, addr := range []string{"nope:epic/03", "plain:epic/03"} {
		_, err = runIn(t, repo, "tickets", "show", addr)
		var ae *tickets.AddressError
		if !errors.As(err, &ae) || ae.Code != tickets.CodeUnknownProject {
			t.Errorf("show %s err = %v, want %s", addr, err, tickets.CodeUnknownProject)
		}
	}
}
