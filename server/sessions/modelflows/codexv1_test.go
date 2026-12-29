package modelflows_test

import (
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
)

// Each case marks only the model it is about, so the worker case switches to an
// unmarked one.
// Large: a refused switch could still bump the run or save the new model; only a live Codex session switched through the real route shows it.
func TestSwitchSession_CodexV1IsRefusedAndKeepsTheRun(t *testing.T) {
	t.Parallel()
	writer := config.DefaultAgentsConfig().Codex.Model
	for _, tc := range []struct{ name, marked, role string }{
		{"requested model", "old-model", wire.CodexRoleDesign},
		{"worker model", writer, wire.CodexRoleWorker},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := rigs.StartCodexPromptSessionAs(t, servertest.WithDefaultHarness("codex"), wire.CreateSessionRequest{Ticket: "proj:map"})
			before := servertest.ReadMeta(t, f.H, f.ID)
			rigs.MarkCodexV1(t, f.CodexHome, tc.marked)
			requested := "old-model"
			if tc.role == wire.CodexRoleWorker {
				requested = "new-model"
			}

			res, err := f.H.Client.Sessions.Switch(f.Ctx, wire.SessionSwitchRequest{ID: f.ID, Model: requested})

			if err != nil {
				t.Fatal(err)
			}
			if !res.Refused || res.Reason != wire.ReasonSessionCodexV1 || res.Role != tc.role || res.Model != tc.marked || !strings.Contains(res.Message, tc.marked) {
				t.Fatalf("switch = %+v, want a %s refusal naming %s", res, tc.role, tc.marked)
			}
			after := servertest.ReadMeta(t, f.H, f.ID)
			for _, k := range []string{"run", "model"} {
				if after[k] != before[k] {
					t.Errorf("meta %s = %v, want %v kept", k, after[k], before[k])
				}
			}
		})
	}
}
