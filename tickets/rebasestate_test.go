package tickets

import "testing"

// Guards the split between "any rebase state set" and "the rebase failed", and
// that only a refused push counts as refused.
func TestEpicRebaseHelpers(t *testing.T) {
	cases := []struct {
		name                     string
		state, push              string
		rebasing, failed, refuse bool
	}{
		{name: "none"},
		{name: "rebasing", state: RebaseStateRebasing, rebasing: true},
		{name: "failed", state: RebaseStateFailed, rebasing: true, failed: true},
		{name: "push pending", push: RebasePushPending},
		{name: "push refused", push: RebasePushRefused, refuse: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := Epic{RebaseState: tc.state, RebasePush: tc.push}
			if got := e.IsRebasing(); got != tc.rebasing {
				t.Errorf("IsRebasing() = %v, want %v", got, tc.rebasing)
			}
			if got := e.RebaseFailed(); got != tc.failed {
				t.Errorf("RebaseFailed() = %v, want %v", got, tc.failed)
			}
			if got := e.PushRefused(); got != tc.refuse {
				t.Errorf("PushRefused() = %v, want %v", got, tc.refuse)
			}
		})
	}
}
