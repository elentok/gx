package tickets

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
)

func newAddEpic(t *testing.T) (epicPath, issuesDir string) {
	t.Helper()
	epicPath = filepath.Join(t.TempDir(), "widget-epic")
	issuesDir = filepath.Join(epicPath, "issues")
	if err := os.MkdirAll(issuesDir, 0755); err != nil {
		t.Fatalf("mkdir issues: %v", err)
	}
	testutil.EnsureEpicTicketMD(t, epicPath)
	return epicPath, issuesDir
}

func TestRunTicketsAddBody_CreatesOpenTicketUnderParent(t *testing.T) {
	t.Parallel()
	epicPath, issuesDir := newAddEpic(t)
	cmdtest.WriteTicket(t, filepath.Join(issuesDir, "12-parent.md"), "12", "done", "implement")

	var stdout bytes.Buffer
	fm := addFrontmatter{ExpectedContextWindow: 30000, set: map[string]bool{"expected_context_window": true}}
	if err := runTicketsAddBody(testDeps(t, nil, nil, nil), epicPath, "12", "child", "## What to build\n\nDo it.\n", fm, AddOptions{}, false, &stdout, io.Discard); err != nil {
		t.Fatalf("runTicketsAddBody: %v", err)
	}

	path := filepath.Join(issuesDir, "12a-child.md")
	ticket, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatalf("ticket failed validation: %v", err)
	}
	if ticket.Status != schema.StatusOpen {
		t.Errorf("status = %q, want open", ticket.Status)
	}
	if ticket.Parent == nil || *ticket.Parent != "12" {
		t.Errorf("parent = %v, want 12", ticket.Parent)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "Do it.") {
		t.Errorf("body missing from file:\n%s", raw)
	}
	if got := strings.TrimSpace(stdout.String()); !strings.HasSuffix(got, "widget-epic/12a") {
		t.Errorf("stdout = %q, want an address ending in widget-epic/12a", got)
	}
}

// The gx-to-tickets template opens with its own frontmatter: add merges it
// into the one block it writes instead of stacking a second one.
func TestRunTicketsAddBody_MergesBodyFrontmatter(t *testing.T) {
	t.Parallel()
	epicPath, issuesDir := newAddEpic(t)
	cmdtest.WriteTicket(t, filepath.Join(issuesDir, "01-first.md"), "01", "open", "implement")
	body := "---\nid: \"07\"\nstatus: open\nblocked_by: [\"01\"]\ntype: grilling\nexpected_context_window: 60000\n---\n\n# Decide it\n\n## Question\n\nWhich?\n"

	var stdout, stderr bytes.Buffer
	if err := runTicketsAddBody(testDeps(t, nil, nil, nil), epicPath, "", "decide", body, addFrontmatter{}, AddOptions{}, false, &stdout, &stderr); err != nil {
		t.Fatalf("runTicketsAddBody: %v", err)
	}

	path := filepath.Join(issuesDir, "02-decide.md")
	ticket, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatalf("ticket failed validation: %v", err)
	}
	if ticket.Type != "grilling" || len(ticket.BlockedBy) != 1 || ticket.BlockedBy[0] != "01" || ticket.ExpectedContextWindow != 60000 {
		t.Errorf("frontmatter not merged: %+v", ticket)
	}
	raw, _ := os.ReadFile(path)
	if n := strings.Count(string(raw), "---\n"); n != 2 {
		t.Errorf("want one frontmatter block, got %d delimiters:\n%s", n, raw)
	}
	if !strings.Contains(string(raw), "## Question") {
		t.Errorf("body missing:\n%s", raw)
	}
	if !strings.Contains(stderr.String(), "allocated id wins") {
		t.Errorf("stderr = %q, want an id-mismatch warning", stderr.String())
	}
}

func TestRunTicketsAddBody_BadBodyFrontmatterRefusesWithoutWriting(t *testing.T) {
	t.Parallel()
	for name, fm := range map[string]string{
		"unknown field": "owner: me\n",
		"done status":   "status: done\n",
		"read-only":     "actual_context_window: 5\n",
		"bad type":      "type: chore\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			epicPath, issuesDir := newAddEpic(t)
			body := "---\n" + fm + "---\n\n# T\n\nBody.\n"
			if err := runTicketsAddBody(testDeps(t, nil, nil, nil), epicPath, "", "bad", body, addFrontmatter{}, AddOptions{}, false, io.Discard, io.Discard); err == nil {
				t.Fatal("want a refusal")
			}
			if entries, _ := os.ReadDir(issuesDir); len(entries) != 0 {
				t.Errorf("files written despite refusal: %v", entries)
			}
		})
	}
}

