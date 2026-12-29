package recovery

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func verifyNote(t *testing.T, body, head string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "01-verify.md")
	if err := os.WriteFile(path, []byte("---\ntype: verify\n---\n# T\n\n"+body), 0o644); err != nil {
		t.Fatal(err)
	}
	return VerifyResumeNote(tickets.Ticket{Type: string(schema.TypeVerify), Path: path}, head)
}

func TestVerifyResumeNote_StoriesSectionOwnsTheList(t *testing.T) {
	t.Parallel()
	stories := schema.SetSection("", schema.StoriesHeading, schema.StoriesSection([]string{"Story 1", "Story 2", "Mock states: empty"}))
	// Story 1 stands at HEAD, story 2 was recorded elsewhere, the Mock unit has no
	// entry. A unit that ## Verified lacks must not drop out of the note.
	body := schema.AppendVerified(stories, schema.VerifiedEntry{Story: "Story 1", Verdict: "pass", Commit: "head1"})
	body = schema.AppendVerified(body, schema.VerifiedEntry{Story: "Story 2", Verdict: "pass", Commit: "head0"})
	got := verifyNote(t, body, "head1")

	skipAt := strings.Index(got, "Skip these stories")
	recheckAt := strings.Index(got, "Re-check these stories")
	newAt := strings.Index(got, "Not yet checked")
	if skipAt < 0 || recheckAt < skipAt || newAt < recheckAt {
		t.Fatalf("want skip, re-check, then not-yet-checked groups:\n%s", got)
	}
	skip, recheck, unrecorded := got[skipAt:recheckAt], got[recheckAt:newAt], got[newAt:]
	if !strings.Contains(skip, "- Story 1 ") || strings.Count(got, "- Story 1 ") != 1 {
		t.Errorf("Story 1 belongs only under skip:\n%s", got)
	}
	if !strings.Contains(recheck, "- Story 2 ") || strings.Count(got, "- Story 2 ") != 1 {
		t.Errorf("Story 2 belongs only under re-check:\n%s", got)
	}
	if !strings.Contains(unrecorded, "- Mock states: empty") || strings.Count(got, "- Mock states: empty") != 1 {
		t.Errorf("the unrecorded unit belongs only under not yet checked:\n%s", got)
	}
	if !strings.Contains(got, VerifyEveryStory) {
		t.Errorf("note lacks the scope sentence:\n%s", got)
	}
}

func TestVerifyResumeNote_StoriesWithoutEntriesListsEveryUnit(t *testing.T) {
	t.Parallel()
	body := schema.SetSection("", schema.StoriesHeading, schema.StoriesSection([]string{"Story 1", "Story 2"}))
	got := verifyNote(t, body, "head1")
	newAt := strings.Index(got, "Not yet checked")
	if newAt < 0 || strings.Contains(got, "Skip these stories") || strings.Contains(got, "Re-check these stories") {
		t.Fatalf("want only the not-yet-checked group:\n%s", got)
	}
	if unrecorded := got[newAt:]; !strings.Contains(unrecorded, "- Story 1") || !strings.Contains(unrecorded, "- Story 2") {
		t.Errorf("want both units under not yet checked:\n%s", got)
	}
	if strings.Contains(got, "This is a relaunch") || !strings.Contains(got, "HEAD is head1.") {
		t.Errorf("a first launch holds the HEAD and is no relaunch:\n%s", got)
	}
}

