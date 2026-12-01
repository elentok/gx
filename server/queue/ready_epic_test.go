package queue_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/readyepic"
)

const readyEpic = "ready-follow-ups"

func TestQueue_StampsAndClosesTheReadyEpic(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		queue func(context.Context, *testing.T, *apiclient.Queue) wire.QueueResult
	}{
		{"epic", func(ctx context.Context, _ *testing.T, c *apiclient.Queue) wire.QueueResult {
			res, _ := c.Add(ctx, "proj:"+readyEpic, "")
			return res
		}},
		{"ticket", func(ctx context.Context, _ *testing.T, c *apiclient.Queue) wire.QueueResult {
			res, _ := c.Add(ctx, "proj:"+readyEpic+"/01", "")
			return res
		}},
		{"replace", func(ctx context.Context, _ *testing.T, c *apiclient.Queue) wire.QueueResult {
			res, _ := c.Replace(ctx, "proj", []wire.QueueItem{{Address: "proj:" + readyEpic + "/01"}})
			return res
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var store string
			h, _ := rigs.StartEpicDetail(t, func(s string) {
				store = s
				rigs.WriteEpicFiles(t, s, "other", queuedAtLoop, map[string]string{queuedAtOpenMD: rigs.IssueMD("01", "open", "", "A")})
				_, unlock, err := readyepic.OpenEpic(t.TempDir(), filepath.Join(s, "proj"), "proj")
				if err != nil {
					t.Fatal(err)
				}
				unlock()
			})
			if got := queuedAtLine(epicTicketMD(t, store, readyEpic)); got != "" {
				t.Fatalf("queued_at before enqueue = %q", got)
			}
			if res := tc.queue(t.Context(), t, h.Client.Queue); res.Refused {
				t.Fatalf("queue refused: %+v", res)
			}
			md := epicTicketMD(t, store, readyEpic)
			if queuedAtLine(md) == "" {
				t.Errorf("queued_at not stamped:\n%s", md)
			}
			if !strings.Contains(md, readyepic.QueuedSummary) || strings.Contains(md, readyepic.OpenSummary) {
				t.Errorf("Summary not replaced:\n%s", md)
			}
			_, unlock, err := readyepic.OpenEpic(t.TempDir(), filepath.Join(store, "proj"), "proj")
			if err != nil {
				t.Fatal(err)
			}
			unlock()
			if got := epicTicketMD(t, store, readyEpic+"-2"); !strings.Contains(got, readyepic.OpenSummary) {
				t.Errorf("no new open ready epic:\n%s", got)
			}
		})
	}
}

func TestQueue_RemoveLeavesTheReadyEpicAlone(t *testing.T) {
	t.Parallel()
	var store string
	h, _ := rigs.StartEpicDetail(t, func(s string) {
		store = s
		rigs.WriteEpicFiles(t, s, "other", queuedAtLoop, map[string]string{queuedAtOpenMD: rigs.IssueMD("01", "open", "", "A")})
		_, unlock, err := readyepic.OpenEpic(t.TempDir(), filepath.Join(s, "proj"), "proj")
		if err != nil {
			t.Fatal(err)
		}
		unlock()
	})
	// A paused queue keeps the epic from being picked up and finished.
	if _, err := h.Client.Queue.Pause(t.Context()); err != nil {
		t.Fatal(err)
	}
	if res, err := h.Client.Queue.Add(t.Context(), "proj:other", ""); err != nil || res.Refused {
		t.Fatalf("add = %+v, %v", res, err)
	}
	before := epicTicketMD(t, store, readyEpic)
	if res, err := h.Client.Queue.Remove(t.Context(), "proj:other"); err != nil || res.Refused {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	if after := epicTicketMD(t, store, readyEpic); after != before {
		t.Errorf("ready epic changed on remove:\n%s", after)
	}
}
