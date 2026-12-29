package designflows

import (
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/gxfixture/codexv1seed"
)

// waitSeededStates polls until the live map's Design is idle and the exited map's is exited, since the live one
// may still be finishing its start turn. On the deadline it returns the last list and the caller's asserts name the states.
func waitSeededStates(t *testing.T, cl *apiclient.Client) ([]wire.SessionInfo, wire.SessionInfo, wire.SessionInfo) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		list, err := cl.Sessions.List(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		byMap := map[string]wire.SessionInfo{}
		for _, s := range list {
			byMap[s.Ticket] = s
		}
		exited, live := byMap[codexv1seed.ExitedMap], byMap[codexv1seed.LiveMap]
		if (exited.Status.State == wire.SessionExited && live.Status.State == wire.SessionIdle) || time.Now().After(deadline) {
			return list, exited, live
		}
		select {
		case <-t.Context().Done():
			t.Fatal(t.Context().Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// Large: a live server could accept a design that the old codex model refuses, which only a real launch of the seeded designs shows.
func TestCodexV1Scenario_SeedsDesignsThatTheV1ModelRefuses(t *testing.T) {
	t.Parallel()
	r := start(t, "codex-v1")
	if r.ModelFakes == nil {
		t.Fatal("output has no model_fakes")
	}
	cl := apiclient.New(r.Socket)
	list, exited, live := waitSeededStates(t, cl)
	for _, s := range list {
		if !s.Design || s.Harness != "codex" {
			t.Errorf("session on %q: design %v, harness %q; want a Codex Design", s.Ticket, s.Design, s.Harness)
		}
	}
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

	models, err := cl.Sessions.Models(t.Context(), exited.ID)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, m := range models.Models {
		ids = append(ids, m.ID)
	}
	// The stored picker mock lists exactly this set of Codex models.
	for id, want := range map[string]bool{"gpt-5.5-codex": true, "gpt-5.4-codex": true, "gpt-6-mini": false, "gpt-5.6-codex": false} {
		if slices.Contains(ids, id) != want {
			t.Errorf("models of the exited Design = %v; want %s listed: %v", ids, id, want)
		}
	}

	r.Stop(t)
}
