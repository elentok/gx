package judges_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// seedBacklogs gives the project a Backlog per name, each with no ticket.
func seedBacklogs(t *testing.T, names ...string) func(store string) {
	return func(store string) {
		for _, name := range names {
			if err := os.MkdirAll(filepath.Join(store, "proj", name, "issues"), 0o755); err != nil {
				t.Fatal(err)
			}
			backlog(t, store, name)
		}
	}
}

// epicNames are the names of the project's epic dirs.
func epicNames(t *testing.T, store string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(store, "proj"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}

func TestSubmit_ABacklogResultMovesTheFollowUp(t *testing.T) {
	for name, c := range map[string]struct {
		kind   wirejudges.BacklogType
		status schema.Status
	}{
		"grilling":         {wirejudges.BacklogGrilling, schema.StatusOpen},
		"research a draft": {wirejudges.BacklogResearch, schema.StatusDraft},
	} {
		t.Run(name, func(t *testing.T) {
			r, judgeTicket := judging(t, seedBacklogs(t, "later"))
			store := r.h.TicketStore
			appendFile(t, judgedPath(store), "\n## Problem\n\nit breaks\n")
			err := schema.UpdateTicket(judgedPath(store), func(tk *schema.Ticket) {
				tk.Status, tk.JudgeCommit = c.status, "abc1234"
			})
			if err != nil {
				t.Fatal(err)
			}
			epics := epicNames(t, store)
			res := backlogResult("later", func(res *wirejudges.Result) {
				res.BacklogType = c.kind
				res.OpenQuestions = []string{"which store?", "keep it?\n## Evidence\nor not"}
			})

			if got := r.submit(t, judge, judged, res); got.Refused {
				t.Fatalf("refused: %s", got.Message)
			}

			if _, err := os.Stat(judgedPath(store)); !os.IsNotExist(err) {
				t.Errorf("stat of the follow-up: %v, want it gone", err)
			}
			path := ticketPath(store, "later", "01", "judged")
			text := read(t, path)
			tk, err := schema.ParseTicket(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(tk.Type) != string(c.kind) || tk.Status != schema.StatusOpen {
				t.Errorf("type %q, status %q; want an open %s ticket", tk.Type, tk.Status, c.kind)
			}
			if tk.JudgeCommit != "abc1234" || !slices.Equal(tk.OriginalAddress, schema.OriginalAddresses{judged.String()}) {
				t.Errorf("commit %q, original %q; want both kept", tk.JudgeCommit, tk.OriginalAddress)
			}
			if tk.JudgeResult != schema.JudgeResultBacklog {
				t.Errorf("judge result = %q, want backlog", tk.JudgeResult)
			}
			body := schema.ParseBody(text)
			want := "- which store?\n- keep it? ## Evidence or not"
			if got := strings.TrimSpace(schema.Section(body, "Question")); got != want {
				t.Errorf("Question = %q, want %q", got, want)
			}
			if got := strings.TrimSpace(schema.Section(body, "Problem")); got != "it breaks" {
				t.Errorf("Problem = %q, want the filed section", got)
			}
			if err := tickets.ValidateTickets(filepath.Join(store, "proj"), []string{path}); err != nil {
				t.Errorf("validate: %v", err)
			}
			if got := epicNames(t, store); !slices.Equal(got, epics) {
				t.Errorf("epics = %q, want %q", got, epics)
			}
			if status := judgeTicket().IterationStatus; status != schema.IterationStatusFinished {
				t.Errorf("judge iteration status = %q, want finished", status)
			}
			scanned := &fakeSubmit{}
			scanned.judges(t, store).FollowUps.Scan()
			if scanned.calls != 0 {
				t.Errorf("judges started after the move = %d, want none", scanned.calls)
			}
		})
	}
}

func TestSubmit_TwoBacklogResultsAtOnceShareOneDefaultBacklog(t *testing.T) {
	second := tickets.Address{Project: "proj", Epic: "follow-ups", ID: "08"}
	other := tickets.Address{Project: "proj", Epic: "one-offs", ID: "02"}
	r, _ := judging(t, func(store string) {
		// The Backlog read lists only a project gx knows.
		if err := servertest.WriteProjectRepo(store, "proj", t.TempDir(), ""); err != nil {
			t.Fatal(err)
		}
		write(t, store, second.Epic, second.ID, "second", servertest.TicketOpts{})
	})
	store := r.h.TicketStore
	if err := r.judges.Create(other, second, ""); err != nil {
		t.Fatal(err)
	}
	err := schema.UpdateTicket(ticketPath(store, second.Epic, second.ID, "second"), func(tk *schema.Ticket) {
		tk.CurrentJudge, tk.JudgeState = other.String(), schema.JudgeStateJudging
	})
	if err != nil {
		t.Fatal(err)
	}
	write(t, store, other.Epic, other.ID, "other-judge", servertest.TicketOpts{Type: "judge"})
	r.all(t, other)

	submits := []wirejudges.SubmitRequest{
		{Judge: judge.String(), FollowUp: judged.String(), Result: backlogResult("")},
		{Judge: other.String(), FollowUp: second.String(), Result: backlogResult("")},
	}
	var wg sync.WaitGroup
	for _, req := range submits {
		wg.Go(func() {
			got, err := r.h.Client.Judges.Submit(context.Background(), req)
			if err != nil || got.Refused {
				t.Errorf("submit of %s = %+v, err = %v", req.Judge, got, err)
			}
		})
	}
	wg.Wait()

	moved, err := filepath.Glob(filepath.Join(store, "proj", "backlog*", "issues", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(moved) != 2 || filepath.Dir(moved[0]) != filepath.Dir(moved[1]) {
		t.Fatalf("moved = %q, want both in one Backlog", moved)
	}
	want := []wire.BacklogEpic{{Address: "proj:backlog", Name: "backlog", Open: 2}}
	servertest.WaitState(t, 10*time.Second, "the default Backlog with both tickets", func() (bool, string) {
		list, err := r.h.Client.Reads.Backlog(context.Background())
		if err != nil {
			return false, err.Error()
		}
		return len(list.Projects) == 1 && slices.Equal(list.Projects[0].Epics, want), fmt.Sprintf("%+v", list.Projects)
	})
}

func TestSubmit_ARefusedBacklogMoveSavesNothing(t *testing.T) {
	t.Run("the Backlog vanished", func(t *testing.T) {
		r, judgeTicket := judging(t, seedBacklogs(t, "later", "someday"))
		if err := os.RemoveAll(filepath.Join(r.h.TicketStore, "proj", "later")); err != nil {
			t.Fatal(err)
		}

		refusedUnchanged(t, r, judgeTicket, backlogResult("later"), "the Backlogs now are: someday")
	})
	t.Run("a done follow-up", func(t *testing.T) {
		r, judgeTicket := judging(t, seedBacklogs(t, "later"))
		if err := schema.UpdateTicket(judgedPath(r.h.TicketStore), func(tk *schema.Ticket) { tk.Status = schema.StatusDone }); err != nil {
			t.Fatal(err)
		}

		refusedUnchanged(t, r, judgeTicket, backlogResult("later"), "only draft or open")
	})
	t.Run("queued or live", func(t *testing.T) {
		r, _ := judging(t, nil)
		store := r.h.TicketStore
		before := read(t, judgedPath(store))
		epics := epicNames(t, store)
		refusing := judges.New(judges.Deps{
			StateDir: r.h.StateDir, Projects: storeProjects(store), Rescan: func() {},
			Dirs:         config.DirsFrom([]string{"HOME=" + t.TempDir()}),
			RefuseActive: func(tickets.Address) error { return &tickets.AddressError{Msg: "it is queued"} },
		})

		got, err := refusing.Submit(wirejudges.SubmitRequest{Judge: judge.String(), FollowUp: judged.String(), Result: backlogResult("")})

		if err != nil || got.Reason != wirejudges.ReasonBadResult || !strings.Contains(got.Message, "it is queued") {
			t.Errorf("got %+v, err = %v, want a refusal saying it is queued", got, err)
		}
		if after := read(t, judgedPath(store)); after != before {
			t.Errorf("follow-up = %s, want it unchanged", after)
		}
		if got := epicNames(t, store); !slices.Equal(got, epics) {
			t.Errorf("epics = %q, want no new Backlog beside %q", got, epics)
		}
	})
}

func TestFinishSaved_ReportsAJudgeThatMovedItsFollowUp(t *testing.T) {
	r, judgeTicket := judging(t, seedBacklogs(t, "later"))
	if got := r.submit(t, judge, judged, backlogResult("later")); got.Refused {
		t.Fatalf("refused: %s", got.Message)
	}
	// As if the server stopped before the report, and the address went to a new follow-up.
	write(t, r.h.TicketStore, judged.Epic, judged.ID, "judged", servertest.TicketOpts{})
	path := filepath.Join(r.h.TicketStore, judge.Project, judge.Epic, "issues", "01-judge.md")
	if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.IterationStatus = "" }); err != nil {
		t.Fatal(err)
	}

	records := judges.New(judges.Deps{StateDir: r.h.StateDir, Projects: storeProjects(r.h.TicketStore)})
	if err := records.FinishSaved(judge); err != nil {
		t.Fatal(err)
	}

	if status := judgeTicket().IterationStatus; status != schema.IterationStatusFinished {
		t.Errorf("judge iteration status = %q, want finished", status)
	}
	if got := r.submit(t, judge, judged, backlogResult("later")); got.Reason != wirejudges.ReasonAlreadySubmitted {
		t.Errorf("second submit = %+v, want already submitted", got)
	}
}
