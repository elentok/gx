package judges_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/repair"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

const retryNote = "look at the new loader"

// oldJudge differs from judge, the address fakeSubmit starts.
var oldJudge = tickets.Address{Project: "proj", Epic: tickets.OneOffsEpic, ID: "80"}

// writeFailed seeds a follow-up whose current judge is oldJudge.
func writeFailed(t *testing.T, store string, mutate func(*schema.Ticket)) string {
	t.Helper()
	write(t, store, tickets.FollowUpsEpic, "01", "slow-scan", servertest.TicketOpts{})
	path := followUpPath(store, "01", "slow-scan")
	update(t, path, func(tk *schema.Ticket) {
		tk.CurrentJudge = oldJudge.String()
		if mutate != nil {
			mutate(tk)
		}
	})
	return path
}

// Large: a retry could start two judges or lose the result, which needs real judge runs.
func TestJudgeRetry_FromTheTicketStartsOneNewJudgeThatSavesAResult(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		web          bool
		fromFollowUp bool
		epic         string
		judge        servertest.TicketOpts
	}{
		"paused":    {epic: tickets.OneOffsEpic, judge: servertest.TicketOpts{PauseReason: "retry-exhausted"}},
		"cancelled": {web: true, epic: tickets.OneOffsEpic, judge: servertest.TicketOpts{Status: "cancelled"}},
		"cancelled and archived": {web: true, epic: queue.OneOffsArchivedEpic, judge: servertest.TicketOpts{
			Status: "cancelled", OriginalAddress: oldJudge.String(),
		}},
		"paused, from the follow-up": {fromFollowUp: true, epic: tickets.OneOffsEpic,
			judge: servertest.TicketOpts{PauseReason: "retry-exhausted"}},
		"cancelled and archived, from the follow-up": {fromFollowUp: true, epic: queue.OneOffsArchivedEpic,
			judge: servertest.TicketOpts{Status: "cancelled", OriginalAddress: oldJudge.String()}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			c.judge.Type = "judge"
			write(t, store, c.epic, oldJudge.ID, "judge", c.judge)
			path := writeFailed(t, store, nil)
			asked := tickets.Address{Project: "proj", Epic: c.epic, ID: oldJudge.ID}.String()
			h := serveJudging(t, store, agentfake.WorkerConfig{Judge: &judgeplay.Config{Scripts: map[string]judgeplay.Script{
				followUp("01").String(): {
					Record:  filepath.Join(t.TempDir(), "judge.jsonl"),
					Results: []json.RawMessage{json.RawMessage(`{"result":"close","evidence":"fake","closeReason":"obsolete"}`)},
				},
			}}})
			records := judges.New(judges.Deps{StateDir: h.StateDir})
			if err := records.Create(oldJudge, followUp("01"), retryNote); err != nil {
				t.Fatal(err)
			}

			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if c.fromFollowUp {
				res, err := h.Client.Judges.RetryFollowUp(ctx, followUp("01").String())
				if err != nil || res.Refused {
					t.Fatalf("retry = %+v, %v", res, err)
				}
			} else {
				rec := httptest.NewRecorder()
				h.Server.TicketOps().Retry(c.web)(rec, httptest.NewRequestWithContext(ctx, http.MethodPost,
					"/v1/tickets/retry", strings.NewReader(`{"address":"`+asked+`"}`)))
				var res wire.QueueResult
				if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || res.Refused {
					t.Fatalf("retry = %d %s: %v", rec.Code, rec.Body, err)
				}
			}

			var started string
			servertest.WaitState(t, 20*time.Second, "the new judge's result", func() (bool, string) {
				got := listJudges(t, h)
				data, _ := json.Marshal(got)
				for _, j := range got {
					if j.Address != asked && string(j.Status) == string(schema.StatusDone) {
						started = j.Address
					}
				}
				return started != "", string(data) + "\nserver log:\n" + h.LogTail(20)
			})
			got := listJudges(t, h)
			if len(got) != 2 {
				t.Errorf("judges = %+v, want the old one and one new", got)
			}
			for _, j := range got {
				if j.Address == asked && string(j.Status) != string(schema.StatusCancelled) {
					t.Errorf("old judge status = %s, want cancelled", j.Status)
				}
			}
			if !skipsPace(t, store, started) {
				t.Error("the judge of a retry does not skip the pace")
			}
			if err := tickets.ValidateTickets(filepath.Join(store, "proj"), []string{ticketFile(t, store, started)}); err != nil {
				t.Errorf("the retried judge ticket is invalid: %v", err)
			}
			addr, err := tickets.ParseAddress(started, tickets.AddressContext{})
			if err != nil {
				t.Fatal(err)
			}
			part, err := records.Assignment(wirejudges.AssignmentRequest{Judge: addr.String(), Part: 1})
			if err != nil || !strings.Contains(part.Text, retryNote) {
				t.Errorf("new assignment = %q, %v; want the note %q (follow-up %s)", part.Text, err, retryNote, path)
			}
		})
	}
}

