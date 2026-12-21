package wire

import "testing"

func TestSessionStatus_Promptable(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		st   SessionStatus
		want bool
	}{
		"idle":                  {SessionStatus{State: SessionIdle}, true},
		"turn over, shell left": {SessionStatus{State: SessionWorking, Background: true}, true},
		"working":               {SessionStatus{State: SessionWorking}, false},
		"blocked":               {SessionStatus{State: SessionBlocked}, false},
		"starting":              {SessionStatus{State: SessionStarting}, false},
	} {
		if got := c.st.Promptable(); got != c.want {
			t.Errorf("%s: Promptable = %v, want %v", name, got, c.want)
		}
	}
}
