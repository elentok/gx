package designflows

import (
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/gxfixture/codexv1seed"
)

// Large: a live server could accept a design that the old codex model refuses, which only a real launch of the seeded designs shows.
func TestCodexV1Scenario_SeedsDesignsThatTheV1ModelRefuses(t *testing.T) {
	t.Parallel()
	r := start(t, "codex-v1")
	if r.ModelFakes == nil {
		t.Fatal("output has no model_fakes")
	}
	cl := apiclient.New(r.Socket)
	list, err := cl.Sessions.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	byMap := map[string]wire.SessionInfo{}
	for _, s := range list {
		if !s.Design || s.Harness != "codex" {
			t.Errorf("session on %q: design %v, harness %q; want a Codex Design", s.Ticket, s.Design, s.Harness)
		}
		byMap[s.Ticket] = s
	}
	exited, live := byMap[codexv1seed.ExitedMap], byMap[codexv1seed.LiveMap]
	if len(list) != 2 || exited.Status.State != wire.SessionExited || live.Status.State != wire.SessionIdle {
		t.Fatalf("sessions = %d, exited map %q, live map %q; want 2, exited, idle", len(list), exited.Status.State, live.Status.State)
	}

	wantRefusal := func(what string, res wire.SessionResult, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if !res.Refused || res.Reason != wire.ReasonSessionCodexV1 || res.Role != wire.CodexRoleDesign || res.Model != codexv1seed.V1Model {
			t.Errorf("%s: refused %v, reason %q, role %q, model %q (%s); want a v1 refusal of the Design model %s",
				what, res.Refused, res.Reason, res.Role, res.Model, res.Message, codexv1seed.V1Model)
		}
	}
	res, err := cl.Sessions.Resume(t.Context(), exited.ID)
	wantRefusal("resume of the exited Design", res, err)
	res, err = cl.Sessions.OpenDesign(t.Context(), wire.DesignOpenRequest{Epic: codexv1seed.ReadyMap})
	wantRefusal("start of the ready map", res, err)

	r.Stop(t)
}
