package ticketsflow

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func TestCompleteEpicNames_ListsEpicsExcludingDotDirectories(t *testing.T) {
	store := isolateTicketStore(t)
	repoDir := testutil.TempRepo(t)
	project := addProject(t, store, "mine", repoDir)
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, "bugs-05"))
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, "widget-epic"))
	testutil.Mkdir(t, filepath.Join(project, ".archive"))

	names, err := ticketref.CompleteEpicNames(config.DirsFrom(envFor(t)), repoDir)
	if err != nil {
		t.Fatalf("CompleteEpicNames: %v", err)
	}

	want := map[string]bool{"bugs-05": true, "widget-epic": true}
	if len(names) != len(want) {
		t.Fatalf("names = %v, want exactly %v", names, want)
	}
	for _, name := range names {
		if !want[name] {
			t.Errorf("unexpected epic name %q in completion list", name)
		}
	}
}

func TestRunTicketsEnsureCodeReview_NoopWhenCodeReviewTicketExists(t *testing.T) {
	t.Parallel()
	scratchDir := t.TempDir()
	epicPath := filepath.Join(scratchDir, "widget-epic")
	issuesDir := filepath.Join(epicPath, "issues")
	if err := os.MkdirAll(issuesDir, 0755); err != nil {
		t.Fatalf("mkdir issues: %v", err)
	}
	writeTicket(t, filepath.Join(issuesDir, "01-do-thing.md"), "01", "done", "implement")
	writeTicket(t, filepath.Join(issuesDir, "02-review.md"), "02", "open", "code-review")

	var stdout bytes.Buffer
	if err := runTicketsEnsureCodeReview(epicPath, &stdout); err != nil {
		t.Fatalf("runTicketsEnsureCodeReview: %v", err)
	}

	entries, err := os.ReadDir(issuesDir)
	if err != nil {
		t.Fatalf("read issues dir: %v", err)
	}
	if len(entries) != 2 {
		t.Errorf("issues dir has %d entries, want 2 (no stub written)", len(entries))
	}
	if !strings.Contains(stdout.String(), "already has a code-review ticket") {
		t.Errorf("stdout = %q, want it to mention the existing code-review ticket", stdout.String())
	}
}

func TestRunTicketsEnsureCodeReview_CreatesValidStubWhenNoneExists(t *testing.T) {
	t.Parallel()
	scratchDir := t.TempDir()
	epicPath := filepath.Join(scratchDir, "widget-epic")
	issuesDir := filepath.Join(epicPath, "issues")
	if err := os.MkdirAll(issuesDir, 0755); err != nil {
		t.Fatalf("mkdir issues: %v", err)
	}
	writeTicket(t, filepath.Join(issuesDir, "01-do-thing.md"), "01", "done", "implement")
	writeTicket(t, filepath.Join(issuesDir, "03-do-other-thing.md"), "03", "done", "implement")

	var stdout bytes.Buffer
	if err := runTicketsEnsureCodeReview(epicPath, &stdout); err != nil {
		t.Fatalf("runTicketsEnsureCodeReview: %v", err)
	}

	stubPath := filepath.Join(issuesDir, "04-code-review.md")
	ticket, err := schema.ParseTicket(stubPath)
	if err != nil {
		t.Fatalf("stub ticket %s failed validate: %v", stubPath, err)
	}
	if ticket.Type != schema.TypeCodeReview {
		t.Errorf("stub ticket type = %q, want %q", ticket.Type, schema.TypeCodeReview)
	}
	if ticket.Status != schema.StatusOpen {
		t.Errorf("stub ticket status = %q, want %q", ticket.Status, schema.StatusOpen)
	}
	if ticket.ID != "04" {
		t.Errorf("stub ticket id = %q, want next sequential id 04", ticket.ID)
	}
	if ticket.CreatedAt.IsZero() {
		t.Error("stub ticket has no created_at")
	}
	wantAddr := tickets.ProjectName(scratchDir) + ":widget-epic/04"
	if ticket.OriginalAddress.String() != wantAddr {
		t.Errorf("stub original_address = %q, want %q", ticket.OriginalAddress, wantAddr)
	}
}

