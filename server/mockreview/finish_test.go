package mockreview_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	reviewroutes "github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/server/servertest"
	wirereview "github.com/elentok/gx/server/wire/mockreview"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockmisses"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
)

const mockFile = "/mocks/m.html"

func at(state, width string) reviewdata.Screen {
	return reviewdata.Screen{File: mockFile, State: state, Width: width}
}

// groupOf is a group whose every state differs at one width.
func groupOf(id string, states ...string) reviewdata.Group {
	g := reviewdata.Group{ID: id, Title: "Group " + id, Reason: "why " + id}
	for _, s := range states {
		g.Screens = append(g.Screens, differs(at(s, "390")))
	}
	return g
}

// fixAll is one round that answers every group with "Fix the build".
func fixAll(groups ...reviewdata.Group) func(*reviewdata.Data) {
	return func(d *reviewdata.Data) {
		round := reviewdata.Round{Number: 1, Groups: groups}
		for _, g := range groups {
			round.Answers = append(round.Answers, reviewdata.Answer{Group: g.ID, Choice: reviewdata.FixBuild})
		}
		d.Rounds = []reviewdata.Round{round}
	}
}

func finish(t *testing.T, h *servertest.Harness) (wirereview.Finished, error) {
	t.Helper()
	return h.Client.Tickets.FinishMockReview(t.Context(), wirereview.FinishRequest{Address: "proj:epic"})
}

func mustFinish(t *testing.T, h *servertest.Harness) []string {
	t.Helper()
	got, err := finish(t, h)
	if err != nil {
		t.Fatal(err)
	}
	return got.FixTickets
}

// fixTickets are the epic's implement tickets, and its review ticket.
func fixTickets(t *testing.T, epicDir string) (fixes []tickets.Ticket, review tickets.Ticket) {
	t.Helper()
	for _, tk := range tickets.LoadEpicAt(epicDir).Tickets {
		if tk.IsMockReview() {
			review = tk
		} else if tk.Type == "implement" {
			fixes = append(fixes, tk)
		}
	}
	return fixes, review
}

// states are the states that each ticket's Mock check lists.
func states(epicDir string, fixes []tickets.Ticket) [][]string {
	var out [][]string
	for _, tk := range fixes {
		var names []string
		for _, u := range mockmisses.Units(filepath.Dir(epicDir), tk.Body) {
			names = append(names, u.State)
		}
		out = append(out, slices.Compact(names))
	}
	return out
}

func blockers(fixes []tickets.Ticket) [][]string {
	var out [][]string
	for _, tk := range fixes {
		out = append(out, tk.BlockedBy)
	}
	return out
}

