// Package urgenttest_test tests the urgent mark rules of server/judges from
// outside, over a real store and no server.
package urgenttest_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// oldJudge differs from started, the address the fake Submit starts.
var (
	oldJudge = oneOffJudge("80")
	started  = oneOffJudge("01")
)

func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	code := m.Run()
	servertest.RemoveFakeCodex()
	os.Exit(code)
}

func oneOffJudge(id string) tickets.Address {
	return tickets.Address{Project: "proj", Epic: tickets.OneOffsEpic, ID: id}
}

func followUp(id string) tickets.Address {
	return tickets.Address{Project: "proj", Epic: tickets.FollowUpsEpic, ID: id}
}

func followUpPath(store, id, slug string) string {
	return filepath.Join(store, "proj", tickets.FollowUpsEpic, "issues", id+"-"+slug+".md")
}

func write(t *testing.T, store, epic, id, slug string, opts servertest.TicketOpts) {
	t.Helper()
	servertest.WriteTicketWith(t, store, "proj", epic, id, slug, opts)
}

func update(t *testing.T, path string, mutate func(*schema.Ticket)) {
	t.Helper()
	if err := schema.UpdateTicket(path, mutate); err != nil {
		t.Fatal(err)
	}
}

func parse(t *testing.T, path string) schema.Ticket {
	t.Helper()
	tk, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// ticketFile is the file of the ticket at address.
func ticketFile(t *testing.T, store, address string) string {
	t.Helper()
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		t.Fatal(err)
	}
	paths, err := filepath.Glob(filepath.Join(store, addr.Project, addr.Epic, "issues", addr.ID+"-*.md"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("ticket of %s = %q, %v; want one", address, paths, err)
	}
	return paths[0]
}

// ask puts the follow-up at path in the asking state, as a Judge's question does.
func ask(t *testing.T, path, judge string) {
	t.Helper()
	result, err := json.Marshal(wirejudges.Result{
		Result:   wirejudges.ResultReadyQuestion,
		Question: &wirejudges.Question{Text: "which?", Options: []string{"a", "b"}, Recommended: "a"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventJudgeResult, By: judge, Result: result}); err != nil {
		t.Fatal(err)
	}
	update(t, path, func(tk *schema.Ticket) {
		tk.CurrentJudge, tk.JudgeState, tk.JudgeResult = judge, schema.JudgeStateAsking, schema.JudgeResultQuestion
	})
}

type storeProjects string

func (s storeProjects) Dir(project string) (string, error) {
	return filepath.Join(string(s), project), nil
}

func (s storeProjects) ProjectFile(string) (config.ProjectFile, error) {
	return config.ProjectFile{}, nil
}

func (s storeProjects) Epics(project string) ([]tickets.Epic, error) {
	dir, _ := s.Dir(project)
	return tickets.LoadResolved(project, dir)
}

// deps reads the store, and starts a judge at started by writing only its record.
func deps(t *testing.T, store string) judges.Deps {
	t.Helper()
	projects := storeProjects(store)
	return judges.Deps{
		StateDir: t.TempDir(),
		Log:      slog.New(slog.DiscardHandler),
		Projects: projects,
		Loaded: func() map[string][]tickets.Epic {
			dir, _ := projects.Dir("proj")
			epics, err := projects.Epics("proj")
			if err != nil {
				t.Error(err)
			}
			return map[string][]tickets.Epic{dir: epics}
		},
		Harness: func(string) string { return "claude" },
		Submit: func(_, _, _ string, _ bool, before func(tickets.Address) error) (wire.OneOffResult, error) {
			return wire.OneOffResult{}, before(started)
		},
		Cancel:       func(wire.QueueRequest) (wire.QueueResult, error) { return wire.QueueResult{}, nil },
		Dirs:         config.DirsFrom([]string{"HOME=" + t.TempDir()}),
		RefuseActive: func(tickets.Address) error { return nil },
		Rescan:       func() {},
	}
}

// post calls the web handler of the route at path, as the page does.
func post(t *testing.T, j *judges.Judges, path, body string) wire.QueueResult {
	t.Helper()
	for _, r := range judges.Routes(func() *judges.Judges { return j }) {
		if r.Pattern != "POST "+path {
			continue
		}
		rec := httptest.NewRecorder()
		r.WebHandler(rec, httptest.NewRequest("POST", path, strings.NewReader(body)))
		var res wire.QueueResult
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("POST %s %s = %d %q, %v", path, body, rec.Code, rec.Body, err)
		}
		return res
	}
	t.Fatalf("no route %s", path)
	return wire.QueueResult{}
}
