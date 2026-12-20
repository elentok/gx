package mockresults

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
)

const unsettledAddr = "gx:demo/02"

func (f fixture) unsettled(t *testing.T, worktree, premise string) string {
	t.Helper()
	return Unsettled(f.project, unsettledAddr, f.body(t), worktree, premise, nil)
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
		if err := Add(o); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUnsettled_NoResultNamesStateReasonAndCommand(t *testing.T) {
	f := newFixture(t, perStateCheck)
	got := f.unsettled(t, f.repo, "")
	for _, want := range []string{"down", "strip", "no result", "gx tickets mock add " + unsettledAddr + " --mock " + f.mock + " --state down --width 390 --part pill"} {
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
		{"fail", "fail", func(fixture) {}, "unapproved difference"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, perStateCheck)
			addAll(t, f, tc.verdict)
			tc.change(f)
			got := f.unsettled(t, f.repo, "")
			if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
				t.Fatalf("want %q, got:\n%s", tc.want, got)
			}
		})
	}
}

func TestUnsettled_FreshFailSettlesOnlyWhenEveryDifferenceIsApproved(t *testing.T) {
	f := newFixture(t, perStateCheck)
	addAll(t, f, "fail")
	body := f.body(t)
	yes := func(_, _, _, part, prop string) bool { return part == "colour" && prop == "differs" }
	if got := Unsettled(f.project, unsettledAddr, body, f.repo, "", yes); got != "" {
		t.Fatalf("approved fail is unsettled:\n%s", got)
	}
	no := func(_, _, _, _, _ string) bool { return false }
	if got := Unsettled(f.project, unsettledAddr, body, f.repo, "", no); !strings.Contains(got, "unapproved difference") {
		t.Fatalf("unapproved fail:\n%s", got)
	}
}

func TestUnsettledCount_CountsStatesNotParts(t *testing.T) {
	f := newFixture(t, perStateCheck)
	// Three unsettled parts: two of "down", one of "up".
	if got := UnsettledCount(f.project, unsettledAddr, f.body(t), f.repo, nil); got != 2 {
		t.Fatalf("count = %d, want 2", got)
	}
}

func TestUnsettled_SummaryAndDeviationTextDoNotSettle(t *testing.T) {
	f := newFixture(t, perStateCheck)
	body := f.body(t) + "\n## Spec deviations\n\n- Mock check not run, cosmetic.\n\n## Iteration summaries\n\n- Mock check: pass\n"
	if got := Unsettled(f.project, unsettledAddr, body, f.repo, "", nil); !strings.Contains(got, "no result") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestUnsettled_NoWorktreeIsUnsettledEvenWithResults(t *testing.T) {
	f := newFixture(t, perStateCheck)
	addAll(t, f, "pass")
	got := f.unsettled(t, "", "")
	if !strings.Contains(got, "no worktree, so no result can be fresh") || !strings.Contains(got, "gx tickets mock add") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestUnsettled_ExemptProjectAndTicketWithoutStates(t *testing.T) {
	f := newFixture(t, perStateCheck)
	noStates := "# T\n\n## Other\n\nkeep\n"
	if got := Unsettled(f.project, unsettledAddr, noStates, f.repo, "", nil); got != "" {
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
	got := Unsettled(f.project, unsettledAddr, handed, f.repo, "", nil)
	if strings.Contains(got, " down ") || !strings.Contains(got, " up ") {
		t.Fatalf("a handed state must be skipped and the other kept:\n%s", got)
	}
}

func TestUnsettled_NamesTheForkRouteBesidesMockAdd(t *testing.T) {
	f := newFixture(t, perStateCheck)
	got := f.unsettled(t, f.repo, "")
	for _, want := range []string{"mock add", "fork a child ticket", "gx tickets mock hand-over"} {
		if !strings.Contains(got, want) {
			t.Fatalf("lacks %q:\n%s", want, got)
		}
	}
}

func TestUnsettled_PremiseRejectedAsksThePerson(t *testing.T) {
	f := newFixture(t, perStateCheck)
	got := f.unsettled(t, f.repo, "bug cannot happen")
	if !strings.Contains(got, "gx tickets ask") || strings.Contains(got, "mock add") {
		t.Fatalf("got:\n%s", got)
	}
}
