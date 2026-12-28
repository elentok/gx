package prflows

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/testutil/gxfixture/catalog/stages"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

const stageEpic = "demo:" + spec.PRFlowEpic

func (r *running) api() *apiclient.Client {
	return apiclient.New(server.SocketPath(r.StateDir))
}

func (r *running) stageDetail(t *testing.T, address string) wire.EpicDetail {
	t.Helper()
	d, err := r.api().Reads.EpicDetail(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func (r *running) createPR(t *testing.T) wire.QueueResult {
	t.Helper()
	res, err := r.api().Tickets.EpicCreatePR(context.Background(), stageEpic)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (r *running) wantTicket(t *testing.T, id, status string) wire.TicketDetail {
	t.Helper()
	d := r.Detail(t, stageEpic+"/"+id)
	if d.Type != "pr-text" || d.Status != status {
		t.Errorf("ticket %s = type %q, status %q; want pr-text, %q", id, d.Type, d.Status, status)
	}
	return d
}

func (r *running) ghState(t *testing.T, mutate func(*ghfake.State)) {
	t.Helper()
	err := ghfake.Locked(filepath.Dir(r.GHState), func(s *ghfake.State) error { mutate(s); return nil })
	if err != nil {
		t.Fatal(err)
	}
}

func (r *running) ghPRs(t *testing.T) (prs []ghfake.PR) {
	t.Helper()
	r.ghState(t, func(s *ghfake.State) { prs = s.PRs })
	return prs
}

// wantRefusedPush runs Create PR, the server's real push, on an epic with a
// finished text.
func (r *running) wantRefusedPush(t *testing.T) {
	t.Helper()
	res := r.createPR(t)
	log, err := ghfake.ReadPushLog(r.Origin)
	if !res.Refused || err != nil || len(log) == 0 || !log[0].Refused || log[0].Ref != "refs/heads/"+spec.PRFlowEpic {
		t.Errorf("create-pr = %+v, push log = %+v, %v; want the epic branch refused", res, log, err)
	}
}

// wantSlice checks the Slice the two opening scenarios are: Slice 1 of its
// Design, with three done tickets and a finished PR text. A Slice has no row of
// its own in the epics list, so the Design's detail is read.
func (r *running) wantSlice(t *testing.T) {
	t.Helper()
	for _, id := range []string{"01", "02", "03"} {
		if d := r.Detail(t, stageEpic+"/"+id); d.Status != "done" {
			t.Errorf("ticket %s status = %q, want done", id, d.Status)
		}
	}
	if d := r.wantTicket(t, "04", "done"); !strings.Contains(d.Body, "Title: Add ticket search") {
		t.Errorf("PR text ticket holds no text:\n%s", d.Body)
	}
	var got []string
	for _, s := range r.stageDetail(t, "demo:search").Slices {
		got = append(got, s.Address)
	}
	if want := []string{stageEpic, "demo:ticket-search-ui"}; !slices.Equal(got, want) {
		t.Errorf("Design slices = %v, want %v", got, want)
	}
}

// wantHeldPush checks that the push waits on the hold, and that the draft opens
// once it is released.
func wantHeldPush(t *testing.T, r *running) {
	t.Helper()
	r.wantSlice(t)
	if prs := r.ghPRs(t); len(prs) != 0 {
		t.Fatalf("PRs = %+v, want none", prs)
	}
	// A flow edits the state file to hold a closed PR.
	r.ghState(t, func(s *ghfake.State) { s.PRs = []ghfake.PR{{Number: 1, Head: "other", State: "CLOSED"}} })
	done := make(chan error, 1)
	go func() {
		_, err := r.api().Tickets.EpicCreatePR(context.Background(), stageEpic)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("create-pr returned while the push is held: %v", err)
	case <-time.After(2 * time.Second):
	}
	if err := os.Remove(filepath.Join(r.Origin, stages.PushHoldFile)); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(r.ghPRs(t), func(p ghfake.PR) bool { return p.Head == spec.PRFlowEpic && p.State == "OPEN" && p.Draft }) {
		t.Errorf("no draft PR after the release: %+v", r.ghPRs(t))
	}
	log, err := ghfake.ReadPushLog(r.Origin)
	if err != nil || len(log) != 1 || log[0].Refused {
		t.Errorf("push log = %+v, %v; want one accepted push", log, err)
	}
}

func TestStageScenarios(t *testing.T) {
	t.Parallel()
	cases := []struct {
		scenario string
		check    func(t *testing.T, r *running)
	}{
		{"pr-flow-waiting", func(t *testing.T, r *running) {
			r.wantTicket(t, "10", "open")
		}},
		{"pr-flow-writing", func(t *testing.T, r *running) {
			r.wantTicket(t, "10", "claimed")
			if row := r.prFlowRow(t); !row.Queued {
				t.Errorf("row = %+v, want it queued", row)
			}
		}},
		{"pr-flow-opening", wantHeldPush},
		{"pr-flow-opening-failed", func(t *testing.T, r *running) {
			r.wantSlice(t)
			if d := r.stageDetail(t, stageEpic); d.PRNotice == "" {
				t.Errorf("detail = %+v, want the failed open's notice once ready", d)
			}
			r.wantRefusedPush(t)
		}},
		{"pr-flow-opening-removed", func(t *testing.T, r *running) {
			if d := r.stageDetail(t, stageEpic); !d.Removed {
				t.Errorf("detail = %+v, want the epic removed", d)
			}
			r.wantTicket(t, "04", "done")
		}},
		{"pr-flow-text-failed", func(t *testing.T, r *running) {
			var row wire.EpicListRow
			if !testutil.Poll(20*time.Second, 100*time.Millisecond, func() bool {
				row = r.prFlowRow(t)
				return row.State == wire.EpicListPRTextFailed
			}) || row.Queued || row.PR != nil {
				t.Errorf("row = %+v, want PR text failed, not queued, no PR", row)
			}
			r.wantTicket(t, "12", "cancelled")
		}},
		{"pr-flow-awaiting-refused", func(t *testing.T, r *running) {
			if row := r.prFlowRow(t); row.State != wire.EpicListAwaitingPR {
				t.Errorf("state = %q, want awaiting PR", row.State)
			}
			// There is no text to push yet: Create PR writes the ticket, which is
			// finished here so that the second Create PR pushes.
			r.createPR(t)
			root := filepath.Dir(filepath.Dir(r.GHState))
			ticket := filepath.Join(root, "data", "gx", "tickets", "demo", spec.PRFlowEpic, "issues", "10-pr-text.md")
			if err := stages.FinishTicket(ticket); err != nil {
				t.Fatal(err)
			}
			if !testutil.Poll(20*time.Second, 100*time.Millisecond, func() bool {
				return r.Detail(t, stageEpic+"/10").Status == "done"
			}) {
				t.Fatal("the finished text ticket was not indexed")
			}
			r.wantRefusedPush(t)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			r := start(t, tc.scenario)
			if !slices.ContainsFunc(r.Epics(t).Epics, func(row wire.EpicListRow) bool {
				return row.Address == stageEpic || slices.Contains(row.Slices, stageEpic)
			}) {
				t.Fatalf("epics list lacks %s: %+v", stageEpic, r.Epics(t).Epics)
			}
			tc.check(t, r)
			r.Stop(t)
		})
	}
}
