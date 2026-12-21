package chat_test

import (
	"slices"
	"testing"

	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/tickets"
)

func TestContinueAction_ByFlowAndAgent(t *testing.T) {
	t.Parallel()
	design := chat.FlowRef{Flow: tickets.FlowDesign, Key: "proj:map/03"}
	triage := chat.FlowRef{Flow: tickets.FlowTriage, Key: "proj"}
	for _, tc := range []struct {
		name  string
		ref   chat.FlowRef
		agent string
		want  []string
	}{
		{"design claude", design, "claude", []string{"/clear", "/gx-design proj:map"}},
		{"design codex", design, "codex", []string{"/new", "$gx-design proj:map"}},
		{"old triage session claude", triage, "claude", nil},
		{"old triage session codex", triage, "codex", nil},
		{"no flow", chat.FlowRef{}, "claude", nil},
	} {
		if got := chat.ContinueAction(tc.ref, tc.agent); !slices.Equal(got, tc.want) {
			t.Errorf("%s = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestRunEndNext_FinalHasTheLineButNoContinue(t *testing.T) {
	t.Parallel()
	ref := chat.FlowRef{Flow: tickets.FlowDesign, Key: "proj:map/03"}
	next, ok := chat.RunEndNext(agentfake.DesignRunEnd, ref, "claude", false)
	if !ok || !next.DesignContinue || !slices.Equal(next.Action, []string{"/clear", "/gx-design proj:map"}) {
		t.Errorf("non-final = %+v, %v; want the design Continue", next, ok)
	}
	final, ok := chat.RunEndNext(agentfake.DesignRunEnd, ref, "claude", true)
	if !ok || final.DesignContinue || final.Action != nil || final.Reason != agentfake.DesignRunEnd || !final.Derived {
		t.Errorf("final = %+v, %v; want the line only", final, ok)
	}
}

func TestRunEndNext_NextOnALaterLine(t *testing.T) {
	t.Parallel()
	ref := chat.FlowRef{Flow: tickets.FlowDesign, Key: "proj:map/03"}
	wrapped := "✅ verify: 16 of 36 rows verified. I stopped because the next batch won't fit.\n\n- 221 is fixed.\n- Next: /clear, then /gx-design proj:map."
	next, ok := chat.RunEndNext(wrapped, ref, "claude", false)
	if !ok || len(next.Action) == 0 {
		t.Fatalf("wrapped = %+v, %v; want the design Continue", next, ok)
	}
	if want := "✅ verify: 16 of 36 rows verified. I stopped because the next batch won't fit."; next.Reason != want {
		t.Errorf("reason = %q, want the first line %q", next.Reason, want)
	}
	far := "✅ verify: done.\n1\n2\n3\n4\n5\n6\n7\nNext: later"
	if _, ok := chat.RunEndNext(far, ref, "claude", false); ok {
		t.Error("a Next: seven lines below matched, want no run end")
	}
}
