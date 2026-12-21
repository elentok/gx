package tickets

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/projectlock"
	"github.com/elentok/gx/repair"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/spf13/cobra"
)

func TestRunTicketsAdd_WaitsForProjectMigrationAndSaysSo(t *testing.T) {
	project := filepath.Join(t.TempDir(), "proj")
	epicPath := filepath.Join(project, "widget-epic")
	if err := os.MkdirAll(filepath.Join(epicPath, "issues"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "project.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	var notice cmdtest.SyncBuffer
	cmdtest.SetWaitHook(t, &notice, 50*time.Millisecond)

	unlock, err := projectlock.Exclusive(project)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	var stdout bytes.Buffer
	go func() {
		done <- runTicketsAdd(testDeps(t, nil, nil, nil), epicPath, "", "new-thing", &stdout)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmdtest.WaitFor(t, ctx, func() bool { return notice.String() != "" })
	select {
	case err := <-done:
		t.Fatalf("add returned while the project migrated: %v", err)
	default:
	}
	unlock()
	if err := <-done; err != nil {
		t.Fatalf("add after release: %v", err)
	}
	if got, want := notice.String(), "waiting for the migration of proj\n"; got != want {
		t.Errorf("notice = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(epicPath, "issues", "01-new-thing.md")); err != nil {
		t.Errorf("ticket not written after release: %v", err)
	}
}

func TestRunTicketsAdd_FlatSibling(t *testing.T) {
	t.Parallel()
	scratchDir := t.TempDir()
	epicPath := filepath.Join(scratchDir, "widget-epic")
	issuesDir := filepath.Join(epicPath, "issues")
	if err := os.MkdirAll(issuesDir, 0755); err != nil {
		t.Fatalf("mkdir issues: %v", err)
	}
	cmdtest.WriteTicket(t, filepath.Join(issuesDir, "01-do-thing.md"), "01", "done", "implement")
	cmdtest.WriteTicket(t, filepath.Join(issuesDir, "02-do-other-thing.md"), "02", "done", "implement")
	cmdtest.WriteTicket(t, filepath.Join(issuesDir, "03-do-third-thing.md"), "03", "done", "implement")

	var stdout bytes.Buffer
	if err := runTicketsAdd(testDeps(t, nil, nil, nil), epicPath, "", "do-fourth-thing", &stdout); err != nil {
		t.Fatalf("runTicketsAdd: %v", err)
	}

	wantPath := filepath.Join(issuesDir, "04-do-fourth-thing.md")
	if got, want := strings.TrimSpace(stdout.String()), repair.EpicTicketLabel(epicPath, "04"); got != want {
		t.Fatalf("stdout = %q, want canonical address %q", got, want)
	}
	if got := cmdtest.AddedPath(t, epicPath, stdout.String()); got != wantPath {
		t.Fatalf("address %q resolves to %q, want %q", stdout.String(), got, wantPath)
	}
	ticket, err := schema.ParseTicket(wantPath)
	if err != nil || ticket.ID != "04" || ticket.Type != schema.TypeImplement {
		t.Errorf("stub ticket = %+v, err %v; want id 04, type implement", ticket, err)
	}
}

func TestRunTicketsAddBody_NewEpicWritesTicketMD(t *testing.T) {
	t.Parallel()
	epicPath := filepath.Join(t.TempDir(), "new-epic")

	var stdout bytes.Buffer
	if err := runTicketsAddBody(testDeps(t, nil, nil, nil), epicPath, "", "x", "# X\n", addFrontmatter{}, AddOptions{}, false, &stdout, nil); err != nil {
		t.Fatalf("runTicketsAddBody: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(epicPath, "ticket.md"))
	if want := "---\nstatus: open\n---\n\n# new-epic\n"; string(raw) != want {
		t.Errorf("epic ticket.md = %q (err %v), want %q", raw, err, want)
	}
	if _, err := schema.ParseTicket(cmdtest.AddedPath(t, epicPath, stdout.String())); err != nil {
		t.Errorf("added ticket: %v", err)
	}
}

func TestExecute_TicketsAddBody_FileOverlap(t *testing.T) {
	t.Parallel()
	const body = "# X\n\n## Where to look\n\n`docs/shared.md`\n"
	epicPath := filepath.Join(t.TempDir(), "widget-epic")
	cmdtest.WriteEpicTicket(t, filepath.Dir(epicPath), "widget-epic", "01-old.md", cmdtest.TicketFrontmatter("01", "")+body)
	testutil.EnsureEpicTicketMD(t, epicPath)
	add := func(extra ...string) (string, error) {
		var stdout bytes.Buffer
		d := testDeps(t, &stdout, bytes.NewBuffer(nil), func() (string, error) { return epicPath, nil })
		err := execute(t, append([]string{"tickets", "add", epicPath, "--slug", "new-thing", "--body", body}, extra...), d)
		return strings.TrimSpace(stdout.String()), err
	}

	_, err := add()
	if err == nil || !strings.Contains(err.Error(), "01 and new-thing both name docs/shared.md") {
		t.Fatalf("err = %v", err)
	}
	if files, _ := filepath.Glob(filepath.Join(epicPath, "issues", "*")); len(files) != 1 {
		t.Fatalf("a refused add wrote %v", files)
	}

	for _, tc := range []struct{ flag, wantID string }{
		{"--blocked-by=01", "/02"},
		{"--allow-file-overlap", "/03"},
	} {
		// The second add collides with 02 too, so only the override lets it in.
		got, err := add(tc.flag)
		if err != nil || !strings.HasSuffix(got, tc.wantID) {
			t.Errorf("%s: address %q, err %v, want id %s", tc.flag, got, err, tc.wantID)
		}
	}
}

func TestExecute_TicketsAddBody_UnfinishedDiffRoundTrip(t *testing.T) {
	const diff = "diff --git a/doc.md b/doc.md\n--- a/doc.md\n+++ b/doc.md\n@@ -1,4 +1,6 @@\n title\n \n ```go\n+## Added heading\n+## Another heading\n ```\n end"
	body := "# X\n\n## What to build\n\nApply the patch.\n\n## Unfinished diff\n\n````diff\n" + diff + "\n````\n"
	repo, _ := cmdtest.SetupShowProject(t)
	added, err := runIn(t, repo, "tickets", "add", "mine:epic", "--slug", "child", "--body", body)
	if err != nil {
		t.Fatal(err)
	}
	out, err := runIn(t, repo, "tickets", "show", strings.TrimSpace(added), "--section", "Unfinished diff")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "````diff\n"+diff+"\n````") {
		t.Errorf("section read back as %q, want the diff byte for byte", out)
	}
}

func TestTicketsAddBody_ClaimLintCheckout(t *testing.T) {
	const body = "# X\n\n## What to build\n\nSee `docs/new.md`.\n"
	for _, c := range []struct {
		name, branch, cwd, flag, wantErr, wantStderr string
	}{
		{name: "cwd in a worktree of the project", branch: "other", cwd: "wt", wantStderr: "lint-claims: checked {wt} "},
		{name: "outside, epic branch worktree", branch: "epic", cwd: "out", wantStderr: "lint-claims: checked {wt} "},
		{name: "no checkout refuses", branch: "other", cwd: "out", wantErr: "run this command from {repo} or a worktree"},
		{name: "no checkout, allowed", branch: "other", cwd: "out", flag: "--allow-claim-misses", wantStderr: "claim lint did not run"},
		{name: "a real miss refuses", branch: "other", cwd: "repo", wantErr: "checkout lacks"},
	} {
		t.Run(c.name, func(t *testing.T) {
			store := cmdtest.IsolateTicketStore(t)
			repo, wt := testutil.TempRepoWithLinkedWorktree(t, c.branch)
			project := cmdtest.AddProject(t, store, "mine", repo)
			testutil.EnsureEpicTicketMD(t, filepath.Join(project, "epic"))
			wt, _ = filepath.EvalSymlinks(wt)
			testutil.WriteFile(t, filepath.Join(wt, "docs"), "new.md", "x\n")
			testutil.CommitAll(t, wt, "doc")
			cwd := map[string]string{"wt": wt, "repo": repo, "out": t.TempDir()}[c.cwd]
			var stderr bytes.Buffer
			d := testDeps(t, bytes.NewBuffer(nil), &stderr, func() (string, error) { return cwd, nil })
			d.CommandTree = func() *cobra.Command { return &cobra.Command{Use: "gx"} }
			args := []string{"tickets", "add", "mine:epic", "--slug", "new-thing", "--body", body}
			err := execute(t, append(args, cmp.Or(c.flag, "--")), d)
			swap := strings.NewReplacer("{wt}", wt, "{repo}", repo)
			if wantErr := swap.Replace(c.wantErr); (err != nil) != (wantErr != "") || err != nil && !strings.Contains(err.Error(), wantErr) {
				t.Errorf("err = %v, want one containing %q", err, wantErr)
			}
			if want := swap.Replace(c.wantStderr); !strings.Contains(stderr.String(), want) {
				t.Errorf("stderr = %q, want %q", stderr.String(), want)
			}
		})
	}
}

func TestRunTicketsAddBody_ExistingEpicKeepsTicketMD(t *testing.T) {
	t.Parallel()
	epicPath := filepath.Join(t.TempDir(), "widget-epic")
	testutil.Mkdir(t, filepath.Join(epicPath, "issues"))
	want := "---\nstatus: draft\nbase: main\n---\n\n# Widgets\n\nKeep me.\n"
	testutil.WriteFile(t, epicPath, "ticket.md", want)

	var stdout bytes.Buffer
	if err := runTicketsAddBody(testDeps(t, nil, nil, nil), epicPath, "", "x", "# X\n", addFrontmatter{}, AddOptions{}, false, &stdout, nil); err != nil {
		t.Fatalf("runTicketsAddBody: %v", err)
	}

	if raw, _ := os.ReadFile(filepath.Join(epicPath, "ticket.md")); string(raw) != want {
		t.Errorf("epic ticket.md = %q, want unchanged %q", raw, want)
	}
}

func TestRunTicketsAddBody_CollectChildTable(t *testing.T) {
	t.Parallel()
	const parentTable = "| story | verdict |\n| --- | --- |\n| 3 | pass |\n| 34 | fail |"
	const ownTable = "| story | verdict |\n| --- | --- |\n| 3 | pass |\n| 34 | pass |"
	collect := "Round: 2\nRole: collect\n\n## Out of Scope\n\nNone.\n"
	cases := []struct {
		name, parentBody, ticketType, body string
		// wantTable is the child's "## Table"; wantErr names the dropped row.
		wantTable, wantErr string
	}{
		{name: "copied without summary", body: collect, wantTable: parentTable},
		{name: "own table wins", body: collect + "\n## Table\n\n" + ownTable + "\n", wantTable: ownTable},
		{name: "dropped row", body: collect + "\n## Table\n\n| 3 | pass |\n", wantErr: "34"},
		{name: "empty own table", body: collect + "\n## Table\n", wantErr: "34"},
		{name: "part child", body: "Round: 2\nRole: part\n"},
		{name: "implement child", ticketType: "implement", body: collect},
		{name: "parent without table", parentBody: "# 01\n", body: collect},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			epicPath, issuesDir := newAddEpic(t)
			parent := filepath.Join(issuesDir, "01-parent.md")
			cmdtest.WriteTicket(t, parent, "01", "open", "verify")
			parentBody := c.parentBody
			if parentBody == "" {
				parentBody = "## Table\n\n" + parentTable + "\n\n### Summary\n\nran it\n"
			}
			raw, _ := os.ReadFile(parent)
			testutil.WriteFile(t, issuesDir, "01-parent.md", string(raw)+"\n"+parentBody)
			fm := addFrontmatter{Type: c.ticketType, ExpectedContextWindow: 30000, set: map[string]bool{"type": true, "expected_context_window": true}}
			if fm.Type == "" {
				fm.Type = "verify"
			}

			err := runTicketsAddBody(testDeps(t, nil, nil, nil), epicPath, "01", "child", c.body, fm, AddOptions{}, false, io.Discard, io.Discard)

			path := filepath.Join(issuesDir, "01a-child.md")
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Errorf("err = %v, want a refusal naming row %s", err, c.wantErr)
				}
				if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
					t.Errorf("refused add created %s (stat: %v)", path, statErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("runTicketsAddBody: %v", err)
			}
			child, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := schema.Section(schema.ParseBody(string(child)), schema.TableHeading); got != c.wantTable {
				t.Errorf("child table = %q, want %q", got, c.wantTable)
			}
		})
	}
}

func TestRunTicketsAdd_ExistingEpicWithoutTicketMDIsRepaired(t *testing.T) {
	t.Parallel()
	projectDir := t.TempDir()
	epicPath := filepath.Join(projectDir, "bare-epic")
	testutil.Mkdir(t, filepath.Join(epicPath, "issues"))

	var stdout bytes.Buffer
	if err := runTicketsAdd(testDeps(t, nil, nil, nil), epicPath, "", "x", &stdout); err != nil {
		t.Fatalf("runTicketsAdd: %v", err)
	}

	if err := tickets.ValidateProject(projectDir); err != nil {
		t.Errorf("ValidateProject after add: %v", err)
	}
}

func TestRunTicketsAdd_WritesStatusDraft(t *testing.T) {
	t.Parallel()
	scratchDir := t.TempDir()
	epicPath := filepath.Join(scratchDir, "widget-epic")
	issuesDir := filepath.Join(epicPath, "issues")
	if err := os.MkdirAll(issuesDir, 0755); err != nil {
		t.Fatalf("mkdir issues: %v", err)
	}
	testutil.EnsureEpicTicketMD(t, epicPath)

	var stdout bytes.Buffer
	if err := runTicketsAdd(testDeps(t, nil, nil, nil), epicPath, "", "do-thing", &stdout); err != nil {
		t.Fatalf("runTicketsAdd: %v", err)
	}

	gotPath := cmdtest.AddedPath(t, epicPath, stdout.String())
	ticket, err := schema.ParseTicket(gotPath)
	if err != nil {
		t.Fatalf("stub ticket failed validation: %v", err)
	}
	if ticket.Status != schema.StatusDraft {
		t.Errorf("stub ticket status = %q, want %q", ticket.Status, schema.StatusDraft)
	}
	if want := strings.TrimSpace(stdout.String()); ticket.OriginalAddress.String() != want || ticket.CreatedAt.IsZero() {
		t.Errorf("stub created_at/original_address = %v/%q, want set/%q", ticket.CreatedAt, ticket.OriginalAddress, want)
	}
}

func TestRunTicketsAddBody_StampsCreatedAndOriginalAddress(t *testing.T) {
	t.Parallel()
	epicPath := filepath.Join(t.TempDir(), "widget-epic")
	testutil.Mkdir(t, filepath.Join(epicPath, "issues"))
	testutil.EnsureEpicTicketMD(t, epicPath)

	for _, parent := range []string{"", "01"} {
		var stdout bytes.Buffer
		fm := addFrontmatter{ExpectedContextWindow: 30000, set: map[string]bool{"expected_context_window": true}}
		if err := runTicketsAddBody(testDeps(t, nil, nil, nil), epicPath, parent, "x", "# X\n", fm, AddOptions{}, false, &stdout, nil); err != nil {
			t.Fatalf("runTicketsAddBody(parent %q): %v", parent, err)
		}
		printed := strings.TrimSpace(stdout.String())
		tk, err := schema.ParseTicket(cmdtest.AddedPath(t, epicPath, printed))
		if err != nil {
			t.Fatal(err)
		}
		if tk.OriginalAddress.String() != printed || tk.CreatedAt.IsZero() {
			t.Errorf("parent %q: created_at/original_address = %v/%q, want set/%q", parent, tk.CreatedAt, tk.OriginalAddress, printed)
		}
	}
}

func TestRunTicketsAdd_EmptySlugFails(t *testing.T) {
	t.Parallel()
	epicPath := filepath.Join(t.TempDir(), "widget-epic")
	issuesDir := filepath.Join(epicPath, "issues")
	testutil.Mkdir(t, issuesDir)

	var stdout bytes.Buffer
	err := runTicketsAdd(testDeps(t, nil, nil, nil), epicPath, "", "", &stdout)
	entries, readErr := os.ReadDir(issuesDir)
	if err == nil || readErr != nil || len(entries) != 0 {
		t.Fatalf("err = %v, issues = %v (%v); want an error and no stub written", err, entries, readErr)
	}
}

func TestRunTicketsAdd_LetteredChild(t *testing.T) {
	t.Parallel()
	scratchDir := t.TempDir()
	epicPath := filepath.Join(scratchDir, "widget-epic")
	issuesDir := filepath.Join(epicPath, "issues")
	if err := os.MkdirAll(issuesDir, 0755); err != nil {
		t.Fatalf("mkdir issues: %v", err)
	}
	cmdtest.WriteTicket(t, filepath.Join(issuesDir, "12-parent.md"), "12", "done", "implement")

	var stdout bytes.Buffer
	if err := runTicketsAdd(testDeps(t, nil, nil, nil), epicPath, "12", "child-a", &stdout); err != nil {
		t.Fatalf("runTicketsAdd: %v", err)
	}
	firstPath := cmdtest.AddedPath(t, epicPath, stdout.String())
	if firstPath != filepath.Join(issuesDir, "12a-child-a.md") {
		t.Fatalf("stdout = %q, want %q", firstPath, filepath.Join(issuesDir, "12a-child-a.md"))
	}

	stdout.Reset()
	if err := runTicketsAdd(testDeps(t, nil, nil, nil), epicPath, "12", "child-b", &stdout); err != nil {
		t.Fatalf("runTicketsAdd (second call): %v", err)
	}
	secondPath := cmdtest.AddedPath(t, epicPath, stdout.String())
	if secondPath != filepath.Join(issuesDir, "12b-child-b.md") {
		t.Fatalf("stdout = %q, want %q", secondPath, filepath.Join(issuesDir, "12b-child-b.md"))
	}
}

func TestRunTicketsAdd_WritesParentFrontmatter(t *testing.T) {
	t.Parallel()
	scratchDir := t.TempDir()
	epicPath := filepath.Join(scratchDir, "widget-epic")
	issuesDir := filepath.Join(epicPath, "issues")
	if err := os.MkdirAll(issuesDir, 0755); err != nil {
		t.Fatalf("mkdir issues: %v", err)
	}
	cmdtest.WriteTicket(t, filepath.Join(issuesDir, "12-parent.md"), "12", "done", "implement")

	var stdout bytes.Buffer
	if err := runTicketsAdd(testDeps(t, nil, nil, nil), epicPath, "12", "child-a", &stdout); err != nil {
		t.Fatalf("runTicketsAdd: %v", err)
	}
	gotPath := cmdtest.AddedPath(t, epicPath, stdout.String())

	ticket, err := schema.ParseTicket(gotPath)
	if err != nil {
		t.Fatalf("stub ticket failed validation: %v", err)
	}
	if ticket.Parent == nil || *ticket.Parent != "12" {
		t.Errorf("stub ticket parent = %v, want \"12\"", ticket.Parent)
	}
}

func TestExecute_TicketsAdd_TicketAddressWithParentFlag(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	if _, err := runIn(t, repo, "tickets", "add", "mine:inbox", "--slug", "parent"); err != nil {
		t.Fatal(err)
	}

	out, err := runIn(t, repo, "tickets", "add", "mine:inbox/01", "--parent", "01", "--slug", "child")
	if err != nil {
		t.Fatalf("same --parent id refused: %v", err)
	}
	tk, err := schema.ParseTicket(cmdtest.AddedPath(t, filepath.Join(project, "inbox"), out))
	if err != nil {
		t.Fatal(err)
	}
	if tk.Parent == nil || *tk.Parent != "01" {
		t.Errorf("parent = %v, want 01", tk.Parent)
	}

	_, err = runIn(t, repo, "tickets", "add", "mine:inbox/01", "--parent", "02", "--slug", "other")
	if err == nil || !strings.Contains(err.Error(), "add <epic> --parent") || !strings.Contains(err.Error(), "add mine:inbox/01") {
		t.Errorf("other --parent err = %v, want a refusal naming both forms", err)
	}
}

// TestRunTicketsAdd_LeavesParentUntouched covers the contraction's other
// half: with children derived from `parent`, adding a fork writes exactly one
// file and leaves the parent byte-identical, so there is no backfill left to
// go missing.
func TestRunTicketsAdd_LeavesParentUntouched(t *testing.T) {
	t.Parallel()
	scratchDir := t.TempDir()
	epicPath := filepath.Join(scratchDir, "widget-epic")
	issuesDir := filepath.Join(epicPath, "issues")
	if err := os.MkdirAll(issuesDir, 0755); err != nil {
		t.Fatalf("mkdir issues: %v", err)
	}
	parentPath := filepath.Join(issuesDir, "12-parent.md")
	cmdtest.WriteTicket(t, parentPath, "12", "done", "implement")

	before, err := os.ReadFile(parentPath)
	if err != nil {
		t.Fatalf("reading parent ticket: %v", err)
	}

	var stdout bytes.Buffer
	if err := runTicketsAdd(testDeps(t, nil, nil, nil), epicPath, "12", "child-a", &stdout); err != nil {
		t.Fatalf("runTicketsAdd: %v", err)
	}

	after, err := os.ReadFile(parentPath)
	if err != nil {
		t.Fatalf("re-reading parent ticket: %v", err)
	}
	if string(after) != string(before) {
		t.Fatalf("parent ticket rewritten:\nbefore %q\nafter  %q", before, after)
	}
}

func TestRunTicketsAdd_NumericLevelPastLetteredParent(t *testing.T) {
	t.Parallel()
	scratchDir := t.TempDir()
	epicPath := filepath.Join(scratchDir, "widget-epic")
	issuesDir := filepath.Join(epicPath, "issues")
	if err := os.MkdirAll(issuesDir, 0755); err != nil {
		t.Fatalf("mkdir issues: %v", err)
	}
	cmdtest.WriteTicket(t, filepath.Join(issuesDir, "12b-child.md"), "12b", "done", "implement")

	var stdout bytes.Buffer
	if err := runTicketsAdd(testDeps(t, nil, nil, nil), epicPath, "12b", "grandchild-1", &stdout); err != nil {
		t.Fatalf("runTicketsAdd: %v", err)
	}
	firstPath := cmdtest.AddedPath(t, epicPath, stdout.String())
	if firstPath != filepath.Join(issuesDir, "12b1-grandchild-1.md") {
		t.Fatalf("stdout = %q, want %q", firstPath, filepath.Join(issuesDir, "12b1-grandchild-1.md"))
	}

	stdout.Reset()
	if err := runTicketsAdd(testDeps(t, nil, nil, nil), epicPath, "12b", "grandchild-2", &stdout); err != nil {
		t.Fatalf("runTicketsAdd (second call): %v", err)
	}
	secondPath := cmdtest.AddedPath(t, epicPath, stdout.String())
	if secondPath != filepath.Join(issuesDir, "12b2-grandchild-2.md") {
		t.Fatalf("stdout = %q, want %q", secondPath, filepath.Join(issuesDir, "12b2-grandchild-2.md"))
	}
}

func TestRunTicketsAdd_LetteredNumericParentAllocatesNextSibling(t *testing.T) {
	t.Parallel()
	scratchDir := t.TempDir()
	epicPath := filepath.Join(scratchDir, "widget-epic")
	issuesDir := filepath.Join(epicPath, "issues")
	if err := os.MkdirAll(issuesDir, 0755); err != nil {
		t.Fatalf("mkdir issues: %v", err)
	}
	cmdtest.WriteTicket(t, filepath.Join(issuesDir, "12b1-child.md"), "12b1", "done", "implement")

	var stdout bytes.Buffer
	if err := runTicketsAdd(testDeps(t, nil, nil, nil), epicPath, "12b1", "sibling", &stdout); err != nil {
		t.Fatalf("runTicketsAdd(parent=12b1): %v", err)
	}
	gotPath := cmdtest.AddedPath(t, epicPath, stdout.String())
	if gotPath != filepath.Join(issuesDir, "12b2-sibling.md") {
		t.Fatalf("stdout = %q, want %q", gotPath, filepath.Join(issuesDir, "12b2-sibling.md"))
	}
}

func TestRunTicketsAdd_ConcurrentCallsAllocateDistinctIDs(t *testing.T) {
	t.Parallel()
	scratchDir := t.TempDir()
	epicPath := filepath.Join(scratchDir, "widget-epic")
	issuesDir := filepath.Join(epicPath, "issues")
	if err := os.MkdirAll(issuesDir, 0755); err != nil {
		t.Fatalf("mkdir issues: %v", err)
	}
	testutil.EnsureEpicTicketMD(t, epicPath)

	const n = 15
	paths := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var buf bytes.Buffer
			errs[i] = runTicketsAdd(testDeps(t, nil, nil, nil), epicPath, "", "concurrent", &buf)
			paths[i] = strings.TrimSpace(buf.String())
		}(i)
	}
	wg.Wait()

	seen := map[string]bool{}
	for i, err := range errs {
		if err != nil {
			t.Fatalf("goroutine %d: %v", i, err)
		}
		if seen[paths[i]] {
			t.Fatalf("duplicate allocated path %q", paths[i])
		}
		seen[paths[i]] = true
	}
	if len(seen) != n {
		t.Fatalf("expected %d unique paths, got %d", n, len(seen))
	}
}

