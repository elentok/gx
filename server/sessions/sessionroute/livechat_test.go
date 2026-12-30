package sessionroute_test

import (
	"reflect"
	"testing"

	"github.com/elentok/gx/server/sessions/sessionroute"
	"github.com/elentok/gx/server/wire"
)

type fakeChatHost struct {
	created wire.SessionResult
	list    []wire.SessionInfo
	got     wire.CreateSessionRequest
}

func (h *fakeChatHost) CreateSession(req wire.CreateSessionRequest) (wire.SessionResult, error) {
	h.got = req
	return h.created, nil
}

func (h *fakeChatHost) ListSessions() ([]wire.SessionInfo, error) { return h.list, nil }

func TestCreateOrOpenLive(t *testing.T) {
	session := func(id, state string) wire.SessionInfo {
		return wire.SessionInfo{ID: id, Name: "chat", Status: wire.SessionStatus{State: state}}
	}
	fresh := session("new", wire.SessionWorking)
	exited, live := session("old", wire.SessionExited), session("live", wire.SessionIdle)
	created := wire.SessionResult{Session: &fresh}
	taken := wire.SessionResult{Refused: true, Reason: wire.ReasonSessionNameTaken, Message: "taken"}
	other := wire.SessionResult{Refused: true, Reason: wire.ReasonSessionBadRequest, Message: "bad"}

	for _, tc := range []struct {
		name    string
		created wire.SessionResult
		list    []wire.SessionInfo
		want    wire.SessionResult
	}{
		{"free name", created, nil, created},
		{"taken name", taken, []wire.SessionInfo{exited, live}, wire.SessionResult{Session: &live}},
		{"taken name with no live session", taken, []wire.SessionInfo{exited}, taken},
		{"another refusal", other, []wire.SessionInfo{live}, other},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := &fakeChatHost{created: tc.created, list: tc.list}

			res, err := sessionroute.CreateOrOpenLive(host, wire.CreateSessionRequest{Name: "chat"})

			if err != nil || !reflect.DeepEqual(res, tc.want) {
				t.Errorf("CreateOrOpenLive = %+v, %v; want %+v", res, err, tc.want)
			}
			if !host.got.UniqueName {
				t.Errorf("request reached the host without UniqueName: %+v", host.got)
			}
		})
	}
}
