package ticketops

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/tickets/schema"
)

func TestClaim_RewritesStatus(t *testing.T) {
	t.Parallel()
	path := fixture.WriteFrontmatterTicket(t, "open")
	if err := Claim(path); err != nil {
		t.Fatalf("Claim: %v", err)
	}
	if got := fixture.MustParse(t, path).Status; got != schema.StatusClaimed {
		t.Errorf("Status = %q, want %q", got, schema.StatusClaimed)
	}
}

func TestClaimAndDone_StampClaimedAtAndDoneAt(t *testing.T) {
	t.Parallel()
	path := fixture.WriteFrontmatterTicket(t, "open")
	before := time.Now().UTC().Add(-time.Second)
	if err := Claim(path); err != nil {
		t.Fatalf("Claim: %v", err)
	}
	got := fixture.MustParse(t, path)
	if got.ClaimedAt.Before(before) || !got.DoneAt.IsZero() {
		t.Fatalf("after claim ClaimedAt = %v, DoneAt = %v, want stamped claim and no done", got.ClaimedAt, got.DoneAt)
	}

	for name, markDone := range map[string]func(string) error{
		"MarkDone":             MarkDone,
		"MarkDoneWithMetadata": func(p string) error { return MarkDoneWithMetadata(p, 0, "") },
		"MarkChildDone":        func(p string) error { return MarkChildDone(p, "s1") },
	} {
		if err := Claim(path); err != nil {
			t.Fatalf("%s: re-claim: %v", name, err)
		}
		if err := markDone(path); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := fixture.MustParse(t, path); got.DoneAt.Before(before) || got.ClaimedAt.Before(before) {
			t.Errorf("%s: ClaimedAt = %v, DoneAt = %v, want both stamped", name, got.ClaimedAt, got.DoneAt)
		}
	}

	if err := Claim(path); err != nil {
		t.Fatalf("re-claim: %v", err)
	}
	if got := fixture.MustParse(t, path); !got.DoneAt.IsZero() {
		t.Errorf("DoneAt = %v after a fresh claim, want cleared", got.DoneAt)
	}
}

func TestClaimWithBase_StampsEveryClaim(t *testing.T) {
	t.Parallel()
	path := fixture.WriteFrontmatterTicket(t, "open")
	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, stamp := range []string{"a@111", "main@222"} {
		// Backdated, so the second pass proves a re-claim moves claimed_at.
		if err := UpdateTicket(path, func(tk *schema.Ticket) { tk.ClaimedAt = old }); err != nil {
			t.Fatalf("backdating claimed_at: %v", err)
		}
		if err := ClaimWithBase(path, stamp); err != nil {
			t.Fatalf("ClaimWithBase: %v", err)
		}
		got := fixture.MustParse(t, path)
		if got.ResolvedBase != stamp {
			t.Errorf("ResolvedBase = %q, want %q", got.ResolvedBase, stamp)
		}
		if !got.ClaimedAt.After(old) {
			t.Errorf("%s: ClaimedAt = %v, want a new stamp", stamp, got.ClaimedAt)
		}
	}
}

// A CLI-style write (schema.UpdateTicket) racing the loop's Claim must never
// lose `claimed`: both read-modify-writes hold the same per-ticket lock.
func TestClaim_RacingCLIWriteKeepsClaimed(t *testing.T) {
	t.Parallel()
	path := fixture.WriteFrontmatterTicket(t, "open")

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if err := Claim(path); err != nil {
			t.Errorf("Claim: %v", err)
		}
	}()
	go func() {
		defer wg.Done()
		err := schema.UpdateTicket(path, func(tk *schema.Ticket) {
			tk.SessionIDs = append(tk.SessionIDs, "cli-sess")
		})
		if err != nil {
			t.Errorf("UpdateTicket: %v", err)
		}
	}()
	wg.Wait()

	got := fixture.MustParse(t, path)
	if got.Status != schema.StatusClaimed {
		t.Errorf("Status = %q, want %q", got.Status, schema.StatusClaimed)
	}
	if len(got.SessionIDs) != 1 {
		t.Errorf("SessionIDs = %v, want the CLI write preserved", got.SessionIDs)
	}
}

