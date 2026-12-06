package judgepace_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/judgepace"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/settings"
	wirelist "github.com/elentok/gx/server/wire/followuplist"
)

func askSpend(t *testing.T, mark int, spend *limits.NewestWindow, now time.Time) judgepace.Answer {
	t.Helper()
	st := &settings.Holder{}
	st.Store(&settings.Settings{JudgeSpendStopMark: mark})
	usage := func(agent.AgentKind) limits.NewestUsage { return limits.NewestUsage{Spend: spend} }
	return judgepace.Open(t.TempDir(), st, usage, func() time.Time { return now }).Ask(agent.AgentKind("claude"))
}

func TestAsk_SpendMark(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_000_000, 0)
	reset := now.Add(2 * time.Hour)
	win := func(percent float64, resetsAt int64) *limits.NewestWindow {
		return &limits.NewestWindow{Name: "spend limit", UsedPercentage: percent, ResetsAt: resetsAt}
	}
	for name, tc := range map[string]struct {
		mark  int
		spend *limits.NewestWindow
		held  bool
		next  time.Time
	}{
		"below the mark":          {80, win(79, reset.Unix()), false, time.Time{}},
		"at the mark":             {80, win(80, reset.Unix()), true, reset},
		"above the mark":          {80, win(86, reset.Unix()), true, reset},
		"reset time passed":       {80, win(86, now.Add(-time.Minute).Unix()), false, time.Time{}},
		"no reset time":           {80, win(86, 0), true, time.Time{}},
		"no reset time and below": {80, win(10, 0), false, time.Time{}},
		"no stored limit":         {80, nil, false, time.Time{}},
		"default mark":            {0, win(80, reset.Unix()), true, reset},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := askSpend(t, tc.mark, tc.spend, now)
			if got.Held != tc.held || !got.Next.Equal(tc.next) {
				t.Fatalf("Held = %v, Next = %v, want %v, %v", got.Held, got.Next, tc.held, tc.next)
			}
			if !tc.held {
				return
			}
			if got.Cause != wirelist.FollowUpPaceCauseSpendMark {
				t.Errorf("Cause = %q, want spend-mark", got.Cause)
			}
		})
	}
}

func TestAsk_SpendMarkWhy(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_000_000, 0)
	got := askSpend(t, 80, &limits.NewestWindow{Name: "spend limit", UsedPercentage: 86, ResetsAt: now.Add(time.Hour).Unix()}, now)
	want := "the spend mark of 80% is reached (86% of the spend limit)"
	if got.Why != want {
		t.Errorf("Why = %q, want %q", got.Why, want)
	}
}

func TestAsk_SpendMarkWithNoResetDoesNotOutlastAnotherCause(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_000_000, 0)
	reset := now.Add(time.Hour)
	st := &settings.Holder{}
	st.Store(&settings.Settings{})
	usage := func(agent.AgentKind) limits.NewestUsage {
		return limits.NewestUsage{
			Weekly: &limits.NewestWindow{Name: "weekly", UsedPercentage: 90, ResetsAt: reset.Unix()},
			Spend:  &limits.NewestWindow{Name: "spend limit", UsedPercentage: 90},
		}
	}
	got := judgepace.Open(t.TempDir(), st, usage, func() time.Time { return now }).Ask(agent.AgentKind("claude"))
	if got.Cause != wirelist.FollowUpPaceCauseWeeklyMark || !got.Next.Equal(reset) {
		t.Errorf("Cause = %q, Next = %v, want weekly-mark, %v", got.Cause, got.Next, reset)
	}
}
