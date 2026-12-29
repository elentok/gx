package ticketops_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/repair"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

func webResume(t *testing.T, h *servertest.Harness, req wire.RepairRequest) wire.RepairResult {
	t.Helper()
	req.Address = answerAddr
	res, err := h.Server.TicketOps().ResumeAsWeb(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func resumeResult(t *testing.T, res wire.RepairResult) repair.ResumeResult {
	t.Helper()
	if res.Refused {
		t.Fatalf("resume refused: %+v", res)
	}
	var out repair.ResumeResult
	if err := json.Unmarshal(res.Data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestWebResume_MissingOrStaleTokenRefusesBeforeAnyChange(t *testing.T) {
	t.Parallel()
	e := startAnswerEnv(t, nil)
	pauseEnvZeroCommit(t, e)

	for name, state := range map[string]string{"missing": "", "stale": "99:paused"} {
		res := webResume(t, e.H, wire.RepairRequest{State: state})
		if !res.Refused || res.Reason != wire.ReasonStale {
			t.Fatalf("%s: resume = %+v; want refusal %s", name, res, wire.ReasonStale)
		}
	}
	if tk, err := schema.ParseTicket(e.Ticket); err != nil || tk.PausedClass() != schema.PauseClassAnswer {
		t.Errorf("ticket = %+v, %v; want still asking", tk, err)
	}
	if got := answerEvents(t, e.Ticket); len(got) != 0 {
		t.Errorf("refusal logged %+v", got)
	}
	if got := e.Fake.Prompts(answerLabel); len(got) != 0 {
		t.Errorf("refusal prompted the agent: %q", got)
	}
}

func TestWebResume_ZeroCommitWithAGoneAgentReopensAndLogsTheAnswer(t *testing.T) {
	t.Parallel()
	e := startAnswerEnv(t, nil)
	state := pauseEnvZeroCommit(t, e)
	if err := e.Fake.Stop(mustFind(t, e.Fake)); err != nil {
		t.Fatal(err)
	}

	out := resumeResult(t, webResume(t, e.H, wire.RepairRequest{State: state}))
	if out.Status != "open" || out.Message != repair.MessageReopened {
		t.Errorf("result = %+v; want open, %q", out, repair.MessageReopened)
	}
	if tk, err := schema.ParseTicket(e.Ticket); err != nil || tk.Status != schema.StatusOpen {
		t.Errorf("ticket = %+v, %v; want open", tk, err)
	}
	got := answerEvents(t, e.Ticket)
	if len(got) != 1 || got[0].Choice != "unpark" || got[0].Source != "web" || got[0].How != ticketlog.HowResume || got[0].Base != "" {
		t.Errorf("answers = %+v; want one web pause.answer{choice: unpark, how: resume}", got)
	}
}

func TestWebResume_SelfReportedWithAGoneAgentEndsTheRoundAsResume(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	state := pauseWithQuestion(t, ticketPath, optionsBlock)
	sess, ok, err := fake.Find("epic-a-iter-01")
	if err != nil || !ok {
		t.Fatalf("Find = %v, %v", ok, err)
	}
	if err := fake.Stop(sess); err != nil {
		t.Fatal(err)
	}

	resumeResult(t, webResume(t, h, wire.RepairRequest{State: state}))
	evs, err := ticketlog.ReadLog(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	rounds := ticketlog.Rounds(evs)
	if len(rounds) != 1 || rounds[0].End == nil || rounds[0].End.How != ticketlog.HowResume || rounds[0].End.Source != ticketlog.SourceWeb {
		t.Errorf("rounds = %+v; want one ended by web resume", rounds)
	}
}

func TestWebResume_ZeroCommitWithALiveAgentPromptsAndKeepsThePause(t *testing.T) {
	t.Parallel()
	e := startAnswerEnv(t, nil)
	state := pauseEnvZeroCommit(t, e)

	out := resumeResult(t, webResume(t, e.H, wire.RepairRequest{State: state}))
	if out.Status != repair.ResumePrompted || out.Message != repair.MessagePrompted {
		t.Errorf("result = %+v; want prompted", out)
	}
	want := "A person reviewed your finish with no commits and wants you to continue. " +
		"Finish the work, or report `--iteration-status finished --commitless true`."
	if got := e.Fake.Prompts(answerLabel); len(got) != 1 || got[0] != want {
		t.Errorf("prompts = %q; want [%q]", got, want)
	}
	if tk, err := schema.ParseTicket(e.Ticket); err != nil || tk.PausedClass() != schema.PauseClassAnswer {
		t.Errorf("ticket = %+v, %v; want still asking", tk, err)
	}
}

func TestWebResume_ZeroCommitWithALiveBackgroundTaskSendsTheWaitPromptAndLogsIt(t *testing.T) {
	t.Parallel()
	e := startAnswerEnv(t, nil)
	state := pauseEnvZeroCommit(t, e)
	e.Fake.SetBackgroundTask(answerLabel, true)

	resumeResult(t, webResume(t, e.H, wire.RepairRequest{State: state}))

	if got := e.Fake.Prompts(answerLabel); len(got) != 1 || got[0] != schema.RetryPromptBackgroundTask {
		t.Errorf("prompts = %q; want [%q]", got, schema.RetryPromptBackgroundTask)
	}
	if strings.Contains(schema.RetryPromptBackgroundTask, "--commitless") {
		t.Errorf("wait prompt mentions --commitless: %q", schema.RetryPromptBackgroundTask)
	}
	evs, _, err := runlog.ReadEvents(filepath.Join(e.H.TicketStore, "proj"), "epic-a")
	if err != nil {
		t.Fatal(err)
	}
	var logged []string
	for _, ev := range evs {
		if ev.Type == string(events.PausePrompted) {
			logged = append(logged, ev.Text)
		}
	}
	if len(logged) != 1 || logged[0] != schema.RetryPromptBackgroundTask {
		t.Errorf("pause-prompted texts = %q; want [%q]", logged, schema.RetryPromptBackgroundTask)
	}
}

func TestWebResume_ZeroCommitPromptKeepsTheRoundOpenAndIsLogged(t *testing.T) {
	t.Parallel()
	e := startAnswerEnv(t, nil, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	state := pauseEnvZeroCommit(t, e)
	hs, err := e.H.Client.Handshake(t.Context())
	if err != nil || hs.WebURL == "" {
		t.Fatalf("handshake = %+v, %v", hs, err)
	}

	resumeResult(t, webResume(t, e.H, wire.RepairRequest{State: state}))

	evs, err := ticketlog.ReadLog(e.Ticket)
	if err != nil {
		t.Fatal(err)
	}
	var prompts []ticketlog.LogEvent
	for _, ev := range evs {
		if ev.Type == ticketlog.EventPausePrompted {
			prompts = append(prompts, ev)
		}
	}
	open := ticketlog.OpenRound(evs)
	if len(prompts) != 1 || open == nil || prompts[0].Question != open.Seq || prompts[0].Source != ticketlog.SourceWeb {
		t.Fatalf("prompts = %+v, open = %+v; want one web pause.prompted on the open round", prompts, open)
	}
	if got := stateOf(t, e.Ticket); got != state {
		t.Errorf("state = %q, want unchanged %q", got, state)
	}

	code, body := servertest.WebDo(t, e.H, http.MethodGet, hs.WebURL+"/v1/tickets/detail?address="+answerAddr)
	if code != http.StatusOK {
		t.Fatalf("detail = %d %s", code, body)
	}
	var d wire.TicketDetail
	if err := json.Unmarshal([]byte(body), &d); err != nil {
		t.Fatal(err)
	}
	want := "Prompt sent to the running agent at " + prompts[0].TS.Local().Format("15:04")
	if d.Latest == nil || d.Latest.Outcome != wire.RoundOpen || d.Latest.Prompt != want {
		t.Errorf("latest = %+v; want an open round with prompt %q", d.Latest, want)
	}
	if !d.AgentRunning {
		t.Errorf("agent_running = false; want true while the prompted agent is alive")
	}

	runLog, err := os.ReadFile(filepath.Join(e.H.TicketStore, "proj", "epic-a", "run-log.jsonl"))
	if err != nil || !strings.Contains(string(runLog), `"type":"`+string(events.PausePrompted)+`"`) {
		t.Errorf("run log = %q, %v; want a pause-prompted event", runLog, err)
	}
	srvLog, err := os.ReadFile(server.LogPath(e.H.StateDir))
	if err != nil || !strings.Contains(string(srvLog), "prompted the live agent") {
		t.Errorf("server.log = %q, %v; want the prompt INFO line", srvLog, err)
	}
}

// Large: web resume could reopen a ticket whose commitless finish arrived after the pause, running it again; only the state
// a zero-commit pause really leaves shows it.
func TestWebResume_ZeroCommitWithALateFinishIsAdopted(t *testing.T) {
	t.Parallel()
	p := pauseZeroCommit(t, false)
	state := stateOf(t, p.TicketPath)

	// The agent reports a commitless finish after the pause. No rescan ping, so
	// the resume is the one that adopts it.
	if err := schema.UpdateTicket(p.TicketPath, p.FinishedLate(true)); err != nil {
		t.Fatal(err)
	}
	out := resumeResult(t, webResume(t, p.H, wire.RepairRequest{State: state}))
	if out.Status != repair.ResumeAdopted || out.Message != repair.MessageAdopted {
		t.Errorf("result = %+v; want adopted as done", out)
	}
	if tk, err := schema.ParseTicket(p.TicketPath); err != nil || tk.Status != schema.StatusDone {
		t.Errorf("ticket = %+v, %v; want done", tk, err)
	}
}

func TestWebResume_AmbiguousBaseMustBeACompetingBlocker(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "epic-a", "02", "second", "")
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "03", "third", servertest.TicketOpts{BlockedBy: []string{"01", "02"}})
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store)
	servertest.RegisterTurn(h)
	if _, err := h.Server.Scheduler().ClaimTicket("proj:epic-a/03", "claude"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store, "proj", "epic-a", "issues", "03-third.md")
	state := stateOf(t, path)
	req := wire.RepairRequest{Address: "proj:epic-a/03", State: state, Base: "99"}

	res, err := h.Server.TicketOps().ResumeAsWeb(req)
	if err != nil || !res.Refused || res.Reason != wire.ReasonBadBase {
		t.Fatalf("resume with a foreign base = %+v, %v; want refusal %s", res, err, wire.ReasonBadBase)
	}
	if tk, err := schema.ParseTicket(path); err != nil || tk.PausedClass() != schema.PauseClassAnswer || tk.Base != "" {
		t.Fatalf("ticket = %+v, %v; want untouched", tk, err)
	}

	req.Base = "02"
	if res, err := h.Server.TicketOps().ResumeAsWeb(req); err != nil || res.Refused {
		t.Fatalf("resume with a competing base = %+v, %v", res, err)
	}
	if tk, err := schema.ParseTicket(path); err != nil || tk.Status != schema.StatusOpen || tk.Base != "02" {
		t.Errorf("ticket = %+v, %v; want open with base 02", tk, err)
	}
	if got := answerEvents(t, path); len(got) != 1 || got[0].Choice != "unpark" || got[0].Base != "02" {
		t.Errorf("answers = %+v; want pause.answer{choice: resume, base: 02}", got)
	}
}

func TestDetail_AmbiguousBaseListsTheCompetingBlockers(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "epic-a", "02", "second", "")
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "03", "third", servertest.TicketOpts{BlockedBy: []string{"01", "02"}})
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store)
	servertest.RegisterTurn(h)
	if _, err := h.Server.Scheduler().ClaimTicket("proj:epic-a/03", "claude"); err != nil {
		t.Fatal(err)
	}
	d, err := h.Client.Reads.Detail(context.Background(), "proj:epic-a/03")
	if err != nil || len(d.Bases) != 2 || !slices.Contains(d.Bases, "01") || !slices.Contains(d.Bases, "02") {
		t.Errorf("bases = %v, %v; want 01 and 02", d.Bases, err)
	}
}