func TestClaim_ClearsIterationStatus(t *testing.T) {
	t.Parallel()
	path := fixture.WriteTicket(t, "---\nid: \"01\"\nstatus: claimed\niteration_status: finished\niteration_finished_at: 2026-01-02T03:04:05Z\ntype: implement\n---\n# Ticket\n\nBody.\n")
	if err := Claim(path); err != nil {
		t.Fatalf("Claim: %v", err)
	}
	ticket := fixture.MustParse(t, path)
	if ticket.IterationStatus != "" {
		t.Errorf("IterationStatus = %q, want cleared", ticket.IterationStatus)
	}
	// A claimed ticket's old finish must never read as a late finish.
	if !ticket.IterationFinishedAt.IsZero() || strings.Contains(fixture.MustRead(t, path), "finished_at") {
		t.Errorf("IterationFinishedAt = %v, want cleared", ticket.IterationFinishedAt)
	}
	if ticket.Status != schema.StatusClaimed {
		t.Errorf("Status = %q, want %q", ticket.Status, schema.StatusClaimed)
	}
	if strings.Contains(fixture.MustRead(t, path), "iteration_status") {
		t.Errorf("ticket file = %q, want iteration_status omitted entirely", fixture.MustRead(t, path))
	}
}

func TestClaim_ClearsPauseKind(t *testing.T) {
	t.Parallel()
	path := fixture.WriteTicket(t, "---\nid: \"01\"\nstatus: needs-answer\npark_kind: zero-commit\ntype: implement\n---\n# Ticket\n\nBody.\n")
	if err := Claim(path); err != nil {
		t.Fatalf("Claim: %v", err)
	}
	ticket := fixture.MustParse(t, path)
	if ticket.PauseReason != "" || ticket.Status == schema.StatusPaused {
		t.Errorf("ticket = (%q, %q), want pause reason cleared", ticket.Status, ticket.PauseReason)
	}
	if raw := fixture.MustRead(t, path); strings.Contains(raw, "park_kind") || strings.Contains(raw, "pause_reason") {
		t.Errorf("ticket file = %q, want park_kind and pause_reason omitted entirely", raw)
	}
}

func TestClaim_PreservesOtherFrontmatterFieldsAndBody(t *testing.T) {
	t.Parallel()
	original := "---\nid: \"01\"\nstatus: open\nblocked_by: [\"02\", \"03\"]\ntype: implement\n---\n" +
		"# Ticket\n\n- [ ] some criterion\n- [ ] another **bold** criterion\n\nTrailing prose with `code`.\n"
	path := fixture.WriteTicket(t, original)
	if err := Claim(path); err != nil {
		t.Fatalf("Claim: %v", err)
	}
	got := fixture.MustParse(t, path)
	if got.Status != schema.StatusClaimed {
		t.Errorf("Status = %q, want %q", got.Status, schema.StatusClaimed)
	}
	if want := []schema.TicketID{"02", "03"}; len(got.BlockedBy) != 2 || got.BlockedBy[0] != want[0] || got.BlockedBy[1] != want[1] {
		t.Errorf("BlockedBy = %v, want %v", got.BlockedBy, want)
	}
	if body := schema.ParseBody(fixture.MustRead(t, path)); !strings.Contains(body, "some criterion") || !strings.Contains(body, "Trailing prose") {
		t.Errorf("body = %q, want original body content preserved", body)
	}
}

func TestMarkDone_RewritesStatus(t *testing.T) {
	t.Parallel()
	path := fixture.WriteFrontmatterTicket(t, "claimed")
	if err := MarkDone(path); err != nil {
		t.Fatalf("MarkDone: %v", err)
	}
	if got := fixture.MustParse(t, path).Status; got != schema.StatusDone {
		t.Errorf("Status = %q, want %q", got, schema.StatusDone)
	}
}

func TestMarkChildDone_RepairsInvalidStatus(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"resolved", "claimed"} {
		path := fixture.WriteFrontmatterTicket(t, status)
		if err := MarkDone(path); status == "resolved" && err == nil {
			t.Fatalf("MarkDone accepted invalid status %q", status)
		}
		if err := MarkChildDone(path, "s1"); err != nil {
			t.Fatalf("MarkChildDone(%s): %v", status, err)
		}
		if got := fixture.MustParse(t, path).Status; got != schema.StatusDone {
			t.Errorf("from %s: Status = %q, want %q", status, got, schema.StatusDone)
		}
	}
}

func TestMarkChildDone_InvalidStatusPlusOtherInvalidFieldErrorsWithoutWriting(t *testing.T) {
	t.Parallel()
	path := fixture.WriteTicket(t, "---\nid: \"01\"\nstatus: resolved\ntype: bogus-type\n---\n# Ticket\n")
	before := fixture.MustRead(t, path)
	err := MarkChildDone(path, "s1")
	if err == nil {
		t.Fatal("MarkChildDone accepted a ticket with another invalid field")
	}
	if !strings.Contains(err.Error(), "still invalid") {
		t.Errorf("err = %v, want a still-invalid error", err)
	}
	if after := fixture.MustRead(t, path); after != before {
		t.Errorf("file rewritten: %q", after)
	}
}