func TestJudgeRetry_TheCancelledJudgePageOffersRetryWhileItIsCurrent(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		current string
		want    []string
	}{
		"current":           {current: oldJudge.String(), want: []string{wire.ActionRetry}},
		"no longer current": {current: "proj:one-offs/90", want: []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			write(t, store, tickets.OneOffsEpic, oldJudge.ID, "judge", servertest.TicketOpts{Type: "judge", Status: "cancelled"})
			writeFailed(t, store, func(tk *schema.Ticket) { tk.CurrentJudge = c.current })
			if err := servertest.WriteProjectRepo(store, "proj", testutil.TempRepo(t), ""); err != nil {
				t.Fatal(err)
			}
			h := servertest.StartWithStore(t, store)
			if err := judges.New(judges.Deps{StateDir: h.StateDir}).Create(oldJudge, followUp("01"), ""); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()

			d, err := h.Client.Reads.Detail(ctx, oldJudge.String())
			if err != nil || !slices.Equal(d.Actions, c.want) {
				t.Fatalf("actions = %v, %v; want %v", d.Actions, err, c.want)
			}
			for _, a := range c.want {
				if info := d.ActionInfo[a]; info.Label != "Retry" || info.Tooltip == "" {
					t.Errorf("action_info[%s] = %+v, want the Retry label and a tooltip", a, info)
				}
			}
		})
	}
}

// retrying is Judges over a fake submit, with oldJudge's ticket and record.
func retrying(t *testing.T, store string, f *fakeSubmit, status string) *judges.Judges {
	t.Helper()
	write(t, store, tickets.OneOffsEpic, oldJudge.ID, "judge", servertest.TicketOpts{Type: "judge", Status: status})
	j := f.judges(t, store)
	if err := j.Create(oldJudge, followUp("01"), retryNote); err != nil {
		t.Fatal(err)
	}
	return j
}

func TestJudgeRetry_TwoAtOnceMakeOneJudge(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	path := writeFailed(t, store, nil)
	f := &fakeSubmit{}
	j := retrying(t, store, f, "cancelled")

	var wg sync.WaitGroup
	results := make([]wire.QueueResult, 8)
	for i := range results {
		wg.Go(func() {
			res, err := j.FollowUps.Retry(wire.QueueRequest{Address: oldJudge.String()})
			if err != nil {
				t.Error(err)
			}
			results[i] = res
		})
	}
	wg.Wait()

	accepted := 0
	for _, res := range results {
		if !res.Refused {
			accepted++
		}
	}
	if accepted != 1 || f.calls != 1 {
		t.Errorf("accepted = %d, submits = %d; want 1 and 1", accepted, f.calls)
	}
	if got := currentJudge(t, path); got != judge.String() {
		t.Errorf("current_judge = %q, want %q", got, judge)
	}
}