func TestExecute_TicketsAdd_CrossProject(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	theirs := cmdtest.AddProject(t, filepath.Dir(project), "theirs", testutil.TempRepo(t))
	cwd := t.TempDir()

	out, err := runIn(t, repo, "tickets", "add", "theirs:inbox", "--slug", "hello", "--body",
		"---\nstatus: draft\ncategory: idea\n---\n\n# Hello\n\ntext\n")
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if got := strings.TrimSpace(out); got != "theirs:inbox/01" {
		t.Errorf("printed %q, want theirs:inbox/01", got)
	}
	tk, err := schema.ParseTicket(filepath.Join(theirs, "inbox", "issues", "01-hello.md"))
	if err != nil {
		t.Fatal(err)
	}
	if tk.Status != schema.StatusDraft || tk.Category != schema.CategoryIdea {
		t.Errorf("status/category = %s/%s, want draft/idea", tk.Status, tk.Category)
	}

	_, err = runIn(t, cwd, "tickets", "add", "nope:inbox", "--slug", "x")
	var ae *tickets.AddressError
	if !errors.As(err, &ae) || ae.Code != tickets.CodeUnknownProject {
		t.Errorf("unknown project err = %v, want %s", err, tickets.CodeUnknownProject)
	}
	if _, statErr := os.Stat(filepath.Join(cwd, "nope:inbox")); !os.IsNotExist(statErr) {
		t.Errorf("stray directory created in cwd: %v", statErr)
	}
}