func TestMarkDoneWithMetadata_SetsStatusAndCompactions(t *testing.T) {
	t.Parallel()
	path := fixture.WriteFrontmatterTicket(t, "claimed")
	if err := MarkDoneWithMetadata(path, 2, "sess-123"); err != nil {
		t.Fatalf("MarkDoneWithMetadata: %v", err)
	}
	got := fixture.MustParse(t, path)
	if got.Status != schema.StatusDone {
		t.Errorf("Status = %q, want %q", got.Status, schema.StatusDone)
	}
	if got.Compactions != 2 {
		t.Errorf("Compactions = %d, want 2", got.Compactions)
	}
}

// TestClaim_DemotesRepairIntoDatedComments pins the ticket 19 behaviour:
// claiming a ticket carrying "## Needs Repair" moves that reason into a
// dated "## Comments" sub-entry and removes the "## Needs Repair" heading.
func TestClaim_DemotesRepairIntoDatedComments(t *testing.T) {
	t.Parallel()
	path := fixture.WriteTicket(t, "---\nid: \"01\"\nstatus: needs-repair\ntype: implement\n---\n"+
		"# Ticket\n\nBody text.\n\n## Needs Repair\n\nsomething broke\n")

	if err := Claim(path); err != nil {
		t.Fatalf("Claim: %v", err)
	}

	body := schema.ParseBody(fixture.MustRead(t, path))
	if strings.Contains(body, "\n## Needs Repair\n") {
		t.Errorf("body = %q, want ## Needs Repair heading removed", body)
	}
	if !strings.Contains(body, "## Comments") {
		t.Errorf("body = %q, want ## Comments heading present", body)
	}
	if !strings.Contains(body, "something broke") {
		t.Errorf("body = %q, want the retired reason preserved", body)
	}
	datePattern := regexp.MustCompile(`\*\*\d{4}-\d{2}-\d{2}\*\* — retired from`)
	if !datePattern.MatchString(body) {
		t.Errorf("body = %q, want a dated retirement line", body)
	}
}

// TestClaim_RepeatedClaimsDoNotStackDuplicateComments pins the fix for the
// live stacking bug: claiming a ticket that has already been demoted once
// (no "## Needs Repair" section left to demote) must not append a second
// entry.
func TestClaim_RepeatedClaimsDoNotStackDuplicateComments(t *testing.T) {
	t.Parallel()
	path := fixture.WriteTicket(t, "---\nid: \"01\"\nstatus: needs-repair\ntype: implement\n---\n"+
		"# Ticket\n\nBody text.\n\n## Needs Repair\n\nfirst failure\n")

	if err := Claim(path); err != nil {
		t.Fatalf("first Claim: %v", err)
	}
	afterFirst := schema.ParseBody(fixture.MustRead(t, path))

	if err := Claim(path); err != nil {
		t.Fatalf("second Claim: %v", err)
	}
	afterSecond := schema.ParseBody(fixture.MustRead(t, path))

	if afterFirst != afterSecond {
		t.Errorf("second Claim changed the body:\nfirst:  %q\nsecond: %q", afterFirst, afterSecond)
	}
	if n := strings.Count(afterSecond, "## Comments"); n != 1 {
		t.Errorf("## Comments appears %d times, want exactly 1", n)
	}
}

// TestClaim_AppendsSecondDemotionAlongsideFirst pins the "repeated" case
// this ticket actually cares about: a ticket paused, resumed, reclaimed,
// and paused again a second time must accumulate two dated entries under
// one "## Comments" heading, not two "## Comments" headings.
func TestClaim_AppendsSecondDemotionAlongsideFirst(t *testing.T) {
	t.Parallel()
	path := fixture.WriteTicket(t, "---\nid: \"01\"\nstatus: needs-repair\ntype: implement\n---\n"+
		"# Ticket\n\nBody text.\n\n## Needs Repair\n\nfirst failure\n")

	if err := Claim(path); err != nil {
		t.Fatalf("first Claim: %v", err)
	}
	if err := markRepairWithReason(path, "second failure", schema.PauseKind(events.IterationError), schema.FaultState{}, false); err != nil {
		t.Fatalf("markRepairWithReason: %v", err)
	}
	if err := Claim(path); err != nil {
		t.Fatalf("second Claim: %v", err)
	}

	body := schema.ParseBody(fixture.MustRead(t, path))
	if n := strings.Count(body, "## Comments"); n != 1 {
		t.Errorf("## Comments appears %d times, want exactly 1", n)
	}
	if !strings.Contains(body, "first failure") || !strings.Contains(body, "second failure") {
		t.Errorf("body = %q, want both retired reasons present", body)
	}
}

