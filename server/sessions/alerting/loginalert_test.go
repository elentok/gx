package alerting

import "testing"

func TestSendsLoginAlert(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   loginAlertCase
		want bool
	}{
		{"transcript failure, no login watched: sent", loginAlertCase{}, true},
		{"transcript failure, login watched: left to the login test", loginAlertCase{LoginState: LoginState{Applies: true}}, false},
		{"transcript failure, login watched and blocking: left to the login", loginAlertCase{LoginState: LoginState{Applies: true, Blocking: true}}, false},
		{"test ended, login does not block: sent", loginAlertCase{LoginState: LoginState{Applies: true}, FromTest: true}, true},
		{"test ended, login blocks: it has its own notice", loginAlertCase{LoginState: LoginState{Applies: true, Blocking: true}, FromTest: true}, false},
		{"test ended, login no longer watched: sent", loginAlertCase{FromTest: true}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := sendsLoginAlert(tt.in); got != tt.want {
				t.Errorf("sendsLoginAlert(%+v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