func TestRunTicketsAddBody_EmptyBodyFailsWithoutWriting(t *testing.T) {
	t.Parallel()
	epicPath, issuesDir := newAddEpic(t)

	var stdout bytes.Buffer
	if err := runTicketsAddBody(testDeps(t, nil, nil, nil), epicPath, "", "empty", "  \n", addFrontmatter{}, AddOptions{}, false, &stdout, io.Discard); err == nil {
		t.Fatal("want error for empty body, got nil")
	}
	entries, _ := os.ReadDir(issuesDir)
	if len(entries) != 0 {
		t.Fatalf("issues dir = %v, want empty", entries)
	}
}

func TestRunTicketsAddBody_JSON(t *testing.T) {
	t.Parallel()
	epicPath, _ := newAddEpic(t)

	var stdout bytes.Buffer
	if err := runTicketsAddBody(testDeps(t, nil, nil, nil), epicPath, "", "thing", "body\n", addFrontmatter{}, AddOptions{}, true, &stdout, io.Discard); err != nil {
		t.Fatalf("runTicketsAddBody: %v", err)
	}
	var got struct{ Address, Path string }
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout not JSON: %v\n%s", err, stdout.String())
	}
	if !strings.HasSuffix(got.Address, "widget-epic/01") || !strings.HasSuffix(got.Path, "01-thing.md") {
		t.Errorf("got %+v", got)
	}
}

func TestSetSection(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, body, heading, content, want string
	}{
		{
			name:    "replaces existing section, keeps neighbours",
			body:    "\n# T\n\n## A\n\nold\n\n## B\n\nkeep\n",
			heading: "A", content: "new\n",
			want: "\n# T\n\n## A\n\nnew\n\n## B\n\nkeep\n",
		},
		{
			name:    "replaces last section",
			body:    "\n# T\n\n## A\n\nold\n",
			heading: "A", content: "new",
			want: "\n# T\n\n## A\n\nnew\n",
		},
		{
			name:    "appends missing section",
			body:    "\n# T\n\n## A\n\nx\n",
			heading: "B", content: "new\n",
			want: "\n# T\n\n## A\n\nx\n\n## B\n\nnew\n",
		},
		{
			name:    "ignores heading-like lines inside code fences",
			body:    "\n## A\n\n```\n## B\n```\n\n## B\n\nold\n",
			heading: "B", content: "new\n",
			want: "\n## A\n\n```\n## B\n```\n\n## B\n\nnew\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := schema.SetSection(tt.body, tt.heading, tt.content); got != tt.want {
				t.Errorf("got:\n%q\nwant:\n%q", got, tt.want)
			}
		})
	}
}