// TestClaim_ResumedButUnclaimedKeepsRepairVisible pins that setting a
// paused ticket's status directly to open (the resume gesture) does not by
// itself retire "## Needs Repair" — only Claim does. A person who resumes a
// ticket should still see what they were told, right up until it's claimed.
func TestClaim_ResumedButUnclaimedKeepsRepairVisible(t *testing.T) {
	t.Parallel()
	path := fixture.WriteTicket(t, "---\nid: \"01\"\nstatus: needs-repair\ntype: implement\n---\n"+
		"# Ticket\n\nBody text.\n\n## Needs Repair\n\nsomething broke\n")

	if err := SetStatus(path, "open"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}

	body := schema.ParseBody(fixture.MustRead(t, path))
	if !strings.Contains(body, "## Needs Repair") {
		t.Errorf("body = %q, want ## Needs Repair still present after resume", body)
	}
}

func TestCancel_RetiresPauseSectionsOnce(t *testing.T) {
	t.Parallel()
	cancels := map[string]func(path string) error{
		"SetStatus":            func(path string) error { return SetStatus(path, "cancelled") },
		"CancelWithResolution": func(path string) error { return CancelWithResolution(path, "withdrawn") },
	}
	for name, cancel := range cancels {
		for _, heading := range []string{"## Paused", "## Needs Answer", "## Needs Repair"} {
			t.Run(name+" "+heading, func(t *testing.T) {
				path := fixture.WriteTicket(t, "---\nid: \"01\"\nstatus: paused\npause_reason: iteration-error\ntype: implement\n---\n"+
					"# Ticket\n\nBody text.\n\n"+heading+"\n\nsomething broke\n")

				for range 2 {
					if err := cancel(path); err != nil {
						t.Fatalf("cancel: %v", err)
					}
				}

				body := schema.ParseBody(fixture.MustRead(t, path))
				if schema.HasSection(body, strings.TrimPrefix(heading, "## ")) {
					t.Errorf("body = %q, want %s retired", body, heading)
				}
				if got := schema.Section(body, "Comments"); strings.Count(got, "something broke") != 1 {
					t.Errorf("Comments = %q, want the pause text exactly once", got)
				}
			})
		}
	}
}

func TestSetStatus_NotCancelledKeepsPausedSection(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"open", "done"} {
		path := fixture.WriteTicket(t, "---\nid: \"01\"\nstatus: paused\npause_reason: iteration-error\ntype: implement\n---\n"+
			"# Ticket\n\n## Paused\n\nsomething broke\n")

		if err := SetStatus(path, value); err != nil {
			t.Fatalf("SetStatus(%s): %v", value, err)
		}

		if body := schema.ParseBody(fixture.MustRead(t, path)); !schema.HasSection(body, "Paused") {
			t.Errorf("SetStatus(%s): body = %q, want ## Paused kept", value, body)
		}
	}
}

// TestReattach_ClearIterationStatusDoesNotRetireRepair pins the ticket
// 19 behaviour change: the ordinary reattach path (a still-claimed ticket
// resumed via schema.ClearIterationStatus) does not
// go through Claim, so it must not retire "## Needs Repair" — only an
// actual claim does. A ticket can reattach several times within one claim;
// retiring here would fire repeatedly instead of exactly once at claim.
func TestReattach_ClearIterationStatusDoesNotRetireRepair(t *testing.T) {
	t.Parallel()
	path := fixture.WriteTicket(t, "---\nid: \"01\"\nstatus: claimed\niteration_status: working\ntype: implement\n---\n"+
		"# Ticket\n\nBody text.\n\n## Needs Repair\n\nsomething broke\n")

	if err := schema.ClearIterationStatus(path); err != nil {
		t.Fatalf("ClearIterationStatus: %v", err)
	}

	body := schema.ParseBody(fixture.MustRead(t, path))
	if !strings.Contains(body, "\n## Needs Repair\n") {
		t.Errorf("body = %q, want ## Needs Repair still present after reattach", body)
	}
}

