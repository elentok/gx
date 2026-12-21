package spec

import "testing"

// sessionIDs compares by key, harness and prompt: BgSeed is a func.
func sessionIDs(list []sessionSpec) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = s.Key + "|" + s.Harness + "|" + s.Prompt
	}
	return out
}

func TestCostSessionsShared(t *testing.T) {
	t.Parallel()
	want := sessionIDs(costSessions())
	if len(want) == 0 {
		t.Fatal("costSessions is empty")
	}

	cost := sessionIDs(CostPopoverScenario().Sessions)
	if len(cost) < len(want) {
		t.Fatalf("cost popover has %d sessions, want at least %d", len(cost), len(want))
	}
	assertIDs(t, "cost popover", cost[:len(want)], want)

	cw := sessionIDs(ContextWindowScenario().Sessions)
	const own = 10
	if len(cw) < own+len(want) {
		t.Fatalf("context window has %d sessions, want at least %d", len(cw), own+len(want))
	}
	assertIDs(t, "context window", cw[own:own+len(want)], want)
}

func assertIDs(t *testing.T, name string, got, want []string) {
	t.Helper()
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s session %d = %q, want %q", name, i, got[i], want[i])
		}
	}
}