func TestRunTicketsSection_WritesAndPrintsAddress(t *testing.T) {
	t.Parallel()
	_, issuesDir := newAddEpic(t)
	path := filepath.Join(issuesDir, "01-a.md")
	cmdtest.WriteTicket(t, path, "01", "open", "implement")

	var stdout bytes.Buffer
	if err := runTicketsSection(testDeps(t, nil, nil, nil), path, "Notes", "hello\n", sectionOptions{}, &stdout); err != nil {
		t.Fatalf("runTicketsSection: %v", err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "## Notes\n\nhello\n") {
		t.Errorf("section not written:\n%s", raw)
	}
	if _, err := schema.ParseTicket(path); err != nil {
		t.Errorf("ticket invalid after section write: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); !strings.HasSuffix(got, "widget-epic/01") {
		t.Errorf("stdout = %q, want an address", got)
	}
}

func TestRunTicketsSection_BlankContentRefusedUnlessCleared(t *testing.T) {
	t.Parallel()
	for _, blank := range []string{"", " \n\t\n"} {
		_, issuesDir := newAddEpic(t)
		path := filepath.Join(issuesDir, "01-a.md")
		cmdtest.WriteTicket(t, path, "01", "open", "implement")
		if err := runTicketsSection(testDeps(t, nil, nil, nil), path, "Notes", "keep me\n", sectionOptions{}, io.Discard); err != nil {
			t.Fatalf("seed: %v", err)
		}
		before, _ := os.ReadFile(path)

		err := runTicketsSection(testDeps(t, nil, nil, nil), path, "Notes", blank, sectionOptions{}, io.Discard)
		if err == nil || !strings.Contains(err.Error(), "--clear") {
			t.Errorf("blank %q: err = %v, want a refusal naming --clear", blank, err)
		}
		if after, _ := os.ReadFile(path); string(after) != string(before) {
			t.Errorf("blank %q changed the ticket:\n%s", blank, after)
		}

		if err := runTicketsSection(testDeps(t, nil, nil, nil), path, "Notes", "", sectionOptions{Clear: true}, io.Discard); err != nil {
			t.Fatalf("clear: %v", err)
		}
		if after, _ := os.ReadFile(path); strings.Contains(string(after), "keep me") {
			t.Errorf("--clear left the old text:\n%s", after)
		}
	}
}

func TestRunTicketsSection_VerifiedUnknownKeyRefused(t *testing.T) {
	t.Parallel()
	_, issuesDir := newAddEpic(t)
	path := filepath.Join(issuesDir, "01-a.md")
	cmdtest.WriteTicket(t, path, "01", "open", "verify")
	d := testDeps(t, nil, nil, nil)
	stories := schema.SetSection("", schema.StoriesHeading, schema.StoriesSection([]string{"Story 1", "Story 2"}))
	if err := runTicketsSection(d, path, schema.StoriesHeading, schema.Section(stories, schema.StoriesHeading), sectionOptions{}, io.Discard); err != nil {
		t.Fatalf("seed stories: %v", err)
	}
	before, _ := os.ReadFile(path)

	err := runTicketsSection(d, path, "Verified", "- Story 9 — pass @ abc\n", sectionOptions{}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "Story 9") || !strings.Contains(err.Error(), "Story 1, Story 2") {
		t.Fatalf("err = %v, want a refusal naming the bad key and the valid keys", err)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("refused write changed the ticket:\n%s", after)
	}
	if err := runTicketsSection(d, path, "Verified", "- Story 1 — pass @ abc\n", sectionOptions{}, io.Discard); err != nil {
		t.Errorf("valid key refused: %v", err)
	}
}

func TestRunTicketsSection_VerifiedBareUncheckedRefused(t *testing.T) {
	t.Parallel()
	_, issuesDir := newAddEpic(t)
	path := filepath.Join(issuesDir, "01-a.md")
	cmdtest.WriteTicket(t, path, "01", "open", "verify")
	d := testDeps(t, nil, nil, nil)
	before, _ := os.ReadFile(path)

	err := runTicketsSection(d, path, "Verified", "- Story 1 — unchecked @ abc\n", sectionOptions{}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "Story 1") || !strings.Contains(err.Error(), schema.VerifiedLineFormat) {
		t.Fatalf("err = %v, want a refusal naming the unit and the line format", err)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("refused write changed the ticket:\n%s", after)
	}
}

const seedTable = "| story | verdict |\n| --- | --- |\n| 3 | pass |\n| 34 | fail |\n\n### Summary\n\nran it\n"

func TestRunTicketsSection_TableDroppedRowRefused(t *testing.T) {
	t.Parallel()
	_, issuesDir := newAddEpic(t)
	path := filepath.Join(issuesDir, "01-a.md")
	cmdtest.WriteTicket(t, path, "01", "open", "verify")
	d := testDeps(t, nil, nil, nil)
	write := func(content string, opts sectionOptions) error {
		return runTicketsSection(d, path, "Table", content, opts, io.Discard)
	}
	if err := write(seedTable, sectionOptions{}); err != nil {
		t.Fatalf("seed table: %v", err)
	}
	before, _ := os.ReadFile(path)

	for name, err := range map[string]error{
		"replace": write("| story | verdict |\n| --- | --- |\n| 3 | pass |\n\nStories 3 to 34 pass.\n", sectionOptions{}),
		"clear":   write("", sectionOptions{Clear: true}),
	} {
		if err == nil || !strings.Contains(err.Error(), "34") {
			t.Errorf("%s: err = %v, want a refusal naming row 34", name, err)
		}
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("refused write changed the ticket:\n%s", after)
	}

	if err := write("| story | verdict |\n| --- | --- |\n| 3 | pass |\n| 34 | pass |\n| 35 | new |\n", sectionOptions{}); err != nil {
		t.Errorf("changed verdict and new row refused: %v", err)
	}
	if err := write("| 36 | appended |\n", sectionOptions{Append: true}); err != nil {
		t.Errorf("append refused: %v", err)
	}
}

func TestRunTicketsSection_TableOnOtherTypeUnchecked(t *testing.T) {
	t.Parallel()
	_, issuesDir := newAddEpic(t)
	path := filepath.Join(issuesDir, "01-a.md")
	cmdtest.WriteTicket(t, path, "01", "open", "implement")
	d := testDeps(t, nil, nil, nil)
	if err := runTicketsSection(d, path, "Table", seedTable, sectionOptions{}, io.Discard); err != nil {
		t.Fatalf("seed table: %v", err)
	}
	if err := runTicketsSection(d, path, "Table", "", sectionOptions{Clear: true}, io.Discard); err != nil {
		t.Errorf("clear on an implement ticket refused: %v", err)
	}
}

func TestTicketsSection_FlagAsContent(t *testing.T) {
	t.Parallel()
	for value, wantHelp := range map[string]bool{
		"-h": true, "--help": true, "--clear": false, "--append": false, "--json": false,
		"--exists": false, "--bogus=x": false,
	} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()
			_, issuesDir := newAddEpic(t)
			path := filepath.Join(issuesDir, "01-a.md")
			cmdtest.WriteTicket(t, path, "01", "open", "implement")
			before, _ := os.ReadFile(path)

			out, err := runIn(t, issuesDir, "tickets", "section", path, "Notes", value)
			if wantHelp {
				if err != nil || !strings.Contains(out, "Usage:") {
					t.Errorf("err = %v, out = %q, want help", err, out)
				}
			} else if err == nil || !strings.Contains(err.Error(), "stdin") {
				t.Errorf("err = %v, want a refusal naming stdin", err)
			}
			const existsHint = "gx tickets show <addr> --section <heading> --exists"
			if value == "--exists" && (err == nil || !strings.Contains(err.Error(), existsHint)) {
				t.Errorf("err = %v, want it to name %q", err, existsHint)
			}
			if after, _ := os.ReadFile(path); string(after) != string(before) {
				t.Errorf("ticket changed:\n%s", after)
			}

			d := testDeps(t, nil, nil, nil)
			d.Stdin = strings.NewReader(value)
			if err := execute(t, []string{"tickets", "section", path, "Notes", "-"}, d); err != nil {
				t.Fatalf("stdin write: %v", err)
			}
			if after, _ := os.ReadFile(path); !strings.Contains(string(after), "## Notes\n\n"+value+"\n") {
				t.Errorf("stdin content not written:\n%s", after)
			}
		})
	}
}

