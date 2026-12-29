package mockresults

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/forkprogress"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
)

const unsettledAddr = "gx:demo/02"

func (f fixture) unsettled(t *testing.T, worktree, premise string) string {
	t.Helper()
	return Unsettled(f.project, unsettledAddr, f.body(t), worktree, premise, nil, nil)
}

func TestUnsettled_ARemovedPartNeedsNoResult(t *testing.T) {
	f := newFixture(t, perStateCheck)
	removed := func(screen mockreview.Screen, part string) bool { return screen.State == "up" || part == "strip" }

	got := Unsettled(f.project, unsettledAddr, f.body(t), f.repo, "", nil, removed)

	if !strings.Contains(got, "down 390px part pill: no result") || strings.Contains(got, "part strip") || strings.Contains(got, " up ") {
		t.Fatalf("got:\n%s", got)
	}
	if n := UnsettledCount(f.project, unsettledAddr, f.body(t), f.repo, nil, removed); n != 1 {
		t.Errorf("count = %d, want 1", n)
	}
}

// addAll records a verdict for every unit of perStateCheck.
func addAll(t *testing.T, f fixture, verdict string) {
	t.Helper()
	for _, u := range [][2]string{{"down", "pill"}, {"down", "strip"}, {"up", "pill"}} {
		o := f.options(verdict, writeTestPNG(t, 32), writeTestPNG(t, 32))
		o.State, o.Part = u[0], u[1]
		if verdict == "fail" {
			o.PNGs, o.Note = nil, "colour differs"
		}
		if verdict == "unchecked" {
			o.PNGs, o.Note = nil, "no browser"
		}
		if verdict == "unshowable" {
			o.Verdict, o.PNGs, o.Note = "unchecked", nil, "the mock part is missing"
		}
		// Written as a line: Add refuses a web pass or fail.
		writeResult(t, f, o)
	}
}

