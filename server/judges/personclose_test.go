package judges_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets"
)

func closeCall(t *testing.T, h *servertest.Harness, address, reason, kept, note string) (closed string, refused bool, message string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := h.Client.Judges.CloseFollowUp(ctx, address, reason, kept, note)
	if err != nil {
		t.Fatal(err)
	}
	return res.Closed, res.Refused, res.Message
}

func archivedSlowScan(t *testing.T, store string) []string {
	t.Helper()
	got, err := filepath.Glob(filepath.Join(store, "proj", tickets.ArchivedFollowUpsEpic, "issues", "*-slow-scan.md"))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestPersonClose_AWaitingFollowUpClosesAndALaterMergeStartsNoJudge(t *testing.T) {
	store := t.TempDir()
	write(t, store, "src", "01", "work", servertest.TicketOpts{})
	write(t, store, tickets.FollowUpsEpic, "01", "judged", servertest.TicketOpts{SourceEpics: []string{"proj:src"}})
	h := holdingJudges(t, store, "01")
	closed, refused, _ := closeCall(t, h, followUp("01").String(), "obsolete", "", "")
	stampSource(t, store, "src", map[string]any{"merged_at": "2026-01-01T00:00:00Z"})
	if rows, kept := listJudges(t, h), archivedPaths(t, store); refused || closed == "" || len(rows) != 0 || len(kept) != 1 {
		t.Errorf("refused=%v closed=%q judges=%v archived=%q; want a close, no judge", refused, closed, rows, kept)
	}
}

func TestPersonClose_EachReasonClosesARunningFollowUpAndItsJudge(t *testing.T) {
	t.Parallel()
	const kept = "proj:later/01"
	for _, c := range []struct{ reason, kept, note, want string }{
		{"not-worth-it", "", "too small", "- reason: not-worth-it\n- note: too small\n"},
		{"fixed", "", "", "- reason: fixed\n"},
		{"obsolete", "", "gone", "- reason: obsolete\n- note: gone\n"},
		{"duplicate", kept, "same cause", "- reason: duplicate\n- note: " + kept + " same cause\n"},
	} {
		t.Run(c.reason, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			write(t, store, "later", "01", "backlog-ticket", servertest.TicketOpts{})
			backlog(t, store, "later")
			h := holdingJudges(t, store, "01")
			liveJudge(t, store, h)

			closed, refused, message := closeCall(t, h, followUp("01").String(), c.reason, c.kept, c.note)
			if refused || closed == "" {
				t.Fatalf("close = %q refused=%v %q", closed, refused, message)
			}

			waitNoLiveJudge(t, h)
			paths := archivedSlowScan(t, store)
			if len(paths) != 1 {
				t.Fatalf("archived = %q, want the follow-up", paths)
			}
			if text := read(t, paths[0]); !strings.Contains(text, c.want) {
				t.Errorf("archived ticket = %s, want %q", text, c.want)
			}
			if got := currentJudge(t, paths[0]); got != "" {
				t.Errorf("current judge = %q, want none", got)
			}
			if tk := read(t, paths[0]); strings.Contains(tk, "judge_result") {
				t.Errorf("archived ticket keeps a judge result: %s", tk)
			}
			// The close clears the follow-up's judge, so nothing reads the
			// cancelled judge as a failure.
			if reason, failed := failure(t, store, currentJudge(t, paths[0])); failed {
				t.Errorf("failure = %q, want none", reason)
			}
		})
	}
}

func TestPersonClose_RefusesWhatItCannotCloseAndClosesNothing(t *testing.T) {
	t.Parallel()
	r := start(t, seedLists(t))
	own := "proj:follow-ups/05"
	for name, c := range map[string]struct{ address, reason, kept string }{
		"a duplicate without an address":      {own, "duplicate", ""},
		"a duplicate of itself":               {own, "duplicate", own},
		"a duplicate of a ticket off the set": {own, "duplicate", "proj:nowhere/01"},
		"a duplicate of a built ticket":       {own, "duplicate", "proj:merged/01"},
		"an unknown reason":                   {own, "later", ""},
		"a ticket that is not a follow-up":    {"proj:later/01", "fixed", ""},
	} {
		if closed, refused, _ := closeCall(t, r.h, c.address, c.reason, c.kept, ""); !refused || closed != "" {
			t.Errorf("%s: closed=%q refused=%v, want a refusal", name, closed, refused)
		}
	}
	if _, err := os.Stat(followUpPath(r.h.TicketStore, "05", "judged")); err != nil {
		t.Errorf("the follow-up left its place: %v", err)
	}
	if _, err := os.Stat(filepath.Join(r.h.TicketStore, "proj", tickets.ArchivedFollowUpsEpic)); err == nil {
		t.Error("an archive epic was created by a refused close")
	}
}

func TestKeptTickets_ListsWhatADuplicateCanKeep(t *testing.T) {
	t.Parallel()
	seed := seedLists(t)
	r := start(t, func(store string) {
		seed(store)
		// Made only from the follow-up itself.
		write(t, store, "work", "03", "from-judged", servertest.TicketOpts{OriginalAddress: "proj:follow-ups/05"})
		// A batch of the follow-up and follow-up 02, each promoted into it.
		write(t, store, "work", "04", "batch", servertest.TicketOpts{OriginalAddress: "[proj:follow-ups/05, proj:follow-ups/02]"})
		for id, orig := range map[string]string{"01": "02", "02": "05"} {
			write(t, store, "follow-ups-archived", id, "promoted-"+orig, servertest.TicketOpts{Status: "cancelled", OriginalAddress: "proj:follow-ups/" + orig})
			appendFile(t, ticketPath(store, "follow-ups-archived", id, "promoted-"+orig), "\n## Resolution\n\n- reason: promoted\n")
		}
		servertest.WriteTicketWith(t, store, "other", "follow-ups", "01", "elsewhere", servertest.TicketOpts{})
	})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := r.h.Client.Judges.KeptTickets(ctx, "proj:follow-ups/05")
	if err != nil || res.Refused {
		t.Fatalf("kept = %+v, %v", res, err)
	}
	var got []string
	for _, k := range res.Tickets {
		if k.Title == "" {
			t.Errorf("row %s has no title", k.Address)
		}
		got = append(got, k.Address)
	}
	slices.Sort(got)
	want := []string{
		"proj:follow-ups-archived/01", // the other follow-up of its batch
		"proj:follow-ups/01", "proj:follow-ups/03", "proj:follow-ups/04", "proj:follow-ups/06", "proj:follow-ups/07",
		"proj:later/01",
		"proj:work/01", // unbuilt, made from follow-ups 02 and 03
	}
	if !slices.Equal(got, want) {
		t.Errorf("kept set = %q, want %q", got, want)
	}
}