func TestExecute_TicketsAdd_BareSlugOutsideProjectRefuses(t *testing.T) {
	cmdtest.SetupShowProject(t)
	cwd := t.TempDir()

	_, err := runIn(t, cwd, "tickets", "add", "inbox", "--slug", "x", "--body", "# X\n")
	if err == nil {
		t.Fatal("bare epic slug outside any project: want an error, got none")
	}
	if _, statErr := os.Stat(filepath.Join(cwd, "inbox")); !os.IsNotExist(statErr) {
		t.Errorf("stray tracker created in cwd: %v", statErr)
	}
}

func TestExecute_TicketsAdd_BareSlugCreatesInTracker(t *testing.T) {
	cases := []struct {
		name      string
		epic      string
		args      []string
		localDir  bool
		wantIssue string
	}{
		{name: "missing epic with body", epic: "fresh", args: []string{"--slug", "x", "--body", "# X\n"}, wantIssue: "01-x.md"},
		{name: "missing epic without body", epic: "plain", args: []string{"--slug", "x"}, wantIssue: "01-x.md"},
		{name: "same-named local folder", epic: "docs", args: []string{"--slug", "x", "--body", "# X\n"}, localDir: true, wantIssue: "01-x.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, project := cmdtest.SetupShowProject(t)
			t.Chdir(repo)
			if tc.localDir {
				if err := os.MkdirAll(filepath.Join(repo, tc.epic), 0o755); err != nil {
					t.Fatal(err)
				}
			}

			args := append([]string{"tickets", "add", tc.epic}, tc.args...)
			if _, err := runIn(t, repo, args...); err != nil {
				t.Fatalf("add: %v", err)
			}
			if _, err := os.Stat(filepath.Join(project, tc.epic, "issues", tc.wantIssue)); err != nil {
				t.Errorf("ticket not in tracker: %v", err)
			}
			for _, stray := range []string{"ticket.md", "issues"} {
				if _, err := os.Stat(filepath.Join(repo, tc.epic, stray)); !os.IsNotExist(err) {
					t.Errorf("stray %s under the current folder: %v", stray, err)
				}
			}
		})
	}
}

