package recovery

import (
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func investigateReport(class string) string {
	return "\n# 02 — Investigate 01\n\n## Result\n\n### Observed\n\nIt spun.\n\n### Evidence\n\nlog line\n\n### Diagnosis\n\nA loop.\n\n### Proposal\n\n" + class + ": add a rule\n"
}

// mergedInvestigation writes an investigate ticket carrying body into a fresh
// store and returns the recovery, the store and the ticket's address and path.
func mergedInvestigation(t *testing.T, body string, followUps string) (*Recovery, string, tickets.Address, string) {
	t.Helper()
	store := t.TempDir()
	epicPath := filepath.Join(store, "proj", "epic-a")
	if err := os.MkdirAll(filepath.Join(epicPath, "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.EnsureEpicTicketMD(t, epicPath)
	if err := os.WriteFile(filepath.Join(store, "proj", "project.json"), []byte(`{"repo":"/x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	parent := schema.TicketID("01")
	out, err := schema.MarshalTicket(schema.Ticket{ID: "02", Status: schema.StatusDone, Type: schema.TypeInvestigate, Parent: &parent}, body)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(epicPath, "issues", "02-investigate.md")
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	env := projects.Env{TicketStore: store}
	var set settings.Holder
	set.Store(&settings.Settings{RecoverySettings: config.RecoveryConfig{FollowUps: followUps}})
	s := New(Deps{Log: log, Settings: &set, Projects: projects.NewRegistry(func() projects.Env { return env }, log, nil, &set, nil, nil, nil)})
	return s, store, tickets.Address{Project: "proj", Epic: "epic-a", ID: "02"}, path
}

// failureWordings is each failure that starts an investigation, with the first
// line today's investigate ticket opens with and the one older tickets carry.
var failureWordings = []struct {
	typ       events.Type
	kind      events.Kind
	id        string
	line, old string
}{
	{events.Paused, events.IterationError, "01", "Ticket 01 paused (iteration-error)", "Ticket 01 paused with paused (iteration-error)"},
	{events.Deadlocked, events.AllPaused, "", "Epic epic-a deadlocked (all-paused)", "Epic epic-a is deadlocked (all-paused)"},
	{events.BackgroundTaskGateHeld, events.BackgroundTaskGate, "01", "Ticket 01 held at the background-task gate (background-task-gate)", "Ticket 01 paused with background-task-gate-held (background-task-gate)"},
	{events.TicketGraphDefect, events.ParentDefect, "01", "Ticket 01 has a ticket-graph defect (parent-defect)", "Ticket 01 paused with ticket-graph-defect (parent-defect)"},
}

// misleadingReason reads like another failure line, which must not be matched.
const misleadingReason = "Ticket 09 paused with x (y): boom"

func TestDedupeKey_OldAndNewWordingGiveTheSameKey(t *testing.T) {
	t.Parallel()
	for _, w := range failureWordings {
		t.Run(string(w.typ), func(t *testing.T) {
			want := string(w.typ) + "/" + string(w.kind) + "/" + proposalCatalogEntry
			for _, line := range []string{w.line, w.old} {
				raw := "\n## What to build\n\n" + line + ": " + misleadingReason + "\n"
				if got := dedupeKey(raw, proposalCatalogEntry); got != want {
					t.Errorf("dedupeKey(%q) = %q, want %q", line, got, want)
				}
			}
		})
	}
}

func TestDedupeKey_IgnoresAFailureLineInsideTheReason(t *testing.T) {
	t.Parallel()
	raw := "\n## What to build\n\nSomething else: " + misleadingReason + "\n\n" + misleadingReason + "\n"
	if got := dedupeKey(raw, proposalCatalogEntry); got != proposalCatalogEntry {
		t.Errorf("dedupeKey = %q, want the class alone", got)
	}
}

func TestWriteInvestigateTicket_FirstLineNamesTheFailureAndDedupes(t *testing.T) {
	t.Parallel()
	for _, w := range failureWordings {
		t.Run(string(w.typ), func(t *testing.T) {
			_, store, addr, _ := mergedInvestigation(t, investigateReport(proposalCatalogEntry), "proj:follow-ups")
			ref := queue.TicketRef{
				Addr:       tickets.Address{Project: addr.Project, Epic: addr.Epic, ID: w.id},
				ProjectDir: filepath.Join(store, addr.Project),
			}
			path, _, err := writeInvestigateTicket(ref, recovery.Failure{Type: w.typ, Kind: w.kind, Reason: misleadingReason}, "entry")
			if err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if want := "## What to build\n\n" + w.line + ": " + misleadingReason + "\n"; !strings.Contains(string(raw), want) {
				t.Errorf("ticket = %q, want %q", raw, want)
			}
			want := string(w.typ) + "/" + string(w.kind) + "/" + proposalCatalogEntry
			if got := dedupeKey(string(raw), proposalCatalogEntry); got != want {
				t.Errorf("dedupeKey = %q, want %q", got, want)
			}
		})
	}
}

func TestFileFollowUp_CatalogEntryFilesADraftResearchTicketAndCreatesTheEpicDraft(t *testing.T) {
	t.Parallel()
	for _, class := range []string{proposalCatalogEntry, proposalOrchestratorFix} {
		t.Run(class, func(t *testing.T) {
			s, store, addr, path := mergedInvestigation(t, investigateReport(class), "proj:follow-ups")
			s.FileFollowUp(addr, path)

			epicPath := filepath.Join(store, "proj", "follow-ups")
			epics, err := tickets.Load(filepath.Join(store, "proj"))
			if err != nil {
				t.Fatal(err)
			}
			var got *tickets.Epic
			for i := range epics {
				if epics[i].Name == "follow-ups" {
					got = &epics[i]
				}
			}
			if got == nil || got.Status != string(schema.StatusDraft) || len(got.Tickets) != 1 {
				t.Fatalf("follow-ups epic = %+v, want a draft epic with one ticket", got)
			}
			tk := got.Tickets[0]
			if tk.Type != string(schema.TypeResearch) || tk.Status != string(schema.StatusDraft) || tk.UrgentMark != (schema.UrgentMark{}) {
				t.Errorf("ticket = %s/%s %+v, want draft research, never marked", tk.Status, tk.Type, tk.UrgentMark)
			}
			if _, err := os.Stat(epicPath); err != nil {
				t.Error(err)
			}
			if tk.CreatedAt.IsZero() || tk.OriginalAddress.String() != "proj:follow-ups/"+tk.Identifier {
				t.Errorf("created_at = %v, original_address = %q, want a stamp and proj:follow-ups/%s", tk.CreatedAt, tk.OriginalAddress, tk.Identifier)
			}
		})
	}
}

func TestEnsureDraftEpic_ExistingDirWithoutTicketMDBecomesValid(t *testing.T) {
	t.Parallel()
	projectDir := t.TempDir()
	epicPath := filepath.Join(projectDir, "follow-ups")
	testutil.Mkdir(t, epicPath)

	if err := EnsureDraftEpic(epicPath); err != nil {
		t.Fatal(err)
	}

	if err := tickets.ValidateProject(projectDir); err != nil {
		t.Errorf("ValidateProject: %v", err)
	}
	epics, err := tickets.Load(projectDir)
	if err != nil || len(epics) != 1 || epics[0].Status != string(schema.StatusDraft) {
		t.Errorf("Load = %+v, %v; want one draft epic", epics, err)
	}
}

func followUpTickets(t *testing.T, store string) []tickets.Ticket {
	t.Helper()
	epics, err := tickets.Load(filepath.Join(store, "proj"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range epics {
		if e.Name == "follow-ups" {
			return e.Tickets
		}
	}
	return nil
}

func TestFileFollowUp_SecondIdenticalReportAddsAnOccurrenceLine(t *testing.T) {
	t.Parallel()
	s, store, addr, path := mergedInvestigation(t, investigateReport(proposalCatalogEntry), "proj:follow-ups")
	s.FileFollowUp(addr, path)
	s.FileFollowUp(addr, path)

	got := followUpTickets(t, store)
	if len(got) != 1 {
		t.Fatalf("follow-ups has %d tickets, want 1", len(got))
	}
	raw, err := os.ReadFile(got[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	_, body, hasFM := schema.SplitFrontmatter(string(raw))
	if !hasFM {
		t.Fatalf("no frontmatter:\n%s", raw)
	}
	if !strings.Contains(schema.Section(body, "Evidence"), "Seen again in proj:epic-a/02") {
		t.Errorf("Evidence has no seen-again entry:\n%s", raw)
	}
	for _, h := range []string{"Source", "Problem", "Evidence", "Suggested fix"} {
		if schema.Section(body, h) == "" {
			t.Errorf("follow-up has no ## %s section", h)
		}
	}
	if tk, perr := schema.ParseTicket(got[0].Path); perr != nil || tk.Category != schema.CategoryBug {
		t.Errorf("category = %q, %v; want bug", tk.Category, perr)
	}
}

func TestFileFollowUp_DifferentClassIsNotADuplicate(t *testing.T) {
	t.Parallel()
	s, store, addr, path := mergedInvestigation(t, investigateReport(proposalCatalogEntry), "proj:follow-ups")
	s.FileFollowUp(addr, path)
	_, _, _, other := mergedInvestigation(t, investigateReport(proposalOrchestratorFix), "proj:follow-ups")
	raw, err := os.ReadFile(other)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	s.FileFollowUp(addr, path)

	if got := followUpTickets(t, store); len(got) != 2 {
		t.Errorf("follow-ups has %d tickets, want 2", len(got))
	}
}

func TestFileFollowUp_MissingProjectFilesNothingAndDoesNotFail(t *testing.T) {
	t.Parallel()
	s, store, addr, path := mergedInvestigation(t, investigateReport(proposalCatalogEntry), "nowhere:follow-ups")
	s.FileFollowUp(addr, path)
	if got := followUpTickets(t, store); got != nil {
		t.Errorf("filed %d tickets with no follow-ups project", len(got))
	}
}

func TestFileFollowUp_HumanOnlyFilesNothing(t *testing.T) {
	t.Parallel()
	s, store, addr, path := mergedInvestigation(t, investigateReport(proposalHumanOnly), "proj:follow-ups")
	s.FileFollowUp(addr, path)
	if _, err := os.Stat(filepath.Join(store, "proj", "follow-ups")); !os.IsNotExist(err) {
		t.Errorf("follow-ups epic exists after a human-only report: %v", err)
	}
}

func TestWriteFollowUp_GuardBodyAndDedupeKey(t *testing.T) {
	t.Parallel()
	s, store, _, _ := mergedInvestigation(t, investigateReport(proposalCatalogEntry), "proj:follow-ups")
	first := tickets.Address{Project: "proj", Epic: "epic-a", ID: "03"}
	second := tickets.Address{Project: "proj", Epic: "epic-a", ID: "04"}
	spec := ticketwrite.FollowUp{Slug: "guard", Title: "Guard fired", Source: "Source text.", Problem: "Problem text.", SuggestedFix: "Fix text.", Key: "guard/a"}

	if _, err := s.WriteFollowUp(first, spec); err != nil {
		t.Fatal(err)
	}
	got := followUpTickets(t, store)
	if len(got) != 1 {
		t.Fatalf("follow-ups has %d tickets, want 1", len(got))
	}
	raw, err := os.ReadFile(got[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ := schema.SplitFrontmatter(string(raw))
	for h, want := range map[string]string{"Source": "Source text.", "Problem": "Problem text.", "Suggested fix": "Fix text."} {
		if g := strings.TrimSpace(schema.Section(body, h)); g != want {
			t.Errorf("## %s = %q, want %q", h, g, want)
		}
	}
	if !strings.Contains(schema.Section(body, "Evidence"), "Dedupe key: guard/a") {
		t.Errorf("Evidence has no dedupe key:\n%s", raw)
	}

	if _, err := s.WriteFollowUp(second, spec); err != nil {
		t.Fatal(err)
	}
	if got = followUpTickets(t, store); len(got) != 1 {
		t.Fatalf("same key filed a second draft: %d tickets", len(got))
	}
	raw, _ = os.ReadFile(got[0].Path)
	if n := strings.Count(string(raw), "Seen again in proj:epic-a/04"); n != 1 {
		t.Errorf("seen-again lines naming 04 = %d, want 1:\n%s", n, raw)
	}

	spec.Key = "guard/b"
	if _, err := s.WriteFollowUp(second, spec); err != nil {
		t.Fatal(err)
	}
	if got = followUpTickets(t, store); len(got) != 2 {
		t.Errorf("other key: %d tickets, want 2", len(got))
	}
}

func TestWriteFollowUp_RecordsTheTicketsEpicAsTheSourceEpic(t *testing.T) {
	t.Parallel()
	s, store, _, _ := mergedInvestigation(t, investigateReport(proposalCatalogEntry), "proj:follow-ups")
	spec := ticketwrite.FollowUp{Slug: "guard", Title: "Guard fired", Source: "S.", Problem: "P.", SuggestedFix: "F.", Key: "guard/a"}
	spec2 := spec
	spec2.Slug, spec2.Key = "other", "guard/b"
	if _, err := s.WriteFollowUp(tickets.Address{Project: "proj", Epic: "epic-a", ID: "03"}, spec); err != nil {
		t.Fatal(err)
	}
	// A ticket of another project files into the configured epic and still names its own epic.
	if _, err := s.WriteFollowUp(tickets.Address{Project: "other", Epic: "epic-b", ID: "01"}, spec2); err != nil {
		t.Fatal(err)
	}

	got := map[string][]string{}
	for _, tk := range followUpTickets(t, store) {
		parsed, err := schema.ParseTicket(tk.Path)
		if err != nil {
			t.Fatal(err)
		}
		got[strings.TrimSuffix(filepath.Base(tk.Path), ".md")] = parsed.SourceEpics
	}
	if want := map[string][]string{"01-guard": {"proj:epic-a"}, "02-other": {"other:epic-b"}}; !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("source epics by follow-up = %v, want %v", got, want)
	}
}

func TestWriteFollowUp_RecordsNoSourceEpicForAnEpicThatLandsNoCode(t *testing.T) {
	t.Parallel()
	for _, epic := range []string{tickets.OneOffsEpic, tickets.FollowUpsEpic, "later"} {
		t.Run(epic, func(t *testing.T) {
			t.Parallel()
			s, store, _, _ := mergedInvestigation(t, investigateReport(proposalCatalogEntry), "proj:follow-ups")
			backlog := filepath.Join(store, "proj", "later")
			testutil.Mkdir(t, backlog)
			testutil.WriteFile(t, backlog, "ticket.md", "---\nkind: backlog\n---\n")
			spec := ticketwrite.FollowUp{Slug: "guard", Title: "Guard fired", Source: "S.", Problem: "P.", SuggestedFix: "F.", Key: "guard/a"}

			path, err := s.WriteFollowUp(tickets.Address{Project: "proj", Epic: epic, ID: "03"}, spec)
			if err != nil {
				t.Fatal(err)
			}
			if parsed, err := schema.ParseTicket(path); err != nil || len(parsed.SourceEpics) != 0 {
				t.Errorf("source epics = %q, %v; want none", parsed.SourceEpics, err)
			}
		})
	}
}

func TestFileBrokenRule_RecordsNoSourceEpic(t *testing.T) {
	t.Parallel()
	s, store, _, _ := mergedInvestigation(t, investigateReport(proposalCatalogEntry), "proj:follow-ups")
	if err := s.FileBrokenRule(brokenRule("rule-a", "v")); err != nil {
		t.Fatal(err)
	}
	got := followUpTickets(t, store)
	if len(got) != 1 {
		t.Fatalf("follow-ups has %d tickets, want 1", len(got))
	}
	if parsed, err := schema.ParseTicket(got[0].Path); err != nil || len(parsed.SourceEpics) != 0 {
		t.Errorf("source epics = %q, %v; want none", parsed.SourceEpics, err)
	}
}

func TestWriteFollowUpIn_FilesIntoTheGivenEpicNotTheConfiguredOne(t *testing.T) {
	t.Parallel()
	_, store, _, _ := mergedInvestigation(t, investigateReport(proposalCatalogEntry), "proj:follow-ups")
	other := filepath.Join(store, "other", "follow-ups")
	from := tickets.Address{Project: "other", Epic: "epic-a", ID: "03"}
	spec := ticketwrite.FollowUp{Slug: "flaky", Title: "Flaky", Source: "S.", Problem: "P.", SuggestedFix: "F.", Key: "w/build"}
	for range 2 {
		if _, err := WriteFollowUpIn(other, from.String(), spec); err != nil {
			t.Fatal(err)
		}
	}
	got := tickets.LoadEpicAt(other).Tickets
	if len(got) != 1 {
		t.Fatalf("given epic has %d tickets, want 1 (the repeat is noted)", len(got))
	}
	raw, _ := os.ReadFile(got[0].Path)
	if !strings.Contains(string(raw), "Seen again in other:epic-a/03") {
		t.Errorf("repeat not noted:\n%s", raw)
	}
	if n := len(followUpTickets(t, store)); n != 0 {
		t.Errorf("configured epic got %d tickets, want none", n)
	}
}

func TestProposalClass_AmbiguousOrMissingFilesNothing(t *testing.T) {
	t.Parallel()
	for name, result := range map[string]string{
		"no proposal":  "Observed: it spun",
		"two classes":  "Proposal: catalog-entry or orchestrator-fix",
		"no class":     "Proposal: do something",
		"class before": "catalog-entry\nProposal: human-only",
	} {
		t.Run(name, func(t *testing.T) {
			want := ""
			if name == "class before" {
				want = proposalHumanOnly
			}
			if got := proposalClass(result); got != want {
				t.Errorf("proposalClass = %q, want %q", got, want)
			}
		})
	}
}
