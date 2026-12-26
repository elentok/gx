package mockreview_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/notifykind"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/server/servertest"
	wirereview "github.com/elentok/gx/server/wire/mockreview"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/mockrun"
	"github.com/elentok/gx/tickets/schema"
)

// build is what the built screens differ in, per state. A state in closed does
// not open.
type build struct {
	differs map[string]reviewdata.Difference
	closed  string
}

func pill(property, built string) reviewdata.Difference {
	return reviewdata.Difference{Part: "pill", Property: property, MockValue: "10px", BuiltValue: built}
}

func differing(states ...string) build {
	b := build{differs: map[string]reviewdata.Difference{}}
	for _, s := range states {
		b.differs[s] = pill("color", "blue")
	}
	return b
}

func (b build) compare(state string, parts []string) (mockcapture.Compared, error) {
	if state == b.closed {
		return mockcapture.Compared{}, &mockcapture.StateFailure{Kind: "click", Click: "#go", Message: "gone"}
	}
	got, err := passingParts(state, parts)
	if d, ok := b.differs[state]; ok {
		got.Parts[0].Differences = []reviewdata.Difference{d}
	}
	return got, err
}

// reviewRounds is a server whose mock check is the real one over a fake build.
type reviewRounds struct {
	f    *servertest.SchedFixture
	epic string

	mu    sync.Mutex
	built build
	// fix runs in every fix ticket's turn.
	fix func(path string)
	// early are the tickets a check found unfinished.
	early []string
}

func newReviewRounds(t *testing.T, first build, fix func(r *reviewRounds, path string)) *reviewRounds {
	t.Helper()
	mock := filepath.Join(t.TempDir(), "01.html")
	testutil.WriteFile(t, filepath.Dir(mock), filepath.Base(mock), unionMock)
	r := &reviewRounds{built: first}
	if fix != nil {
		r.fix = func(path string) { fix(r, path) }
	}
	check := func(ctx context.Context, e tickets.Epic, browser mockcapture.Browser, out io.Writer, _ mockrun.Deps) mockreview.Result {
		r.mu.Lock()
		built := r.built
		for _, tk := range e.Tickets {
			if !tk.IsMockReview() && !tk.IsTerminal() {
				r.early = append(r.early, tk.Identifier)
			}
		}
		r.mu.Unlock()
		return mockreview.Check(ctx, e, browser, out, mockrun.Deps{
			Prepare: func(context.Context, string) error { return nil },
			Start: func(context.Context, string, []string, string) (mockcapture.Fixture, error) {
				return mockcapture.Fixture{WebURL: "https://x", Stop: func() error { return nil }}, nil
			},
			Compare: func(_ context.Context, _ mockcapture.Browser, req mockcapture.CompareRequest) (mockcapture.Compared, error) {
				return built.compare(req.State.Name, req.Parts)
			},
			Repair: func(context.Context, mockcapture.Browser, mockcapture.RepairRequest, io.Writer) error { return nil },
		})
	}
	r.f = servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{
		"01": {Status: "done", Sections: "## Mock check\n\n- " + mock + ", down, 390px, parts: pill\n- " + mock + ", up, 390px, parts: pill\n"},
		"02": {},
	}, func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
		path := f.TicketFile(t, id)
		if strings.HasSuffix(path, "-mock-review.md") {
			servertest.ReportIteration(t, path, "finished")
			return
		}
		if id != "02" && !strings.HasSuffix(path, "-verify-fix.md") && r.fix != nil {
			r.fix(path)
		}
		servertest.CommitWork(t, p, id)
	}, func(c *server.Config) {
		c.CheckMocks = check
		c.AddMockReviews = true
	}, servertest.WithChannel("desktop", true, []string{notifykind.PausedTicket}))
	r.epic = filepath.Join(r.f.Store, "proj", servertest.SchedEpic)
	testutil.WriteFile(t, r.f.Repo, "webui/src/a.ts", "a")
	testutil.WriteFile(t, r.f.Repo, "testutil/gxfixture/f.go", "package gxfixture")
	testutil.CommitAll(t, r.f.Repo, "web")
	r.f.QueueEpic(t.Context(), t, "02")
	return r
}