// writeResult puts o's line in the ticket as `gx tickets mock check` would.
func writeResult(t *testing.T, f fixture, o AddOptions) {
	t.Helper()
	ids, err := CurrentIDs(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	r := Result{File: o.Mock, State: o.State, Width: o.Width, Part: o.Part, Verdict: o.Verdict, Binding: binding(o.Terminal, ids), MockHash: Hashes{}.Of(o.Mock, o.State, o.Terminal, nil), Note: o.Note}
	err = schema.UpdateTicketWithBody(f.ticket, func(_ *schema.Ticket, body *string) {
		*body = schema.SetSection(*body, Heading, replaceLine(schema.Section(*body, Heading), r))
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestUnsettled_NoResultNamesStateReasonAndCommand(t *testing.T) {
	f := newFixture(t, perStateCheck)
	got := f.unsettled(t, f.repo, "")
	for _, want := range []string{"down", "strip", "no result", "gx tickets mock check " + unsettledAddr} {
		if !strings.Contains(got, want) {
			t.Fatalf("refusal lacks %q:\n%s", want, got)
		}
	}
}

func TestUnsettled_VerdictsAndFreshness(t *testing.T) {
	cases := []struct {
		name    string
		verdict string
		change  func(f fixture)
		want    string // "" settled
	}{
		{"fresh pass", "pass", func(fixture) {}, ""},
		{"stale pass", "pass", func(f fixture) { testutil.WriteFile(t, f.repo, "webui/src/a.ts", "changed") }, "stale"},
		{"unchecked", "unchecked", func(fixture) {}, "unchecked"},
		{"fresh fail", "fail", func(fixture) {}, ""},
		{"stale fail", "fail", func(f fixture) { testutil.WriteFile(t, f.repo, "webui/src/a.ts", "changed") }, "stale"},
		{"none", "", func(fixture) {}, "no result"},
		{"fresh unshowable", "unshowable", func(fixture) {}, ""},
		{"stale unshowable", "unshowable", func(f fixture) { testutil.WriteFile(t, f.repo, "webui/src/a.ts", "changed") }, "stale"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, perStateCheck)
			if tc.verdict != "" {
				addAll(t, f, tc.verdict)
			}
			tc.change(f)
			got := f.unsettled(t, f.repo, "")
			if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
				t.Fatalf("want %q, got:\n%s", tc.want, got)
			}
		})
	}
}

func TestUnsettled_TerminalFailNeedsEveryDifferenceApproved(t *testing.T) {
	f := newFixture(t, perStateCheck)
	addAll(t, f, "pass")
	o := f.options("fail")
	o.State, o.Part, o.Note, o.Terminal = "down", "strip", "strip colour; strip width", true
	writeResult(t, f, o)
	approving := func(properties ...string) ApprovedFunc {
		return func(_, _, _ string, d mockreview.Difference) bool { return slices.Contains(properties, d.Property) }
	}
	for _, approved := range []ApprovedFunc{nil, approving("colour")} {
		got := Unsettled(f.project, unsettledAddr, f.body(t), f.repo, "", approved, nil)
		if !strings.Contains(got, "down 390px part strip: unapproved difference") || strings.Contains(got, "part pill") {
			t.Fatalf("got:\n%s", got)
		}
	}
	if got := Unsettled(f.project, unsettledAddr, f.body(t), f.repo, "", approving("colour", "width"), nil); got != "" {
		t.Fatalf("every difference is approved, got:\n%s", got)
	}
}

func TestUnsettled_TerminalPartTheMockCannotShowBlocks(t *testing.T) {
	f := newFixture(t, perStateCheck)
	addAll(t, f, "pass")
	o := f.options("unchecked")
	o.State, o.Part, o.Note, o.Terminal = "down", "strip", "the mock part is missing", true
	writeResult(t, f, o)
	if got := f.unsettled(t, f.repo, ""); !strings.Contains(got, "down 390px part strip: unchecked") {
		t.Fatalf("got:\n%s", got)
	}
}

// addUnshowable records down/strip through Add as the Agent would.
func addUnshowable(t *testing.T, f fixture, mark bool) {
	t.Helper()
	o := f.options("unchecked")
	o.State, o.Part, o.Note, o.Terminal, o.Unshowable = "down", "strip", "the strip is broken", true, mark
	if err := Add(o); err != nil {
		t.Fatal(err)
	}
}

func TestUnsettled_MarkedTerminalPartSettlesUntilStaleOrRerecorded(t *testing.T) {
	cases := []struct {
		name   string
		change func(t *testing.T, f fixture)
		want   string // "" settled
	}{
		{"fresh", func(*testing.T, fixture) {}, ""},
		{"stale", func(t *testing.T, f fixture) { testutil.WriteFile(t, f.repo, "notes.txt", "changed") }, "down 390px part strip: stale"},
		{"recorded again unmarked", func(t *testing.T, f fixture) { addUnshowable(t, f, false) }, "down 390px part strip: unchecked"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, perStateCheck)
			addAll(t, f, "pass")
			addUnshowable(t, f, true)
			tc.change(t, f)
			got := f.unsettled(t, f.repo, "")
			if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
				t.Fatalf("want %q, got:\n%s", tc.want, got)
			}
		})
	}
}