func TestAppendSessionID_AppendsWithoutOverwriting(t *testing.T) {
	t.Parallel()
	path := fixture.WriteTicket(t, "---\nid: \"01\"\nstatus: claimed\ntype: implement\nsession_ids: [\"sess-1\"]\n---\n# Ticket\n\nBody.\n")

	if err := AppendSessionID(path, "sess-2"); err != nil {
		t.Fatalf("AppendSessionID: %v", err)
	}

	got := fixture.MustParse(t, path)
	want := []string{"sess-1", "sess-2"}
	if len(got.SessionIDs) != len(want) || got.SessionIDs[0] != want[0] || got.SessionIDs[1] != want[1] {
		t.Errorf("SessionIDs = %v, want %v", got.SessionIDs, want)
	}
}

func TestAppendSessionID_FirstEntryOnUnsetField(t *testing.T) {
	t.Parallel()
	path := fixture.WriteFrontmatterTicket(t, "claimed")

	if err := AppendSessionID(path, "sess-1"); err != nil {
		t.Fatalf("AppendSessionID: %v", err)
	}

	got := fixture.MustParse(t, path)
	if want := []string{"sess-1"}; len(got.SessionIDs) != 1 || got.SessionIDs[0] != want[0] {
		t.Errorf("SessionIDs = %v, want %v", got.SessionIDs, want)
	}
}

func TestClaimThenMarkDone_UpdatesStatus(t *testing.T) {
	t.Parallel()
	path := fixture.WriteFrontmatterTicket(t, "open")

	if err := Claim(path); err != nil {
		t.Fatalf("Claim: %v", err)
	}
	if got := fixture.MustParse(t, path).Status; got != schema.StatusClaimed {
		t.Errorf("after Claim, Status = %q, want %q", got, schema.StatusClaimed)
	}

	if err := MarkDone(path); err != nil {
		t.Fatalf("MarkDone: %v", err)
	}
	if got := fixture.MustParse(t, path).Status; got != schema.StatusDone {
		t.Errorf("after MarkDone, Status = %q, want %q", got, schema.StatusDone)
	}
}

func TestClaim_MissingFileReturnsError(t *testing.T) {
	t.Parallel()
	if err := Claim(filepath.Join(t.TempDir(), "does-not-exist.md")); err == nil {
		t.Error("Claim(missing file) = nil error, want error")
	}
}

// TestClaim_FrontmatterTicket_RoundTripsThroughSchema verifies ticket 07:
// Claim on a frontmatter-format ticket rewrites status via
// schema.ParseTicketFromRaw/MarshalTicket rather than line-splicing, so the
// YAML block stays valid (rather than gaining a stray capitalized "Status:"
// line that no longer matches the "status" key).
func TestClaim_FrontmatterTicket_RoundTripsThroughSchema(t *testing.T) {
	t.Parallel()
	path := fixture.WriteTicket(t, "---\nid: \"01\"\nstatus: open\ntype: implement\n---\n# Ticket\n\nBody.\n")
	if err := Claim(path); err != nil {
		t.Fatalf("Claim: %v", err)
	}

	raw := fixture.MustRead(t, path)
	ticket, err := schema.ParseTicketFromRaw(raw, path)
	if err != nil {
		t.Fatalf("ParseTicketFromRaw: %v (raw=%q)", err, raw)
	}
	if ticket.Status != schema.StatusClaimed {
		t.Errorf("Status = %q, want claimed", ticket.Status)
	}
	if !strings.Contains(raw, "Body.") {
		t.Errorf("body content lost:\n%s", raw)
	}
}