func TestTicketsSection_ListContentWrites(t *testing.T) {
	t.Parallel()
	_, issuesDir := newAddEpic(t)
	path := filepath.Join(issuesDir, "01-a.md")
	cmdtest.WriteTicket(t, path, "01", "open", "implement")
	if _, err := runIn(t, issuesDir, "tickets", "section", path, "Notes", "- item"); err != nil {
		t.Fatalf("section: %v", err)
	}
	if after, _ := os.ReadFile(path); !strings.Contains(string(after), "## Notes\n\n- item\n") {
		t.Errorf("list not written:\n%s", after)
	}
}

func TestTicketsSection_MisplacedArgsRefused(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"flag as heading":       {[]string{"--append", "Notes"}, "before the address"},
		"flag as heading, read": {[]string{"--exists"}, "gx tickets show"},
		"four args":             {[]string{"Notes", "--append", "-"}, "before the address"},
		"unquoted heading":      {[]string{"Spec", "deviations", "text"}, "must be quoted"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, issuesDir := newAddEpic(t)
			path := filepath.Join(issuesDir, "01-a.md")
			cmdtest.WriteTicket(t, path, "01", "open", "implement")
			before, _ := os.ReadFile(path)

			_, err := runIn(t, issuesDir, append([]string{"tickets", "section", path}, tc.args...)...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to name %q", err, tc.want)
			}
			if after, _ := os.ReadFile(path); string(after) != string(before) {
				t.Errorf("ticket changed:\n%s", after)
			}
		})
	}
}