func (r *reviewRounds) setBuild(b build) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.built = b
}

func (r *reviewRounds) review() string {
	found, _ := filepath.Glob(filepath.Join(r.f.Issues, "*-mock-review.md"))
	if len(found) != 1 {
		return ""
	}
	data, _ := os.ReadFile(found[0])
	return string(data)
}

func (r *reviewRounds) data(t *testing.T) reviewdata.Data {
	t.Helper()
	data, err := reviewdata.Load(r.epic)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// waitReview waits for round n to pause the review ticket.
func (r *reviewRounds) waitReview(t *testing.T, n int) reviewdata.Round {
	t.Helper()
	var round reviewdata.Round
	servertest.WaitFor(t, 30*time.Second, "the review's pause", func() bool {
		data, err := reviewdata.Load(r.epic)
		if err != nil || len(data.Rounds) != n || data.Rounds[n-1].Finished {
			return false
		}
		round = data.Rounds[n-1]
		text := r.review()
		return strings.Contains(text, "\nstatus: paused") && strings.Contains(text, "\npause_reason: mock-review")
	})
	return round
}

// finish answers the groups of the state keep with "Keep the build", the others
// with "Fix the build", and finishes the review.
func (r *reviewRounds) finish(t *testing.T, keep string) {
	t.Helper()
	err := reviewdata.Update(r.epic, func(d *reviewdata.Data) error {
		round := &d.Rounds[len(d.Rounds)-1]
		for _, g := range round.Groups {
			// Screen by screen: one group can hold screens with different answers.
			for _, s := range g.Screens {
				choice := reviewdata.FixBuild
				if s.Screen.State == keep {
					choice = reviewdata.KeepBuild
				}
				round.Answers = append(round.Answers, reviewdata.Answer{Group: g.ID, Screen: &s.Screen, Choice: choice})
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	req := wirereview.FinishRequest{Address: "proj:" + servertest.SchedEpic}
	if _, err := r.f.H.Client.Tickets.FinishMockReview(t.Context(), req); err != nil {
		t.Fatal(err)
	}
}

// waitMerged waits for the review ticket to be done and the epic merged.
func (r *reviewRounds) waitMerged(t *testing.T) {
	t.Helper()
	servertest.WaitFor(t, 30*time.Second, "the review done and the epic merged", func() bool {
		epic, _ := os.ReadFile(filepath.Join(r.epic, "ticket.md"))
		return strings.Contains(r.review(), "\nstatus: done") && strings.Contains(string(epic), "\nmerged_at:")
	})
}

// assertNoEarlyCheck is that no check ran while a fix or verify ticket was open.
func (r *reviewRounds) assertNoEarlyCheck(t *testing.T) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.early) > 0 {
		t.Errorf("a check ran while tickets %v were unfinished", r.early)
	}
}

func screensOf(round reviewdata.Round) []string {
	var out []string
	for _, g := range round.Groups {
		for _, s := range g.Screens {
			name := s.Screen.State
			if len(s.Differences) == 0 {
				name += " closed"
			}
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

func TestRounds_ARejectedScreenThatStillDiffersComesBackAfterItsVerify(t *testing.T) {
	t.Parallel()
	r := newReviewRounds(t, differing("down"), func(_ *reviewRounds, path string) {
		if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.BehaviourChanged = "yes" }); err != nil {
			t.Error(err)
		}
	})
	r.waitReview(t, 1)

	r.finish(t, "")

	if got := screensOf(r.waitReview(t, 2)); !slices.Equal(got, []string{"down"}) {
		t.Errorf("round 2 screens = %v, want down", got)
	}
	if found, _ := filepath.Glob(filepath.Join(r.f.Issues, "*-verify-fix.md")); len(found) != 1 {
		t.Errorf("verify tickets = %v, want 1", found)
	}
	r.assertNoEarlyCheck(t)
}

func TestRounds_AWorkingFixWithTheRestKeptMergesTheEpic(t *testing.T) {
	t.Parallel()
	r := newReviewRounds(t, differing("down", "up"), func(r *reviewRounds, _ string) { r.setBuild(differing("up")) })
	r.waitReview(t, 1)

	r.finish(t, "up")

	r.waitMerged(t)
	reviewID := func(id string) bool { return strings.HasSuffix(r.f.TicketFile(t, id), "-mock-review.md") }
	agents := 0
	for _, id := range r.f.Turns() {
		if reviewID(id) {
			agents++
		}
	}
	if agents != 1 {
		t.Errorf("final-check agent runs = %d, want 1", agents)
	}
	if got := len(r.data(t).Rounds); got != 1 {
		t.Errorf("rounds = %d, want 1", got)
	}
	r.assertNoEarlyCheck(t)
}

func TestRounds_TheNextReviewHoldsWhatIsNew(t *testing.T) {
	t.Parallel()
	kept := func(property, built string) build {
		b := differing("down")
		b.differs["up"] = pill(property, built)
		return b
	}
	closedUp := differing()
	closedUp.closed = "up"
	cases := map[string]struct {
		first, then build
		keep        string
		want        []string
	}{
		"a new difference":            {first: differing("down"), then: differing("up"), want: []string{"up"}},
		"a kept difference":           {first: kept("color", "blue"), then: kept("color", "blue"), keep: "up", want: []string{"down"}},
		"a kept one with a new value": {first: kept("color", "blue"), then: kept("color", "green"), keep: "up", want: []string{"down", "up"}},
		"a kept one moved by 1px":     {first: kept("box-x", "14px"), then: kept("box-x", "15px"), keep: "up", want: []string{"down"}},
		"a screen that does not open": {first: differing("up"), then: closedUp, want: []string{"up closed"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newReviewRounds(t, tc.first, func(r *reviewRounds, _ string) { r.setBuild(tc.then) })
			r.waitReview(t, 1)

			r.finish(t, tc.keep)

			if got := screensOf(r.waitReview(t, 2)); !slices.Equal(got, tc.want) {
				t.Errorf("round 2 screens = %v, want %v", got, tc.want)
			}
			r.assertNoEarlyCheck(t)
		})
	}
}

func TestRounds_ARepairMadeAfterTheFinishGetsItsOwnReviewOnce(t *testing.T) {
	t.Parallel()
	r := newReviewRounds(t, differing("down"), func(r *reviewRounds, _ string) {
		r.setBuild(differing())
		if err := reviewdata.Update(r.epic, func(d *reviewdata.Data) error {
			d.Repairs = []reviewdata.Repair{{ID: "r1", Title: "Wider box"}}
			return nil
		}); err != nil {
			t.Error(err)
		}
	})
	r.waitReview(t, 1)
	sent := func() int { return len(r.f.H.Banners.Sent()) }
	servertest.WaitFor(t, 20*time.Second, "the first notification", func() bool { return sent() == 1 })

	r.finish(t, "")

	round := r.waitReview(t, 2)
	if got := screensOf(round); len(got) != 0 || !slices.Equal(round.ShownRepairs, []string{"r1"}) {
		t.Errorf("round 2 = screens %v, repairs %v, want only r1", got, round.ShownRepairs)
	}
	servertest.WaitFor(t, 20*time.Second, "the second notification", func() bool { return sent() == 2 })

	r.finish(t, "")

	r.waitMerged(t)
	if got := len(r.data(t).Rounds); got != 2 {
		t.Errorf("rounds = %d, want 2", got)
	}
}

func TestRounds_AThirdRoundFollowsTheSameRules(t *testing.T) {
	t.Parallel()
	r := newReviewRounds(t, differing("down"), nil)
	for n := 1; n <= 2; n++ {
		if got := screensOf(r.waitReview(t, n)); !slices.Equal(got, []string{"down"}) {
			t.Errorf("round %d screens = %v, want down", n, got)
		}
		r.finish(t, "")
	}
	r.waitReview(t, 3)

	r.finish(t, "down")

	r.waitMerged(t)
	if got := len(r.data(t).Rounds); got != 3 {
		t.Errorf("rounds = %d, want 3", got)
	}
	r.assertNoEarlyCheck(t)
}
