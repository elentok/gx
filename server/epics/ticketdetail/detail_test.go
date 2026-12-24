package ticketdetail_test

import (
	"context"
	"encoding/json"
	neturl "net/url"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

func TestDetail_OpenSelfReportedQuestion(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	state := pauseWithQuestion(t, ticketPath, optionsBlock)
	d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != string(schema.StatusLegacyAnswer) || d.PauseReason != string(schema.PauseSelfReported) || d.Title == "" {
		t.Errorf("header = %+v", d)
	}
	if d.State != state {
		t.Errorf("state = %q, want %q", d.State, state)
	}
	if d.Latest == nil || d.Latest.Kind != ticketlog.QuestionOptions || len(d.Latest.Options) != 2 || d.Latest.Handoff != "h" || d.Latest.Outcome != wire.RoundOpen {
		t.Errorf("latest = %+v", d.Latest)
	}
	if want := []string{wire.ActionAnswer}; !slices.Equal(d.Actions, want) {
		t.Errorf("live agent actions = %v, want %v", d.Actions, want)
	}
	sess, ok, err := fake.Find("epic-a-iter-01")
	if err != nil || !ok {
		t.Fatalf("Find = %v, %v", ok, err)
	}
	if err := fake.Stop(sess); err != nil {
		t.Fatal(err)
	}
	d, err = h.Client.Reads.Detail(context.Background(), answerAddr)
	if want := []string{wire.ActionAnswer, wire.ActionResume}; err != nil || !slices.Equal(d.Actions, want) {
		t.Errorf("gone agent actions = %v, %v; want %v", d.Actions, err, want)
	}
	if got := d.ActionInfo[wire.ActionResume].Label; got != "Resume without answering" {
		t.Errorf("resume label beside answer = %q", got)
	}
	if got, want := d.ActionInfo[wire.ActionResume].Tooltip, schema.VerbResume.Tooltip(); got != want {
		t.Errorf("resume tooltip = %q, want the verb's %q", got, want)
	}
}

func TestDetail_AnswerCarriesHow(t *testing.T) {
	t.Parallel()
	for _, how := range []string{ticketlog.HowAnswer, ticketlog.HowResume} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			h, ticketPath, _ := startWaitingRestartFake(t, 0)
			waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
			pauseWithQuestion(t, ticketPath, optionsBlock)
			ev := ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, Question: 1, Source: "web", Choice: "b", How: how}
			if how == ticketlog.HowResume {
				ev.Choice = "resume"
			}
			if _, err := ticketlog.AppendLog(ticketPath, ev); err != nil {
				t.Fatal(err)
			}
			d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
			if err != nil || d.Latest == nil || d.Latest.Answer == nil {
				t.Fatalf("detail = %+v, %v", d, err)
			}
			if d.Latest.Answer.How != how {
				t.Errorf("how = %q, want %q", d.Latest.Answer.How, how)
			}
		})
	}
}

func TestDetail_OpenQuestionLoadsPermissionCard(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	pauseWithQuestion(t, ticketPath, optionsBlock)
	d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
	if err != nil || d.Permission != nil {
		t.Fatalf("without a prompt: permission = %+v, %v", d.Permission, err)
	}
	fake.SetPending("epic-a-iter-01", &agentrunner.Pending{
		ID: "req-1", Tool: "Bash", Input: json.RawMessage(`{"command":"ls"}`), Description: "List files",
	})
	d, err = h.Client.Reads.Detail(context.Background(), answerAddr)
	if err != nil || d.Permission == nil || d.Permission.RequestID != "req-1" {
		t.Fatalf("blocked at a prompt: permission = %+v, %v", d.Permission, err)
	}
	if want := []string{wire.ActionApprove, wire.ActionAnswer}; !slices.Equal(d.Actions, want) {
		t.Errorf("actions = %v, want %v", d.Actions, want)
	}
}