func TestExecute_TicketsEnsureCodeReview_StubLandsInStore(t *testing.T) {
	store := isolateTicketStore(t)
	repoDir := testutil.TempRepo(t)
	project := addProject(t, store, "mine", repoDir)
	issuesDir := filepath.Join(project, "widget-epic", "issues")
	testutil.Mkdir(t, issuesDir)
	writeTicket(t, filepath.Join(issuesDir, "01-do-thing.md"), "01", "done", "implement")

	if _, err := runIn(t, repoDir, "tickets", "ensure-code-review", "widget-epic"); err != nil {
		t.Fatalf("ensure-code-review: %v", err)
	}

	if _, err := schema.ParseTicket(filepath.Join(issuesDir, "02-code-review.md")); err != nil {
		t.Fatalf("stub not written inside the store: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repoDir, ".scratch")); !os.IsNotExist(err) {
		t.Errorf("legacy .scratch dir was touched: %v", err)
	}
}

func TestRunTicketsEnsureVerify_CreatesOneValidStubThenNoops(t *testing.T) {
	t.Parallel()
	epicPath := filepath.Join(t.TempDir(), "widget-epic")
	issuesDir := filepath.Join(epicPath, "issues")
	if err := os.MkdirAll(issuesDir, 0755); err != nil {
		t.Fatalf("mkdir issues: %v", err)
	}
	writeTicket(t, filepath.Join(issuesDir, "01-do-thing.md"), "01", "done", "implement")

	var stdout bytes.Buffer
	if err := runTicketsEnsureVerify(epicPath, &stdout); err != nil {
		t.Fatalf("first run: %v", err)
	}
	ticket, err := schema.ParseTicket(filepath.Join(issuesDir, "02-verify.md"))
	if err != nil {
		t.Fatalf("stub failed validate: %v", err)
	}
	if ticket.Type != schema.TypeVerify || !ticket.IsCommitless() {
		t.Errorf("stub type = %q commitless = %v, want commitless verify", ticket.Type, ticket.IsCommitless())
	}

	stdout.Reset()
	if err := runTicketsEnsureVerify(epicPath, &stdout); err != nil {
		t.Fatalf("second run: %v", err)
	}
	entries, _ := os.ReadDir(issuesDir)
	if len(entries) != 2 {
		t.Errorf("issues dir has %d entries, want 2 (second run is a no-op)", len(entries))
	}
	if !strings.Contains(stdout.String(), "already has a verify ticket") {
		t.Errorf("stdout = %q, want it to mention the existing verify ticket", stdout.String())
	}
}

func TestRunTicketsEnsureVerify_StubGetsSeventyKBudget(t *testing.T) {
	t.Parallel()
	epicPath := filepath.Join(t.TempDir(), "widget-epic")
	writeDoneImplTicket(t, epicPath)

	if err := runTicketsEnsureVerify(epicPath, io.Discard); err != nil {
		t.Fatal(err)
	}
	ticket, err := schema.ParseTicket(filepath.Join(epicPath, "issues", "02-verify.md"))
	if err != nil {
		t.Fatal(err)
	}
	if ticket.ExpectedContextWindow != 70000 {
		t.Errorf("expected_context_window = %d, want 70000", ticket.ExpectedContextWindow)
	}
}

func TestRunTicketsEnsureCodeReview_BudgetScalesWithCodeTickets(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		implement int
		budget    int
	}{
		{"none", 0, 30000},
		{"a few", 3, 36000},
		{"capped", 40, 80000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			epicPath := filepath.Join(t.TempDir(), "widget-epic")
			issues := filepath.Join(epicPath, "issues")
			if err := os.MkdirAll(issues, 0755); err != nil {
				t.Fatal(err)
			}
			// Tickets that change no code never count.
			writeTicket(t, filepath.Join(issues, "01-verify.md"), "01", "done", "verify")
			writeTicket(t, filepath.Join(issues, "02-merge.md"), "02", "done", "merge")
			writeTicket(t, filepath.Join(issues, "03-dropped.md"), "03", "cancelled", "implement")
			for i := range tc.implement {
				id := fmt.Sprintf("%02d", i+4)
				writeTicket(t, filepath.Join(issues, id+"-do.md"), id, "done", "implement")
			}

			if err := runTicketsEnsureCodeReview(epicPath, io.Discard); err != nil {
				t.Fatal(err)
			}
			matches, err := filepath.Glob(filepath.Join(issues, "*-code-review.md"))
			if err != nil || len(matches) != 1 {
				t.Fatalf("code-review stubs = %v, %v, want one", matches, err)
			}
			ticket, err := schema.ParseTicket(matches[0])
			if err != nil {
				t.Fatal(err)
			}
			if ticket.ExpectedContextWindow != tc.budget {
				t.Errorf("expected_context_window = %d, want %d", ticket.ExpectedContextWindow, tc.budget)
			}
		})
	}
}

