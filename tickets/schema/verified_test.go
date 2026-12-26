package schema

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

const oldBody = "# Title\n\n## What to build\n\nThing.\n\n## Comments\n\nhi\n"

func TestVerifiedRoundTrip(t *testing.T) {
	a := VerifiedEntry{Story: "45 launch proof", Verdict: "pass", Commit: "abc123"}
	b := VerifiedEntry{Story: "69 old body — parses", Verdict: "fail", Commit: "def456"}
	body := AppendVerified(AppendVerified(oldBody, a), b)

	if got := ParseVerified(body); !reflect.DeepEqual(got, []VerifiedEntry{a, b}) {
		t.Fatalf("ParseVerified = %+v", got)
	}
	if !a.Counts("abc123") || a.Counts("def456") || a.Counts("") {
		t.Fatal("Counts must match only the entry's own commit")
	}
	if got := Section(body, "Comments"); got != "hi" {
		t.Fatalf("other sections changed: %q", got)
	}
}

func TestVerifiedAddCommand_NamesMockStatesUnit(t *testing.T) {
	got := VerifiedAddCommand("ticket.md")
	if !strings.Contains(got, "`gx tickets mock check`") || strings.Contains(got, "--mock-label") {
		t.Fatalf("VerifiedAddCommand = %q, want the unit named without a colon", got)
	}
}

func TestVerifiedBareUnchecked(t *testing.T) {
	withStories := SetSection(oldBody, StoriesHeading, StoriesSection([]string{"Story 1"}))
	for _, tc := range []struct {
		verdict string
		history bool
		ok      bool
	}{
		{verdict: "pass", ok: true},
		{verdict: "fail", ok: true},
		{verdict: "unchecked, needs human", ok: true},
		{verdict: "unchecked no gx fixture", ok: true},
		{verdict: "unchecked"},
		{verdict: "unchecked,"},
		{verdict: "unchecked —"},
		{verdict: "Unchecked"},
		{verdict: "unchecked", history: true, ok: true},
	} {
		e := VerifiedEntry{Story: "Story 1", Verdict: tc.verdict, Commit: "abc", History: tc.history}
		if got, want := e.Counts("abc"), tc.ok && !tc.history; got != want {
			t.Errorf("%q history=%v: Counts = %v, want %v", tc.verdict, tc.history, got, want)
		}
		for name, body := range map[string]string{"with Stories": withStories, "without Stories": oldBody} {
			err := ValidateVerifiedKeys(body, e.line())
			if (err == nil) != tc.ok {
				t.Errorf("%q history=%v %s: err = %v, want ok=%v", tc.verdict, tc.history, name, err, tc.ok)
			}
			if err != nil && (!strings.Contains(err.Error(), "Story 1") || !strings.Contains(err.Error(), VerifiedLineFormat)) {
				t.Errorf("%q %s: err = %v, want the unit and the line format", tc.verdict, name, err)
			}
		}
	}
}

func TestParseStories_StrictLines(t *testing.T) {
	body := SetSection(oldBody, StoriesHeading, StoriesSection([]string{StoryKey("3"), MockStatesKey("empty  state"), StoryKey("14"), StoryKey("36a")})+
		"\n- story 4\n- Story 0\n- Story 5 extra\n-Story 6\nStory 7\n- Story 8A\n- Story 9ab\n- Mock states:")
	want := []string{"Story 3", "Mock states: empty state", "Story 14", "Story 36a"}
	if got := ParseStories(body); !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseStories = %q, want %q", got, want)
	}
	if got := ParseStories(oldBody); got != nil {
		t.Fatalf("body without the section = %q", got)
	}
}

func TestIsOptionalSection(t *testing.T) {
	for _, heading := range []string{"Iteration summaries", "Stories", "Person-only checks", "Spec deviations", "Results", "Notes for the mock review"} {
		if !IsOptionalSection(heading) {
			t.Errorf("%s should be optional", heading)
		}
	}
	if IsOptionalSection("What to build") {
		t.Error("What to build should not be optional")
	}
}

