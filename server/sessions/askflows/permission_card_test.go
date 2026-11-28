package askflows_test

import (
	"context"
	"encoding/json"
	"github.com/elentok/gx/server/servertest/rigs"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets/schema"
)

var startBlockedClaimed = rigs.StartBlockedClaimed

func activeNeedsApproval(t *testing.T, h *servertest.Harness) bool {
	t.Helper()
	snap, err := h.Client.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range snap.Epics {
		for _, tk := range e.Active {
			if tk.Address == answerAddr {
				return tk.NeedsApproval
			}
		}
	}
	t.Fatalf("no active %s in %+v", answerAddr, snap.Epics)
	return false
}

func TestPermissionCard_AppearsForBlockedAgentAndVanishesAfterAnswer(t *testing.T) {
	t.Parallel()
	h, fake := startBlockedClaimed(t, &agentrunner.Pending{
		ID: "req-1", Tool: "Bash", Input: json.RawMessage(`{"command":"ls"}`), Description: "List files",
	})
	ctx := context.Background()

	d, err := h.Client.Reads.Detail(ctx, answerAddr)
	if err != nil {
		t.Fatal(err)
	}
	want := wire.PermissionCard{RequestID: "req-1", Tool: "Bash", Input: `{"command":"ls"}`, Description: "List files"}
	if d.Permission == nil || *d.Permission != want {
		t.Fatalf("permission = %+v, want %+v", d.Permission, want)
	}
	if !slices.Contains(d.Actions, wire.ActionApprove) {
		t.Errorf("actions = %v, want approve", d.Actions)
	}
	if !activeNeedsApproval(t, h) {
		t.Error("snapshot does not flag the blocked ticket")
	}

	if res, err := h.Client.Tickets.AgentAnswer(ctx, answerAddr, "allow", ""); err != nil || res.Refused {
		t.Fatalf("answer = %+v, %v", res, err)
	}
	d, err = h.Client.Reads.Detail(ctx, answerAddr)
	if err != nil || d.Permission != nil || slices.Contains(d.Actions, wire.ActionApprove) {
		t.Errorf("after answer: permission %+v, actions %v, err %v", d.Permission, d.Actions, err)
	}
	if activeNeedsApproval(t, h) {
		t.Error("snapshot still flags the ticket after the decision")
	}
	if got := fake.Answers("epic-a-iter-01"); len(got) != 1 || got[0].Decision != agentrunner.DecisionAllow {
		t.Errorf("answers = %+v", got)
	}
}

func pauseBlockedPane(t *testing.T, h *servertest.Harness) {
	t.Helper()
	paths, _ := filepath.Glob(filepath.Join(h.TicketStore, "proj", "epic-a", "issues", "01-*.md"))
	if len(paths) != 1 {
		t.Fatalf("ticket files = %v", paths)
	}
	if err := schema.UpdateTicket(paths[0], func(tk *schema.Ticket) {
		tk.Status, tk.PauseReason = schema.StatusPaused, schema.PauseBlockedPane
	}); err != nil {
		t.Fatal(err)
	}
}

// A ticket paused blocked-pane keeps its agent's approvable prompt, so Approve is
// the web button that ends that pause.
func TestPermissionCard_StaysOnABlockedPanePause(t *testing.T) {
	t.Parallel()
	h, _ := startBlockedClaimed(t, &agentrunner.Pending{ID: "req-1", Tool: "Bash", Input: json.RawMessage(`{"command":"ls"}`)})
	pauseBlockedPane(t, h)

	d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
	if err != nil {
		t.Fatal(err)
	}
	if d.Permission == nil || d.Permission.RequestID != "req-1" {
		t.Errorf("permission = %+v, want the pending request", d.Permission)
	}
	if !slices.Contains(d.Actions, wire.ActionApprove) {
		t.Errorf("actions = %v, want approve", d.Actions)
	}
}

// awaitTicketChanged waits for a ticket-changed event naming addr.
func awaitTicketChanged(t *testing.T, ctx context.Context, evs <-chan wire.Event, addr, why string) {
	t.Helper()
	for {
		select {
		case ev := <-evs:
			if ev.Type == wire.EventTicketChanged && ev.Address == addr {
				return
			}
		case <-ctx.Done():
			t.Fatalf("no ticket-changed for %s %s", addr, why)
		}
	}
}

// An open page learns of a prompt only from an event: the card and the
// "needs approval" row are read when a page fetches, and nothing else makes it
// fetch.
func TestPermissionCard_BlockAndClearPublishTicketChanged(t *testing.T) {
	t.Parallel()
	h, fake := startBlockedClaimed(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}

	fake.SetPending("epic-a-iter-01", &agentrunner.Pending{ID: "req-1", Tool: "Bash"})
	awaitTicketChanged(t, ctx, evs, answerAddr, "when the agent blocked")

	// Answered in the TUI: the server sends nothing, the agent just moves on.
	fake.SetState("epic-a-iter-01", agentrunner.StateWorking, "")
	awaitTicketChanged(t, ctx, evs, answerAddr, "when the block cleared")
}

