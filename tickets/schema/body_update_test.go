package schema

import (
	"strings"
	"testing"
	"time"
)

const unclosedBody = "# T\n\n## Mock check\n\n```text\ngx tickets mock add x\n\n## Verified\n\n- old — pass @ abc\n"

func TestFenceReaderAndWriterAgreeOnUnclosedFence(t *testing.T) {
	if HasSection(unclosedBody, "Verified") {
		t.Fatal("a ## line inside an unclosed fence must not be a heading for the reader")
	}
	got := SetSection(unclosedBody, "Verified", "- new")
	if n := strings.Count(got, "## Verified"); n != 2 {
		t.Fatalf("writer appends one new section, reader sees none: %q", got)
	}
	if got := ParseVerified(unclosedBody); len(got) != 0 {
		t.Fatalf("ParseVerified read inside a fence: %+v", got)
	}
}

func TestFenceLongerFenceHoldsInnerFence(t *testing.T) {
	body := "# T\n\n## A\n\n````md\n```\n## Verified\n```\n````\n\n## Verified\n\n- s — pass @ c\n"
	if got := ParseVerified(body); len(got) != 1 || got[0].Story != "s" {
		t.Fatalf("ParseVerified = %+v", got)
	}
	if got := SetSection(body, "Verified", "- n"); strings.Count(got, "## Verified") != 2 || !strings.HasSuffix(got, "## Verified\n\n- n\n") {
		t.Fatalf("SetSection = %q", got)
	}
	if _, secs := SplitSections(body); len(secs) != 2 {
		t.Fatalf("sections = %+v", secs)
	}
	if err := ValidateFences(body); err != nil {
		t.Fatal(err)
	}
}

func TestFenceValidateNamesOpenerLine(t *testing.T) {
	err := ValidateFences(unclosedBody)
	if err == nil || !strings.Contains(err.Error(), "line 5") {
		t.Fatalf("err = %v, want it to name line 5", err)
	}
}

func TestVerifiedRecordResultRepairsUnclosedFence(t *testing.T) {
	got, err := RecordResult(unclosedBody, StoryResult{Unit: "Story 1", Verdict: "pass", Note: "ok", Commit: "abc"})
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(got, "## Verified"); n != 1 || ValidateFences(got) != nil {
		t.Fatalf("want one Verified section and balanced fences: %q", got)
	}
	if !strings.Contains(got, "```text\ngx tickets mock add x\n\n```\n\n## Verified") {
		t.Fatalf("closer not placed before the heading: %q", got)
	}
	found := false
	for _, e := range ParseVerified(got) {
		found = found || e.Story == "Story 1"
	}
	if !found {
		t.Fatalf("entry not read back: %q", got)
	}
	got, err = RecordResult("# T\n\n```\nopen\n", StoryResult{Unit: "S", Verdict: "pass", Note: "ok", Commit: "abc"})
	if err != nil || !strings.HasPrefix(got, "# T\n\n```\nopen\n```\n") || ValidateFences(got) != nil {
		t.Fatalf("end-of-body close: %v %q", err, got)
	}
}

func TestFenceSectionWritersKeepBalance(t *testing.T) {
	body := "# T\n\n## A\n\n```go\nx\n```\n\n## B\n\ntext\n"
	writers := map[string]string{
		"SetSection":    SetSection(body, "A", "```\ny\n```"),
		"AppendSection": AppendSection(body, "A", "```\ny\n```"),
		"AppendToB":     AppendSection(body, "B", "more"),
		"DemoteSection": DemoteSection(body, "A", time.Unix(0, 0)),
		"UpdateSection": UpdateSection(body, "A", func(c string) string { return c }),
		"AppendToSect":  AppendToSection(body, "A", "note"),
		"AppendComment": AppendComment(body, "note"),
	}
	for name, got := range writers {
		if err := ValidateFences(got); err != nil {
			t.Errorf("%s dropped a fence: %v\n%s", name, err, got)
		}
	}
}

func TestUpdateSectionRewritesOnlyNamedSection(t *testing.T) {
	body := "# Title\n\nintro\n\n## Problem\n\nbroken\n\n##  Evidence \n\nold\n\n### Detail\n\n## Comments\n\nhi\n"

	var got string
	updated := UpdateSection(body, "Evidence", func(content string) string {
		got = content
		return "\nnew\n"
	})

	if want := "\nold\n\n### Detail\n"; got != want {
		t.Errorf("content passed to rewrite = %q, want %q", got, want)
	}
	want := "# Title\n\nintro\n\n## Problem\n\nbroken\n\n##  Evidence \n\nnew\n\n## Comments\n\nhi\n"
	if updated != want {
		t.Errorf("updated = %q, want %q", updated, want)
	}
}

func TestUpdateSectionWithoutSectionReturnsBodyUnchanged(t *testing.T) {
	body := "\n## Problem\n\nbroken\n"

	updated := UpdateSection(body, "Evidence", func(string) string {
		t.Error("rewrite called for a missing section")
		return "new"
	})

	if updated != body {
		t.Errorf("updated = %q, want %q", updated, body)
	}
}

func TestAppendToSection(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{
			name: "empty section",
			body: "intro\n## Evidence\n\n## Comments\n",
			want: "intro\n## Evidence\n\nentry\n\n## Comments\n",
		},
		{
			name: "filled section",
			body: "intro\n## Evidence\n\nold\n\n## Comments\n",
			want: "intro\n## Evidence\n\nold\n\nentry\n\n## Comments\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := AppendToSection(tc.body, "Evidence", "entry"); got != tc.want {
				t.Errorf("AppendToSection = %q, want %q", got, tc.want)
			}
		})
	}
}
