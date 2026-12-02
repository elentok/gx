package rigs

import (
	"context"
	"github.com/elentok/gx/server/servertest"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
)

const (
	APIError401 = `{"type":"assistant","uuid":"e1","isApiErrorMessage":true,"error":"authentication_error","apiErrorStatus":401,"timestamp":"2026-01-01T10:00:00Z","message":{"content":[{"type":"text","text":"Invalid API key"}]}}`
	// The login error with no status, and the refusals that are not one.
	APIErrorNoStatus = `{"type":"assistant","uuid":"e2","isApiErrorMessage":true,"error":"authentication_failed","timestamp":"2026-01-01T10:00:02Z"}`
	APIError403      = `{"type":"assistant","uuid":"e3","isApiErrorMessage":true,"error":"authentication_failed","apiErrorStatus":403,"timestamp":"2026-01-01T10:00:03Z"}`
	APIErrorEdge     = `{"type":"assistant","uuid":"e4","isApiErrorMessage":true,"error":"authentication_failed","apiError":"network_edge_blocked","timestamp":"2026-01-01T10:00:04Z"}`
	Reply            = `{"type":"assistant","uuid":"a1","timestamp":"2026-01-01T10:00:01Z","message":{"content":[{"type":"text","text":"hi"}]}}`
)

// FailureNow reads session id's failure from the list route and the chat route.
func FailureNow(ctx context.Context, t *testing.T, h *servertest.Harness, id string) (list, chat *wire.SessionFailure) {
	t.Helper()
	sessions, err := h.Client.Sessions.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sessions {
		if s.ID == id {
			list = s.Failure
		}
	}
	res, err := h.Client.Sessions.Chat(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return list, res.Failure
}

// WaitForFailure polls until the session's failure has kind ("" for none) on
// both routes and returns it.
func WaitForFailure(ctx context.Context, t *testing.T, h *servertest.Harness, id, kind string) *wire.SessionFailure {
	t.Helper()
	var list, chat *wire.SessionFailure
	for {
		list, chat = FailureNow(ctx, t, h, id)
		if kindOf(list) == kind && kindOf(chat) == kind {
			if list != nil && *list != *chat {
				t.Fatalf("list failure %+v differs from chat failure %+v", list, chat)
			}
			return list
		}
		select {
		case <-ctx.Done():
			t.Fatalf("failure never became %q; list %+v, chat %+v", kind, list, chat)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func kindOf(f *wire.SessionFailure) string {
	if f == nil {
		return ""
	}
	return f.Kind
}
