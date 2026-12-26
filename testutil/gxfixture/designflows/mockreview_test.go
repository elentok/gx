package designflows

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

const (
	buttonsTitle  = "The model picker lost its Cancel and Switch buttons"
	cardTitle     = `The "is out" card has an extra line about Settings`
	switcherTitle = "The session model switcher has a different layout"
	widerTitle    = "Message box is wider on desktop (760px to 968px)"
)

// Large: the scenario could seed review data a started server's store does not hold, which a smaller test without the seed run cannot see.
func TestMockReviewScenario_SeedsEveryReviewState(t *testing.T) {
	t.Parallel()
	r := start(t, "mock-review")
	projectDir := filepath.Join(r.Root(), "data", "gx", "tickets", project)
	defer r.Stop(t)

	// pausedTicket is the epic's ticket of the type, which must be paused.
	pausedTicket := func(t *testing.T, epic string, typ schema.TicketType, reason schema.PauseReason) tickets.Ticket {
		t.Helper()
		e := tickets.LoadEpicAt(filepath.Join(projectDir, epic))
		i := slices.IndexFunc(e.Tickets, func(tk tickets.Ticket) bool { return tk.Type == string(typ) })
		if i < 0 {
			t.Fatalf("%s has no %s ticket", epic, typ)
		}
		if got := e.Tickets[i].PauseReason; got != reason {
			t.Errorf("%s pause reason = %q, want %q", epic, got, reason)
		}
		return e.Tickets[i]
	}
	// load is the epic's review data, with every named picture checked.
	load := func(t *testing.T, epic string) mockreview.Data {
		t.Helper()
		pausedTicket(t, epic, schema.TypeMockReview, schema.PauseMockReview)
		dir := filepath.Join(projectDir, epic)
		data, err := mockreview.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		var pictures []string
		for _, round := range data.Rounds {
			for _, g := range round.Groups {
				for _, s := range g.Screens {
					for _, d := range s.Differences {
						pictures = append(pictures, d.MockPicture, d.BuiltPicture)
					}
				}
			}
		}
		for _, repair := range data.Repairs {
			pictures = append(pictures, repair.BeforePicture, repair.AfterPicture)
		}
		for _, name := range pictures {
			if info, err := os.Stat(filepath.Join(mockreview.PicturesDir(dir), name)); err != nil || info.IsDir() {
				t.Errorf("%s: picture %q is not a file: %v", epic, name, err)
			}
		}
		return data
	}
	// groups are those of the epic's latest round, as "title: recommendation".
	groups := func(t *testing.T, data mockreview.Data) []string {
		t.Helper()
		if len(data.Rounds) == 0 {
			return nil
		}
		var out []string
		for _, g := range data.Rounds[len(data.Rounds)-1].Groups {
			out = append(out, g.Title+": "+g.Recommendation)
		}
		return out
	}
	three := []string{buttonsTitle + ": fix", cardTitle + ": keep", switcherTitle + ": fix"}
	repairs := func(data mockreview.Data) []string {
		var out []string
		for _, repair := range data.Repairs {
			out = append(out, repair.Title)
		}
		return out
	}
	wantGroups := func(t *testing.T, data mockreview.Data, want []string) {
		t.Helper()
		if got := groups(t, data); !slices.Equal(got, want) {
			t.Errorf("groups = %q, want %q", got, want)
		}
	}
	screens := func(data mockreview.Data) (widths []string, differences int) {
		for _, round := range data.Rounds {
			for _, g := range round.Groups {
				for _, s := range g.Screens {
					widths = append(widths, s.Screen.Width)
					differences += len(s.Differences)
				}
			}
		}
		return widths, differences
	}

	t.Run("bundle-epic", func(t *testing.T) {
		data := load(t, "bundle-epic")
		wantGroups(t, data, three)
		if _, n := screens(data); n == 0 {
			t.Error("the groups hold no difference, so no picture")
		}
		if got := repairs(data); !slices.Equal(got, []string{widerTitle}) {
			t.Errorf("repairs = %q", got)
		}
	})
	t.Run("mock-screen-group", func(t *testing.T) {
		data := load(t, "mock-screen-group")
		wantGroups(t, data, []string{`Changes on the "is out" card that share no cause: `})
		if widths, _ := screens(data); !slices.Equal(widths, []string{"390"}) {
			t.Errorf("screen widths = %v, want the phone only", widths)
		}
	})
	t.Run("mock-failed", func(t *testing.T) {
		data := load(t, "mock-failed")
		wantGroups(t, data, []string{"The model switcher screen did not open: "})
		if widths, n := screens(data); !slices.Equal(widths, []string{"1280"}) || n != 0 {
			t.Errorf("screen widths = %v with %d differences, want one desktop screen with none", widths, n)
		}
	})
	t.Run("mock-second", func(t *testing.T) {
		data := load(t, "mock-second")
		wantGroups(t, data, []string{switcherTitle + ": fix"})
		if len(data.Rounds) != 2 || data.Rounds[1].Number != 2 {
			t.Errorf("rounds = %+v, want the group in round 2", data.Rounds)
		}
	})
	t.Run("mock-updates", func(t *testing.T) {
		data := load(t, "mock-updates")
		wantGroups(t, data, nil)
		if got := repairs(data); !slices.Equal(got, []string{widerTitle}) {
			t.Errorf("repairs = %q", got)
		}
	})
	t.Run("mock-unshown", func(t *testing.T) {
		data := load(t, "mock-unshown")
		wantGroups(t, data, []string{"The mock cannot show the model picker's footer: keep"})
		dir := filepath.Join(projectDir, "mock-unshown")
		for _, m := range data.Measurements {
			mock, build := mockresults.PictureUnit{
				TicketPath: filepath.Join(dir, "issues", "02.md"),
				File:       m.Screen.File, State: m.Screen.State, Width: m.Screen.Width,
			}.Names()
			for _, name := range []string{mock, build} {
				if _, err := os.Stat(filepath.Join(mockreview.PicturesDir(dir), name)); err != nil {
					t.Errorf("unshown screen: %v", err)
				}
			}
		}
		if widths, n := screens(data); len(data.Measurements) != len(widths) || n != 0 {
			t.Errorf("%d measurements for widths %v with %d differences", len(data.Measurements), widths, n)
		}
	})
	t.Run("mock-save-fails", func(t *testing.T) {
		wantGroups(t, load(t, "mock-save-fails"), three)
	})
	t.Run("mock-finished", func(t *testing.T) {
		data := load(t, "mock-finished")
		wantGroups(t, data, three)
		round := data.Rounds[0]
		var got []string
		for _, g := range round.Groups {
			i := slices.IndexFunc(round.Answers, func(a mockreview.Answer) bool { return a.Group == g.ID })
			if i >= 0 {
				got = append(got, string(round.Answers[i].Choice)+" "+strings.Join(g.FixTickets, ","))
			}
		}
		if want := []string{"fix 03", "keep ", "fix 04"}; !round.Finished || !slices.Equal(got, want) {
			t.Errorf("finished = %v, answers and fix tickets = %q, want %q", round.Finished, got, want)
		}
		if !slices.Equal(round.FixTickets, []string{"03", "04"}) || len(data.Repairs) != 1 ||
			!slices.Equal(round.ShownRepairs, []string{data.Repairs[0].ID}) {
			t.Errorf("round fix tickets = %v, shown = %v, %d updates", round.FixTickets, round.ShownRepairs, len(data.Repairs))
		}
	})
	t.Run("one-offs", func(t *testing.T) {
		tk := pausedTicket(t, "one-offs", schema.TypeImplement, schema.PauseSelfReported)
		events, err := ticketlog.ReadLog(tk.FilePath())
		if err != nil {
			t.Fatal(err)
		}
		open := ticketlog.OpenQuestion(events)
		if open == nil {
			t.Fatal("no open question")
		}
		if want := "Remove the Cancel and Switch buttons from the approved model picker?"; open.Summary != want {
			t.Errorf("question = %q, want %q", open.Summary, want)
		}
		q, err := ticketlog.ParseQuestionBlock(open.Block)
		if err != nil {
			t.Fatal(err)
		}
		var labels []string
		for _, o := range q.Options {
			labels = append(labels, o.Label)
		}
		if want := []string{"Remove the part", "Keep the part"}; !slices.Equal(labels, want) {
			t.Errorf("options = %q, want %q", labels, want)
		}
		if state, part, ok := mockapprovals.RemovesPart(ticketlog.QuestionOfEvent(*open)); !ok {
			t.Errorf("the question removes no part: %q %q", state, part)
		}
		if open.Pictures == nil {
			t.Fatal("the question has no pictures")
		}
		dir := mockreview.PicturesDir(filepath.Join(projectDir, "one-offs"))
		for _, p := range []ticketlog.QuestionPicture{open.Pictures.Mock, open.Pictures.Build} {
			if info, err := os.Stat(filepath.Join(dir, p.File)); err != nil || info.IsDir() {
				t.Errorf("picture %q is not a file: %v", p.File, err)
			}
		}
	})
}
