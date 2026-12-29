package mockreview_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	wirereview "github.com/elentok/gx/server/wire/mockreview"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
)

var (
	wideRef  = &wirereview.ScreenRef{File: "m.html", State: "open", Width: "1280"}
	phoneRef = &wirereview.ScreenRef{File: "m.html", State: "open", Width: "390"}
)

// unanswered is the full review before the Person saved anything.
func unanswered(d *reviewdata.Data) {
	seedFullReview(d)
	d.Rounds[1].Answers, d.Marks = nil, nil
}

func answer(t *testing.T, h *servertest.Harness, group string, screen *wirereview.ScreenRef, choice wirereview.Choice, note string) wirereview.Saved {
	t.Helper()
	got, err := h.Client.Tickets.SaveMockAnswer(t.Context(), wirereview.AnswerRequest{
		Address: "proj:epic", Group: group, Screen: screen, Choice: choice, Note: note,
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func mark(t *testing.T, h *servertest.Harness, choice wirereview.MarkChoice) {
	t.Helper()
	req := wirereview.MarkRequest{Address: "proj:epic", Repair: "r1", Choice: choice}
	if _, err := h.Client.Tickets.SaveMockMark(t.Context(), req); err != nil {
		t.Fatal(err)
	}
}

// answers are the saved answers of group g1: the group's, then each screen's.
func answers(t *testing.T, h *servertest.Harness) []*wirereview.Answer {
	t.Helper()
	g := read(t, h).Groups[0]
	return []*wirereview.Answer{g.Answer, g.Screens[0].Answer, g.Screens[1].Answer}
}

func wantAnswers(t *testing.T, h *servertest.Harness, group, wide, phone *wirereview.Answer) {
	t.Helper()
	want := []*wirereview.Answer{group, wide, phone}
	if got := answers(t, h); !reflect.DeepEqual(got, want) {
		t.Errorf("answers (group, wide, phone) = %+v, want %+v", got, want)
	}
}

func TestSave_AnAnswerAndItsNoteComeBackAfterARestart(t *testing.T) {
	t.Parallel()
	h := reviewEpic(t, waiting, unanswered)

	saved := answer(t, h, "g1", nil, wirereview.ChoiceKeep, "as built")
	h.Restart(t)

	if !reflect.DeepEqual(saved, wirereview.Saved{Answered: 1, Total: 2, AnsweredGroups: []string{"g1"}}) {
		t.Errorf("saved = %+v, want 1 of 2: g1", saved)
	}
	wantAnswers(t, h, &wirereview.Answer{Choice: wirereview.ChoiceKeep, Note: "as built"}, nil, nil)
	if got := read(t, h); got.Answered != 1 || got.Total != 2 {
		t.Errorf("read answered = %d of %d, want 1 of 2", got.Answered, got.Total)
	}
}

func TestSave_AGroupCountsOnlyWhenEveryScreenIsAnswered(t *testing.T) {
	t.Parallel()
	h := reviewEpic(t, waiting, unanswered)
	fix := &wirereview.Answer{Choice: wirereview.ChoiceFix}
	keep := &wirereview.Answer{Choice: wirereview.ChoiceKeep}
	step := func(saved wirereview.Saved, want int) {
		t.Helper()
		if saved.Answered != want {
			t.Errorf("saved answered = %d, want %d", saved.Answered, want)
		}
		wantIDs := []string{"g1"}[:want]
		if !reflect.DeepEqual(saved.AnsweredGroups, wantIDs) {
			t.Errorf("saved answered groups = %#v, want %#v", saved.AnsweredGroups, wantIDs)
		}
		got := read(t, h)
		if got.Answered != want || got.Groups[0].Answered != (want == 1) {
			t.Errorf("read answered = %d, g1 flag %v, want %d", got.Answered, got.Groups[0].Answered, want)
		}
	}

	step(answer(t, h, "g1", wideRef, wirereview.ChoiceFix, ""), 0)
	step(answer(t, h, "g1", phoneRef, wirereview.ChoiceKeep, ""), 1)
	wantAnswers(t, h, nil, fix, keep)
	step(answer(t, h, "g1", wideRef, "", ""), 0)
	wantAnswers(t, h, nil, nil, keep)

	// A group answer replaces the screen answers.
	step(answer(t, h, "g1", nil, wirereview.ChoiceKeep, ""), 1)
	wantAnswers(t, h, keep, nil, nil)
	// A screen answer splits the group answer, so the other screen keeps it.
	step(answer(t, h, "g1", wideRef, wirereview.ChoiceFix, ""), 1)
	wantAnswers(t, h, nil, fix, keep)
	step(answer(t, h, "g1", nil, wirereview.ChoiceKeep, ""), 1)
	step(answer(t, h, "g1", phoneRef, "", ""), 0)
	wantAnswers(t, h, nil, keep, nil)
	step(answer(t, h, "g1", nil, "", ""), 0)
	wantAnswers(t, h, nil, nil, nil)
}

func TestSave_TheEachScreenSwitchIsKept(t *testing.T) {
	t.Parallel()
	h := reviewEpic(t, waiting, unanswered)
	flip := func(each bool) {
		t.Helper()
		req := wirereview.AnswerRequest{Address: "proj:epic", Group: "g1", Each: &each}
		if _, err := h.Client.Tickets.SaveMockAnswer(t.Context(), req); err != nil {
			t.Fatal(err)
		}
		if got := read(t, h).Groups[0].Each; got != each {
			t.Errorf("each = %v, want %v", got, each)
		}
	}
	keep := &wirereview.Answer{Choice: wirereview.ChoiceKeep, Note: "n"}
	fix := &wirereview.Answer{Choice: wirereview.ChoiceFix, Note: "both"}

	answer(t, h, "g1", nil, wirereview.ChoiceKeep, "n")
	flip(true)
	wantAnswers(t, h, nil, keep, keep)
	// Equal answers stay as the group's.
	flip(false)
	wantAnswers(t, h, keep, nil, nil)

	flip(true)
	// The note is the group's, so a screen save gives it to every screen.
	answer(t, h, "g1", wideRef, wirereview.ChoiceFix, "both")
	wantAnswers(t, h, nil, fix, &wirereview.Answer{Choice: wirereview.ChoiceKeep, Note: "both"})
	flip(false)
	wantAnswers(t, h, nil, nil, nil)
}

func TestSave_UndoAndKeepMarksAreReadBack(t *testing.T) {
	t.Parallel()
	h, epicDir := reviewEpicAt(t, waiting, unanswered)
	// stored are the marks a fresh server reads from the epic.
	stored := func() []reviewdata.Mark {
		t.Helper()
		data, err := reviewdata.Load(epicDir)
		if err != nil {
			t.Fatal(err)
		}
		return data.Marks
	}

	mark(t, h, wirereview.MarkChoiceUndo)
	h.Restart(t)

	if !read(t, h).Repairs[0].Undone {
		t.Error("the repair is not marked Undo")
	}
	if want := []reviewdata.Mark{{Repair: "r1", Choice: reviewdata.UndoRepair}}; !slices.Equal(stored(), want) {
		t.Errorf("marks = %+v, want %+v", stored(), want)
	}

	mark(t, h, wirereview.MarkChoiceKeep)

	if read(t, h).Repairs[0].Undone {
		t.Error("the repair is still marked Undo after Keep")
	}
	if want := []reviewdata.Mark{{Repair: "r1", Choice: reviewdata.KeepRepair}}; !slices.Equal(stored(), want) {
		t.Errorf("marks = %+v, want %+v", stored(), want)
	}
}

// Other open pages refetch on this event, as the review data file is not a ticket
// file and so raises none by itself.
func TestSave_PublishesThatTheReviewTicketChanged(t *testing.T) {
	t.Parallel()
	cases := map[string]func(*testing.T, *servertest.Harness){
		"answer": func(t *testing.T, h *servertest.Harness) { answer(t, h, "g1", nil, wirereview.ChoiceKeep, "") },
		"mark":   func(t *testing.T, h *servertest.Harness) { mark(t, h, wirereview.MarkChoiceUndo) },
	}
	for name, save := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := reviewEpic(t, waiting, unanswered)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			snap, err := h.Client.Snapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			events, err := h.Client.Events(ctx, snap.Seq)
			if err != nil {
				t.Fatal(err)
			}

			save(t, h)

			for {
				select {
				case ev, ok := <-events:
					if !ok {
						t.Fatal("no ticket-changed event for proj:epic/01")
					}
					if ev.Type == wire.EventTicketChanged && ev.Address == "proj:epic/01" {
						return
					}
				case <-ctx.Done():
					t.Fatal("no ticket-changed event for proj:epic/01")
				}
			}
		})
	}
}