func TestExecute_TicketsEnsureVerify_BodyNamesRepoSpecWithOrWithoutImplSuffix(t *testing.T) {
	store := isolateTicketStore(t)
	repoDir := testutil.TempRepo(t)
	project := addProject(t, store, "mine", repoDir)
	if err := os.MkdirAll(filepath.Join(repoDir, "docs", "specs"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "docs", "specs", "widget.md"), []byte("# spec\n"), 0644); err != nil {
		t.Fatal(err)
	}
	writeMapDesign(t, project, "widget", "widget-impl", "widget-part-2")
	for _, epic := range []string{"widget-impl", "widget-part-2", "widget", "other-impl"} {
		writeDoneImplTicket(t, filepath.Join(project, epic))
	}

	for epic, wantSpec := range map[string]bool{"widget-impl": true, "widget-part-2": true, "widget": true, "other-impl": false} {
		if _, err := runIn(t, repoDir, "tickets", "ensure-verify", epic); err != nil {
			t.Fatalf("ensure-verify %s: %v", epic, err)
		}
		body, err := os.ReadFile(filepath.Join(project, epic, "issues", "02-verify.md"))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(body), "docs/specs/widget.md"); got != wantSpec {
			t.Errorf("%s: body names repo spec = %v, want %v\n%s", epic, got, wantSpec, body)
		}
		if !wantSpec && strings.Contains(string(body), "Spec:") {
			t.Errorf("%s: body names a spec but none exists\n%s", epic, body)
		}
	}
}

func TestRunTicketsEnsureVerify_BodyNamesEpicOwnSpecMd(t *testing.T) {
	t.Parallel()
	epicPath := filepath.Join(t.TempDir(), "widget-epic")
	writeDoneImplTicket(t, epicPath)
	if err := os.WriteFile(filepath.Join(epicPath, "spec.md"), []byte("# spec\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := runTicketsEnsureVerify(epicPath, io.Discard); err != nil {
		t.Fatal(err)
	}

	body, err := os.ReadFile(filepath.Join(epicPath, "issues", "02-verify.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), filepath.Join(epicPath, "spec.md")) {
		t.Errorf("body does not name the epic's spec.md\n%s", body)
	}
}

func TestExecute_TicketsEnsureCodeReview_BodyNamesSpecAndCommitPrefix(t *testing.T) {
	store := isolateTicketStore(t)
	repoDir := testutil.TempRepo(t)
	project := addProject(t, store, "mine", repoDir)
	if err := os.MkdirAll(filepath.Join(repoDir, "docs", "specs"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "docs", "specs", "widget.md"), []byte("# spec\n"), 0644); err != nil {
		t.Fatal(err)
	}
	writeMapDesign(t, project, "widget", "widget-impl", "widget-part-2")
	for _, epic := range []string{"widget-impl", "widget-part-2", "other-impl"} {
		writeDoneImplTicket(t, filepath.Join(project, epic))
	}

	for epic, wantSpec := range map[string]bool{"widget-impl": true, "widget-part-2": true, "other-impl": false} {
		if _, err := runIn(t, repoDir, "tickets", "ensure-code-review", epic); err != nil {
			t.Fatalf("ensure-code-review %s: %v", epic, err)
		}
		raw, err := os.ReadFile(filepath.Join(project, epic, "issues", "02-code-review.md"))
		if err != nil {
			t.Fatal(err)
		}
		body := string(raw)
		if got := strings.Contains(body, "docs/specs/widget.md"); got != wantSpec {
			t.Errorf("%s: body names repo spec = %v, want %v\n%s", epic, got, wantSpec, body)
		}
		if !strings.Contains(body, "`"+epic+"/`") {
			t.Errorf("%s: body does not name the commit subject prefix\n%s", epic, body)
		}
	}
}

// writeDoneImplTicket gives epicPath one done implement ticket, creating its
// issues dir.
func writeDoneImplTicket(t *testing.T, epicPath string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(epicPath, "issues"), 0755); err != nil {
		t.Fatal(err)
	}
	writeTicket(t, filepath.Join(epicPath, "issues", "01-do-thing.md"), "01", "done", "implement")
}

// writeTicket writes a minimal valid ticket fixture with the given id,
// status, and type.
func writeTicket(t *testing.T, path, id, status, ticketType string) {
	t.Helper()
	ensureIssueEpic(t, path)
	content := "---\nid: \"" + id + "\"\nstatus: " + status + "\ntype: " + ticketType + "\n---\n\n# " + id + "\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write ticket %s: %v", path, err)
	}
}