func TestExecute_TicketsAdd_FieldFlags(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)

	if _, err := runIn(t, repo, "tickets", "add", "mine:inbox", "--slug", "first", "--body", "# First\n"); err != nil {
		t.Fatalf("add first: %v", err)
	}
	if _, err := runIn(t, repo, "tickets", "add", "mine:inbox", "--slug", "second", "--body", "# Second\n",
		"--blocked-by", "01", "--type", "research", "--expected-context-window", "60000",
		"--commitless", "true", "--category", "bug"); err != nil {
		t.Fatalf("add with flags: %v", err)
	}
	tk, err := schema.ParseTicket(filepath.Join(project, "inbox", "issues", "02-second.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(tk.BlockedBy) != 1 || tk.BlockedBy[0] != "01" || tk.Type != schema.TicketType("research") ||
		tk.ExpectedContextWindow != 60000 || !tk.Commitless || tk.Category != schema.CategoryBug ||
		tk.Status != schema.StatusOpen {
		t.Errorf("ticket = %+v, want the flags' fields, open", tk)
	}
}

func TestExecute_TicketsAdd_FieldFlagErrors(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)

	for name, args := range map[string][]string{
		"conflicts with body": {"--body", "---\ntype: research\n---\n\n# X\n", "--type", "research"},
		"bool conflict":       {"--body", "---\ncommitless: false\n---\n\n# X\n", "--commitless", "true"},
		"bad type":            {"--body", "# X\n", "--type", "nope"},
		"bad window":          {"--body", "# X\n", "--expected-context-window", "lots"},
		"window in K":         {"--body", "# X\n", "--expected-context-window", "57"},
		"bad commitless":      {"--body", "# X\n", "--commitless", "maybe"},
		"bad category":        {"--body", "# X\n", "--category", "nope"},
		"dangling blocked_by": {"--body", "# X\n", "--blocked-by", "07"},
		"bad flag on a stub":  {"--type", "nope"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := runIn(t, repo, append([]string{"tickets", "add", "mine:inbox", "--slug", "x"}, args...)...); err == nil {
				t.Errorf("add %v succeeded, want an error", args)
			}
		})
	}
	if matches, _ := filepath.Glob(filepath.Join(project, "inbox", "issues", "*.md")); len(matches) != 0 {
		t.Errorf("refused adds left tickets behind: %v", matches)
	}
}

