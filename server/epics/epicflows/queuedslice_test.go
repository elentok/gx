package epicflows_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
)

const (
	openSliceMD   = "---\nstatus: open\n---\n"
	finishedSlice = "---\nstatus: done\ncompleted_at: 2026-01-05T10:00:00Z\n---\n"
	mergedSlice   = "---\nstatus: done\ncompleted_at: 2026-01-05T10:00:00Z\nmerged_at: 2026-01-06T10:00:00Z\n---\n"
)

func TestEpicList_QueuedSliceNamesTheFirstQueuedAfterTheCurrent(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		slices [3]string // frontmatter of s, s-2, s-3
		queue  []string
		want   string
	}{
		{"none queued", [3]string{openSliceMD, openSliceMD, openSliceMD}, nil, ""},
		{"only the current queued", [3]string{openSliceMD, openSliceMD, openSliceMD}, []string{"proj:s"}, ""},
		{"current and next queued", [3]string{openSliceMD, openSliceMD, openSliceMD}, []string{"proj:s", "proj:s-2"}, "proj:s-2"},
		{"second finished and unqueued, third queued", [3]string{openSliceMD, finishedSlice, openSliceMD}, []string{"proj:s", "proj:s-3"}, "proj:s-3"},
		{"first merged, second current with nothing after", [3]string{mergedSlice, openSliceMD, openSliceMD}, []string{"proj:s-2"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h, base := rigs.StartEpicDetail(t, func(store string) {
				rigs.WriteEpicFiles(t, store, "d", joinedMapMD("branch", "s", "s-2", "s-3"), nil)
				for i, name := range []string{"s", "s-2", "s-3"} {
					fm := c.slices[i]
					if i > 0 {
						fm = fm[:len(fm)-len("---\n")] + "blocked_by: [" + []string{"s", "s-2"}[i-1] + "]\n---\n"
					}
					status := "open"
					if strings.Contains(fm, "completed_at") {
						status = "done"
					}
					rigs.WriteEpicFiles(t, store, name, fm, map[string]string{"01-a.md": rigs.IssueMD("01", status, "", "A")})
				}
			})
			for _, addr := range c.queue {
				if res, err := h.Client.Queue.Add(t.Context(), addr, ""); err != nil || res.Refused {
					t.Fatalf("queue %s: %v %+v", addr, err, res)
				}
			}
			code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/epics")
			if code != http.StatusOK {
				t.Fatalf("status %d: %s", code, body)
			}
			for _, r := range rigs.GetEpicList(t, code, body).Epics {
				if r.Name == "d" {
					if r.QueuedSlice != c.want {
						t.Errorf("queued_slice = %q, want %q", r.QueuedSlice, c.want)
					}
					return
				}
			}
			t.Fatal("no row for d")
		})
	}
}
