package ticketops_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/sliceorder"
	"github.com/elentok/gx/testutil"
)

func queued(t *testing.T, h *servertest.Harness) []string {
	t.Helper()
	items, err := h.Client.Queue.Items(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		got = append(got, it.Address)
	}
	return got
}

// removedSlices starts a paused server whose Design lists Slices a and b, each
// with one open ticket "01", queues both tickets, removes them and pauses them.
func removedSlices(t *testing.T) (*servertest.Harness, string) {
	t.Helper()
	store := t.TempDir()
	rigs.WriteSlicedDesign(t, store, "proj", "a", "b")
	for _, e := range []string{"a", "b"} {
		rigs.WriteEpicFiles(t, store, e, "---\nstatus: open\n---\n", map[string]string{"01-t.md": rigs.IssueMD("01", "open", "", "t")})
	}
	servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store)
	ctx := context.Background()
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	for _, addr := range []string{"proj:a/01", "proj:b/01"} {
		if res, err := h.Client.Queue.Add(ctx, addr, ""); err != nil || res.Refused {
			t.Fatalf("add %s: %+v, %v", addr, res, err)
		}
	}
	for _, addr := range []string{"proj:b/01", "proj:a/01"} {
		if res, err := h.Client.Queue.Remove(ctx, addr); err != nil || res.Refused {
			t.Fatalf("remove %s: %+v, %v", addr, res, err)
		}
		if err := h.Server.PauseAs(addr, events.IterationError, "broken"); err != nil {
			t.Fatal(err)
		}
	}
	return h, store
}

func TestRetry_OnARemovedEpicQueuesItAgain(t *testing.T) {
	t.Parallel()
	h, _ := removedSlices(t)
	res, err := h.Client.Tickets.Retry(context.Background(), "proj:a/01", false)
	if err != nil || res.Refused {
		t.Fatalf("retry = %+v, %v", res, err)
	}
	if got := queued(t, h); !slices.Equal(got, []string{"proj:a"}) {
		t.Errorf("queue = %v, want the epic", got)
	}
}

func TestRetry_OnANeverQueuedEpicQueuesNothing(t *testing.T) {
	t.Parallel()
	h, _, _ := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	pauseOnGate(t, h.Server, h.TicketStore+"/proj", "")
	res, err := h.Client.Tickets.Retry(context.Background(), answerAddr, false)
	if err != nil || res.Refused {
		t.Fatalf("retry = %+v, %v", res, err)
	}
	if got := queued(t, h); slices.Contains(got, "proj:epic-a") {
		t.Errorf("queue = %v, want no epic entry", got)
	}
}

func TestRetry_OnALaterSliceNeedsThePreviousSliceAndChangesNothing(t *testing.T) {
	t.Parallel()
	h, store := removedSlices(t)
	path := store + "/proj/b/issues/01-t.md"
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	res, err := h.Client.Tickets.Retry(context.Background(), "proj:b/01", false)
	if err != nil || !res.Refused || res.Reason != sliceorder.ReasonSliceOrder || !strings.Contains(res.Message, "proj:a") {
		t.Fatalf("retry = %+v, %v; want a Slice order refusal naming proj:a", res, err)
	}
	after, _ := os.ReadFile(path)
	if string(after) != string(before) {
		t.Errorf("ticket changed by a refused retry:\n%s", after)
	}
	if got := queued(t, h); len(got) != 0 {
		t.Errorf("queue = %v, want empty", got)
	}
}

func TestRetry_PromptOnARemovedEpicQueuesItWithoutInvestigatingTheTicket(t *testing.T) {
	t.Parallel()
	h, _, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	ctx := context.Background()
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	pauseOnGate(t, h.Server, h.TicketStore+"/proj", "")
	if res, err := h.Client.Queue.Add(ctx, answerAddr, ""); err != nil {
		t.Fatalf("add: %+v, %v", res, err)
	}
	if res, err := h.Client.Queue.Remove(ctx, answerAddr); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	res, err := h.Client.Tickets.Retry(ctx, answerAddr, false)
	if err != nil || res.Refused {
		t.Fatalf("retry = %+v, %v", res, err)
	}
	if n := len(fake.Prompts("epic-a-iter-01")); n != 1 {
		t.Errorf("prompts = %d, want 1", n)
	}
	if got := queued(t, h); !slices.Equal(got, []string{"proj:epic-a"}) {
		t.Errorf("queue = %v, want the epic", got)
	}
	for _, tk := range rigs.EpicTickets(t, h).Tickets {
		if tk.Type == "investigate" {
			t.Errorf("investigate ticket %s exists for the retried ticket", tk.Path)
		}
	}
}

func TestAnswer_GoneAgentOnARemovedEpicQueuesItAgain(t *testing.T) {
	t.Parallel()
	h, ticketPath, fake := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	ctx := context.Background()
	state := pauseWithQuestion(t, ticketPath, optionsBlock)
	sess, ok, err := fake.Find("epic-a-iter-01")
	if err != nil || !ok {
		t.Fatalf("Find = %v, %v", ok, err)
	}
	if err := fake.Stop(sess); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	if res, err := h.Client.Queue.Add(ctx, answerAddr, ""); err != nil {
		t.Fatalf("add: %+v, %v", res, err)
	}
	if res, err := h.Client.Queue.Remove(ctx, answerAddr); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	res, err := h.Client.Tickets.Answer(ctx, wire.QueueRequest{Address: answerAddr, State: state, Choice: "a"})
	requireQueued(t, h, ticketPath, fake, res, err)
	if got := queued(t, h); !slices.Equal(got, []string{"proj:epic-a"}) {
		t.Errorf("queue = %v, want the epic", got)
	}
}

func TestAnswer_LiveAgentOnARemovedEpicQueuesNothing(t *testing.T) {
	t.Parallel()
	h, ticketPath, _ := startWaitingRestartFake(t, 0)
	waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })
	ctx := context.Background()
	state := pauseWithQuestion(t, ticketPath, optionsBlock)
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	if res, err := h.Client.Queue.Add(ctx, answerAddr, ""); err != nil {
		t.Fatalf("add: %+v, %v", res, err)
	}
	if res, err := h.Client.Queue.Remove(ctx, answerAddr); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	res, err := h.Client.Tickets.Answer(ctx, wire.QueueRequest{Address: answerAddr, State: state, Choice: "a"})
	if err != nil || res.Refused || res.Outcome != wire.OutcomeDelivered {
		t.Fatalf("answer = %+v, %v; want delivered", res, err)
	}
	if got := queued(t, h); len(got) != 0 {
		t.Errorf("queue = %v, want empty", got)
	}
}