func TestExecute_TicketsAdd_OpenImplementChildNeedsEstimate(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	if _, err := runIn(t, repo, "tickets", "add", "mine:inbox", "--slug", "parent"); err != nil {
		t.Fatal(err)
	}
	// Distinct titles: a repeated one is refused as a retried add.
	cases := []struct {
		name    string
		args    []string
		refused bool
	}{
		{"parent flag", []string{"mine:inbox", "--parent", "01", "--body", "# Flag\n"}, true},
		{"address argument", []string{"mine:inbox/01", "--body", "# Address\n"}, true},
		{"body frontmatter parent", []string{"mine:inbox", "--body", "---\nparent: \"01\"\nstatus: open\n---\n\n# Frontmatter\n"}, true},
		{"estimate", []string{"mine:inbox/01", "--expected-context-window", "30000", "--body", "# Estimated\n"}, false},
		{"draft body", []string{"mine:inbox/01", "--body", "---\nstatus: draft\n---\n\n# Draft\n"}, false},
		{"no parent", []string{"mine:inbox", "--body", "# Root\n"}, false},
		{"other type", []string{"mine:inbox/01", "--type", "research", "--body", "# Research\n"}, false},
	}
	// Not parallel: the cases share one epic, so the file count shows what each wrote.
	files := func() int {
		matches, _ := filepath.Glob(filepath.Join(project, "inbox", "issues", "*.md"))
		return len(matches)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := files()
			_, err := runIn(t, repo, append([]string{"tickets", "add", "--slug", "x"}, c.args...)...)
			if !c.refused {
				if err != nil {
					t.Fatalf("add: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "--expected-context-window") {
				t.Errorf("err = %v, want a refusal naming --expected-context-window", err)
			}
			if got := files(); got != before {
				t.Errorf("ticket files = %d, want %d: a refused add writes nothing", got, before)
			}
		})
	}
}

