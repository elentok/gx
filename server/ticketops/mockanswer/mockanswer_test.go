// Package mockanswer_test tests the ask key checks and the answer-based mock
// approval and unit removal. It is its own package so server/ticketops stays
// under its size limits.
package mockanswer_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/mockapprove"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

const (
	addr                = servertest.AnswerAddr
	mockCheckAndResults = "\n## Mock check\n\n- /m/a.html, default, 390px, parts: badge, card\n- /m/a.html, empty, 390px, parts: badge\n\n" +
		"## Mock results\n\n- /m/a.html | default | 390 | badge | fail | web:t | h | badge color\n"
	keyDifference = "default | badge | color"
)

// Without RunSessionProcesses the binary re-runs the suite in every child and
// forks without end.
func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	code := m.Run()
	servertest.RemoveFakeCodex()
	os.Exit(code)
}

// fixture is a claimed ticket whose body holds a mock check and a failed result.
func fixture(t *testing.T) (*servertest.Harness, string) {
	t.Helper()
	return fixtureWith(t, mockCheckAndResults)
}

func fixtureWith(t *testing.T, section string) (*servertest.Harness, string) {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "01", "first", servertest.TicketOpts{Type: "implement", Status: "claimed"})
	servertest.SetProjectRepo(t, store, "proj", t.TempDir())
	path := filepath.Join(store, "proj", "epic-a", "issues", "01-first.md")
	err := schema.UpdateTicketWithBody(path, func(_ *schema.Ticket, body *string) { *body += section })
	if err != nil {
		t.Fatal(err)
	}
	return servertest.StartWithStore(t, store), path
}

