package sched_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
)

func TestJudgePlay_FakeClaudeReadsEveryPartAndHearsTheSubmitRefusal(t *testing.T) {
	t.Parallel()
	judge := tickets.Address{Project: "proj", Epic: "epic-a", ID: "01"}
	followUp := tickets.Address{Project: "proj", Epic: "follow-ups", ID: "07"}
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicketWith(t, store, judge.Project, judge.Epic, judge.ID, "judge", servertest.TicketOpts{Type: "judge"})
	servertest.WriteTicketWith(t, store, followUp.Project, followUp.Epic, followUp.ID, "big", servertest.TicketOpts{})
	// Longer than one part, so reading the whole assignment takes a loop.
	appendFile(t, filepath.Join(store, followUp.Project, followUp.Epic, "issues", followUp.ID+"-big.md"),
		"\n## Problem\n\n"+strings.Repeat("a long line of the follow-up's body\n", wirejudges.PartLimit/20))
	if err := servertest.WriteProjectRepo(store, judge.Project, repo,
		`,"agents":{"claude":{"judge":{"model":"judge-model","effort":"high"}}}`); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(t.TempDir(), "judge.jsonl")
	worker, err := json.Marshal(agentfake.WorkerConfig{Judge: &judgeplay.Config{Scripts: map[string]judgeplay.Script{
		judge.String(): {
			Record:  record,
			Results: []json.RawMessage{json.RawMessage(`{"result":"close","evidence":"fake","closeReason":"obsolete"}`)},
		},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	appendFile(t, filepath.Join(repo, agentfake.WorkerConfigFile), string(worker))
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

	var events []judgeplay.Event
	servertest.WaitState(t, 20*time.Second, "the end of the judge play", func() (bool, string) {
		data, _ := os.ReadFile(record)
		var done bool
		events, done = playEvents(data)
		return done, string(data) + "\nserver log:\n" + h.LogTail(20)
	})

	if ready, err := records.IsReady(judge); err != nil || !ready {
		t.Errorf("IsReady = %v, %v; want true", ready, err)
	}
	if read, err := records.AllRead(judge); err != nil || !read {
		t.Errorf("AllRead = %v, %v; want true", read, err)
	}
	var parts []string
	var submits []judgeplay.Event
	for _, e := range events {
		switch e.Name {
		case wirejudges.ToolReadAssignment:
			if e.IsError {
				t.Errorf("read_assignment %s: %s", e.Args, e.Reply)
			}
			heading, _, _ := strings.Cut(e.Reply, "\n")
			parts = append(parts, heading)
		case wirejudges.ToolSubmitResult:
			submits = append(submits, e)
		}
	}
	if len(parts) < 2 {
		t.Errorf("read %d parts, want at least 2: %q", len(parts), parts)
	}
	for i, heading := range parts {
		if want := fmt.Sprintf("# Assignment, part %d of %d", i+1, len(parts)); heading != want {
			t.Errorf("read %d = %q, want %q", i, heading, want)
		}
	}
	if len(submits) != 1 || !submits[0].IsError || !strings.Contains(submits[0].Reply, "gx cannot save results yet") {
		t.Errorf("submits = %+v, want one refused as not saveable", submits)
	}
}

// playEvents decodes the first play of a judge record, and reports whether it
// has ended.
func playEvents(data []byte) ([]judgeplay.Event, bool) {
	var events []judgeplay.Event
	for line := range bytes.Lines(data) {
		var e judgeplay.Event
		if json.Unmarshal(line, &e) != nil {
			break
		}
		if e.Name == judgeplay.EventEnd {
			return events, true
		}
		events = append(events, e)
	}
	return events, false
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
