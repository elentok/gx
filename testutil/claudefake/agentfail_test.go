package claudefake

import "testing"

func TestTicketTurnError_FailsOnlyTheNamedTicketWhileTheAPIIsOK(t *testing.T) {
	fake := New(t)
	t.Setenv(DirEnv, fake.dir)
	fake.Update(func(s *State) { s.SetAgentFail("demo:epic/01", true) })

	check := func(address string, want APIError, wantFailed bool) {
		t.Helper()
		got, failed, err := TicketTurnError(address)
		if err != nil || failed != wantFailed || got != want {
			t.Errorf("TicketTurnError(%q) = %+v, %v, %v; want %+v, %v", address, got, failed, err, want, wantFailed)
		}
	}
	check("demo:epic/01", APIError{Name: "authentication_failed", Status: 401}, true)
	check("demo:epic/02", APIError{}, false)
	if _, failed, err := TurnError(); failed || err != nil {
		t.Errorf("TurnError() = %v, %v; want other turns to succeed", failed, err)
	}

	fake.Update(func(s *State) { s.SetAgentFail("demo:epic/01", false) })
	check("demo:epic/01", APIError{}, false)

	fake.Update(func(s *State) { s.API = APILoggedOut })
	check("demo:epic/01", APIError{Name: "authentication_failed"}, true)
}