func TestDetail_ZeroCommitOffersRetryOnly(t *testing.T) {
	t.Parallel()
	h, ticketPath, _ := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	if err := schema.UpdateTicket(ticketPath, func(tk *schema.Ticket) {
		tk.Status, tk.PauseKind = schema.StatusLegacyAnswer, schema.PauseKindZeroCommit
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ticketlog.AppendLog(ticketPath, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "gx", Summary: "no commits"}); err != nil {
		t.Fatal(err)
	}
	d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
	if want := []string{wire.ActionRetry}; err != nil || !slices.Equal(d.Actions, want) {
		t.Errorf("actions = %v, %v; want %v", d.Actions, err, want)
	}
	if got, want := d.ActionInfo[wire.ActionRetry], (wire.ActionInfo{Label: schema.VerbRetry.Label(), Tooltip: schema.VerbRetry.Tooltip()}); got != want {
		t.Errorf("retry info = %+v, want %+v", got, want)
	}
}

func TestDetail_ActionsFollowTheTable(t *testing.T) {
	t.Parallel()
	h, ticketPath, _ := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	if _, err := ticketlog.AppendLog(ticketPath, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "gx", Summary: "paused"}); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		reason schema.PauseReason
		// tracked is what the run still being tracked leaves; want is the untracked list.
		tracked []string
		want    []string
	}{
		{schema.PauseIterationError, []string{}, []string{wire.ActionRetry, wire.ActionStartOver}},
		{schema.PauseMergeConflict, []string{wire.ActionMerge, wire.ActionAlreadyMerged}, []string{wire.ActionMerge, wire.ActionAlreadyMerged, wire.ActionStartOver}},
		{schema.PauseStrandedCommits, []string{wire.ActionReopenAndRetry}, []string{wire.ActionReopenAndRetry}},
		{schema.PauseAmbiguousBase, []string{wire.ActionChooseBase}, []string{wire.ActionChooseBase}},
		{schema.PauseBlockedPane, []string{wire.ActionRetry}, []string{wire.ActionRetry}},
		{schema.PauseBackgroundTaskGate, []string{wire.ActionRetry, wire.ActionStartOver}, []string{wire.ActionRetry, wire.ActionStartOver}},
		{schema.PauseManual, []string{wire.ActionResume, wire.ActionStartOver}, []string{wire.ActionResume, wire.ActionStartOver}},
	}
	check := func(label string, want func(int) []string, finishing func(int) bool) {
		for i, c := range cases {
			if err := schema.UpdateTicket(ticketPath, func(tk *schema.Ticket) {
				tk.Status, tk.PauseReason = schema.StatusPaused, c.reason
			}); err != nil {
				t.Fatal(err)
			}
			d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
			if err != nil || !slices.Equal(d.Actions, want(i)) {
				t.Errorf("%s %s: actions = %v, %v; want %v", label, c.reason, d.Actions, err, want(i))
			}
			if d.RunFinishing != finishing(i) {
				t.Errorf("%s %s: run_finishing = %v, want %v", label, c.reason, d.RunFinishing, finishing(i))
			}
			if c.reason == schema.PauseStrandedCommits && d.ActionInfo[wire.ActionReopenAndRetry].Label != "Reopen and retry" {
				t.Errorf("stranded-commits label = %q", d.ActionInfo[wire.ActionReopenAndRetry].Label)
			}
		}
	}
	check("tracked", func(i int) []string { return cases[i].tracked }, func(i int) bool {
		return len(cases[i].tracked) < len(cases[i].want)
	})
	h.Server.Registry().Delete(answerAddr)
	check("untracked", func(i int) []string { return cases[i].want }, func(int) bool { return false })
}

// A permission card and a commitless finish add Approve and Merge to any other
// ticket, so the judge carries both.
func TestDetail_PausedJudgeOffersRetryOnly(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	pauseWithQuestion(t, ticketPath, optionsBlock)
	fake.SetPending("epic-a-iter-01", &agentrunner.Pending{
		ID: "req-1", Tool: "Bash", Input: json.RawMessage(`{"command":"ls"}`), Description: "List files",
	})
	check := func(label string, allowed func([]string) bool) {
		for _, reason := range []schema.PauseReason{
			schema.PauseSelfReported, schema.PauseIterationError, schema.PauseMergeConflict,
			schema.PauseStrandedCommits, schema.PauseAmbiguousBase, schema.PauseBlockedPane,
			schema.PauseBackgroundTaskGate, schema.PauseManual, schema.PauseZeroCommit,
		} {
			if err := schema.UpdateTicket(ticketPath, func(tk *schema.Ticket) {
				tk.Type, tk.Status, tk.PauseReason = schema.TypeJudge, schema.StatusPaused, reason
				tk.PauseKind = ""
				tk.IterationStatus, tk.Commitless = schema.IterationStatusFinished, true
			}); err != nil {
				t.Fatal(err)
			}
			d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
			if err != nil || !allowed(d.Actions) {
				t.Errorf("%s %s: actions = %v, %v", label, reason, d.Actions, err)
			}
		}
	}
	retry := []string{wire.ActionRetry}
	// A tracked run may hold Retry back until it ends, but offers nothing else.
	check("tracked", func(got []string) bool { return len(got) == 0 || slices.Equal(got, retry) })
	h.Server.Registry().Delete(answerAddr)
	check("untracked", func(got []string) bool { return slices.Equal(got, retry) })
}

