package sessionroute_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/sessionroute"
	"github.com/elentok/gx/server/wire"
)

func TestDecode(t *testing.T) {
	type req struct{ Name string }
	handler := sessionroute.Decode(func(r req) (map[string]string, error) {
		if r.Name == "boom" {
			return nil, errors.New("call failed")
		}
		return map[string]string{"name": r.Name}, nil
	})

	for _, tc := range []struct {
		name, body, want string
		status           int
	}{
		{"bad body", "{", "unexpected EOF\n", http.StatusBadRequest},
		{"call error", `{"Name":"boom"}`, "call failed\n", http.StatusInternalServerError},
		{"result", `{"Name":"ann"}`, `{"name":"ann"}` + "\n", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body)))

			if w.Code != tc.status || w.Body.String() != tc.want {
				t.Errorf("got %d %q, want %d %q", w.Code, w.Body.String(), tc.status, tc.want)
			}
		})
	}
}

func TestRefuseQueue(t *testing.T) {
	id := queue.AgentIDPrefix + "1"

	res, refused := sessionroute.RefuseQueue(id)

	want := wire.SessionResult{Refused: true, Reason: wire.ReasonSessionQueue, Message: "session " + id + " is a Queue agent"}
	if !refused || !reflect.DeepEqual(res, want) {
		t.Errorf("RefuseQueue(%q) = %+v, %v; want %+v, true", id, res, refused, want)
	}
	if res, refused := sessionroute.RefuseQueue("chat-1"); refused || res.Refused {
		t.Errorf("RefuseQueue(chat-1) = %+v, %v; want no refusal", res, refused)
	}
}

func TestRefuseNotPlain(t *testing.T) {
	res, refused := sessionroute.RefuseNotPlain("s1", sessions.Meta{Ticket: "p:e/1"})

	want := wire.SessionResult{Refused: true, Reason: wire.ReasonSessionNotPlain, Message: "session s1 is not a plain chat"}
	if !refused || !reflect.DeepEqual(res, want) {
		t.Errorf("RefuseNotPlain = %+v, %v; want %+v, true", res, refused, want)
	}
	if res, refused := sessionroute.RefuseNotPlain("s1", sessions.Meta{}); refused || res.Refused {
		t.Errorf("RefuseNotPlain of a plain chat = %+v, %v; want no refusal", res, refused)
	}
}
