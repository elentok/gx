package sessionroute

import "github.com/elentok/gx/server/wire"

// ChatHost is what CreateOrOpenLive needs from the server.
type ChatHost interface {
	CreateSession(req wire.CreateSessionRequest) (wire.SessionResult, error)
	ListSessions() ([]wire.SessionInfo, error)
}

// CreateOrOpenLive creates the chat named req.Name, or returns the live session
// that already has that name, so a second start opens the first chat.
func CreateOrOpenLive(host ChatHost, req wire.CreateSessionRequest) (wire.SessionResult, error) {
	req.UniqueName = true
	res, err := host.CreateSession(req)
	if err != nil || !res.Refused || res.Reason != wire.ReasonSessionNameTaken {
		return res, err
	}
	list, err := host.ListSessions()
	if err != nil {
		return res, err
	}
	for i := range list {
		if list[i].Name == req.Name && list[i].Status.State != wire.SessionExited {
			return wire.SessionResult{Session: &list[i]}, nil
		}
	}
	return res, nil
}
