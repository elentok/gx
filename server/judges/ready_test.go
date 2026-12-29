package judges_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
)

func readyIssues(t *testing.T, store string) []string {
	t.Helper()
	got, err := filepath.Glob(filepath.Join(store, "proj", "ready-follow-ups", "issues", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestSubmit_AReadyResultPublishesTicketsAndArchivesTheFollowUp(t *testing.T) {
	r, _ := judging(t, nil)
	res := readyResult()
	res.Decisions = []string{"used the small store"}

	r.accept(t, judge, judged, res)

	// The epic holds the code review ticket (01), then one ticket per part.
	first := ticketPath(r.h.TicketStore, "ready-follow-ups", "02", "first")
	second := ticketPath(r.h.TicketStore, "ready-follow-ups", "03", "second")
	text := read(t, first)
	for _, want := range []string{
		"# first", "## What to build\n\n### From proj:follow-ups/05", "## Acceptance criteria",
		"## Follow-ups\n\n### From proj:follow-ups/05", "- used the small store (decided by agent)", "#### Evidence\n\ne",
		"type: implement", "status: open", "plain_estimate: 3000", "expected_context_window: 4470",
		"original_address:", "proj:follow-ups/05",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("first ticket lacks %q:\n%s", want, text)
		}
	}
	if got := readyepic.Decisions(text)["proj:follow-ups/05"]; len(got) != 1 || got[0] != "used the small store" {
		t.Errorf("decisions read back = %q", got)
	}
	if tk, err := schema.ParseTicket(second); err != nil || len(tk.BlockedBy) != 1 || tk.BlockedBy[0] != "02" {
		t.Errorf("second ticket blocked_by = %v (err %v), want [02]", tk.BlockedBy, err)
	}
	epic := read(t, filepath.Join(r.h.TicketStore, "proj", "ready-follow-ups", "ticket.md"))
	if !strings.Contains(epic, readyepic.OpenSummary) {
		t.Errorf("epic = %s, want the open Summary", epic)
	}
	paths := archivedPaths(t, r.h.TicketStore)
	if len(paths) != 1 {
		t.Fatalf("archived = %q, want the follow-up", paths)
	}
	want := "- reason: promoted\n- note: promoted to proj:ready-follow-ups/02, proj:ready-follow-ups/03\n"
	if got := read(t, paths[0]); !strings.Contains(got, want) {
		t.Errorf("archived follow-up = %s, want the resolution %q", got, want)
	}
}

func TestSubmit_AReadyResultWithoutChoicesHasNoDecisionsPart(t *testing.T) {
	r, _ := judging(t, nil)
	r.accept(t, judge, judged, readyResult())
	if text := read(t, ticketPath(r.h.TicketStore, "ready-follow-ups", "02", "first")); strings.Contains(text, "#### Decisions") {
		t.Errorf("ticket has a Decisions part:\n%s", text)
	}
}

// judgeTwoRelated publishes the first follow-up, then the second one with
// another harness, so the two cannot share a batch. Both cite a.go.
func judgeTwoRelated(t *testing.T, r rig, between func()) {
	t.Helper()
	r.judgeSecond(t)
	r.accept(t, judge, judged, onePart("first", 3000))
	between()
	// The repo stays, so the server still finds the project's tickets.
	if err := servertest.WriteProjectRepo(r.h.TicketStore, "proj", t.TempDir(), `,"agents":{"default-harness":"codex"}`); err != nil {
		t.Fatal(err)
	}
	r.accept(t, secondJudge, secondFollowUp, onePart("second", 4000))
}

func TestSubmit_AFullReadyEpicSendsTheNextFollowUpToASecondOne(t *testing.T) {
	r, _ := judging(t, nil)
	r.judgeSecond(t)
	project := filepath.Join(r.h.TicketStore, "proj", "project.json")
	if err := os.WriteFile(project, []byte(`{"name":"proj","fix-batch":{"max-follow-ups":1,"max-epic-tickets":1}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	r.accept(t, judge, judged, onePart("first", 3000))
	r.accept(t, secondJudge, secondFollowUp, onePart("second", 4000))
	read(t, ticketPath(r.h.TicketStore, "ready-follow-ups-2", "02", "second"))
}

func TestSubmit_ANewerRelatedTicketWaitsForTheOlderOneInTheSameEpic(t *testing.T) {
	r, _ := judging(t, nil)

	judgeTwoRelated(t, r, func() {})

	older := ticketPath(r.h.TicketStore, "ready-follow-ups", "02", "first")
	newer := ticketPath(r.h.TicketStore, "ready-follow-ups", "03", "second")
	if tk, err := schema.ParseTicket(newer); err != nil || !slices.Equal(tk.BlockedBy, []schema.TicketID{"02"}) {
		t.Errorf("newer blocked_by = %v (err %v), want [02]", tk.BlockedBy, err)
	}
	if tk, err := schema.ParseTicket(older); err != nil || len(tk.BlockedBy) != 0 {
		t.Errorf("older blocked_by = %v (err %v), want none", tk.BlockedBy, err)
	}
	section := schema.Section(read(t, newer), "Older fix")
	for _, want := range []string{"- `proj:ready-follow-ups/02` first. Fix: Change it."} {
		if !strings.Contains(section, want) {
			t.Errorf("Older fix = %q, want %q", section, want)
		}
	}
	if err := tickets.ValidateTickets(filepath.Join(r.h.TicketStore, "proj"), []string{older, newer}); err != nil {
		t.Errorf("validate: %v", err)
	}
}

func TestSubmit_ANewerRelatedTicketInANewEpicWaitsForTheOlderEpic(t *testing.T) {
	// Cancel finds a ticket only in a project with a repo.
	r, _ := judging(t, func(store string) {
		if err := servertest.WriteProjectRepo(store, "proj", t.TempDir(), ""); err != nil {
			t.Fatal(err)
		}
		write(t, store, "other", "01", "other", servertest.TicketOpts{})
	})
	ctx := context.Background()
	epicDir := func(name string) string { return filepath.Join(r.h.TicketStore, "proj", name) }

	judgeTwoRelated(t, r, func() {
		first := epicDir("ready-follow-ups")
		if err := epicstamp.StampEpicFields(first, map[string]any{"queued_at": "2026-01-01T00:00:00Z"}); err != nil {
			t.Fatal(err)
		}
		if err := readyepic.MarkQueued(first); err != nil {
			t.Fatal(err)
		}
	})

	second := tickets.LoadEpicAt(epicDir("ready-follow-ups-2"))
	if !slices.Equal(second.BlockedBy, []string{"ready-follow-ups"}) || !slices.Equal(second.RemovableBlockers, []string{"ready-follow-ups"}) {
		t.Fatalf("epic blocked_by = %q, removable_blockers = %q; want the older epic in both", second.BlockedBy, second.RemovableBlockers)
	}
	for _, tk := range second.Tickets {
		if len(tk.BlockedBy) != 0 {
			t.Errorf("ticket %s blocked_by = %q, want none naming the other epic", tk.Identifier, tk.BlockedBy)
		}
	}

	// A blocker the person adds stays when the ticket that needed gx's one goes.
	if res, err := r.h.Client.Tickets.EpicBlocker(ctx, "proj:ready-follow-ups-2", "proj:other", false); err != nil || res.Refused {
		t.Fatalf("person blocker: %+v, %v", res, err)
	}
	// Publish wrote the ticket file behind the server's index.
	r.h.Server.Rescan()
	var needing string
	for _, tk := range second.Tickets {
		if tk.Type == "implement" {
			needing = "proj:ready-follow-ups-2/" + tk.Identifier
		}
	}
	if res, err := r.h.Client.Tickets.Cancel(ctx, needing, false); err != nil || res.Refused {
		t.Fatalf("cancel: %+v, %v", res, err)
	}

	second = tickets.LoadEpicAt(epicDir("ready-follow-ups-2"))
	if !slices.Equal(second.BlockedBy, []string{"other"}) || len(second.RemovableBlockers) != 0 {
		t.Errorf("after cancel: blocked_by = %q, removable_blockers = %q; want only the person's other", second.BlockedBy, second.RemovableBlockers)
	}
}

// Setting an epic blocker with a rescan runs Scan, which takes scanMu, while
// Submit holds j.mu (and Answer holds scanMu) around the publish. So the publish
// must not rescan itself: the caller does it once its locks are free.
func TestSubmit_APublishWithAnEpicBlockerLeavesTheRescanUntilTheLocksAreFree(t *testing.T) {
	r, _ := judging(t, nil)
	r.judgeSecond(t)
	if got := r.submit(t, judge, judged, onePart("first", 3000)); got.Refused {
		t.Fatalf("first refused: %s", got.Message)
	}
	first := filepath.Join(r.h.TicketStore, "proj", "ready-follow-ups")
	if err := epicstamp.StampEpicFields(first, map[string]any{"queued_at": "2026-01-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if err := readyepic.MarkQueued(first); err != nil {
		t.Fatal(err)
	}
	if err := servertest.WriteProjectRepo(r.h.TicketStore, "proj", t.TempDir(), `,"agents":{"default-harness":"codex"}`); err != nil {
		t.Fatal(err)
	}
	var blockers, rescans int
	direct := judges.New(judges.Deps{
		StateDir: r.h.StateDir, Projects: storeProjects(r.h.TicketStore),
		Dirs:         config.DirsFrom([]string{"HOME=" + t.TempDir()}),
		Harness:      func(string) string { return "codex" },
		Rescan:       func() { rescans++ },
		RefuseActive: func(tickets.Address) error { return nil },
		EpicBlocker: func(req wire.EpicBlockerRequest) (wire.EpicBlockerResult, error) {
			blockers++
			if !req.NoRescan {
				t.Error("the epic blocker was set with a rescan, which deadlocks while a lock is held")
			}
			return wire.EpicBlockerResult{}, nil
		},
	})

	got, err := direct.Submit(wirejudges.SubmitRequest{Judge: secondJudge.String(), FollowUp: secondFollowUp.String(), Result: onePart("second", 4000)})

	if err != nil || got.Refused {
		t.Fatalf("second: %+v, %v", got, err)
	}
	if blockers == 0 {
		t.Fatal("no epic blocker was set, so the test checks nothing")
	}
	if rescans == 0 {
		t.Error("no rescan after the publish, so the new blocker is not seen")
	}
}

func TestSubmit_AReadyResultWhoseCloseFailsPartWayLeavesNothing(t *testing.T) {
	// A finished ticket may name another epic, so the move's plan passes and the
	// ref rewrite is what fails.
	holder := func(store string) string { return ticketPath(store, "other", "01", "holder") }
	r, judgeTicket := judging(t, func(store string) {
		write(t, store, "other", "01", "holder", servertest.TicketOpts{})
		if err := schema.UpdateTicket(holder(store), func(tk *schema.Ticket) {
			tk.Status = schema.StatusDone
			tk.BlockedBy = []schema.TicketID{"follow-ups/05"}
		}); err != nil {
			t.Fatal(err)
		}
	})
	store := r.h.TicketStore
	followUpBefore, holderBefore := read(t, judgedPath(store)), read(t, holder(store))
	issues := filepath.Dir(holder(store))
	if err := os.Chmod(issues, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(issues, 0o755) })

	// Not r.submit: the submit fails with a server error.
	_, err := r.h.Client.Judges.Submit(context.Background(), wirejudges.SubmitRequest{
		Judge: judge.String(), FollowUp: judged.String(), Result: readyResult(),
	})

	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("submit err = %v, want the ref rewrite's permission error", err)
	}
	for _, p := range readyIssues(t, store) {
		if !strings.HasSuffix(p, "code-review.md") {
			t.Errorf("ticket %s was left behind", p)
		}
	}
	if paths := archivedPaths(t, store); len(paths) > 0 {
		t.Errorf("archived = %q, want none", paths)
	}
	if got := read(t, judgedPath(store)); got != followUpBefore {
		t.Errorf("follow-up = %s, want it unchanged:\n%s", got, followUpBefore)
	}
	if got := read(t, holder(store)); got != holderBefore {
		t.Errorf("ref ticket = %s, want it unchanged", got)
	}
	if status := judgeTicket().IterationStatus; status == schema.IterationStatusFinished {
		t.Errorf("judge iteration status = %q, want it not finished", status)
	}
}

func TestSubmit_AFailedPublishLeavesNoTicketAndNoArchivedFollowUp(t *testing.T) {
	r, _ := judging(t, nil)
	// A done follow-up is one the close refuses, after the tickets were written.
	if err := schema.UpdateTicket(judgedPath(r.h.TicketStore), func(tk *schema.Ticket) { tk.Status = schema.StatusDone }); err != nil {
		t.Fatal(err)
	}

	got := r.submit(t, judge, judged, readyResult())

	if !got.Refused || !strings.Contains(got.Message, "only draft or open") {
		t.Fatalf("got %+v, want the close refusal", got)
	}
	for _, p := range readyIssues(t, r.h.TicketStore) {
		if !strings.HasSuffix(p, "code-review.md") {
			t.Errorf("ticket %s was left behind", p)
		}
	}
	if paths := archivedPaths(t, r.h.TicketStore); len(paths) > 0 {
		t.Errorf("archived = %q, want none", paths)
	}
	if _, err := os.Stat(judgedPath(r.h.TicketStore)); err != nil {
		t.Errorf("follow-up: %v, want it still open", err)
	}
}
