package fixturetest

import "testing"

func TestSharedRegistry_StartedIsNilForAViewNobodyStarted(t *testing.T) {
	var g sharedRegistry
	if v := g.started("none/"); v != nil {
		t.Errorf("started = %v, want nil", v)
	}
	if _, err := g.get("one/", func() (*Running, error) { return &Running{StateDir: t.TempDir()}, nil }); err != nil {
		t.Fatal(err)
	}
	if g.started("one/") == nil {
		t.Error("started view is nil")
	}
}

func TestRunFilterMatches(t *testing.T) {
	names := []string{"TestQuestionScenarios_OneOffQuestionIsPausedAgentAsk", "TestOther_Thing"}
	for _, tc := range []struct {
		filter string
		want   bool
	}{
		{"", true},
		{"TestQuestionScenarios", true},
		{"^TestQuestionScenarios_One.*Ask$", true},
		{"Pause[d]Agent", true},
		{"TestOther_Thing/sub", true},
		{"TestUnrelated", false},
		{"^TestQuestionScenarios_Long", false},
		{"(", true}, // not a regexp: unsure, so start
		{"/sub", true},
	} {
		if got := runFilterMatches(tc.filter, names); got != tc.want {
			t.Errorf("-run %q: got %v, want %v", tc.filter, got, tc.want)
		}
	}
}
