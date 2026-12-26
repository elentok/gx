package skilltext

import (
	"strings"
	"testing"
)

// CheckAnchors fails for each wanted phrase that the file lacks.
func CheckAnchors(t *testing.T, path string, wants ...string) {
	t.Helper()
	text := NormalizeSpace(ReadFile(t, path))
	for _, want := range wants {
		if !strings.Contains(text, NormalizeSpace(want)) {
			t.Errorf("%s lacks %q", path, want)
		}
	}
}

// RequirePhrases fails for each wanted phrase that text lacks. The caller has
// already collapsed the spaces in text.
func RequirePhrases(t *testing.T, name, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, NormalizeSpace(want)) {
			t.Errorf("%s lacks %q", name, want)
		}
	}
}

// SectionAfter returns text from start up to end, or to the end of text.
func SectionAfter(t *testing.T, text, start, end string) string {
	t.Helper()
	i := strings.Index(text, NormalizeSpace(start))
	if i < 0 {
		t.Fatalf("no section starting %q", start)
	}
	sec := text[i:]
	if j := strings.Index(sec[len(start):], NormalizeSpace(end)); j >= 0 {
		sec = sec[:len(start)+j]
	}
	return sec
}

// Section returns the text from start up to (not including) the next occurrence
// of end after it.
func Section(t *testing.T, text, start, end string) string {
	t.Helper()
	i := strings.Index(text, start)
	if i < 0 {
		t.Fatalf("the text lacks %q", start)
	}
	rest := text[i:]
	if end == "" {
		return rest
	}
	j := strings.Index(rest[len(start):], end)
	if j < 0 {
		t.Fatalf("the text lacks %q after %q", end, start)
	}
	return rest[:len(start)+j]
}

// DesignStep returns the "## Step <step>: " section of a gx-design step file
// (spec.md, review.md, slices.md), with spaces collapsed.
func DesignStep(t *testing.T, file, step string) string {
	t.Helper()
	raw := ReadFile(t, "gx-design/"+file)
	start := "\n## Step " + step + ": "
	i := strings.Index(raw, start)
	if i < 0 {
		t.Fatalf("gx-design/%s has no %q section", file, strings.TrimSpace(start))
	}
	rest := raw[i+len(start):]
	if j := strings.Index(rest, "\n## "); j >= 0 {
		rest = rest[:j]
	}
	return NormalizeSpace(rest)
}

// DesignAll returns gx-design's SKILL.md and its step files, joined, for checks
// that a phrase is gone from the whole skill.
func DesignAll(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for _, f := range []string{"SKILL.md", "spec.md", "review.md", "slices.md", "claims.md", "amend-spec.md", "ticket.md", "asking.md"} {
		b.WriteString(ReadFile(t, "gx-design/"+f))
		b.WriteString("\n")
	}
	return b.String()
}