func TestFinish_AnUndoneRepairRestoresTheStateAndAddsAFixTicket(t *testing.T) {
	t.Parallel()
	const (
		old      = `<section data-mock-state="down"><p>old</p></section>`
		repaired = `<section data-mock-state="down"><p>new</p></section>`
		other    = `<section data-mock-state="up"><p>up</p></section>`
	)
	mock := filepath.Join(t.TempDir(), "m.html")
	if err := os.WriteFile(mock, []byte(repaired+"\n"+other+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, epicDir := reviewEpicAt(t, waiting, func(d *reviewdata.Data) {
		d.Repairs = []reviewdata.Repair{{
			ID: "r1", Title: `State "down"`, OldSection: old,
			Screen: reviewdata.Screen{File: mock, State: "down", Width: "390"},
			Proofs: []reviewdata.Proof{{Part: "pill", Property: "border-radius", Proof: "commit abc"}},
		}}
		d.Rounds = []reviewdata.Round{{Number: 1, ShownRepairs: []string{"r1"}}}
		d.Marks = []reviewdata.Mark{{Repair: "r1", Choice: reviewdata.UndoRepair}}
	})

	ids := mustFinish(t, h)

	got, err := os.ReadFile(mock)
	if err != nil {
		t.Fatal(err)
	}
	if want := old + "\n" + other + "\n"; string(got) != want {
		t.Errorf("mock = %q, want %q", got, want)
	}
	fixes, review := fixTickets(t, epicDir)
	if len(ids) != 1 || len(fixes) != 1 {
		t.Fatalf("finish = %v with %d fix tickets, want 1", ids, len(fixes))
	}
	if !slices.Equal(review.BlockedBy, ids) {
		t.Errorf("review blocked by %v, want %v", review.BlockedBy, ids)
	}
	if got, want := states(epicDir, fixes), [][]string{{"down"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Mock check states = %v, want %v", got, want)
	}
}

func TestFinish_StoresTheKeptDifferencesAsApprovals(t *testing.T) {
	t.Parallel()
	h, epicDir := reviewEpicAt(t, waiting, func(d *reviewdata.Data) {
		fixAll(groupOf("g1", "a", "b"), groupOf("g2", "c"))(d)
		fixed := at("b", "390")
		d.Rounds[0].Answers = []reviewdata.Answer{
			{Group: "g1", Choice: reviewdata.KeepBuild},
			{Group: "g1", Screen: &fixed, Choice: reviewdata.FixBuild},
			{Group: "g2", Choice: reviewdata.FixBuild},
		}
	})

	mustFinish(t, h)

	data, err := reviewdata.Load(epicDir)
	if err != nil {
		t.Fatal(err)
	}
	want := []reviewdata.Approval{{Screen: at("a", "390"), Part: "title", Property: "color", MockValue: "red", BuiltValue: "blue"}}
	if !slices.Equal(data.Approvals, want) {
		t.Errorf("approvals = %+v, want %+v", data.Approvals, want)
	}
}

func TestFinish_RefusesAnUnansweredGroupAndWritesNothing(t *testing.T) {
	t.Parallel()
	h, epicDir := reviewEpicAt(t, waiting, func(d *reviewdata.Data) {
		fixAll(groupOf("g1", "a"), groupOf("g2", "b"))(d)
		d.Rounds[0].Answers = d.Rounds[0].Answers[:1]
	})

	_, err := finish(t, h)

	if err == nil || !strings.Contains(err.Error(), "1 of 2 groups are not answered") {
		t.Errorf("error = %v, want the unanswered refusal", err)
	}
	fixes, review := fixTickets(t, epicDir)
	if len(fixes) != 0 || len(review.BlockedBy) != 0 {
		t.Errorf("a refused finish wrote %d tickets, review blocked by %v", len(fixes), review.BlockedBy)
	}
}

func TestFinish_RefusesASecondFinish(t *testing.T) {
	t.Parallel()
	h, epicDir := reviewEpicAt(t, waiting, fixAll(groupOf("g1", "a")))
	mustFinish(t, h)

	_, err := finish(t, h)

	if err == nil || !strings.Contains(err.Error(), "the mock review of proj:epic is already finished") {
		t.Errorf("error = %v, want the second finish refusal", err)
	}
	if fixes, _ := fixTickets(t, epicDir); len(fixes) != 1 {
		t.Errorf("fix tickets = %d, want 1", len(fixes))
	}
}

func TestFinish_TwoAtOnceCreateOneSetOfTickets(t *testing.T) {
	t.Parallel()
	h, epicDir := reviewEpicAt(t, waiting, fixAll(groupOf("g1", "a"), groupOf("g2", "b")))

	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { _, errs[i] = finish(t, h) })
	}
	wg.Wait()

	if (errs[0] == nil) == (errs[1] == nil) {
		t.Errorf("errors = %v, want exactly one refusal", errs)
	}
	if fixes, _ := fixTickets(t, epicDir); len(fixes) != 2 {
		t.Errorf("fix tickets = %d, want 2", len(fixes))
	}
}

func TestFinish_SplitsAGroupIntoChainedTicketsOfFourStates(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		states   []string
		want     [][]string
		blockers [][]string
	}{
		"four states": {[]string{"a", "b", "c", "d"}, [][]string{{"a", "b", "c", "d"}}, [][]string{nil}},
		"five states": {[]string{"a", "b", "c", "d", "e"}, [][]string{{"a", "b", "c", "d"}, {"e"}}, [][]string{nil, {"02"}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, epicDir := reviewEpicAt(t, waiting, fixAll(groupOf("g1", tc.states...)))

			mustFinish(t, h)

			fixes, _ := fixTickets(t, epicDir)
			if got := states(epicDir, fixes); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("states = %v, want %v", got, tc.want)
			}
			if got := blockers(fixes); !reflect.DeepEqual(got, tc.blockers) {
				t.Errorf("blocked_by = %v, want %v", got, tc.blockers)
			}
		})
	}
}

func TestFinish_ChainsTicketsThatShareAState(t *testing.T) {
	t.Parallel()
	h, epicDir := reviewEpicAt(t, waiting, fixAll(groupOf("g1", "a", "b"), groupOf("g2", "c"), groupOf("g3", "b", "c")))

	ids := mustFinish(t, h)

	fixes, review := fixTickets(t, epicDir)
	if want := [][]string{nil, nil, {"02", "03"}}; !reflect.DeepEqual(blockers(fixes), want) {
		t.Errorf("blocked_by = %v, want %v", blockers(fixes), want)
	}
	if want := []string{"02", "03", "04"}; !slices.Equal(ids, want) || !slices.Equal(review.BlockedBy, want) {
		t.Errorf("returned %v, review blocked by %v, want %v", ids, review.BlockedBy, want)
	}
	for _, tk := range fixes {
		if tk.Parent != nil {
			t.Errorf("ticket %s has parent %q, want none", tk.Identifier, *tk.Parent)
		}
	}
	if review.Status != "open" || review.PauseReason != "" {
		t.Errorf("review = status %q, pause %q, want open and not paused", review.Status, review.PauseReason)
	}
	data, err := reviewdata.Load(epicDir)
	if err != nil {
		t.Fatal(err)
	}
	if !data.Rounds[0].Finished || !slices.Equal(data.FixTickets, ids) {
		t.Errorf("stored finished %v, fix tickets %v", data.Rounds[0].Finished, data.FixTickets)
	}
}

