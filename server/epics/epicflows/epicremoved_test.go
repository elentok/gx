package epicflows_test

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

// removedEpics starts a paused server with one epic per entry of finals, each
// held behind an open blocker epic, queued, removed by the Person, and then
// rewritten to its final ticket files. projectExtra goes into project.json.
func removedEpics(t *testing.T, projectExtra string, finals map[string]map[string]string) (*servertest.Harness, string) {
	t.Helper()
	open := map[string]string{"01-a.md": rigs.IssueMD("01", "open", "", "A")}
	repo := testutil.TempRepo(t)
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "blocker", "---\nstatus: open\n---\n", open)
		for name := range finals {
			rigs.WriteEpicFiles(t, store, name, "---\nstatus: open\nblocked_by: [blocker]\n---\n", open)
		}
		if err := servertest.WriteProjectRepo(store, "proj", repo, projectExtra); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := h.Client.Queue.Pause(t.Context()); err != nil {
		t.Fatal(err)
	}
	for name, files := range finals {
		addr := "proj:" + name
		if res, err := h.Client.Queue.Add(t.Context(), addr, ""); err != nil || res.Refused {
			t.Fatalf("add %s = %+v, %v", addr, res, err)
		}
		// Rewritten before the remove: the remove is then the last write that can
		// touch the removed mark.
		for file, content := range files {
			path := filepath.Join(h.TicketStore, "proj", name, "issues", file)
			if file == "ticket.md" {
				path = filepath.Join(h.TicketStore, "proj", name, file)
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := h.Server.PR.RescanIndex(); err != nil {
			t.Fatal(err)
		}
		if res, err := h.Client.Queue.Remove(t.Context(), addr); err != nil || res.Refused {
			t.Fatalf("remove %s = %+v, %v", addr, res, err)
		}
		if !h.Server.Queue().Removed(queue.RootRef{Project: "proj", Epic: name}) {
			t.Fatalf("%s is not marked removed right after the remove", name)
		}
	}
	return h, base
}

func removedRow(t *testing.T, h *servertest.Harness, base, address string) wire.EpicListRow {
	t.Helper()
	code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/epics")
	for _, r := range rigs.GetEpicList(t, code, body).Epics {
		if r.Address == address {
			return r
		}
	}
	t.Fatalf("no row %s in %s", address, body)
	return wire.EpicListRow{}
}

func TestRemovedEpic_WithUnfinishedWorkOrAPRCanBeQueuedAgain(t *testing.T) {
	t.Parallel()
	finals := map[string]map[string]string{
		"paused": {"01-a.md": rigs.IssueMD("01", "paused", "pause_reason: self-reported\n", "A")},
		"haspr": {
			"01-a.md":   rigs.IssueMD("01", "done", "", "A"),
			"ticket.md": "---\nstatus: open\nblocked_by: [blocker]\npr_number: 7\npr_url: https://github.com/o/r/pull/7\n---\n",
		},
	}
	h, base := removedEpics(t, `,"auto-ff-merge":true`, finals)
	for name := range finals {
		addr := "proj:" + name
		row := removedRow(t, h, base, addr)
		hasQueue := slices.ContainsFunc(row.Actions, func(a wire.CardAction) bool { return a.Kind == wire.CardActionQueue })
		if !row.Queueable || !hasQueue {
			t.Errorf("%s row = queueable %v actions %v", name, row.Queueable, row.Actions)
		}
		if _, d, body := rigs.GetEpicDetail(t, h, base, addr); !d.Queueable {
			t.Errorf("%s detail not queueable (%s)", name, body)
		}
		if res, err := h.Client.Queue.Add(t.Context(), addr, ""); err != nil || res.Refused {
			t.Errorf("add %s = %+v, %v", name, res, err)
		}
	}
}

func TestRemovedEpic_NeverQueuedFinishedEpicIsNotQueueable(t *testing.T) {
	t.Parallel()
	done := map[string]string{"01-a.md": rigs.IssueMD("01", "done", "", "A")}
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "fresh", "---\nstatus: open\n---\n", done)
	})
	row := removedRow(t, h, base, "proj:fresh")
	if row.Removed || row.Queueable {
		t.Errorf("row = removed %v queueable %v", row.Removed, row.Queueable)
	}
}

// assertFinishedRemoved removes a finished epic and checks what its row and detail offer.
func assertFinishedRemoved(t *testing.T, projectExtra string, action wire.CardActionKind, words string) {
	t.Helper()
	// completed_at is stamped: the reconciler merges a removed, all-done epic that lacks it.
	finals := map[string]map[string]string{"gone": {
		"01-a.md":   rigs.IssueMD("01", "done", "", "A"),
		"ticket.md": "---\nstatus: open\nblocked_by: [blocker]\ncompleted_at: 2026-01-02T03:04:05Z\n---\n",
	}}
	h, base := removedEpics(t, projectExtra, finals)
	row := removedRow(t, h, base, "proj:gone")
	if row.Section != wire.SectionNeedsYou || row.StatePill != "" || row.Reason != "" || !row.Removed || row.Queueable {
		t.Errorf("row = %+v", row)
	}
	has := func(k wire.CardActionKind) bool {
		return slices.ContainsFunc(row.Actions, func(a wire.CardAction) bool { return a.Kind == k })
	}
	if !has(action) || has(wire.CardActionQueue) {
		t.Errorf("actions = %v", row.Actions)
	}
	if row.StatusWords != words {
		t.Errorf("row words = %q", row.StatusWords)
	}
	_, d, body := rigs.GetEpicDetail(t, h, base, "proj:gone")
	if !d.Removed || d.Queueable || d.StatusWords != words {
		t.Errorf("detail = removed %v queueable %v words %q (%s)", d.Removed, d.Queueable, d.StatusWords, body)
	}
	if res, err := h.Client.Queue.Add(t.Context(), "proj:gone", ""); err != nil || !res.Refused || res.Reason != wire.ReasonNoOpenTickets {
		t.Errorf("add = %+v, %v", res, err)
	}
}

func TestRemovedEpic_FinishedOffersMergeNotQueue(t *testing.T) {
	t.Parallel()
	assertFinishedRemoved(t, `,"auto-ff-merge":true`, wire.CardActionMerge, "Not queued · ready to merge")
}

func TestRemovedEpic_FinishedInAPRProjectOffersCreatePR(t *testing.T) {
	t.Parallel()
	assertFinishedRemoved(t, `,"delivery":"pr"`, wire.CardActionCreatePR, "Not queued · ready for a PR")
}