func TestMarkVerifiedHistory(t *testing.T) {
	body := AppendVerified(oldBody, VerifiedEntry{Story: "s", Verdict: "pass", Commit: "abc"})
	got := ParseVerified(MarkVerifiedHistory(body))
	if len(got) != 1 || !got[0].History || got[0].Counts("abc") {
		t.Fatalf("entries = %+v", got)
	}
	if MarkVerifiedHistory(oldBody) != oldBody {
		t.Fatal("body without Verified must be unchanged")
	}
}

func TestIterationSummaryRoundTrip(t *testing.T) {
	a := IterationSummary{
		SessionID: "s1", Time: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Label: "gx",
		Did: "built it", WentWrong: "nothing", Decisions: "kiss", Left: "none",
	}
	b := a
	b.SessionID, b.Label = "s2", "claude"
	c := a
	c.SessionID, c.Label, c.RedFirst, c.Overrun = "s3", "agent", "n/a: fake agent", "read the whole spec"
	body := AppendIterationSummary(AppendIterationSummary(AppendIterationSummary(oldBody, a), b), c)

	if got := ParseIterationSummaries(body); !reflect.DeepEqual(got, []IterationSummary{a, b, c}) {
		t.Fatalf("ParseIterationSummaries = %+v", got)
	}
	if got := strings.Count(body, "Red-first:"); got != 1 {
		t.Errorf("Red-first lines = %d, want 1 (only the entry that sets it)", got)
	}
	if got := strings.Count(body, "- Overrun: read the whole spec"); got != 1 || strings.Count(body, "Overrun:") != 1 {
		t.Errorf("Overrun lines = %d, want 1 (only the entry that sets it):\n%s", got, body)
	}
}

func TestIterationSummaryIsEmptyGx(t *testing.T) {
	empty := IterationSummary{
		SessionID: "s1", Label: "gx", Did: "launched the agent and settled the run",
		WentWrong: "none recorded", Decisions: "none", Left: "none",
	}
	for _, tc := range []struct {
		name   string
		change func(*IterationSummary)
		want   bool
	}{
		{"empty gx entry", func(*IterationSummary) {}, true},
		{"agent label", func(s *IterationSummary) { s.Label = "agent" }, false},
		{"gx action", func(s *IterationSummary) { s.Did = "1 relaunch" }, false},
		{"context overrun", func(s *IterationSummary) { s.WentWrong = "context overrun: 2x" }, false},
		{"decision", func(s *IterationSummary) { s.Decisions = "kiss" }, false},
		{"leftover", func(s *IterationSummary) { s.Left = "docs" }, false},
	} {
		s := empty
		tc.change(&s)
		if got := s.IsEmptyGx(); got != tc.want {
			t.Errorf("%s: IsEmptyGx = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestWithoutEmptyGxEntries(t *testing.T) {
	emptyGx := IterationSummary{
		SessionID: "s1", Time: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Label: GxSummaryLabel,
		Did: GxDidNothing, WentWrong: GxWentWrongNothing, Decisions: GxNone, Left: GxNone,
	}.block()
	agent := IterationSummary{SessionID: "s2", Label: "agent", Did: "built it", Left: "docs"}.block()
	for _, tc := range []struct{ name, section, want string }{
		{"only empty entries", emptyGx + "\n\n" + emptyGx, ""},
		{"text before the entries", "note\n\n" + emptyGx + "\n\n" + agent, "note\n\n" + agent},
		{"text after an empty entry", emptyGx + "\n\nlater note\n- Did: by hand", "later note\n- Did: by hand"},
		{"heading that is not an entry", "### Notes\n\ntext", "### Notes\n\ntext"},
		{"overrun bullet belongs to its entry", emptyGx + "\n- Overrun: x\n\nlater note", "later note"},
	} {
		if got := WithoutEmptyGxEntries(tc.section); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestOldBodyParsesUnchanged(t *testing.T) {
	if ParseVerified(oldBody) != nil || ParseIterationSummaries(oldBody) != nil {
		t.Fatal("old body must yield no entries")
	}
}