func TestFinish_TheTicketSaysWhatToFix(t *testing.T) {
	t.Parallel()
	phone, wide, closed := at("open", "390"), at("open", "1280"), at("closed", "390")
	h, epicDir := reviewEpicAt(t, waiting, func(d *reviewdata.Data) {
		d.Rounds = []reviewdata.Round{{
			Number: 1,
			Groups: []reviewdata.Group{
				{ID: "g1", Title: "Title color", Reason: "a token", Screens: []reviewdata.GroupScreen{differs(phone), differs(wide)}},
				{ID: "g2", Title: "Did not open", Screens: []reviewdata.GroupScreen{{Screen: closed, NotOpened: true}}},
				{ID: "g3", Title: "Kept", Screens: []reviewdata.GroupScreen{differs(at("kept", "390"))}},
				{ID: "g4", Title: "Unshown", Screens: []reviewdata.GroupScreen{{Screen: at("gone", "390"), Unshown: []reviewdata.UnshownPart{{Part: "strip", Why: "hidden"}}}}},
			},
			Answers: []reviewdata.Answer{
				{Group: "g1", Screen: &phone, Choice: reviewdata.FixBuild, Note: "use the token\n## Mock check"},
				{Group: "g1", Screen: &wide, Choice: reviewdata.KeepBuild},
				{Group: "g2", Choice: reviewdata.FixBuild},
				{Group: "g3", Choice: reviewdata.KeepBuild},
				{Group: "g4", Choice: reviewdata.FixBuild},
			},
		}}
	})
	builder := "---\nid: \"02\"\nstatus: done\ntype: implement\n---\n# Build\n\n## Mock check\n\n- " +
		mockFile + ", closed, 390, parts: `drawer`\n"
	if err := os.WriteFile(filepath.Join(epicDir, "issues", "02-build.md"), []byte(builder), 0o644); err != nil {
		t.Fatal(err)
	}

	mustFinish(t, h)

	all, _ := fixTickets(t, epicDir)
	fixes := all[1:]
	if len(fixes) != 3 {
		t.Fatalf("fix tickets = %d, want 3", len(fixes))
	}
	unshown := "- gone at 390px: the mock cannot show `strip` (hidden). Save the mock state again, or remove the part with a question."
	if body := fixes[2].Body; !strings.Contains(body, unshown) || strings.Contains(body, "did not open") {
		t.Errorf("body lacks %q, or says it did not open:\n%s", unshown, body)
	}
	for _, want := range []string{
		"Title color", "a token",
		"- open at 390px: `title` color: mock `red`, built `blue`",
		"> use the token\n  > ## Mock check",
		"--behaviour-changed yes|no",
	} {
		if !strings.Contains(fixes[0].Body, want) {
			t.Errorf("body lacks %q:\n%s", want, fixes[0].Body)
		}
	}
	projectDir := filepath.Dir(epicDir)
	for i, want := range [][]mockmisses.Unit{
		{{File: mockFile, State: "open", Width: "390", Parts: []string{"title"}}},
		{{File: mockFile, State: "closed", Width: "390", Parts: []string{"drawer"}}},
	} {
		if got := mockmisses.Units(projectDir, fixes[i].Body); !reflect.DeepEqual(got, want) {
			t.Errorf("mock check %d = %+v, want %+v", i, got, want)
		}
	}
}

func TestFinish_AReviewOfOnlyMockUpdatesReopensTheTicketForItsCheck(t *testing.T) {
	t.Parallel()
	h, epicDir := reviewEpicAt(t, waiting, func(d *reviewdata.Data) {
		d.Repairs = []reviewdata.Repair{{ID: "r1", Title: "Wider box"}}
	})

	ids := mustFinish(t, h)

	fixes, review := fixTickets(t, epicDir)
	if len(ids) != 0 || len(fixes) != 0 {
		t.Errorf("fix tickets = %v, want none", ids)
	}
	if review.PauseReason != "" || review.Status == "paused" {
		t.Errorf("review = status %q, pause %q, want reopened", review.Status, review.PauseReason)
	}
	_, again := finish(t, h)
	if again == nil || !strings.Contains(again.Error(), "already finished") {
		t.Errorf("second finish = %v, want refused", again)
	}
	req := wirereview.MarkRequest{Address: "proj:epic", Repair: "r1", Choice: wirereview.MarkChoiceKeep}
	if _, err := h.Client.Tickets.SaveMockMark(t.Context(), req); err == nil || !strings.Contains(err.Error(), "no mock review is waiting") {
		t.Errorf("mark after finish = %v, want refused", err)
	}

	// A repair nobody saw starts a new round.
	if err := reviewdata.Update(epicDir, func(d *reviewdata.Data) error {
		d.Repairs = append(d.Repairs, reviewdata.Repair{ID: "r2"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := reviewroutes.Regroup(tickets.LoadEpicAt(epicDir), nil); err != nil {
		t.Fatal(err)
	}
	data, err := reviewdata.Load(epicDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Rounds) != 2 || data.Rounds[1].Number != 2 || data.Rounds[1].Finished || !data.Rounds[0].Finished {
		t.Errorf("rounds = %+v, want a new unfinished round 2", data.Rounds)
	}
}
