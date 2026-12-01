package readyepic_test

import (
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/readyepic"
)

func TestUpdateEvidence_RewritesOnlyTheNamedFollowUpsEvidence(t *testing.T) {
	t.Parallel()
	body := readyepic.Render("Fix it", partBody, readyepic.FollowUp{Address: "p:follow-ups/05", Decisions: []string{"d"}, Evidence: "first"})
	second := readyepic.Render("Other", partBody, readyepic.FollowUp{Address: "p:follow-ups/06", Evidence: "second"})
	_, block, _ := strings.Cut(second, "## Follow-ups\n\n")
	body += "\n" + block

	var seen string
	got, ok := readyepic.UpdateEvidence(body, "p:follow-ups/05", func(ev string) string {
		seen = ev
		return ev + "\n\nSeen again."
	})

	if !ok || seen != "first" {
		t.Fatalf("ok = %v, rewrite saw %q, want true and %q", ok, seen, "first")
	}
	if !strings.Contains(got, "first\n\nSeen again.") || strings.Count(got, "Seen again.") != 1 {
		t.Errorf("note missing or repeated:\n%s", got)
	}
	if !strings.Contains(got, "second") || strings.Index(got, "Seen again.") > strings.Index(got, "### From p:follow-ups/06\n\n- Title") {
		t.Errorf("note landed in the wrong part:\n%s", got)
	}
	if !strings.Contains(got, "- d (decided by agent)") {
		t.Errorf("Decisions part lost:\n%s", got)
	}
}

func TestUpdateEvidence_UnknownAddressLeavesTheBodyAlone(t *testing.T) {
	t.Parallel()
	body := readyepic.Render("Fix it", partBody, readyepic.FollowUp{Address: "p:follow-ups/05", Evidence: "first"})

	got, ok := readyepic.UpdateEvidence(body, "p:follow-ups/09", func(ev string) string { return ev + "x" })

	if ok || got != body {
		t.Errorf("ok = %v, body changed = %v, want false and unchanged", ok, got != body)
	}
}
