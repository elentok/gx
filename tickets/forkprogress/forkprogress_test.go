package forkprogress

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/tickets/mockmisses"
)

const plan = "# fork\n\n## Recovery plan\n\nThe parent ran flows only; the child records the pass first.\n"

var (
	cardFailed = mockmisses.StateKey{File: "card.html", State: "card-failed"}
	other      = mockmisses.StateKey{File: "a.html", State: "x"}
)

type keys = []mockmisses.StateKey

var linked = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

// inheriting is a parent that got cardFailed from its own parent.
func inheriting() Marker {
	return Marker{Inherited: keys{cardFailed}, Linked: linked}
}

func mustRefuse(t *testing.T, in Input, want string) {
	t.Helper()
	_, err := Check(in)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want one holding %q", err, want)
	}
}

func mustAccept(t *testing.T, in Input) Marker {
	t.Helper()
	m, err := Check(in)
	if err != nil {
		t.Fatalf("refused: %v", err)
	}
	return m
}

func TestProgress_FirstLinkForksWithNoPlan(t *testing.T) {
	m := mustAccept(t, Input{Unsettled: keys{cardFailed}, Body: "# fork\n"})
	if m.NoProgress != 0 {
		t.Fatalf("NoProgress = %d, want 0", m.NoProgress)
	}
}

func TestProgress_DefectPair(t *testing.T) {
	// 02a recorded no mock result, so card-failed is still unsettled.
	defective := Input{Parent: inheriting(), Unsettled: keys{cardFailed}, Body: "# 02a1\n"}
	mustRefuse(t, defective, "## Recovery plan")
	defective.Body = "# 02a1\n\n## Recovery plan\n\n  \n"
	mustRefuse(t, defective, "## Recovery plan")
	defective.Body = plan
	if m := mustAccept(t, defective); m.NoProgress != 1 {
		t.Fatalf("NoProgress = %d, want 1", m.NoProgress)
	}
	// 02a recorded a pass for card-failed.
	fixed := Input{Parent: inheriting(), Body: "# 02a1\n"}
	if m := mustAccept(t, fixed); m.NoProgress != 0 {
		t.Fatalf("NoProgress = %d, want 0", m.NoProgress)
	}
}

func TestProgress_ThreeLinkChain(t *testing.T) {
	in := Input{Parent: inheriting(), Unsettled: keys{cardFailed}, Body: plan}
	second := mustAccept(t, in) // link 1: no progress, plan allows it once
	second.Inherited, second.Linked = keys{cardFailed}, linked
	in2 := Input{Parent: second, Unsettled: keys{cardFailed}, Body: plan}
	// link 2: no progress again
	in2.Addr = "p:e/02a1"
	mustRefuse(t, in2, `gx tickets mock hand-over p:e/02a1 mock-review --note "<text>"`)
	if _, err := Check(in2); strings.Contains(err.Error(), "gx tickets ask") {
		t.Errorf("refusal still names gx tickets ask: %v", err)
	}
	in2.Unsettled = nil // link 2 settled the state instead
	third := mustAccept(t, in2)
	if third.NoProgress != 0 {
		t.Fatalf("NoProgress = %d, want 0 after a settled link", third.NoProgress)
	}
}

func TestMayHandToReview(t *testing.T) {
	stuckOnce := inheriting()
	stuckOnce.NoProgress = 1
	for name, tc := range map[string]struct {
		marker    Marker
		unsettled keys
		want      bool
	}{
		"no progress and every inherited state unsettled": {stuckOnce, keys{cardFailed, other}, true},
		"no marker":                     {Marker{}, keys{cardFailed}, false},
		"the last link made progress":   {inheriting(), keys{cardFailed}, false},
		"an inherited state is settled": {stuckOnce, keys{other}, false},
	} {
		if got := tc.marker.MayHandToReview(tc.unsettled); got != tc.want {
			t.Errorf("%s: MayHandToReview = %v, want %v", name, got, tc.want)
		}
	}
	if got, want := HandToReviewCommand("p:e/02a"), `gx tickets mock hand-over p:e/02a mock-review --note "<text>"`; got != want {
		t.Errorf("HandToReviewCommand = %q, want %q", got, want)
	}
}

func TestProgress_MarkerRoundTrip(t *testing.T) {
	m := Marker{Inherited: keys{cardFailed, other}, NoProgress: 2, Linked: linked, OpenDifferences: true}
	if !strings.Contains(Section(m), "- inherited: a.html|x\n") {
		t.Errorf("section does not write the stored inherited line:\n%s", Section(m))
	}
	if strings.Contains(Section(m), "answer") {
		t.Errorf("section still writes an answer line:\n%s", Section(m))
	}
	// A marker written before the chain question was removed has an answer line.
	got := Parse("# t\n\n## Fork progress\n\n" + Section(m) + "- answer: 5\n")
	if !slices.Equal(got.Inherited, m.Inherited) || got.NoProgress != 2 || !got.Linked.Equal(linked) || !got.OpenDifferences {
		t.Fatalf("got %+v, want %+v", got, m)
	}
}