func TestSave_KeepingAnUnshowablePartRemovesItWhereItIsKept(t *testing.T) {
	t.Parallel()
	store, u := newStoredUnionEpic(t)
	u.twoWidths(t)
	stripHiddenWhenDown := cannotShow("hidden", []string{"strip"}, "down", "wide-down")
	u.check(t, nil, stripHiddenWhenDown)
	servertest.WriteTicketWith(t, store, "proj", "epic", "03", "mock-review",
		servertest.TicketOpts{Type: "mock-review", PauseReason: "mock-review"})
	h := servertest.StartWithStore(t, store)
	answer(t, h, "g1", nil, wirereview.ChoiceKeep, "")
	mustFinish(t, h)

	removals, err := mockapprovals.LoadRemovals(u.epic, u.load().Tickets)
	if err != nil {
		t.Fatal(err)
	}
	screen := func(state, width string) reviewdata.Screen {
		return reviewdata.Screen{File: u.mock, State: state, Width: width}
	}
	for s, want := range map[reviewdata.Screen]bool{
		screen("down", "390"):       true,
		screen("wide-down", "1280"): true,
		screen("up", "390"):         false,
	} {
		if got := removals.Part(s, "strip"); got != want {
			t.Errorf("%s %s: removed = %t, want %t", s.State, s.Width, got, want)
		}
	}

	u.check(t, nil, stripHiddenWhenDown)

	if round := u.round(t); !round.Finished {
		t.Errorf("asked again in %+v, want no new round", round.Groups)
	}
}

