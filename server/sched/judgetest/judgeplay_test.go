package judgetest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

const (
	closeResult = `{"result":"close","evidence":"fake","closeReason":"obsolete"}`
	fixedResult = `{"result":"close","evidence":"fixed","closeReason":"fixed"}`
	badResult   = `{"result":"close","evidence":"fake","closeReason":"bored"}`
)

// isCurrent seeds the follow-up with playJudge's judge as its current one.
func isCurrent(tk *schema.Ticket) { tk.CurrentJudge = "proj:epic-a/01" }

type scriptedJudge struct {
	h       *servertest.Harness
	store   string
	records *judges.Judges
	judge   tickets.Address
	record  string
	repo    string
}

// playJudge queues a judge ticket that the TUI fake plays by script. worker adds
// the settings of the fake that are not the Judge's own. seed edits the
// follow-up before the launch.
func playJudge(t *testing.T, script judgeplay.Script, worker agentfake.WorkerConfig, seed ...func(*schema.Ticket)) scriptedJudge {
	t.Helper()
	judge := tickets.Address{Project: "proj", Epic: "epic-a", ID: "01"}
	followUp := tickets.Address{Project: "proj", Epic: "follow-ups", ID: "07"}
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicketWith(t, store, judge.Project, judge.Epic, judge.ID, "judge", servertest.TicketOpts{Type: "judge"})
	servertest.WriteTicketWith(t, store, followUp.Project, followUp.Epic, followUp.ID, "big", servertest.TicketOpts{})
	// Longer than one part, so reading the whole assignment takes a loop.
	followUpFile := followUpPath(store)
	appendFile(t, followUpFile, "\n## Problem\n\n"+strings.Repeat("a long line of the follow-up's body\n", wirejudges.PartLimit/20))
	for _, edit := range seed {
		if err := schema.UpdateTicket(followUpFile, edit); err != nil {
			t.Fatal(err)
		}
	}
	if err := servertest.WriteProjectRepo(store, judge.Project, repo,
		`,"agents":{"claude":{"judge":{"model":"judge-model","effort":"high"}}}`); err != nil {
		t.Fatal(err)
	}
	script.Record = filepath.Join(t.TempDir(), "judge.jsonl")
	worker.Judge = &judgeplay.Config{Scripts: map[string]judgeplay.Script{judge.String(): script}}
	data, err := json.Marshal(worker)
	if err != nil {
		t.Fatal(err)
	}
	appendFile(t, filepath.Join(repo, agentfake.WorkerConfigFile), string(data))
	testutil.CommitAll(t, repo, "script the fake judge")

	h := servertest.StartWithStore(t, store, func(c *server.Config) {
		c.ClaudeVersion = func([]string) string { return "2.1.328 (Claude Code)" }
	})
	// The record is written first: queuing the ticket launches it.
	records := judges.New(judges.Deps{StateDir: h.StateDir})
	if err := records.Create(judge, followUp, ""); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if res, err := h.Client.Queue.Add(ctx, judge.String(), "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	return scriptedJudge{h: h, store: store, records: records, judge: judge, record: script.Record, repo: repo}
}

// followUpPath is the file of the follow-up that playJudge's judge judges, in
// the archive once a result has closed it.
func followUpPath(store string) string {
	// The only error is a bad pattern.
	if archived, _ := filepath.Glob(filepath.Join(store, "proj", "follow-ups-archived", "issues", "*-big.md")); len(archived) == 1 {
		return archived[0]
	}
	return filepath.Join(store, "proj", "follow-ups", "issues", "07-big.md")
}

func TestJudgePlay_FollowUpHoldsTheCommitTheJudgeReads(t *testing.T) {
	t.Parallel()
	s := playJudge(t, judgeplay.Script{
		Before: []judgeplay.Call{{Tool: wirejudges.ToolGitHistory, Args: json.RawMessage(`{"limit":1}`)}},
	}, agentfake.WorkerConfig{}, isCurrent)
	events := s.waitEvent(t, judgeplay.EventEnd)

	followUp, err := schema.ParseTicket(followUpPath(s.store))
	if err != nil {
		t.Fatal(err)
	}
	if want := judgeGit(t, s.repo, "rev-parse", "main"); followUp.JudgeCommit != want {
		t.Errorf("judge_commit = %q, want the checkout's commit %q", followUp.JudgeCommit, want)
	}
	i := slices.IndexFunc(events, func(e judgeplay.Event) bool { return e.Name == wirejudges.ToolGitHistory })
	if i < 0 || events[i].IsError || !strings.Contains(events[i].Reply, "script the fake judge") {
		t.Errorf("git history = %+v, want the commits behind the saved one", events)
	}
}

// waitEvent waits until the first play has recorded name, then returns the
// events so far.
func (s scriptedJudge) waitEvent(t *testing.T, name string) []judgeplay.Event {
	t.Helper()
	var events []judgeplay.Event
	servertest.WaitState(t, 20*time.Second, "the "+name+" event of the judge play", func() (bool, string) {
		data, _ := os.ReadFile(s.record)
		events = playEvents(data)
		return slices.ContainsFunc(events, func(e judgeplay.Event) bool { return e.Name == name }),
			string(data) + "\nserver log:\n" + s.h.LogTail(20)
	})
	return events
}

func (s scriptedJudge) waitTicket(t *testing.T, text string) {
	t.Helper()
	servertest.WaitState(t, 20*time.Second, "the reason in the judge ticket", func() (bool, string) {
		body := readJudgeTicket(t, s.store)
		return strings.Contains(body, text), body + "\nserver log:\n" + s.h.LogTail(20)
	})
}

func (s scriptedJudge) wantReady(t *testing.T, want bool) {
	t.Helper()
	if ready, err := s.records.Records.IsReady(s.judge); err != nil || ready != want {
		t.Errorf("IsReady = %v, %v; want %v", ready, err, want)
	}
}

func TestJudgePlay_FakeClaudeReadsEveryPartAndHearsTheSubmitRefusal(t *testing.T) {
	t.Parallel()
	s := playJudge(t, judgeplay.Script{Results: []json.RawMessage{json.RawMessage(closeResult)}}, agentfake.WorkerConfig{})
	events := s.waitEvent(t, judgeplay.EventEnd)

	s.wantReady(t, true)
	if read, err := s.records.Records.AllRead(s.judge); err != nil || !read {
		t.Errorf("AllRead = %v, %v; want true", read, err)
	}
	var parts []string
	for _, e := range events {
		if e.Name != wirejudges.ToolReadAssignment {
			continue
		}
		if e.IsError {
			t.Errorf("read_assignment %s: %s", e.Args, e.Reply)
		}
		heading, _, _ := strings.Cut(e.Reply, "\n")
		parts = append(parts, heading)
	}
	if len(parts) < 2 {
		t.Errorf("read %d parts, want at least 2: %q", len(parts), parts)
	}
	for i, heading := range parts {
		if want := fmt.Sprintf("# Assignment, part %d of %d", i+1, len(parts)); heading != want {
			t.Errorf("read %d = %q, want %q", i, heading, want)
		}
	}
	wantSubmits(t, events, submit{closeResult, "not the current judge"})
}

// Large: the tool server could accept a bad result or refuse the good one after it, which needs a real judge agent process calling the real tool server.
func TestJudgePlay_LooksFirstHoldsThenSubmitsEachResultInTurn(t *testing.T) {
	t.Parallel()
	hold := filepath.Join(t.TempDir(), "hold")
	appendFile(t, hold, "")
	s := playJudge(t, judgeplay.Script{
		Before: []judgeplay.Call{
			{Tool: wirejudges.ToolOpenTicket, Args: json.RawMessage(`{"address":"proj:epic-a/99"}`)},
			{Tool: wirejudges.ToolGitHistory, Args: json.RawMessage(`{"commit":"HEAD"}`)},
		},
		Hold:    true,
		Results: []json.RawMessage{json.RawMessage(badResult), json.RawMessage(fixedResult)},
	}, agentfake.WorkerConfig{Hold: hold, HoldTimeout: "30s"}, isCurrent)

	s.waitEvent(t, judgeplay.EventHold)
	submitted := func() bool {
		data, _ := os.ReadFile(s.record)
		return slices.ContainsFunc(playEvents(data), func(e judgeplay.Event) bool {
			return e.Name == wirejudges.ToolSubmitResult
		})
	}
	// A play that does not wait submits at once.
	if servertest.Poll(500*time.Millisecond, submitted) {
		t.Fatal("submitted while the hold file exists")
	}
	if err := os.Remove(hold); err != nil {
		t.Fatal(err)
	}
	events := s.waitEvent(t, judgeplay.EventEnd)

	refusedLooks := map[string]string{
		wirejudges.ToolOpenTicket: `does not list "proj:epic-a/99"`,
		wirejudges.ToolGitHistory: "must be a hex hash",
	}
	var names []string
	for _, e := range events {
		// The number of parts is the assignment's business.
		if len(names) == 0 || names[len(names)-1] != e.Name || e.Name != wirejudges.ToolReadAssignment {
			names = append(names, e.Name)
		}
		// The server refuses both looks here, which shows that the arguments arrived
		// and that a refusal does not stop the script.
		if want, ok := refusedLooks[e.Name]; ok && (!e.IsError || !strings.Contains(e.Reply, want)) {
			t.Errorf("%s %s = %q, want a refusal saying %q", e.Name, e.Args, e.Reply, want)
		}
	}
	want := []string{
		"initialize", "tools/list", "gx_ready",
		wirejudges.ToolOpenTicket, wirejudges.ToolGitHistory, wirejudges.ToolReadAssignment,
		judgeplay.EventHold, wirejudges.ToolSubmitResult, wirejudges.ToolSubmitResult, judgeplay.EventEnd,
	}
	if !slices.Equal(names, want) {
		t.Errorf("events = %q, want %q", names, want)
	}
	wantSubmits(t, events, submit{badResult, "unknown close reason"}, submit{fixedResult, ""})

	followUp, err := schema.ParseTicket(followUpPath(s.store))
	if err != nil {
		t.Fatal(err)
	}
	if followUp.JudgeState != schema.JudgeStateResult || followUp.JudgeResult != schema.JudgeResultClosedFixed {
		t.Errorf("follow-up: state %q, result %q; want the accepted result", followUp.JudgeState, followUp.JudgeResult)
	}
	s.h.WaitDoneAndStopped(t, servertest.Target{Project: "proj", Epic: "epic-a"}, filepath.Join(s.store, "proj", "epic-a", "issues", "01-judge.md"))
}

func TestJudgePlay_NoResultEndsTheTurnWithNoSubmit(t *testing.T) {
	t.Parallel()
	s := playJudge(t, judgeplay.Script{}, agentfake.WorkerConfig{})
	events := s.waitEvent(t, judgeplay.EventEnd)

	s.wantReady(t, true)
	wantSubmits(t, events)
	if last := events[len(events)-2].Name; last != wirejudges.ToolReadAssignment {
		t.Errorf("last call = %q, want %q", last, wirejudges.ToolReadAssignment)
	}
}

// Large: a judge that never reports ready could be treated as working, which needs a real judge agent process that stalls or exits.
func TestJudgePlay_NeverReadyFailsTheLaunch(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		behaviour string
		reason    string
	}{
		"never ready": {judgeplay.BehaviourNeverReady, turnEndedUnready},
		"exit":        {judgeplay.BehaviourExit, exitedUnready},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := playJudge(t, judgeplay.Script{
				Behaviour: tc.behaviour,
				Results:   []json.RawMessage{json.RawMessage(closeResult)},
			}, agentfake.WorkerConfig{})
			events := s.waitEvent(t, judgeplay.EventEnd)
			s.wantReady(t, false)
			s.waitTicket(t, tc.reason)

			for _, e := range events {
				if e.Name == "gx_ready" || e.Name == wirejudges.ToolReadAssignment || e.Name == wirejudges.ToolSubmitResult {
					t.Errorf("recorded %s, want no call after the tools are listed", e.Name)
				}
			}
		})
	}
}

