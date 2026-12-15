package agent

import "testing"

func TestAgentFor(t *testing.T) {
	for name, want := range map[string]AgentKind{"codex": AgentCodex, "claude": AgentClaude, "": AgentClaude} {
		if got := AgentFor(name); got != want {
			t.Errorf("AgentFor(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestTierValid(t *testing.T) {
	if len(AllTiers) != 3 {
		t.Errorf("AllTiers = %v, want 3 tiers", AllTiers)
	}
	for _, tier := range AllTiers {
		if !tier.Valid() {
			t.Errorf("%q should be valid", tier)
		}
	}
	for _, tier := range []Tier{"", "bogus"} {
		if tier.Valid() {
			t.Errorf("%q should be invalid", tier)
		}
	}
}

func TestLevelForTokens(t *testing.T) {
	t.Parallel()
	cases := []struct {
		tokens int
		want   ContextLevel
	}{
		{0, LevelGreen},
		{74_999, LevelGreen},
		{75_000, LevelYellow},
		{99_999, LevelYellow},
		{100_000, LevelOrange},
		{129_999, LevelOrange},
		{130_000, LevelRed},
	}
	for _, tc := range cases {
		if got := LevelForTokens(tc.tokens); got != tc.want {
			t.Errorf("LevelForTokens(%d) = %q, want %q", tc.tokens, got, tc.want)
		}
	}
}
