package skilltext

import (
	"strings"
	"testing"
)

// designStep returns the "## Step <step>: " section of a gx-design step file
// (spec.md, review.md, slices.md), with spaces collapsed.
func designStep(t *testing.T, file, step string) string {
	t.Helper()
	raw := readFile(t, "gx-design/"+file)
	start := "\n## Step " + step + ": "
	i := strings.Index(raw, start)
	if i < 0 {
		t.Fatalf("gx-design/%s has no %q section", file, strings.TrimSpace(start))
	}
	rest := raw[i+len(start):]
	if j := strings.Index(rest, "\n## "); j >= 0 {
		rest = rest[:j]
	}
	return collapseSpace(rest)
}

// designAll returns gx-design's SKILL.md and its step files, joined, for checks
// that a phrase is gone from the whole skill.
func designAll(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for _, f := range []string{"SKILL.md", "spec.md", "review.md", "slices.md", "claims.md", "amend-spec.md", "ticket.md", "asking.md"} {
		b.WriteString(readFile(t, "gx-design/"+f))
		b.WriteString("\n")
	}
	return b.String()
}
