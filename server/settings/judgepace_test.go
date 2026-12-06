package settings

import "testing"

func TestJudgePaceOfEmptySettingsIsTheDefaults(t *testing.T) {
	t.Parallel()
	want := JudgePace{StartsPerHour: 6, FiveHourStopMark: 70, WeeklyStopMark: 80, SpendStopMark: 80}
	if got := (&Settings{}).JudgePace(); got != want {
		t.Errorf("JudgePace = %+v, want %+v", got, want)
	}
}