func TestExecute_TicketsAdd_ChildEstimateWarning(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	add := func(t *testing.T, args ...string) (stdout, stderr string) {
		t.Helper()
		var out, errOut bytes.Buffer
		d := testDeps(t, &out, &errOut, func() (string, error) { return repo, nil })
		if err := execute(t, append([]string{"tickets", "add", "--slug", "x"}, args...), d); err != nil {
			t.Fatalf("add %v: %v", args, err)
		}
		return out.String(), errOut.String()
	}
	// 01 has an estimate, 02 has none, 03 is not an implement ticket.
	add(t, "mine:inbox", "--expected-context-window", "45000", "--body", "# Parent\n")
	add(t, "mine:inbox", "--body", "# No estimate\n")
	add(t, "mine:inbox", "--type", "research", "--expected-context-window", "45000", "--body", "# Research\n")

	// Not parallel: the cases share one epic. Titles differ so none is a retry.
	cases := []struct {
		name     string
		args     []string
		warnings int
	}{
		{"lower", []string{"mine:inbox/01", "--expected-context-window", "30000", "--body", "# Lower\n"}, 1},
		{"equal", []string{"mine:inbox/01", "--expected-context-window", "45000", "--body", "# Equal\n"}, 0},
		{"higher", []string{"mine:inbox/01", "--expected-context-window", "50000", "--body", "# Higher\n"}, 0},
		{"parent without estimate", []string{"mine:inbox/02", "--expected-context-window", "30000", "--body", "# Bare\n"}, 0},
		{"non-implement parent", []string{"mine:inbox/03", "--expected-context-window", "30000", "--body", "# Fix\n"}, 0},
		{"non-implement child", []string{"mine:inbox/01", "--type", "research", "--expected-context-window", "30000", "--body", "# Study\n"}, 0},
		{"draft body", []string{"mine:inbox/01", "--expected-context-window", "30000", "--body", "---\nstatus: draft\n---\n\n# Draft\n"}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stdout, stderr := add(t, c.args...)
			if got := strings.Count(stderr, "warning:"); got != c.warnings {
				t.Fatalf("stderr = %q, want %d warnings", stderr, c.warnings)
			}
			if strings.Contains(stdout, "warning:") {
				t.Errorf("stdout = %q, want no warning", stdout)
			}
			if c.warnings == 0 {
				return
			}
			for _, want := range []string{"mine:inbox/01a", "mine:inbox/01's", "30000", "45000", "gx tickets set mine:inbox/01a --expected-context-window <tokens>"} {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr = %q, want %q", stderr, want)
				}
			}
			matches, _ := filepath.Glob(filepath.Join(project, "inbox", "issues", "01a-*.md"))
			if len(matches) != 1 {
				t.Fatalf("child files = %v, want one", matches)
			}
			if raw, _ := os.ReadFile(matches[0]); !strings.Contains(string(raw), "status: open") {
				t.Errorf("ticket file = %q, want it written open", raw)
			}
		})
	}
}

