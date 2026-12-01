package ticketops_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/elentok/gx/repair"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/schema"
)

func TestPausedJudge_EveryVerbButRetryIsRefused(t *testing.T) {
	t.Parallel()
	e := startAnswerEnv(t, nil)
	state := pauseEnvZeroCommit(t, e)
	if err := schema.UpdateTicket(e.Ticket, func(tk *schema.Ticket) { tk.Type = schema.TypeJudge }); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(e.Ticket)
	if err != nil {
		t.Fatal(err)
	}
	ops := e.H.Server.TicketOps()
	const refusal = answerAddr + " is a paused judge; use retry"

	repairReq := wire.RepairRequest{Address: answerAddr}
	for _, verb := range []string{"resume", "start-over", "merge"} {
		res, err := e.H.Client.Admin.Repair(context.Background(), verb, repairReq)
		if err != nil || !res.Refused || res.Reason != repair.ReasonStatusRefused || res.Message != refusal {
			t.Errorf("%s = %+v, %v; want refusal %q", verb, res, err, refusal)
		}
	}
	webReq := wire.RepairRequest{Address: answerAddr, State: state, Reason: "again"}
	for verb, do := range map[string]func(wire.RepairRequest) (wire.RepairResult, error){
		"web resume": ops.ResumeAsWeb, "web start-over": ops.StartOverAsWeb,
	} {
		res, err := do(webReq)
		if err != nil || !res.Refused || res.Message != refusal {
			t.Errorf("%s = %+v, %v; want refusal %q", verb, res, err, refusal)
		}
	}
	queueReq := wire.QueueRequest{Address: answerAddr, State: state, Decision: "allow"}
	for verb, do := range map[string]func(wire.QueueRequest) (wire.QueueResult, error){
		"answer": ops.Answer, "unmute": ops.Unmute, "keep waiting": ops.KeepWaiting,
		"stop task": ops.StopTask, "agent answer": ops.AgentAnswer,
	} {
		res, err := do(queueReq)
		if err != nil || res.Reason != repair.ReasonStatusRefused || res.Message != refusal {
			t.Errorf("%s = %+v, %v; want refusal %q", verb, res, err, refusal)
		}
	}

	if after, err := os.ReadFile(e.Ticket); err != nil || string(after) != string(before) {
		t.Errorf("ticket changed (%v):\n%s", err, after)
	}
	if got := answerEvents(t, e.Ticket); len(got) != 0 {
		t.Errorf("refusals logged %+v", got)
	}
	if got := e.Fake.Prompts(answerLabel); len(got) != 0 {
		t.Errorf("refusals prompted the agent: %q", got)
	}
	mustFind(t, e.Fake)

	rec := httptest.NewRecorder()
	body := strings.NewReader(`{"address":"` + answerAddr + `"}`)
	ops.Retry(false)(rec, httptest.NewRequest(http.MethodPost, "/v1/tickets/retry", body))
	var res wire.QueueResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("retry = %d %s: %v", rec.Code, rec.Body, err)
	}
	// This ticket has no judge record, so the judges retry refuses it.
	if want := `no judge "` + answerAddr + `"`; !res.Refused || res.Message != want {
		t.Errorf("retry = %+v; want refusal %q", res, want)
	}
	if got := e.Fake.Prompts(answerLabel); len(got) != 0 {
		t.Errorf("retry prompted the agent: %q", got)
	}
}