func TestPermissionCard_NotApprovablePromptShowsTheHint(t *testing.T) {
	t.Parallel()
	h, _ := startBlockedClaimed(t, &agentrunner.Pending{ID: "req-2", Tool: "ExitPlanMode", NotApprovable: true})
	d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
	if err != nil {
		t.Fatal(err)
	}
	if d.Permission == nil || d.Permission.Hint != "gx cannot approve this prompt." || d.Permission.RequestID != "" || d.Permission.Tool != "ExitPlanMode" {
		t.Errorf("permission = %+v", d.Permission)
	}
	if slices.Contains(d.Actions, wire.ActionApprove) {
		t.Errorf("actions = %v, want no approve", d.Actions)
	}
	if !activeNeedsApproval(t, h) {
		t.Error("snapshot does not flag the blocked ticket")
	}
}

// The Queue runner reports no Pending for a dialog gx may not approve.
func TestPermissionCard_BlockedWithNoPendingHasNoApprove(t *testing.T) {
	t.Parallel()
	h, fake := startBlockedClaimed(t, nil)
	fake.SetState("epic-a-iter-01", agentrunner.StateBlocked, "permission prompt")
	d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
	if err != nil {
		t.Fatal(err)
	}
	if d.Permission == nil || d.Permission.RequestID != "" || d.Permission.Hint == "" {
		t.Errorf("permission = %+v, want a hint and no request ID", d.Permission)
	}
	if slices.Contains(d.Actions, wire.ActionApprove) {
		t.Errorf("actions = %v, want no approve", d.Actions)
	}
}

func TestPermissionCard_NoCardWhenNotBlocked(t *testing.T) {
	t.Parallel()
	h, _ := startBlockedClaimed(t, nil)
	d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
	if err != nil || d.Permission != nil {
		t.Errorf("permission = %+v, err %v; want none", d.Permission, err)
	}
	if activeNeedsApproval(t, h) {
		t.Error("snapshot flags a ticket that is not blocked")
	}
}

func TestWeb_AgentAnswerNeedsRequestIDAndOrigin(t *testing.T) {
	t.Parallel()
	h, base := servertest.StartWeb(t)
	js := map[string]string{"Origin": base, "Content-Type": "application/json"}
	post := func(headers map[string]string, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, base+"/v1/agents/answer", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(servertest.Login(t, h.StateDir, base))
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := servertest.WebClient().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var res wire.QueueResult
		_ = json.NewDecoder(resp.Body).Decode(&res)
		return resp.StatusCode, res.Reason
	}

	if code, _ := post(map[string]string{"Origin": "http://evil.example", "Content-Type": "application/json"}, `{"address":"proj:epic-a/01","decision":"allow","request_id":"r"}`); code != http.StatusForbidden {
		t.Errorf("wrong Origin = %d, want 403", code)
	}
	code, reason := post(js, `{"address":"proj:epic-a/01","decision":"allow"}`)
	if code != http.StatusOK || reason != wire.ReasonRequestIDRequired {
		t.Errorf("no request_id = %d %q, want 200 %q", code, reason, wire.ReasonRequestIDRequired)
	}
	// With a request ID the call goes through to the verb (and refuses: nothing is live).
	code, reason = post(js, `{"address":"proj:epic-a/01","decision":"allow","request_id":"r"}`)
	if code != http.StatusOK || reason == wire.ReasonRequestIDRequired || reason == "" {
		t.Errorf("with request_id = %d %q, want the verb's own refusal", code, reason)
	}
}

// The web cannot approve a Codex prompt: its card only describes it, and a
// blocked-pane pause offers Retry. The command line still answers it.
func TestPermissionCard_CodexPromptIsDescribedAndOnlyTheCommandLineAnswers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, decision, text string
		want                 agentrunner.Decision
	}{
		{"approve", "allow", "", agentrunner.DecisionAllow},
		{"deny with reason", "deny", "use fd instead", agentrunner.DecisionDeny},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, fake := rigs.StartBlockedClaimedAs(t, "codex", &agentrunner.Pending{
				ID: "codex-req-1", Tool: "Bash", Input: json.RawMessage(`{"command":"rg foo"}`), Description: "rg foo",
			})
			ctx := context.Background()
			d, err := h.Client.Reads.Detail(ctx, answerAddr)
			if err != nil {
				t.Fatal(err)
			}
			want := wire.PermissionCard{Tool: "Bash", Input: `{"command":"rg foo"}`, Description: "rg foo"}
			if d.Permission == nil || *d.Permission != want || slices.Contains(d.Actions, wire.ActionApprove) {
				t.Fatalf("permission = %+v, actions %v, want %+v without approve", d.Permission, d.Actions, want)
			}
			pauseBlockedPane(t, h)
			d, err = h.Client.Reads.Detail(ctx, answerAddr)
			if err != nil {
				t.Fatal(err)
			}
			if d.Permission == nil || *d.Permission != want || !slices.Contains(d.Actions, schema.VerbRetry.Word()) {
				t.Fatalf("paused: permission = %+v, actions %v, want %+v with retry", d.Permission, d.Actions, want)
			}
			if res, err := h.Client.Tickets.AgentAnswer(ctx, answerAddr, tc.decision, tc.text); err != nil || res.Refused {
				t.Fatalf("answer = %+v, %v", res, err)
			}
			got := fake.Answers("epic-a-iter-01")
			if len(got) != 1 || got[0].Decision != tc.want || got[0].Text != tc.text {
				t.Errorf("answers = %+v", got)
			}
		})
	}
}