// A gate pause's live-task verbs follow a fresh read of the agent's task: Stop
// task needs a task gx can stop, which only a Claude run has.
func TestDetail_GatePauseVerbsFollowTheLiveTask(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	if _, err := ticketlog.AppendLog(ticketPath, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "gx", Summary: "task still running"}); err != nil {
		t.Fatal(err)
	}
	if err := schema.UpdateTicket(ticketPath, func(tk *schema.Ticket) {
		tk.Status, tk.PauseReason = schema.StatusPaused, schema.PauseBackgroundTaskGate
	}); err != nil {
		t.Fatal(err)
	}
	setAgent := func(agent string) {
		run, ok := h.Server.Registry().Tracked(answerAddr)
		if !ok {
			t.Fatal("run not tracked")
		}
		run.Agent = agent
		h.Server.Registry().Put(run)
	}
	cases := []struct {
		name  string
		agent string
		task  bool
		want  []string
	}{
		{"claude, live task", "claude", true, []string{wire.ActionKeepWaiting, wire.ActionStopTask, wire.ActionRetry, wire.ActionStartOver}},
		{"codex, live task", "codex", true, []string{wire.ActionKeepWaiting, wire.ActionRetry, wire.ActionStartOver}},
		{"claude, no live task", "claude", false, []string{wire.ActionRetry, wire.ActionStartOver}},
		{"codex, no live task", "codex", false, []string{wire.ActionRetry, wire.ActionStartOver}},
	}
	for _, c := range cases {
		setAgent(c.agent)
		fake.SetBackgroundTask("epic-a-iter-01", c.task)
		d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
		if err != nil || !slices.Equal(d.Actions, c.want) {
			t.Errorf("%s: actions = %v, %v; want %v", c.name, d.Actions, err, c.want)
		}
		if got := d.ActionInfo[wire.ActionKeepWaiting]; c.task && got.Label != "Keep waiting" {
			t.Errorf("%s: keep-waiting info = %+v", c.name, got)
		}
	}
}

func TestDetail_FinishedCommitlessOffersMergeOnly(t *testing.T) {
	t.Parallel()
	h, ticketPath, _ := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	cases := []struct {
		name       string
		status     schema.Status
		iter       schema.IterationStatus
		commitless bool
		want       []string
	}{
		{"finished commitless", schema.StatusClaimed, schema.IterationStatusFinished, true, []string{wire.ActionMerge}},
		{"finished with commits", schema.StatusClaimed, schema.IterationStatusFinished, false, []string{}},
		{"unfinished commitless", schema.StatusClaimed, schema.IterationStatusWorking, true, []string{}},
		{"done commitless", schema.StatusDone, schema.IterationStatusFinished, true, []string{}},
	}
	for _, c := range cases {
		if err := schema.UpdateTicket(ticketPath, func(tk *schema.Ticket) {
			tk.Status, tk.IterationStatus, tk.Commitless = c.status, c.iter, c.commitless
		}); err != nil {
			t.Fatal(err)
		}
		d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
		if err != nil || !slices.Equal(d.Actions, c.want) {
			t.Errorf("%s: actions = %v, %v; want %v", c.name, d.Actions, err, c.want)
		}
	}
}

