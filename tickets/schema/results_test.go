package schema

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestParseStoryUnits(t *testing.T) {
	for _, tc := range []struct {
		in      string
		want    []UnitRange
		wantErr string
	}{
		{in: "1-3,5", want: []UnitRange{{"1-3", 1, 3}, {"5", 5, 5}}},
		{in: "7", want: []UnitRange{{"7", 7, 7}}},
		{in: "3-1", wantErr: `"3-1"`},
		{in: "0", wantErr: `"0"`},
		{in: "a", wantErr: `"a"`},
		{in: "1,,2", wantErr: `""`},
	} {
		got, err := ParseStoryUnits(tc.in)
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("ParseStoryUnits(%q) error = %v, want %q", tc.in, err, tc.wantErr)
			}
			continue
		}
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("ParseStoryUnits(%q) = %v, %v; want %v", tc.in, got, err, tc.want)
		}
	}
}

func TestRecordResultVerified(t *testing.T) {
	const mock = "Mock states: open"
	stories := SetSection(oldBody, StoriesHeading, StoriesSection([]string{"Story 1", "Story 2", mock}))
	story := StoryResult{Unit: "Story 1", Verdict: "pass", Note: "TestX", Commit: "abc"}
	with := func(change func(*StoryResult)) StoryResult {
		r := story
		change(&r)
		return r
	}
	for _, tc := range []struct {
		name         string
		verified     string
		results      string
		record       StoryResult
		wantVerified string
		wantResults  string
		wantErr      string
	}{
		{
			name: "new sections", record: story,
			wantVerified: "- Story 1 — pass @ abc",
			wantResults:  "- Story 1: pass, TestX",
		},
		{
			name:         "replaces the live entry and line, keeps history and findings",
			verified:     "- Story 1 — fail @ old [history]\n- Story 1 — fail @ old\n- Story 2 — pass @ old",
			results:      "- Story 1: fail, broke\n- Story 2: pass, TestY\n\nFinding: Story 1 broke.",
			record:       story,
			wantVerified: "- Story 1 — fail @ old [history]\n- Story 1 — pass @ abc\n- Story 2 — pass @ old",
			wantResults:  "- Story 1: pass, TestX\n- Story 2: pass, TestY\n\nFinding: Story 1 broke.",
		},
		{
			name:         "a new line goes above the findings",
			results:      "- Story 2: pass, TestY\n\n- Story 1: a finding without a verdict",
			record:       story,
			wantVerified: "- Story 1 — pass @ abc",
			wantResults:  "- Story 2: pass, TestY\n- Story 1: pass, TestX\n\n- Story 1: a finding without a verdict",
		},
		{
			name:         "a lettered story line counts as a result line",
			results:      "- Story 3a: pass, TestA",
			record:       story,
			wantVerified: "- Story 1 — pass @ abc",
			wantResults:  "- Story 3a: pass, TestA\n- Story 1: pass, TestX",
		},
		{
			name:         "a new line goes right after a lettered line, above the findings",
			results:      "- Story 3a: pass, TestA\n\nFinding: slow.",
			record:       story,
			wantVerified: "- Story 1 — pass @ abc",
			wantResults:  "- Story 3a: pass, TestA\n- Story 1: pass, TestX\n\nFinding: slow.",
		},
		{
			name:         "findings without result lines",
			results:      "The fixture did not start.",
			record:       story,
			wantVerified: "- Story 1 — pass @ abc",
			wantResults:  "- Story 1: pass, TestX\n\nThe fixture did not start.",
		},
		{
			name: "unchecked keeps its reason on one line, without the entry separator",
			record: with(func(r *StoryResult) {
				r.Verdict, r.Note = "unchecked", "blocked — no\nlogin"
			}),
			wantVerified: "- Story 1 — unchecked blocked - no login @ abc",
			wantResults:  "- Story 1: unchecked, blocked — no login",
		},
		{
			name:    "a mock unit with a label is refused",
			record:  with(func(r *StoryResult) { r.Unit, r.MockLabel = mock, "Mock a.html open 390" }),
			wantErr: "gx tickets mock add",
		},
		{name: "unknown unit", record: with(func(r *StoryResult) { r.Unit = "Story 9" }), wantErr: "valid keys: Story 1, Story 2, " + mock},
		{name: "blank unit", record: with(func(r *StoryResult) { r.Unit = " " }), wantErr: "unit is blank"},
		{name: "blank note", record: with(func(r *StoryResult) { r.Note = " \n" }), wantErr: "note is blank"},
		{name: "unchecked punctuation note", record: with(func(r *StoryResult) { r.Verdict, r.Note = "unchecked", "—" }), wantErr: "no reason"},
		{name: "bad verdict", record: with(func(r *StoryResult) { r.Verdict = "ok" }), wantErr: "pass, fail or unchecked"},
		{name: "mock unit without label", record: with(func(r *StoryResult) { r.Unit = mock }), wantErr: "gx tickets mock add"},
		{name: "story with label", record: with(func(r *StoryResult) { r.MockLabel = "Mock a.html open 390" }), wantErr: "gx tickets mock add"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := stories
			if tc.verified != "" {
				body = SetSection(body, VerifiedHeading, tc.verified)
			}
			if tc.results != "" {
				body = SetSection(body, ResultsHeading, tc.results)
			}
			got, err := RecordResult(body, tc.record)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || got != body {
					t.Fatalf("err = %v, body changed = %v, want error %q and the old body", err, got != body, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			gotSections := []string{Section(got, VerifiedHeading), Section(got, ResultsHeading)}
			if want := []string{tc.wantVerified, tc.wantResults}; !reflect.DeepEqual(gotSections, want) {
				t.Fatalf("sections = %q, want %q", gotSections, want)
			}
		})
	}
}