// submit is one expected submit_result call. refusal is part of its refusal,
// empty when gx accepts the result.
type submit struct{ result, refusal string }

// wantSubmits checks that exactly submits were made, in order, with their answers.
func wantSubmits(t *testing.T, events []judgeplay.Event, submits ...submit) {
	t.Helper()
	events = slices.DeleteFunc(slices.Clone(events), func(e judgeplay.Event) bool { return e.Name != wirejudges.ToolSubmitResult })
	if len(events) != len(submits) {
		t.Fatalf("submits = %+v, want %+v", events, submits)
	}
	for i, want := range submits {
		e := events[i]
		refused := want.refusal != ""
		if string(e.Args) != want.result || e.IsError != refused || !strings.Contains(e.Reply, want.refusal) {
			t.Errorf("submit %s = error %v, %q; want %+v", e.Args, e.IsError, e.Reply, want)
		}
	}
}

// playEvents decodes the first play of a judge record, up to its end.
func playEvents(data []byte) []judgeplay.Event {
	var events []judgeplay.Event
	for line := range bytes.Lines(data) {
		var e judgeplay.Event
		if json.Unmarshal(line, &e) != nil {
			break
		}
		events = append(events, e)
		if e.Name == judgeplay.EventEnd {
			break
		}
	}
	return events
}

// appendFile appends text to the file at path, creating it if needed.
func appendFile(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