// TestMarkDoneWithMetadata_FrontmatterTicket_KeepsMergedContextWindow
// verifies ticket 07's fix for the corruption described in its issue: a
// frontmatter ticket already carrying actual_context_window/elapsed_time
// (as mergeCherryPick writes) stays valid and gx-tickets-validate-passing
// after MarkDoneWithMetadata, with status: done — and, since
// follow-ups-2026-10-11/04, the merged peak actual_context_window untouched.
func TestMarkDoneWithMetadata_FrontmatterTicket_KeepsMergedContextWindow(t *testing.T) {
	t.Parallel()
	path := fixture.WriteTicket(t, "---\nid: \"01\"\nstatus: claimed\ntype: implement\nactual_context_window: 500\nelapsed_time: 10\n---\n# Ticket\n\nBody.\n")
	if err := MarkDoneWithMetadata(path, 0, "sess-123"); err != nil {
		t.Fatalf("MarkDoneWithMetadata: %v", err)
	}

	raw := fixture.MustRead(t, path)
	ticket, err := schema.ParseTicketFromRaw(raw, path)
	if err != nil {
		t.Fatalf("ParseTicketFromRaw: %v (raw=%q)", err, raw)
	}
	if err := schema.Validate(ticket); err != nil {
		t.Errorf("Validate: %v", err)
	}
	if ticket.Status != schema.StatusDone {
		t.Errorf("Status = %q, want done", ticket.Status)
	}
	if ticket.ActualContextWindow != 500 {
		t.Errorf("ActualContextWindow = %d, want 500 (untouched)", ticket.ActualContextWindow)
	}
	if ticket.ElapsedTime != 10 {
		t.Errorf("ElapsedTime = %d, want 10 (untouched)", ticket.ElapsedTime)
	}
	if !strings.Contains(raw, "Body.") {
		t.Errorf("body content lost:\n%s", raw)
	}
}

// TestClaimThenMarkDone_FrontmatterTicket_RoundTripsThroughSchema exercises
// the same claim -> done sequence as
// TestClaimThenMarkDone_RoundTripsThroughParseTicket, but for a
// frontmatter-format ticket.
func TestClaimThenMarkDone_FrontmatterTicket_RoundTripsThroughSchema(t *testing.T) {
	t.Parallel()
	path := fixture.WriteTicket(t, "---\nid: \"01\"\nstatus: open\ntype: implement\n---\n# Ticket\n\nBody.\n")

	if err := Claim(path); err != nil {
		t.Fatalf("Claim: %v", err)
	}
	ticket, err := schema.ParseTicketFromRaw(fixture.MustRead(t, path), path)
	if err != nil {
		t.Fatalf("ParseTicketFromRaw: %v", err)
	}
	if ticket.Status != schema.StatusClaimed {
		t.Errorf("after Claim, Status = %q, want claimed", ticket.Status)
	}

	if err := MarkDone(path); err != nil {
		t.Fatalf("MarkDone: %v", err)
	}
	ticket, err = schema.ParseTicketFromRaw(fixture.MustRead(t, path), path)
	if err != nil {
		t.Fatalf("ParseTicketFromRaw: %v", err)
	}
	if ticket.Status != schema.StatusDone {
		t.Errorf("after MarkDone, Status = %q, want done", ticket.Status)
	}
}

// TestClaim_NoFrontmatterReturnsError verifies ticket 04: with the old
// bold-line-regex format retired, a ticket file with no YAML frontmatter is
// no longer a valid ticket at all, so Claim must return an error rather than
// silently line-splicing a Status: line into it.
func TestClaim_NoFrontmatterReturnsError(t *testing.T) {
	t.Parallel()
	path := fixture.WriteTicket(t, "# Ticket\n\nJust a body, no frontmatter.\n")
	if err := Claim(path); err == nil {
		t.Error("Claim(file with no frontmatter) = nil error, want error")
	}
}

// TestSetStatus_ConcurrentWritesAndReads_NeverExposesATornFile guards
// against a real race the scheduler hits under --max-parallel: one
// goroutine rewriting a ticket's status field (Claim/MarkDone) while
// another (the frontier scan) reads the same file. An in-place os.WriteFile
// truncates before it writes, so a concurrent reader can observe an empty
// or partial file; SetStatus must instead write via a temp file plus
// rename so every read sees a complete, valid ticket.
func TestSetStatus_ConcurrentWritesAndReads_NeverExposesATornFile(t *testing.T) {
	t.Parallel()
	path := fixture.WriteFrontmatterTicket(t, "open")

	var wg sync.WaitGroup
	stop := make(chan struct{})
	readErrs := make(chan string, 1000)

	wg.Go(func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			value := "claimed"
			if i%2 == 1 {
				value = "done"
			}
			if err := SetStatus(path, value); err != nil {
				t.Errorf("SetStatus: %v", err)
				return
			}
		}
	})

	for range 8 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				raw, err := os.ReadFile(path)
				if err != nil {
					continue // a rename mid-open is a valid miss, not a torn read
				}
				if len(raw) == 0 || !strings.Contains(string(raw), "Body text.") {
					select {
					case readErrs <- string(raw):
					default:
					}
				}
			}
		})
	}

	time.Sleep(200 * time.Millisecond)
	close(stop)
	wg.Wait()

	select {
	case got := <-readErrs:
		t.Errorf("read a torn/incomplete file mid-write: %q", got)
	default:
	}
}