func TestDetail_AnsweredAndClosedRounds(t *testing.T) {
	t.Parallel()
	h, ticketPath, _ := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	pauseWithQuestion(t, ticketPath, optionsBlock)
	if _, err := ticketlog.AppendLog(ticketPath, ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, Question: 1, Source: "web", Choice: "b"}); err != nil {
		t.Fatal(err)
	}
	if err := schema.UpdateTicket(ticketPath, func(tk *schema.Ticket) { tk.Status = schema.StatusOpen }); err != nil {
		t.Fatal(err)
	}
	d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
	if err != nil || !d.Answered || len(d.Actions) != 0 {
		t.Fatalf("answered = %+v, %v", d, err)
	}
	if d.Latest.Answer == nil || d.Latest.Answer.Choice != "b" || len(d.Chat) != 2 {
		t.Errorf("answer = %+v, chat = %+v", d.Latest.Answer, d.Chat)
	}

	// A second round: the first is now one line, and a closed round is read-only.
	if err := schema.UpdateTicket(ticketPath, func(tk *schema.Ticket) { tk.Status = schema.StatusLegacyAnswer }); err != nil {
		t.Fatal(err)
	}
	q, err := ticketlog.AppendLog(ticketPath, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "agent", Summary: "again", Handoff: "h"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ticketlog.AppendLog(ticketPath, ticketlog.LogEvent{Type: ticketlog.EventPauseClosed, Question: q.Seq, Reason: "resumed"}); err != nil {
		t.Fatal(err)
	}
	d, err = h.Client.Reads.Detail(context.Background(), answerAddr)
	if err != nil || len(d.Rounds) != 1 || d.Rounds[0].Outcome != wire.RoundAnswered || d.Rounds[0].Options != nil {
		t.Fatalf("earlier rounds = %+v, %v", d.Rounds, err)
	}
	if d.Latest.Outcome != wire.RoundClosed || d.Latest.ClosedReason != "resumed" || slices.Contains(d.Actions, wire.ActionAnswer) {
		t.Errorf("closed round = %+v, actions = %v", d.Latest, d.Actions)
	}
}

func TestDetail_StuckHasNoAnswerAction(t *testing.T) {
	t.Parallel()
	h, ticketPath, _ := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	pauseWithQuestion(t, ticketPath, optionsBlock)
	if err := schema.UpdateTicket(ticketPath, func(tk *schema.Ticket) { tk.Status = schema.StatusLegacyRepair }); err != nil {
		t.Fatal(err)
	}
	d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
	if err != nil || slices.Contains(d.Actions, wire.ActionAnswer) {
		t.Errorf("stuck actions = %v, %v", d.Actions, err)
	}
}

func TestDetail_BadBlockReadsAsText(t *testing.T) {
	t.Parallel()
	h, ticketPath, _ := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	pauseWithQuestion(t, ticketPath, "type: nonsense\n")
	d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
	if err != nil || d.Latest == nil || d.Latest.Kind != ticketlog.QuestionText || len(d.Latest.Options) != 0 {
		t.Errorf("latest = %+v, %v; want a text question", d.Latest, err)
	}
}

func TestDetail_OpenQuestionCarriesItsPictures(t *testing.T) {
	t.Parallel()
	h, ticketPath, _ := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	pauseWithQuestion(t, ticketPath, optionsBlock)
	if _, err := ticketlog.AppendLog(ticketPath, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "agent", Summary: "Remove it?", Handoff: "h", Pictures: &ticketlog.QuestionPictures{
		Mock:  ticketlog.QuestionPicture{File: "ask-1.png", Width: 10, Height: 20},
		Build: ticketlog.QuestionPicture{File: "ask-2.png", Width: 30, Height: 40},
	}}); err != nil {
		t.Fatal(err)
	}
	d, err := h.Client.Reads.Detail(context.Background(), answerAddr)
	if err != nil || d.Latest == nil {
		t.Fatalf("detail = %+v, %v", d, err)
	}
	var srcs []string
	for _, p := range d.Latest.Pictures {
		srcs = append(srcs, p.Src)
	}
	url := "/v1/mock-review/picture?address=" + neturl.QueryEscape(strings.Split(answerAddr, "/")[0]) + "&question="
	if want := []string{url + "ask-1.png", url + "ask-2.png"}; !slices.Equal(srcs, want) {
		t.Errorf("picture URLs = %v, want %v", srcs, want)
	}
}

func TestDetail_UnknownAddressIs404(t *testing.T) {
	t.Parallel()
	h, _, _ := startWaitingRestartFake(t, 0)
	if _, err := h.Client.Reads.Detail(context.Background(), "proj:epic-a/99"); err == nil {
		t.Error("unknown ticket returned no error")
	}
}
