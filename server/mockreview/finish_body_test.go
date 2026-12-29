package mockreview_test

import (
	"os"
	"path/filepath"
	"testing"

	reviewdata "github.com/elentok/gx/tickets/mockreview"
)

const reportLine = "When you report this ticket finished, add `--behaviour-changed yes|no` to `gx tickets set`. " + reviewdata.BehaviourRule

// onlyFix finishes the review of one group, every screen answered "Fix the
// build" with note, and gives the body of its one fix ticket.
func onlyFix(t *testing.T, note string, group reviewdata.Group) string {
	t.Helper()
	h, epicDir := reviewEpicAt(t, waiting, func(d *reviewdata.Data) {
		fixAll(group)(d)
		d.Rounds[0].Answers[0].Note = note
	})
	mustFinish(t, h)
	return onlyFixBody(t, epicDir)
}

func onlyFixBody(t *testing.T, epicDir string) string {
	t.Helper()
	fixes, _ := fixTickets(t, epicDir)
	if len(fixes) != 1 {
		t.Fatalf("fix tickets = %d, want 1", len(fixes))
	}
	return fixes[0].Body
}

func assertBody(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("body = %q\nwant %q", got, want)
	}
}

func unshownScreen(s reviewdata.Screen) reviewdata.GroupScreen {
	return reviewdata.GroupScreen{Screen: s, Unshown: []reviewdata.UnshownPart{{Part: "strip", Why: "hidden"}}}
}

func TestFinish_TheBodyOfAMeasuredFix(t *testing.T) {
	t.Parallel()

	got := onlyFix(t, "", groupOf("g1", "open"))

	assertBody(t, got, "\n# 02 — Fix the build: Group g1\n\n"+
		"## What to build\n\n"+
		"Make the built screens match the mock, as the Person asked in the mock review.\n\n"+
		"why g1\n\n"+
		reportLine+"\n\n"+
		"Differences to fix:\n\n"+
		"- open at 390px: `title` color: mock `red`, built `blue`\n\n"+
		"## Test seams\n\n"+
		"none — a look fix, proven by the Mock check.\n\n"+
		"## Mock check\n\n"+
		"- /mocks/m.html, open, 390, parts: `title`\n\n"+
		"## Acceptance criteria\n\n"+
		"- [ ] Every listed difference is gone\n"+
		"- [ ] `gx check` passes\n")
}

func TestFinish_TheBodyOfANoteFix(t *testing.T) {
	t.Parallel()
	group := reviewdata.Group{ID: "g1", Title: "Unshown strip", Reason: "hidden in the mock", Screens: []reviewdata.GroupScreen{unshownScreen(at("alone", "390"))}}

	got := onlyFix(t, "drop the strip", group)

	assertBody(t, got, "\n# 02 — Fix the build: Unshown strip\n\n"+
		"## What to build\n\n"+
		"Do what the Person's note from the mock review says.\n\n"+
		"hidden in the mock\n\n"+
		reportLine+"\n\n"+
		"Parts the mock cannot show:\n\n"+
		"- `/mocks/m.html`, alone at 390px: the mock cannot show `strip` (hidden). Do what the Person's note says about it.\n\n"+
		"The Person's note:\n\n"+
		"  > drop the strip\n\n"+
		"## Test seams\n\n"+
		"none — the Person's note says what to change.\n\n"+
		"## Acceptance criteria\n\n"+
		"- [ ] The Person's note is done\n"+
		"- [ ] `gx check` passes\n")
}

func TestFinish_TheBodyOfAMixedFix(t *testing.T) {
	t.Parallel()
	group := reviewdata.Group{ID: "g1", Title: "Mixed", Reason: "both kinds", Screens: []reviewdata.GroupScreen{
		differs(at("open", "390")), unshownScreen(at("alone", "390")),
	}}

	got := onlyFix(t, "drop the strip", group)

	assertBody(t, got, "\n# 02 — Fix the build: Mixed\n\n"+
		"## What to build\n\n"+
		"Do what the Person's note from the mock review says.\n\n"+
		"both kinds\n\n"+
		reportLine+"\n\n"+
		"Parts the mock cannot show:\n\n"+
		"- open at 390px: `title` color: mock `red`, built `blue`\n"+
		"- `/mocks/m.html`, alone at 390px: the mock cannot show `strip` (hidden). Do what the Person's note says about it.\n\n"+
		"The Person's note:\n\n"+
		"  > drop the strip\n\n"+
		"## Test seams\n\n"+
		"none — the Person's note says what to change.\n\n"+
		"## Mock check\n\n"+
		"- /mocks/m.html, open, 390, parts: `title`\n\n"+
		"## Acceptance criteria\n\n"+
		"- [ ] Every listed difference is gone\n"+
		"- [ ] The Person's note is done\n"+
		"- [ ] `gx check` passes\n")
}

func TestFinish_TheBodyOfAnUndoneRepairFix(t *testing.T) {
	t.Parallel()
	mock := filepath.Join(t.TempDir(), "m.html")
	if err := os.WriteFile(mock, []byte(`<section data-mock-state="down"><p>new</p></section>`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, epicDir := reviewEpicAt(t, waiting, func(d *reviewdata.Data) {
		d.Repairs = []reviewdata.Repair{{
			ID: "r1", Title: `State "down"`, OldSection: `<section data-mock-state="down"><p>old</p></section>`,
			Screen: reviewdata.Screen{File: mock, State: "down", Width: "390"},
			Proofs: []reviewdata.Proof{{Part: "pill", Property: "border-radius", Proof: "commit abc"}},
		}}
		d.Rounds = []reviewdata.Round{{Number: 1, ShownRepairs: []string{"r1"}}}
		d.Marks = []reviewdata.Mark{{Repair: "r1", Choice: reviewdata.UndoRepair}}
	})

	mustFinish(t, h)

	assertBody(t, onlyFixBody(t, epicDir), "\n# 02 — Fix the build: State \"down\"\n\n"+
		"## What to build\n\n"+
		"The Person undid a mock update, so the mock holds its old picture again. Make the built screen match it.\n\n"+
		reportLine+"\n\n"+
		"Differences to fix:\n\n"+
		"- down at 390px: `pill` border-radius\n\n"+
		"## Test seams\n\n"+
		"none — a look fix, proven by the Mock check.\n\n"+
		"## Mock check\n\n"+
		"- "+mock+", down, 390, parts: `pill`\n\n"+
		"## Acceptance criteria\n\n"+
		"- [ ] Every listed difference is gone\n"+
		"- [ ] `gx check` passes\n")
}
