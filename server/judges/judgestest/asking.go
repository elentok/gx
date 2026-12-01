// Package judgestest writes the follow-ups that tests of the asking state need.
// It imports no server package, so the server's own tests can use it.
package judgestest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

func followUpPath(store, project, id string) string {
	return filepath.Join(store, project, tickets.FollowUpsEpic, "issues", id+"-f"+id+".md")
}

// WriteFollowUp writes an open follow-up id of project that no judge has asked.
func WriteFollowUp(t *testing.T, store, project, id string) {
	t.Helper()
	path := followUpPath(store, project, id)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(store, project, "project.json"):                     `{"name":"` + project + `"}`,
		filepath.Join(store, project, tickets.FollowUpsEpic, "ticket.md"): "---\nstatus: open\n---\n",
		path: "---\nid: \"" + id + "\"\nstatus: open\ntype: implement\n---\n\n# f" + id + "\n",
	}
	for p, body := range files {
		if _, err := os.Stat(p); err == nil {
			continue
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// WriteAskingFollowUp writes follow-up id of project asking question through the
// current judge judge (an address), as a Judge's ready_question result leaves it.
func WriteAskingFollowUp(t *testing.T, store, project, id, judge, question string) {
	t.Helper()
	WriteFollowUp(t, store, project, id)
	path := followUpPath(store, project, id)
	raw, err := json.Marshal(wirejudges.Result{
		Result:   wirejudges.ResultReadyQuestion,
		Question: &wirejudges.Question{Text: question, Options: []string{"a", "b"}, Recommended: "a"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventJudgeResult, By: judge, Result: raw}); err != nil {
		t.Fatal(err)
	}
	if err := schema.UpdateTicket(path, func(tk *schema.Ticket) {
		tk.CurrentJudge, tk.JudgeState, tk.JudgeResult = judge, schema.JudgeStateAsking, schema.JudgeResultQuestion
	}); err != nil {
		t.Fatal(err)
	}
}

// AnswerFollowUp ends the question of follow-up id as an answer does: a new
// current judge, no state, no result.
func AnswerFollowUp(t *testing.T, store, project, id, newJudge string) {
	t.Helper()
	if err := schema.UpdateTicket(followUpPath(store, project, id), func(tk *schema.Ticket) {
		tk.CurrentJudge, tk.JudgeState, tk.JudgeResult = newJudge, "", ""
	}); err != nil {
		t.Fatal(err)
	}
}
