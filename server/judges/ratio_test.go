package judges_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets/schema"
)

// seedJudged writes n done judged tickets of harness whose work is ratio times
// their plain estimate, from id first on, in epic.
func seedJudged(t *testing.T, store, epic string, first, n int, harness string, ratio float64) {
	t.Helper()
	const plain, prefix = 1000, 500
	for i := range n {
		write(t, store, epic, fmt.Sprintf("%02d", first+i), fmt.Sprintf("seed-%02d", first+i), servertest.TicketOpts{
			Status: "done", DoneAt: fmt.Sprintf("2026-03-%02dT00:00:00Z", 1+i),
			PlainEstimate: plain, JudgeHarness: harness,
			ActualContextWindow: prefix + int(ratio*plain), PrefixTokens: prefix,
		})
	}
}

func TestSubmit_AReadyResultConvertsItsEstimateAtTheLearnedRatioOnce(t *testing.T) {
	var archivedSeed string
	r, _ := judging(t, func(store string) {
		// Nine live and one archived: ten samples at a ratio of 2.
		seedJudged(t, store, "history", 1, 9, "claude", 2)
		archivedSeed = ".archive/old-history"
		seedJudged(t, store, archivedSeed, 1, 1, "claude", 2)
	})

	if got := r.submit(t, judge, judged, readyResult()); got.Refused {
		t.Fatalf("refused: %s", got.Message)
	}

	first := ticketPath(r.h.TicketStore, "ready-follow-ups", "02", "first")
	second := ticketPath(r.h.TicketStore, "ready-follow-ups", "03", "second")
	for path, want := range map[string]int{first: 6000, second: 8000} {
		if tk, err := schema.ParseTicket(path); err != nil || tk.ExpectedContextWindow != want {
			t.Errorf("%s window = %d (err %v), want %d", path, tk.ExpectedContextWindow, err, want)
		}
	}
	paths := archivedPaths(t, r.h.TicketStore)
	if len(paths) != 1 {
		t.Fatalf("archived = %q, want the follow-up", paths)
	}
	if tk, err := schema.ParseTicket(paths[0]); err != nil || tk.PlainEstimate != 7000 || tk.ConvertedSize != 14000 {
		t.Errorf("archived follow-up plain = %d, converted = %d (err %v), want 7000 and 14000", tk.PlainEstimate, tk.ConvertedSize, err)
	}

	// Later work moves the median, and the published windows stay as they were.
	seedJudged(t, r.h.TicketStore, archivedSeed, 2, 30, "claude", 3)
	if tk, err := schema.ParseTicket(first); err != nil || tk.ExpectedContextWindow != 6000 {
		t.Errorf("window after the median moved = %d (err %v), want 6000", tk.ExpectedContextWindow, err)
	}
}

// recreateOn replaces judge's record with one that saves harness, and reads its
// assignment again.
func (r rig) recreateOn(t *testing.T, harness string) {
	t.Helper()
	r.judges = judges.New(judges.Deps{
		StateDir: r.h.StateDir, Projects: storeProjects(r.h.TicketStore),
		Harness: func(string) string { return harness },
	})
	r.create(t, judge, "")
	r.all(t, judge)
}

// wantPublished checks the harness and the window of the two published parts.
func wantPublished(t *testing.T, store, harness string, first, second int) {
	t.Helper()
	for path, want := range map[string]int{
		ticketPath(store, "ready-follow-ups", "02", "first"):  first,
		ticketPath(store, "ready-follow-ups", "03", "second"): second,
	} {
		tk, err := schema.ParseTicket(path)
		if err != nil || tk.JudgeHarness != harness || tk.ExpectedContextWindow != want {
			t.Errorf("%s harness = %q, window = %d (err %v), want %q and %d", path, tk.JudgeHarness, tk.ExpectedContextWindow, err, harness, want)
		}
	}
}

func TestSubmit_AReadyResultKeepsTheJudgesHarness(t *testing.T) {
	r, _ := judging(t, nil)
	r.recreateOn(t, "codex")

	if got := r.submit(t, judge, judged, readyResult()); got.Refused {
		t.Fatalf("refused: %s", got.Message)
	}

	wantPublished(t, r.h.TicketStore, "codex", 6150, 8200)
	paths := archivedPaths(t, r.h.TicketStore)
	if len(paths) != 1 {
		t.Fatalf("archived = %q, want the follow-up", paths)
	}
	if tk, err := schema.ParseTicket(paths[0]); err != nil || tk.ConvertedSize != 14350 {
		t.Errorf("archived follow-up converted = %d (err %v), want 14350", tk.ConvertedSize, err)
	}
}

func TestSubmit_APartOverTheSavedLimitIsRefusedThenChainedPartsAreAccepted(t *testing.T) {
	r, _ := judging(t, nil)
	// The start ratio of 1.49 leaves 40268 plain tokens to a part.
	oversized := readyResult(func(res *wirejudges.Result) {
		res.Parts = res.Parts[:1]
		res.Parts[0].Estimate = 50000
	})

	got := r.submit(t, judge, judged, oversized)

	if !got.Refused || !strings.Contains(got.Message, "50000 is over the limit of 40268 tokens") || !strings.Contains(got.Message, "chained parts") {
		t.Fatalf("got %+v, want the refusal with the number and the chained-parts text", got)
	}
	chained := readyResult(func(res *wirejudges.Result) {
		res.Parts[0].Estimate, res.Parts[1].Estimate = 30000, 30000
	})
	if got := r.submit(t, judge, judged, chained); got.Refused {
		t.Fatalf("chained parts refused: %s", got.Message)
	}
	second := ticketPath(r.h.TicketStore, "ready-follow-ups", "03", "second")
	if tk, err := schema.ParseTicket(second); err != nil || len(tk.BlockedBy) != 1 || tk.BlockedBy[0] != "02" {
		t.Errorf("second ticket blocked_by = %v (err %v), want [02]", tk.BlockedBy, err)
	}
}

func TestSubmit_PartsOfOneResultMustBeChained(t *testing.T) {
	r, _ := judging(t, nil)
	unchained := readyResult(func(res *wirejudges.Result) { res.Parts[1].BlockedBy = nil })

	got := r.submit(t, judge, judged, unchained)

	if !got.Refused || !strings.Contains(got.Message, "this part must be blocked by part 1") {
		t.Fatalf("got %+v, want the chain refusal", got)
	}
	if paths := archivedPaths(t, r.h.TicketStore); len(paths) > 0 {
		t.Errorf("archived = %q, want none", paths)
	}
}