func TestResume_CLIWithoutATokenStillWorks(t *testing.T) {
	t.Parallel()
	e := startAnswerEnv(t, nil)
	pauseEnvZeroCommit(t, e)
	if err := e.Fake.Stop(mustFind(t, e.Fake)); err != nil {
		t.Fatal(err)
	}

	res, err := e.H.Client.Admin.Repair(context.Background(), "resume", wire.RepairRequest{Address: answerAddr})
	if err != nil || res.Refused {
		t.Fatalf("resume = %+v, %v; want reopened", res, err)
	}
	if tk, err := schema.ParseTicket(e.Ticket); err != nil || tk.Status != schema.StatusOpen {
		t.Errorf("ticket = %+v, %v; want open", tk, err)
	}
	if got := answerEvents(t, e.Ticket); len(got) != 0 {
		t.Errorf("the CLI path logged %+v", got)
	}
}

func TestWebResume_AFailedReopenLeavesNoAnswerAndTheNextResumeWorks(t *testing.T) {
	t.Parallel()
	e := startAnswerEnv(t, nil)
	state := pauseEnvZeroCommit(t, e)
	if err := e.Fake.Stop(mustFind(t, e.Fake)); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Dir(e.Ticket)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	restored := false
	restore := func() {
		if !restored {
			restored = true
			if err := os.Chmod(dir, 0o755); err != nil {
				t.Error(err)
			}
		}
	}
	defer restore()

	if res, err := e.H.Server.TicketOps().ResumeAsWeb(wire.RepairRequest{Address: answerAddr, State: state}); err == nil && !res.Refused {
		t.Fatalf("resume = %+v; want a failure", res)
	}
	restore()
	if got := answerEvents(t, e.Ticket); len(got) != 0 {
		t.Errorf("failed resume logged %+v", got)
	}

	out := resumeResult(t, webResume(t, e.H, wire.RepairRequest{State: state}))
	if out.Status != "open" {
		t.Errorf("retry = %+v; want open", out)
	}
	if got := answerEvents(t, e.Ticket); len(got) != 1 {
		t.Errorf("answers = %+v; want one", got)
	}
}

func TestWebResume_AnUnreadableLogIsAnErrorNotStale(t *testing.T) {
	t.Parallel()
	e := startAnswerEnv(t, nil)
	state := pauseEnvZeroCommit(t, e)

	logPath := ticketlog.LogPath(e.Ticket)
	if err := os.Chmod(logPath, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(logPath, 0o644)

	res, err := e.H.Server.TicketOps().ResumeAsWeb(wire.RepairRequest{Address: answerAddr, State: state})
	if err == nil {
		t.Fatalf("resume = %+v; want an error", res)
	}
	if res.Refused {
		t.Errorf("resume = %+v; a read error must not be a stale refusal", res)
	}
}
