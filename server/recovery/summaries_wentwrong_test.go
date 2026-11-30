package recovery

import "testing"

func TestGxDid_Wording(t *testing.T) {
	tests := []struct {
		name string
		c    gxCounts
		want string
	}{
		{"none", gxCounts{}, "launched the agent and settled the run"},
		{"all one", gxCounts{resends: 1, nudges: 1, relaunches: 1, holders: 1},
			"1 prompt resend, 1 nudge, 1 relaunch, 1 holder re-adoption or closure"},
		{"all two", gxCounts{resends: 2, nudges: 2, relaunches: 2, holders: 2},
			"2 prompt resends, 2 nudges, 2 relaunches, 2 holder re-adoptions or closures"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gxDid(tt.c); got != tt.want {
				t.Errorf("gxDid = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGxWentWrong_Wording(t *testing.T) {
	tests := []struct {
		name string
		c    gxCounts
		want string
	}{
		{"none", gxCounts{}, "none recorded"},
		{"all one", gxCounts{resends: 1, relaunches: 1, launchFailures: 1, escalations: 1, finishBlocks: 1, refreshes: 1, retries: 1},
			"1 prompt resend, 1 relaunch, 1 launch failure, 1 recovery escalation, 1 finish block, 1 skill refresh, 1 skill retry"},
		{"all two", gxCounts{resends: 2, relaunches: 2, launchFailures: 2, escalations: 2, finishBlocks: 2, refreshes: 2, retries: 2},
			"2 prompt resends, 2 relaunches, 2 launch failures, 2 recovery escalations, 2 finish blocks, 2 skill refreshes, 2 skill retries"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gxWentWrong(tt.c); got != tt.want {
				t.Errorf("gxWentWrong = %q, want %q", got, tt.want)
			}
		})
	}
}
