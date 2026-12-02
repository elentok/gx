package claudefake

import (
	"os"
	"slices"
)

// SetAgentFail makes the turns of ticket's agent fail, or stops that, while
// everything else still answers as State.API says.
func (s *State) SetAgentFail(ticket string, on bool) {
	s.AgentFail = slices.DeleteFunc(s.AgentFail, func(t string) bool { return t == ticket })
	if on {
		s.AgentFail = append(s.AgentFail, ticket)
	}
}

// TicketTurnError is TurnError for the agent working on ticket.
func TicketTurnError(ticket string) (failure APIError, failed bool, err error) {
	if dir := os.Getenv(DirEnv); dir != "" {
		var failing bool
		if err := locked(dir, func(s *State) error { failing = slices.Contains(s.AgentFail, ticket); return nil }); err != nil {
			return APIError{}, false, err
		}
		if failing {
			return apiErrors[APIRefresh401], true, nil
		}
	}
	return TurnError()
}