func TestSave_RefusesWithANamedMessage(t *testing.T) {
	t.Parallel()
	closedRef := &wirereview.ScreenRef{File: "m.html", State: "closed", Width: "390"}
	h := reviewEpic(t, waiting, unanswered)
	finished := reviewEpic(t, servertest.TicketOpts{Status: "done"}, unanswered)
	answer := func(h *servertest.Harness, req wirereview.AnswerRequest) error {
		req.Address = "proj:epic"
		_, err := h.Client.Tickets.SaveMockAnswer(t.Context(), req)
		return err
	}
	mark := func(h *servertest.Harness, repair string, choice wirereview.MarkChoice) error {
		_, err := h.Client.Tickets.SaveMockMark(t.Context(), wirereview.MarkRequest{Address: "proj:epic", Repair: repair, Choice: choice})
		return err
	}
	fix := wirereview.ChoiceFix
	keep := wirereview.ChoiceKeep

	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"unknown group":  {answer(h, wirereview.AnswerRequest{Group: "g9", Choice: fix}), "unknown group g9"},
		"unknown screen": {answer(h, wirereview.AnswerRequest{Group: "g2", Screen: wideRef, Choice: fix}), "unknown screen m.html open 1280 in group g2"},
		"unknown choice": {answer(h, wirereview.AnswerRequest{Group: "g1", Choice: "maybe"}), "choice must be fix or keep, or empty to clear"},
		"keep a screen that did not open": {
			answer(h, wirereview.AnswerRequest{Group: "g2", Screen: closedRef, Choice: keep}),
			"screen m.html closed 390 did not open, so its build cannot be kept",
		},
		"keep a group with a screen that did not open": {
			answer(h, wirereview.AnswerRequest{Group: "g2", Choice: keep}),
			"screen m.html closed 390 did not open, so its build cannot be kept",
		},
		"unknown repair":            {mark(h, "r9", wirereview.MarkChoiceUndo), "unknown repair r9"},
		"unknown mark":              {mark(h, "r1", "maybe"), "choice must be undo or keep"},
		"answer, no waiting review": {answer(finished, wirereview.AnswerRequest{Group: "g1", Choice: fix}), "no mock review is waiting in proj:epic"},
		"mark, no waiting review":   {mark(finished, "r1", wirereview.MarkChoiceUndo), "no mock review is waiting in proj:epic"},
	} {
		if tc.err == nil || !strings.Contains(tc.err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want %q", name, tc.err, tc.want)
		}
	}
	if got := read(t, h); got.Answered != 0 || got.Repairs[0].Undone {
		t.Errorf("a refused save was stored: %d answered, undone %v", got.Answered, got.Repairs[0].Undone)
	}
}

func TestSave_AFailedWriteReturnsAnErrorAndStoresNothing(t *testing.T) {
	t.Parallel()
	h, epicDir := reviewEpicAt(t, waiting, unanswered)
	// A directory in place of the epic's lock file fails every write, not reads.
	lock := filepath.Join(epicDir, ".alloc.lock")
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lock, 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := h.Client.Tickets.SaveMockAnswer(t.Context(), wirereview.AnswerRequest{
		Address: "proj:epic", Group: "g1", Choice: wirereview.ChoiceFix,
	})

	if err == nil || !strings.Contains(err.Error(), ".alloc.lock") {
		t.Errorf("error = %v, want the failed write", err)
	}
	if got := read(t, h); got.Answered != 0 || got.Groups[0].Answer != nil {
		t.Errorf("a failed save was stored: %d answered, answer %+v", got.Answered, got.Groups[0].Answer)
	}
}
