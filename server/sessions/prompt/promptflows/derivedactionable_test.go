package promptflows_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
)

const (
	grillTurn   = "❓ **Q1** Which store?\n"
	runEndTurn  = "Done.\n✅ Map: drafted. Next: start a fresh session"
	runEndLine  = "✅ Map: drafted. Next: start a fresh session"
	plainTurn   = "All done, nothing to ask."
	grillReason = "Grilling: waiting for your answers"
)

// assistantLine is one transcript line in the shape writeAssistantMessage writes.
func assistantLine(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "line.jsonl")
	writeAssistantMessage(t, path, text)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

// designPromptSession is servertest.StartPromptSession spread into the
// arguments the helpers here take.
func designPromptSession(t *testing.T) (*servertest.Harness, context.Context, <-chan wire.Event, string, string, string) {
	t.Helper()
	f := rigs.StartPromptSession(t, longPromptGrace)
	return f.H, f.Ctx, f.Evs, f.ID, f.Conv, f.Transcript
}

// idleWith ends a turn with text: working, then idle.
func idleWith(ctx context.Context, t *testing.T, h *servertest.Harness, evs <-chan wire.Event, id, conv, path, text string) {
	t.Helper()
	writeAssistantMessage(t, path, text)
	idleAfterWork(ctx, t, h, evs, id, conv)
}

func idleAfterWork(ctx context.Context, t *testing.T, h *servertest.Harness, evs <-chan wire.Event, id, conv string) {
	t.Helper()
	report(t, conv, agentfake.Control{State: "working"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	report(t, conv, agentfake.Control{State: "idle"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
}

// settled returns the Actionable after the detection of the last idle ran: a
// later status change orders the read after it.
func settled(ctx context.Context, t *testing.T, h *servertest.Harness, evs <-chan wire.Event, id, conv string) wire.SessionActionable {
	t.Helper()
	report(t, conv, agentfake.Control{State: "working"})
	return waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking }).Actionable
}

func TestDerivedActionable_PageAnswerClearsGrilling(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv, path := designPromptSession(t)
	idleWith(ctx, t, h, evs, id, conv, path, grillTurn)
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Actionable.Grilling })
	res, err := h.Client.Sessions.Prompt(ctx, wire.SessionPromptRequest{ID: id, Text: "my answer"})
	if err != nil || res.Refused {
		t.Fatalf("prompt = %+v, %v", res, err)
	}
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Actionable.Reason == "" })
}

func TestDerivedActionable_RunEndAfterGrilling(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]func(*testing.T, *servertest.Harness, context.Context, string){
		"pane input": func(t *testing.T, h *servertest.Harness, _ context.Context, id string) { clearByInput(t, h, id) },
		"page prompt": func(t *testing.T, h *servertest.Harness, ctx context.Context, id string) {
			if _, err := h.Client.Sessions.Prompt(ctx, wire.SessionPromptRequest{ID: id, Text: "my answer"}); err != nil {
				t.Fatal(err)
			}
		},
		"no answer": func(*testing.T, *servertest.Harness, context.Context, string) {},
	} {
		t.Run(name, func(t *testing.T) {
			h, ctx, evs, id, conv, path := designPromptSession(t)
			idleWith(ctx, t, h, evs, id, conv, path, grillTurn)
			waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Actionable.Grilling })
			answer(t, h, ctx, id)
			idleWith(ctx, t, h, evs, id, conv, path, runEndTurn)
			got := waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Actionable.Reason == runEndLine }).Actionable
			if len(got.Action) != 2 || got.Grilling {
				t.Errorf("actionable = %+v, want Continue with its action", got)
			}
		})
	}
}

func TestDerivedActionable_PlainTurnAfterGrillingClears(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv, path := designPromptSession(t)
	idleWith(ctx, t, h, evs, id, conv, path, grillTurn)
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Actionable.Grilling })
	idleWith(ctx, t, h, evs, id, conv, path, plainTurn)
	if got := settled(ctx, t, h, evs, id, conv); got.Reason != "" {
		t.Errorf("actionable = %+v, want none", got)
	}
}

func TestDerivedActionable_RoundWhileSubagentRuns(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv, path := designPromptSession(t)
	writeAssistantMessage(t, path, grillTurn)
	report(t, conv, agentfake.Control{State: "working"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	report(t, conv, agentfake.Control{State: "background"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.Background && s.Actionable.Grilling })

	// The snapshot can show the question before its event is out, and the card
	// list is cached until then.
	for {
		list, err := h.Client.Reads.Epics(ctx)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(list.Epics, func(r wire.EpicListRow) bool { return slices.Contains(r.Addresses, "proj:map") })
		if i < 0 {
			t.Fatalf("no row for proj:map in %+v", list.Epics)
		}
		r := list.Epics[i]
		if r.Section == wire.SectionNeedsYou && !r.Working {
			return
		}
		t.Logf("row = section %q working %v, want needs-you and not working", r.Section, r.Working)
		servertest.WaitForEvent(ctx, t, evs, wire.EventSessionChanged, id)
	}
}

// A question read after the turn settles has no status change to announce it, so
// the detection has to.
func TestDerivedActionable_SettledQuestionIsAnnounced(t *testing.T) {
	t.Parallel()
	f := rigs.StartPromptSessionWith(t, longPromptGrace, func(c *server.Config) { c.TurnSettleTimeout = time.Minute })
	h, ctx, evs, id := f.H, f.Ctx, f.Evs, f.ID
	// No end-of-turn line, so the idle turn stays unsettled until one is added.
	writeAssistantMessage(t, f.Transcript, plainTurn)
	idleAfterWork(ctx, t, h, evs, id, f.Conv)

	// A fresh stream: an event of the turn still unread in evs would wake the
	// wait below in place of the detection's own.
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	evs, err = h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}
	servertest.AppendLines(t, f.Transcript, assistantLine(t, grillTurn), servertest.TurnDurationLine)
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Actionable.Grilling })
}

func TestDerivedActionable_AgentRaised(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		text   string
		reason string
	}{
		"plain turn keeps it":       {plainTurn, "review ready"},
		"run-end turn replaces it":  {runEndTurn, runEndLine},
		"grilling turn replaces it": {grillTurn, grillReason},
	} {
		t.Run(name, func(t *testing.T) {
			h, ctx, evs, id, conv, path := designPromptSession(t)
			if res, err := h.Client.Sessions.MarkActionable(ctx, wire.MarkActionableRequest{ID: id, Reason: "review ready"}); err != nil || res.Refused {
				t.Fatalf("mark = %+v, %v", res, err)
			}
			idleWith(ctx, t, h, evs, id, conv, path, tc.text)
			if got := settled(ctx, t, h, evs, id, conv); got.Reason != tc.reason {
				t.Errorf("actionable = %+v, want reason %q", got, tc.reason)
			}
		})
	}
}
