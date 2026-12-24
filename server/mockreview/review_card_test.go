package mockreview_test

import (
	"context"
	"fmt"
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
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/mockrun"
)

// pausedReview is an epic whose mock review paused, with a check that answers
// NeedsReview and stores one group, on the next of the given states.
type pausedReview struct {
	f       *servertest.SchedFixture
	address string

	mu     sync.Mutex
	checks int
}

func newPausedReview(t *testing.T, states ...string) *pausedReview {
	t.Helper()
	p := &pausedReview{}
	check := func(_ context.Context, e tickets.Epic, _ mockcapture.Browser, _ io.Writer, _ mockrun.Deps) mockreview.Result {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.checks++
		err := reviewdata.Update(e.Path, func(d *reviewdata.Data) error {
			if len(d.Rounds) == 0 {
				d.Rounds = []reviewdata.Round{{Number: 1}}
			}
			// A new ID each time: the groups are compared by what they hold.
			d.Rounds[0].Groups = []reviewdata.Group{{ID: fmt.Sprintf("g%d", p.checks), Screens: []reviewdata.GroupScreen{
				{Screen: reviewdata.Screen{State: states[min(p.checks, len(states))-1]}},
			}}}
			return nil
		})
		if err != nil {
			t.Error(err)
		}
		return mockreview.Result{Outcome: mockreview.NeedsReview}
	}
	p.f = servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{
		"01": {Status: "done", Sections: checkSection},
		"02": {},
	}, func(_ *servertest.SchedFixture, turn *servertest.Turn, id string) {
		servertest.CommitWork(t, turn, id)
	}, func(c *server.Config) { c.CheckMocks = check },
		servertest.WithChannel("desktop", true, []string{notifykind.PausedTicket}))
	commitFixture(t, p.f.Repo)
	p.f.QueueEpic(t.Context(), t, "02")
	p.waitPause(t, 1)
	return p
}

// waitPause waits for the n-th check to have paused the review.
func (p *pausedReview) waitPause(t *testing.T, n int) {
	t.Helper()
	servertest.WaitFor(t, 20*time.Second, "the mock review's pause", func() bool {
		found, _ := filepath.Glob(filepath.Join(p.f.Issues, "*-mock-review.md"))
		p.mu.Lock()
		checks := p.checks
		p.mu.Unlock()
		if checks < n || len(found) != 1 {
			return false
		}
		id, _, _ := strings.Cut(filepath.Base(found[0]), "-")
		p.address = "proj:" + servertest.SchedEpic + "/" + id
		data, _ := os.ReadFile(found[0])
		return strings.Contains(string(data), "\nstatus: paused")
	})
}

func (p *pausedReview) retry(t *testing.T) {
	t.Helper()
	// The pause is written a moment before the server releases the claim.
	servertest.WaitFor(t, 20*time.Second, "an accepted retry", func() bool {
		res, err := p.f.H.Client.Tickets.Retry(t.Context(), p.address, false)
		if err != nil {
			t.Fatalf("retry: %v", err)
		}
		return !res.Refused
	})
	p.waitPause(t, 2)
}

func TestServer_APausedMockReviewSaysSoOnItsCards(t *testing.T) {
	t.Parallel()
	p := newPausedReview(t, "down")
	epic := "proj:" + servertest.SchedEpic
	link := "#/e/" + epic + "/mock-review"
	// The notification follows the index refresh, which the cards read.
	servertest.WaitFor(t, 20*time.Second, "the notification", func() bool { return len(p.f.H.Banners.Sent()) > 0 })

	list, err := p.f.H.Client.Reads.Epics(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list.Epics, func(r wire.EpicListRow) bool { return r.Address == epic })
	if i < 0 {
		t.Fatalf("no card for %s", epic)
	}
	card := list.Epics[i]
	if card.Section != wire.SectionNeedsYou || card.StatePill != "Mock review" {
		t.Errorf("card section %q, pill %q, want needs-you and Mock review", card.Section, card.StatePill)
	}
	want := wire.CardAction{Kind: wire.CardActionOpen, Label: "Review mocks", Target: epic, Link: link}
	if !slices.Contains(card.Actions, want) {
		t.Errorf("card actions = %+v, want %+v", card.Actions, want)
	}

	detail, err := p.f.H.Client.Reads.EpicDetail(t.Context(), epic)
	if err != nil {
		t.Fatal(err)
	}
	j := slices.IndexFunc(detail.Rows, func(r wire.EpicDetailRow) bool { return r.Address == p.address })
	if j < 0 {
		t.Fatalf("no row for %s", p.address)
	}
	if row := detail.Rows[j]; row.Reason != "Mock review" || row.ReviewLink != link {
		t.Errorf("row reason %q, review link %q, want Mock review and %q", row.Reason, row.ReviewLink, link)
	}
}

func TestServer_APausedMockReviewNotifiesOncePerSetOfGroups(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		states []string
		want   int
	}{
		{name: "a retry that ends in the same groups", states: []string{"down", "down"}, want: 1},
		{name: "a retry that ends in new groups", states: []string{"down", "up"}, want: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newPausedReview(t, tc.states...)
			sent := func() int { return len(p.f.H.Banners.Sent()) }
			servertest.WaitFor(t, 20*time.Second, "the first notification", func() bool { return sent() > 0 })
			servertest.WaitFor(t, 20*time.Second, "the phone push", func() bool { return len(p.f.H.Pushes.Sent()) > 0 })
			want := "/e/proj:" + servertest.SchedEpic + "/mock-review"
			if got := p.f.H.Pushes.Sent()[0].Path; got != want {
				t.Errorf("push path = %q, want %q", got, want)
			}

			p.retry(t)

			// Polls past the wanted count, so a late extra notification shows.
			servertest.Poll(3*servertest.SessionBannerDelay, func() bool { return sent() > tc.want })
			if got := sent(); got != tc.want {
				t.Errorf("notifications = %d, want %d", got, tc.want)
			}
		})
	}
}
