package tickets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
)

const verifyTicket = "---\nid: \"01\"\nstatus: claimed\ntype: verify\n---\n\n# Part\n\n" +
	"## Stories\n\n- Story 1\n- Story 2\n- Story 3\n- Story 5\n- Mock states: open\n"

func TestTicketsVerifiedAdd(t *testing.T) {
	repo := testutil.TempRepo(t)
	head, err := git.RevParse(repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "01-part.md")
	if err := os.WriteFile(path, []byte(verifyTicket), 0o644); err != nil {
		t.Fatal(err)
	}
	read := func() string {
		raw, _ := os.ReadFile(path)
		return string(raw)
	}
	add := func(note string, flags ...string) (string, error) {
		args := append([]string{"tickets", "verified", "add", path, "--verdict", "pass", "--note", note}, flags...)
		return runIn(t, repo, args...)
	}
	section := func(heading string) string { return schema.Section(schema.ParseBody(read()), heading) }

	if _, err := add("TestX", "--unit", "Story 1"); err != nil {
		t.Fatal(err)
	}
	if got, want := section(schema.VerifiedHeading), "- Story 1 — pass @ "+head; got != want {
		t.Errorf("Verified = %q, want %q", got, want)
	}
	before := read()
	for _, tc := range []struct {
		note  string
		flags []string
		want  string
	}{
		{"x", []string{"--unit", "Story 9"}, "valid keys: Story 1, Story 2, Story 3, Story 5, Mock states: open"},
		{"  ", []string{"--unit", "Story 1"}, "note is blank"},
		{"x", []string{"--units", "1", "--mock-label", "m"}, "--units cannot be combined"},
		{"x", []string{"--units", "1,,2"}, `bad --units item ""`},
		{"x", []string{"--units", "2,9"}, "valid keys"},
		{"x", nil, "--unit or --units is required"},
	} {
		if _, err := add(tc.note, tc.flags...); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("add(%q, %v) = %v, want %q", tc.note, tc.flags, err, tc.want)
		}
		if got := read(); got != before {
			t.Fatalf("a refused call changed the ticket:\n%s", got)
		}
	}

	out, err := add("x", "--units", "1-3,5")
	if err != nil || !strings.HasPrefix(out, "Story 1-3: pass\nStory 5: pass\n") || strings.Count(out, "01-part") > 1 {
		t.Errorf("output = %q, %v; want one line per range, then the address once", out, err)
	}
	want := "- Story 1: pass, x\n- Story 2: pass, x\n- Story 3: pass, x\n- Story 5: pass, x"
	if got := section(schema.ResultsHeading); got != want || strings.Count(section(schema.VerifiedHeading), "— pass @ "+head) != 4 {
		t.Errorf("Results = %q, Verified = %q", got, section(schema.VerifiedHeading))
	}
}
