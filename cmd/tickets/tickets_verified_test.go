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
	"## Stories\n\n- Story 1\n- Mock states: open\n"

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
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	add := func(unit, verdict, note string, extra ...string) error {
		args := append([]string{"tickets", "verified", "add", path, "--unit", unit, "--verdict", verdict, "--note", note}, extra...)
		_, err := runIn(t, repo, args...)
		return err
	}

	for _, err := range []error{
		add("Story 1", "fail", "TestX failed"),
		add("Story 1", "pass", "TestX"),
		add("Mock states: open", "pass", "colours", "--mock-label", "Mock a.html open 390"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	body := schema.ParseBody(read())
	wantVerified := "- Story 1 — pass @ " + head + "\n- Mock states: open — pass @ " + head
	if got := schema.Section(body, schema.VerifiedHeading); got != wantVerified {
		t.Errorf("Verified = %q, want %q", got, wantVerified)
	}
	wantResults := "- Story 1: pass, TestX\n- Mock a.html open 390: pass, colours"
	if got := schema.Section(body, schema.ResultsHeading); got != wantResults {
		t.Errorf("Results = %q, want %q", got, wantResults)
	}

	before := read()
	for _, tc := range []struct{ unit, note, want string }{
		{unit: "Story 9", note: "TestX", want: "valid keys: Story 1, Mock states: open"},
		{unit: "Story 1", note: "  ", want: "note is blank"},
	} {
		if err := add(tc.unit, "pass", tc.note); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("add(%q, %q) = %v, want %q", tc.unit, tc.note, err, tc.want)
		}
	}
	if got := read(); got != before {
		t.Errorf("a refused call changed the ticket:\n%s", got)
	}
}