func TestAdd_UnshowableRefusals(t *testing.T) {
	cases := []struct {
		name     string
		verdict  string
		note     string
		terminal bool
		mark     bool
		state    string
		want     string
	}{
		{"no terminal flag", "unchecked", "broken", false, true, "down", "--unshowable needs --terminal"},
		{"pass", "pass", "", true, true, "down", "--unshowable takes only --verdict unchecked"},
		{"fail", "fail", "strip colour", true, true, "down", "--unshowable takes only --verdict unchecked"},
		{"hand-typed mark", "unchecked", UnshowableMark + "broken", true, false, "down", "only --unshowable writes"},
		{"state the mock lacks", "unchecked", "broken", true, true, "gone", `has no state "gone"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, perStateCheck+"\n- {mock}, gone, 390px, parts: pill")
			o := f.options(tc.verdict)
			o.State, o.Note, o.Terminal, o.Unshowable = tc.state, tc.note, tc.terminal, tc.mark

			err := Add(o)

			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Add = %v, want %q", err, tc.want)
			}
		})
	}
	t.Run("part the state lacks is accepted", func(t *testing.T) {
		f := newFixture(t, "- {mock}, up, 390px, parts: strip")
		o := f.options("unchecked")
		o.State, o.Part, o.Note, o.Terminal, o.Unshowable = "up", "strip", "not drawn", true, true

		if err := Add(o); err != nil {
			t.Fatal(err)
		}
	})
}

func TestUnsettled_OnlyTheChangedStateGoesStale(t *testing.T) {
	state := func(name, commit, clicks, width, doc string) string {
		return fmt.Sprintf("<section data-mock-state=%q data-mock-width=%q data-mock-build-clicks=%q data-mock-commit=%q>"+
			"<iframe srcdoc='%s<b data-mock-part=\"pill\"></b><i data-mock-part=\"strip\"></i>'></iframe></section>\n",
			name, width, clicks, commit, doc)
	}
	down := state("down", "c1", "a", "390", "one")
	cases := []struct {
		name  string
		up    string
		stale bool
	}{
		{"new commit only", state("up", "c2", "a", "390", "one"), false},
		{"markup", state("up", "c1", "a", "390", "two"), true},
		{"build clicks", state("up", "c1", "b", "390", "one"), true},
		{"size", state("up", "c1", "a", "400", "one"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, perStateCheck)
			testutil.WriteFile(t, f.project, "demo/mocks/01.html", down+state("up", "c1", "a", "390", "one"))
			addAll(t, f, "pass")
			testutil.WriteFile(t, f.project, "demo/mocks/01.html", down+tc.up)
			got := f.unsettled(t, f.repo, "")
			if strings.Contains(got, " down ") {
				t.Fatalf("the unchanged state is unsettled:\n%s", got)
			}
			if strings.Contains(got, " up ") != tc.stale {
				t.Fatalf("up stale = %v, want %v:\n%s", !tc.stale, tc.stale, got)
			}
		})
	}
}

func TestUnsettled_OneUncheckedPartBlocksItsState(t *testing.T) {
	f := newFixture(t, perStateCheck)
	addAll(t, f, "fail")
	o := f.options("unchecked")
	o.State, o.Part, o.Note = "down", "strip", "no browser"
	writeResult(t, f, o)
	got := f.unsettled(t, f.repo, "")
	if !strings.Contains(got, "not checked") || !strings.Contains(got, "down 390px part strip: unchecked") ||
		strings.Contains(got, "part pill") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestUnsettledCount_CountsStatesNotParts(t *testing.T) {
	f := newFixture(t, perStateCheck)
	// Three unsettled parts: two of "down", one of "up".
	if got := UnsettledCount(f.project, unsettledAddr, f.body(t), f.repo, nil, nil); got != 2 {
		t.Fatalf("count = %d, want 2", got)
	}
}

func TestUnsettled_SummaryAndDeviationTextDoNotSettle(t *testing.T) {
	f := newFixture(t, perStateCheck)
	body := f.body(t) + "\n## Spec deviations\n\n- Mock check not run, cosmetic.\n\n## Iteration summaries\n\n- Mock check: pass\n"
	if got := Unsettled(f.project, unsettledAddr, body, f.repo, "", nil, nil); !strings.Contains(got, "no result") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestUnsettled_NoWorktreeIsUnsettledEvenWithResults(t *testing.T) {
	f := newFixture(t, perStateCheck)
	addAll(t, f, "pass")
	got := f.unsettled(t, "", "")
	if !strings.Contains(got, "no worktree, so no result can be fresh") || !strings.Contains(got, "gx tickets mock check") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestUnsettled_ExemptProjectAndTicketWithoutStates(t *testing.T) {
	f := newFixture(t, perStateCheck)
	noStates := "# T\n\n## Other\n\nkeep\n"
	if got := Unsettled(f.project, unsettledAddr, noStates, f.repo, "", nil, nil); got != "" {
		t.Fatalf("ticket with no states: %s", got)
	}
	// The trunk tree loses the fixture dir; the exemption follows the commit.
	testutil.GitOutput(t, f.repo, "rm", "-r", "-q", "testutil/gxfixture")
	testutil.GitOutput(t, f.repo, "commit", "-m", "drop fixture")
	if got := f.unsettled(t, f.repo, ""); got != "" {
		t.Fatalf("project without fixture: %s", got)
	}
}

func TestUnsettled_UncommittedFixtureDeleteStaysGated(t *testing.T) {
	f := newFixture(t, perStateCheck)
	if err := os.RemoveAll(fmt.Sprintf("%s/testutil/gxfixture", f.repo)); err != nil {
		t.Fatal(err)
	}
	if got := f.unsettled(t, f.repo, ""); got == "" {
		t.Fatal("an uncommitted delete exempted the ticket")
	}
}

func TestUnsettled_HandedStateIsSkipped(t *testing.T) {
	f := newFixture(t, perStateCheck)
	addAll(t, f, "pass")
	testutil.WriteFile(t, f.repo, "webui/src/a.ts", "changed")
	if got := f.unsettled(t, f.repo, ""); !strings.Contains(got, "down") || !strings.Contains(got, "up") {
		t.Fatalf("before the hand-over:\n%s", got)
	}
	body := f.body(t)
	handed := schema.SetSection(body, Heading, schema.Section(body, Heading)+"\n"+HandedPrefix+"gx:demo/03 | "+f.mock+" | down")
	got := Unsettled(f.project, unsettledAddr, handed, f.repo, "", nil, nil)
	if strings.Contains(got, " down ") || !strings.Contains(got, " up ") {
		t.Fatalf("a handed state must be skipped and the other kept:\n%s", got)
	}
}

func TestUnsettled_NamesTheForkRouteBesidesMockAdd(t *testing.T) {
	f := newFixture(t, perStateCheck)
	got := f.unsettled(t, f.repo, "")
	for _, want := range []string{"mock check", "fork a child ticket", "gx tickets mock hand-over"} {
		if !strings.Contains(got, want) {
			t.Fatalf("lacks %q:\n%s", want, got)
		}
	}
}

func TestUnsettled_NamesTheMockReviewHandOverForAnEligibleTicketOnly(t *testing.T) {
	f := newFixture(t, perStateCheck)
	down := mockmisses.StateKey{File: f.mock, State: "down"}
	for name, tc := range map[string]struct {
		marker forkprogress.Marker
		want   bool
	}{
		"eligible":                    {forkprogress.Marker{Inherited: []mockmisses.StateKey{down}, NoProgress: 1}, true},
		"no no-progress link":         {forkprogress.Marker{Inherited: []mockmisses.StateKey{down}}, false},
		"one inherited state settled": {forkprogress.Marker{Inherited: []mockmisses.StateKey{down, {File: f.mock, State: "gone"}}, NoProgress: 1}, false},
	} {
		body := schema.SetSection(f.body(t), forkprogress.Heading, forkprogress.Section(tc.marker))

		got := Unsettled(f.project, unsettledAddr, body, f.repo, "", nil, nil)

		at := strings.Index(got, forkprogress.HandToReviewCommand(unsettledAddr))
		if tc.want && (at < 0 || at > strings.Index(got, "fork a child ticket")) {
			t.Errorf("%s: the hand-over is not named before the fork advice:\n%s", name, got)
		}
		if !tc.want && at >= 0 {
			t.Errorf("%s: names the mock review hand-over:\n%s", name, got)
		}
	}
}

func TestUnsettled_PremiseRejectedAsksThePerson(t *testing.T) {
	f := newFixture(t, perStateCheck)
	got := f.unsettled(t, f.repo, "bug cannot happen")
	if !strings.Contains(got, "gx tickets ask") || strings.Contains(got, "gx tickets mock check") {
		t.Fatalf("got:\n%s", got)
	}
}