func TestExecute_TicketsAdd_RefusesRetriedChild(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)
	add := func(title string) error {
		_, err := runIn(t, repo, "tickets", "add", "mine:inbox", "--slug", "x", "--parent", "01", "--expected-context-window", "30000", "--body", "# "+title+"\n\ntext\n")
		return err
	}
	if _, err := runIn(t, repo, "tickets", "add", "mine:inbox", "--slug", "parent"); err != nil {
		t.Fatal(err)
	}
	if err := add("Fix it"); err != nil {
		t.Fatal(err)
	}
	err := add("Fix it")
	var ae *tickets.AddressError
	if !errors.As(err, &ae) || ae.Code != tickets.CodeDuplicateTicket || !strings.Contains(ae.Msg, "mine:inbox/01a") {
		t.Fatalf("retry err = %v, want %s naming mine:inbox/01a", err, tickets.CodeDuplicateTicket)
	}
	if err := add("Fix something else"); err != nil {
		t.Errorf("different title refused: %v", err)
	}
	if matches, _ := filepath.Glob(filepath.Join(project, "inbox", "issues", "01*.md")); len(matches) != 3 {
		t.Errorf("files = %v, want 01 plus two children", matches)
	}
}

func TestExecute_TicketsAdd_FollowUpsNeedsCategory(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)

	_, err := runIn(t, repo, "tickets", "add", "mine:follow-ups", "--slug", "x", "--body", "# X\n\ntext\n")
	var ae *tickets.AddressError
	if !errors.As(err, &ae) || ae.Code != tickets.CodeCategoryRequired {
		t.Fatalf("err = %v, want %s", err, tickets.CodeCategoryRequired)
	}
	if _, statErr := os.Stat(filepath.Join(project, "follow-ups")); !os.IsNotExist(statErr) {
		t.Errorf("follow-ups was created: %v", statErr)
	}

	if _, err := runIn(t, repo, "tickets", "add", "mine:follow-ups", "--slug", "x", "--body",
		"---\ncategory: bug\n---\n\n# X\n\ntext\n"); err != nil {
		t.Errorf("add with category: %v", err)
	}
}