func logOf(t *testing.T, path string) []ticketlog.LogEvent {
	t.Helper()
	evs, err := ticketlog.ReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

// keyedAsk is an ask whose question block carries extra key lines.
func keyedAsk(keys string) string {
	return "## Question\n\nKeep the badge color?\n\n```gx-question\ntype: yes-no\n" + keys + "```\n\n## Handoff\n\nBuilt the badge.\n"
}

func TestAskKey_RefusesAKeyThatIsNotANamedDifference(t *testing.T) {
	t.Parallel()
	h, path := fixture(t)
	res, err := h.Client.Tickets.Ask(context.Background(), addr, keyedAsk("difference: \"default | badge | border\"\n"))
	if err != nil || !res.Refused || res.Reason != mockapprove.ReasonAskKey {
		t.Fatalf("ask = %+v, %v; want refused %s", res, err, mockapprove.ReasonAskKey)
	}
	if n := len(logOf(t, path)); n != 0 {
		t.Errorf("log has %d events, want 0", n)
	}
}

func TestAskKey_RefusesASecondAskForADifferenceAnsweredNo(t *testing.T) {
	t.Parallel()
	h, path := fixture(t)
	state := servertest.PauseWithQuestion(t, path, "type: yes-no\nunit: \"empty\"\n")
	res, err := h.Server.TicketOps().Answer(wire.QueueRequest{Address: addr, State: state, Choice: "no", Source: ticketlog.SourceWeb})
	if err != nil || res.Refused {
		t.Fatalf("answer = %+v, %v", res, err)
	}
	res, err = h.Client.Tickets.Ask(context.Background(), addr, keyedAsk("unit: \"empty\"\n"))
	if err != nil || !res.Refused || res.Reason != mockapprove.ReasonAskDeclined {
		t.Fatalf("ask = %+v, %v; want refused %s", res, err, mockapprove.ReasonAskDeclined)
	}
}

func TestAskKey_RefusesAWebDifferenceAndWritesNothing(t *testing.T) {
	t.Parallel()
	h, path := fixture(t)
	res, err := h.Client.Tickets.Ask(context.Background(), addr, keyedAsk("difference: \""+keyDifference+"\"\n"))
	if err != nil || !res.Refused || res.Reason != mockapprove.ReasonAskKey {
		t.Fatalf("ask = %+v, %v; want refused %s", res, err, mockapprove.ReasonAskKey)
	}
	if n := len(logOf(t, path)); n != 0 {
		t.Errorf("log has %d events, want 0", n)
	}
}

func TestAskKey_RefusesAForkChainQuestionAndNamesTheHandOver(t *testing.T) {
	t.Parallel()
	h, path := fixture(t)
	res, err := h.Client.Tickets.Ask(context.Background(), addr, keyedAsk("fork: chain\n"))
	if err != nil || !res.Refused || res.Reason != mockapprove.ReasonAskKey {
		t.Fatalf("ask = %+v, %v; want refused %s", res, err, mockapprove.ReasonAskKey)
	}
	if !strings.Contains(res.Message, "gx tickets mock hand-over") {
		t.Errorf("refusal lacks the hand-over: %q", res.Message)
	}
	if n := len(logOf(t, path)); n != 0 {
		t.Errorf("log has %d events, want 0", n)
	}
}

// answeredKey asks a keyed question on the ticket, answers it yes from source
// through the server Answer path, and returns the question's seq.
func answeredKey(t *testing.T, key, source string) (*servertest.Harness, string, int) {
	t.Helper()
	return answeredKeyIn(t, mockCheckAndResults, key, source)
}

func answeredKeyIn(t *testing.T, section, key, source string) (*servertest.Harness, string, int) {
	t.Helper()
	h, path := fixtureWith(t, section)
	state := servertest.PauseWithQuestion(t, path, "type: yes-no\n"+key+"\n")
	res, err := h.Server.TicketOps().Answer(wire.QueueRequest{Address: addr, State: state, Choice: "yes", Source: source})
	if err != nil || res.Refused {
		t.Fatalf("answer = %+v, %v", res, err)
	}
	return h, path, logOf(t, path)[0].Seq
}

func approvalEvents(t *testing.T, path string) (n int) {
	t.Helper()
	for _, e := range logOf(t, path) {
		if e.Type == ticketlog.EventMockApproval {
			n++
		}
	}
	return n
}

func TestMockApprove_ByWebAnswerNeedsNoCLIStep(t *testing.T) {
	t.Parallel()
	h, path, seq := answeredKey(t, "difference: \""+keyDifference+"\"", ticketlog.SourceWeb)
	res, err := h.Client.Tickets.MockApprove(context.Background(), mockapprove.Request{Address: addr, Question: seq})
	if err != nil || res.Refused {
		t.Fatalf("approve = %+v, %v", res, err)
	}
	raw, _ := os.ReadFile(path)
	if _, after, _ := strings.Cut(string(raw), "## Mock approvals"); strings.Count(after, "\n- ") != 1 {
		t.Errorf("approval lines != 1 in %q", after)
	}
	if n := approvalEvents(t, path); n != 1 {
		t.Errorf("mock.approval events = %d, want 1", n)
	}
}

func TestMockApprove_ByCLIAnswerIsRefusedAndWritesNothing(t *testing.T) {
	t.Parallel()
	h, path, seq := answeredKey(t, "difference: \""+keyDifference+"\"", ticketlog.SourceCLI)
	res, err := h.Client.Tickets.MockApprove(context.Background(), mockapprove.Request{Address: addr, Question: seq})
	if err != nil || !res.Refused || res.Reason != mockapprove.ReasonNotPerson {
		t.Fatalf("approve = %+v, %v; want refused %s", res, err, mockapprove.ReasonNotPerson)
	}
	if n := approvalEvents(t, path); n != 0 {
		t.Errorf("mock.approval events = %d, want 0", n)
	}
}

func TestMockApprove_RemoveUnitOnOldFormTicket(t *testing.T) {
	t.Parallel()
	old := "\n## Mock check\n\n- Mock file: `/m/a.html`\n- States: `default` at 390px; `empty` at 390px\n- Parts this ticket builds: `badge`, `card`\n\n## Mock results\n\n"
	h, path, seq := answeredKeyIn(t, old, "unit: \"default | card\"", ticketlog.SourceWeb)
	res, err := h.Client.Tickets.MockApprove(context.Background(), mockapprove.Request{Address: addr, Question: seq, RemoveUnit: true})
	if err != nil || res.Refused {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "default, 390px, parts: badge\n") || strings.Contains(string(raw), "default, 390px, parts: badge, card") {
		t.Errorf("part not removed from the old form:\n%s", raw)
	}
	if n := approvalEvents(t, path); n != 1 {
		t.Errorf("mock.approval events = %d, want 1", n)
	}
}

func TestMockApprove_RemoveUnitByWebAnswer(t *testing.T) {
	t.Parallel()
	h, path, seq := answeredKey(t, "unit: \"empty\"", ticketlog.SourceWeb)
	res, err := h.Client.Tickets.MockApprove(context.Background(), mockapprove.Request{Address: addr, Question: seq, RemoveUnit: true})
	if err != nil || res.Refused {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	raw, _ := os.ReadFile(path)
	check, _, _ := strings.Cut(strings.SplitN(string(raw), "## Mock check", 2)[1], "## Mock results")
	if strings.Contains(check, "empty") {
		t.Errorf("## Mock check still lists the unit: %q", check)
	}
	if n := approvalEvents(t, path); n != 1 {
		t.Errorf("mock.approval events = %d, want 1", n)
	}
}