func TestVerifyResumeNote_NoVerifiedSectionDropsEarlierVerdictsSentence(t *testing.T) {
	t.Parallel()
	body := schema.SetSection("", schema.StoriesHeading, schema.StoriesSection([]string{"Story 1", "Story 2"}))
	got := verifyNote(t, body, "head1")
	if strings.Contains(got, "records earlier verdicts") {
		t.Errorf("no ## Verified section, yet the note promises verdicts:\n%s", got)
	}
	for _, want := range []string{"gx tickets verified add ", "01-verify.md", "--unit", "--verdict", "--note", "gx tickets mock add", "Story 1; Story 2"} {
		if !strings.Contains(got, want) {
			t.Errorf("note lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, schema.VerifiedLineFormat) {
		t.Errorf("note still asks for a hand-written line:\n%s", got)
	}
	withEntry := schema.AppendVerified(body, schema.VerifiedEntry{Story: "Story 1", Verdict: "pass", Commit: "head0"})
	got = verifyNote(t, withEntry, "head1")
	for _, want := range []string{"This is a relaunch", "records earlier verdicts"} {
		if !strings.Contains(got, want) {
			t.Errorf("a ticket with entries lacks %q:\n%s", want, got)
		}
	}
}

func TestVerifyResumeNote_VerifiedAddListLeavesOutMockStates(t *testing.T) {
	t.Parallel()
	body := schema.SetSection("", schema.StoriesHeading, schema.StoriesSection([]string{"Story 1", "Story 2", "Mock states: empty"}))
	got := verifyNote(t, body, "head1")
	if !strings.Contains(got, "exactly as in ## Stories: Story 1; Story 2\n") {
		t.Errorf("the verified add list must hold only the stories:\n%s", got)
	}
	for _, want := range []string{"Record Mock states: empty part by part with `gx tickets mock check ", "- Mock states: empty"} {
		if !strings.Contains(got, want) {
			t.Errorf("note lacks %q:\n%s", want, got)
		}
	}
}

func TestVerifyResumeNote_OnlyMockStatesHasNoVerifiedAdd(t *testing.T) {
	t.Parallel()
	body := schema.SetSection("", schema.StoriesHeading, schema.StoriesSection([]string{"Mock states: empty"}))
	got := verifyNote(t, body, "head1")
	if strings.Contains(got, "gx tickets verified add") {
		t.Errorf("no story to record, yet the note names verified add:\n%s", got)
	}
	if !strings.Contains(got, "gx tickets mock add ") {
		t.Errorf("note lacks the mock add line:\n%s", got)
	}
}

func TestVerifyResumeNote_EveryUnitCheckedAsksOnlyForTheFinish(t *testing.T) {
	t.Parallel()
	body := schema.SetSection("", schema.StoriesHeading, schema.StoriesSection([]string{"Story 1", "Story 2", "Mock states: empty"}))
	body = schema.AppendVerified(body, schema.VerifiedEntry{Story: "Story 1", Verdict: "pass", Commit: "head1"})
	body = schema.AppendVerified(body, schema.VerifiedEntry{Story: "Story 2", Verdict: "fail", Commit: "head1"})
	body = schema.AppendVerified(body, schema.VerifiedEntry{Story: "Mock states: empty", Verdict: "pass", Commit: "head1"})
	got := verifyNote(t, body, "head1")

	for _, absent := range []string{VerifyEveryStory, "gx tickets verified add", "gx tickets mock"} {
		if strings.Contains(got, absent) {
			t.Errorf("a fully checked note must not say %q:\n%s", absent, got)
		}
	}
	for _, want := range []string{
		"Every story already has a verdict at HEAD head1", "Check no story again", "steps 5 to 7", "report `finished`",
		"- Story 1 (pass @ head1)", "- Story 2 (fail @ head1)", "- Mock states: empty (pass @ head1)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("note lacks %q:\n%s", want, got)
		}
	}
}

func TestVerifyResumeNote_NoStoriesSectionKeepsVerifiedSource(t *testing.T) {
	t.Parallel()
	body := schema.AppendVerified("", schema.VerifiedEntry{Story: "43", Verdict: "pass", Commit: "head1"})
	got := verifyNote(t, body, "head1")
	if !strings.Contains(got, VerifyEveryStory) || !strings.Contains(got, "Skip these stories") || !strings.Contains(got, "- 43 ") {
		t.Errorf("note changed for a ticket without ## Stories:\n%s", got)
	}
	if verifyNote(t, "", "head1") != "" {
		t.Error("a ticket with neither section gets no note")
	}
}