func TestTicketsSection_HelpAfterAddress(t *testing.T) {
	t.Parallel()
	_, issuesDir := newAddEpic(t)
	path := filepath.Join(issuesDir, "01-a.md")
	cmdtest.WriteTicket(t, path, "01", "open", "implement")
	out, err := runIn(t, issuesDir, "tickets", "section", path, "--help")
	// The newline after the content pins that no trailing [flags] follows it.
	if err != nil || !strings.Contains(out, "section [flags] <addr|path> <heading> [<content|->]\n") || !strings.Contains(out, "gx tickets section --append <addr> <heading> -") {
		t.Errorf("err = %v, out = %q, want help with flags before the address", err, out)
	}
}

func TestTicketsAdd_HelpSaysWhereTheTitleComes(t *testing.T) {
	t.Parallel()
	_, issuesDir := newAddEpic(t)
	out, _ := runIn(t, issuesDir, "tickets", "add", "--help")
	for _, want := range []string{"# ", "no --title flag", "--slug"} {
		if !strings.Contains(out, want) {
			t.Errorf("help lacks %q:\n%s", want, out)
		}
	}
}

func TestTicketsSection_DashContentWrites(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"---", "-- note", "--flag in a sentence", "--a\nsecond line"} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()
			_, issuesDir := newAddEpic(t)
			path := filepath.Join(issuesDir, "01-a.md")
			cmdtest.WriteTicket(t, path, "01", "open", "implement")
			if _, err := runIn(t, issuesDir, "tickets", "section", path, "Notes", value); err != nil {
				t.Fatalf("section: %v", err)
			}
			if after, _ := os.ReadFile(path); !strings.Contains(string(after), "## Notes\n\n"+value+"\n") {
				t.Errorf("content not written:\n%s", after)
			}
		})
	}
}

func TestExecute_TicketsSection_BareEpicSlug(t *testing.T) {
	repo, project := cmdtest.SetupShowProject(t)

	if _, err := runIn(t, repo, "tickets", "section", "epic", "Notes", "seen again"); err != nil {
		t.Fatalf("section: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(project, "epic", "ticket.md")); !strings.Contains(string(got), "## Notes\n\nseen again") {
		t.Errorf("epic ticket.md has no section:\n%s", got)
	}
	for _, a := range [][]string{{"section", "--clear", "epic", "Decisions so far"}, {"show", "epic", "--section", "Decisions so far"}, {"section", "--append", "epic", "Decisions so far", "- first"}} {
		if _, err := runIn(t, repo, append([]string{"tickets"}, a...)...); err != nil {
			t.Fatalf("%v: %v", a, err)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(project, "epic", "ticket.md")); !strings.Contains(string(got), "## Decisions so far\n\n- first") {
		t.Errorf("append did not land under the cleared heading:\n%s", got)
	}
}

func TestRunTicketsSection_Append(t *testing.T) {
	t.Parallel()
	_, issuesDir := newAddEpic(t)
	path := filepath.Join(issuesDir, "01-a.md")
	cmdtest.WriteTicket(t, path, "01", "open", "implement")
	d := testDeps(t, nil, nil, nil)

	// A missing section is created with the appended content.
	if err := runTicketsSection(d, path, "Evidence", "first\n", sectionOptions{Append: true}, io.Discard); err != nil {
		t.Fatalf("append to missing: %v", err)
	}
	if err := runTicketsSection(d, path, "Evidence", "second\n", sectionOptions{Append: true}, io.Discard); err != nil {
		t.Fatalf("append: %v", err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "## Evidence\n\nfirst\n\nsecond\n") {
		t.Errorf("append did not keep old text:\n%s", raw)
	}
	if _, err := schema.ParseTicket(path); err != nil {
		t.Errorf("ticket invalid after append: %v", err)
	}

	before := raw
	err := runTicketsSection(d, path, "Evidence", " \n", sectionOptions{Append: true}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "--clear") {
		t.Errorf("blank append: err = %v, want a refusal naming --clear", err)
	}
	err = execute(t, []string{"tickets", "section", "--append", "--clear", path, "Evidence"}, d)
	if err == nil || !strings.Contains(err.Error(), "[append clear]") {
		t.Errorf("--append --clear: err = %v, want a refusal", err)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("refused calls changed the ticket:\n%s", after)
	}
}