func TestJudgeRetry_AFollowUpThatIsNotFailedIsRefused(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		status   string
		followUp func(*schema.Ticket)
	}{
		"a running judge":       {status: "claimed"},
		"a done judge":          {status: "done"},
		"not the current judge": {status: "cancelled", followUp: func(tk *schema.Ticket) { tk.CurrentJudge = "proj:one-offs/90" }},
		"a saved result":        {status: "cancelled", followUp: func(tk *schema.Ticket) { tk.JudgeResult = schema.JudgeResultReady }},
		"a claimed follow-up":   {status: "cancelled", followUp: func(tk *schema.Ticket) { tk.Status = schema.StatusClaimed }},
		"no judge":              {status: "cancelled", followUp: func(tk *schema.Ticket) { tk.CurrentJudge = "" }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			// The running judge that took over, for "not the current judge".
			write(t, store, tickets.OneOffsEpic, "90", "newer", servertest.TicketOpts{Type: "judge", Status: "claimed"})
			writeFailed(t, store, c.followUp)
			f := &fakeSubmit{}
			j := retrying(t, store, f, c.status)

			for asked, retry := range map[string]func(wire.QueueRequest) (wire.QueueResult, error){
				oldJudge.String():       j.FollowUps.Retry,
				followUp("01").String(): j.FollowUps.RetryFollowUp,
			} {
				res, err := retry(wire.QueueRequest{Address: asked})
				if err != nil || res.Reason != repair.ReasonStatusRefused || f.calls != 0 {
					t.Errorf("retry %s = %+v, %v, submits = %d; want a status refusal and none", asked, res, err, f.calls)
				}
			}
		})
	}
}

func TestJudgeRetry_AnUnknownFollowUpIsRefused(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	writeFailed(t, store, nil)
	j := (&fakeSubmit{}).judges(t, store)

	for asked, reason := range map[string]string{
		followUp("77").String(): wire.ReasonUnknownTicket,
		"nonsense":              wire.ReasonInvalidAddress,
	} {
		res, err := j.FollowUps.RetryFollowUp(wire.QueueRequest{Address: asked})
		if err != nil || res.Reason != reason {
			t.Errorf("retry %s = %+v, %v; want the reason %s", asked, res, err, reason)
		}
	}
}

func TestJudgeRetry_TheWebFollowUpRouteNeedsNoStateToken(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	writeFailed(t, store, nil)
	f := &fakeSubmit{}
	j := retrying(t, store, f, "cancelled")
	routes := judges.Routes(func() *judges.Judges { return j })
	i := slices.IndexFunc(routes, func(r wire.Route) bool { return r.Pattern == "POST /v1/follow-ups/retry" })
	if i < 0 || routes[i].WebHandler == nil {
		t.Fatalf("no web follow-up retry route in %+v", routes)
	}

	rec := httptest.NewRecorder()
	routes[i].WebHandler(rec, httptest.NewRequestWithContext(context.Background(), http.MethodPost,
		"/v1/follow-ups/retry", strings.NewReader(`{"address":"`+followUp("01").String()+`"}`)))

	var res wire.QueueResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || res.Refused || f.calls != 1 {
		t.Errorf("retry = %d %s, submits = %d: %v; want it accepted", rec.Code, rec.Body, f.calls, err)
	}
}

func TestJudgeRetry_AFailedStartKeepsThePreviousJudge(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	path := writeFailed(t, store, nil)
	j := retrying(t, store, &fakeSubmit{err: errors.New("disk full")}, "cancelled")

	if res, err := j.FollowUps.Retry(wire.QueueRequest{Address: oldJudge.String()}); err == nil {
		t.Errorf("retry = %+v, want the submit error", res)
	}
	if got := currentJudge(t, path); got != oldJudge.String() {
		t.Errorf("current_judge = %q, want %q", got, oldJudge)
	}
}
