package workspaces

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"
)

func TestEachTarget_RefusalContinuesAndErrorAborts(t *testing.T) {
	boom := errors.New("boom")
	do := func(key string) (wire.TargetResult, error) {
		switch key {
		case "refuse":
			return targetOutcome(key, ReasonNotJoinable)
		case "boom":
			return targetOutcome(key, boom)
		}
		return targetOutcome(key, nil)
	}

	res, err := eachTarget([]string{"a", "refuse", "b"}, do)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Results) != 3 {
		t.Fatalf("results = %d, want 3", len(res.Results))
	}
	if r := res.Results[1]; r.Status != wire.TargetRefused || r.Reason != wire.ReasonWorkspaceNotJoinable {
		t.Fatalf("refused result = %+v", r)
	}
	if res.Results[2].Status != wire.TargetDone {
		t.Fatalf("loop did not continue after a refusal: %+v", res.Results[2])
	}

	res, err = eachTarget([]string{"a", "boom", "b"}, do)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if len(res.Results) != 0 {
		t.Fatalf("partial result returned: %+v", res.Results)
	}
}

func TestTargetsRoute_BadBody(t *testing.T) {
	called := false
	route := targetsRoute(func() *Store { return nil }, "POST /x", false, func(*Store, wire.WorkspaceRequest) (wire.TargetsResult, error) {
		called = true
		return wire.TargetsResult{}, nil
	})
	rec := httptest.NewRecorder()
	route.Handler(rec, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("{not json")))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code = %d, want 400", rec.Code)
	}
	if called {
		t.Fatal("do ran on a bad body")
	}
}
