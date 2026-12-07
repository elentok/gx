package ticketspec

import (
	"strings"
	"testing"
)

func TestBodyCheckerSliceOrder(t *testing.T) {
	first := ManifestEntry{Slug: "a", Type: "implement", Slice: 1, Body: "## What to build\n\nAdd `docs/nowhere.md`.\n"}
	second := ManifestEntry{Slug: "b", Type: "implement", Slice: 2, Body: "## Test seams\n\n{{a}} `docs/nowhere.md`\n"}
	c := BodyChecker{
		Entries: []ManifestEntry{first, second},
		Env:     LintEnv{Root: t.TempDir(), TopDirs: []string{"docs"}},
		Canon:   func(s string) string { return s },
	}
	if r := c.Check(second); len(r.Refs) != 0 || len(r.Claims) != 0 {
		t.Errorf("a reference into an earlier Slice: refs %v, claims %v", r.Refs, r.Claims)
	}
	first.Body += "{{b}}\n"
	c.Entries[0] = first
	if r := c.Check(first); len(r.Refs) != 1 || !strings.Contains(r.Refs[0], "{{b}}") {
		t.Errorf("a reference into a later Slice: refs %v", r.Refs)
	}
}
