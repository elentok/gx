package promptflows_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
)

// mapCase is one Design map in the readiness store: its design step, the
// status of its impl epic and a tweak made once the server is up.
type mapCase struct {
	name, step, implStatus string
	base                   string
	setup                  func(t *testing.T, h *servertest.Harness, store string)
	wantReason             string // substring of the reason; "" is ready
}

func writeMapCase(t *testing.T, store string, c mapCase) {
	t.Helper()
	dir := filepath.Join(store, "proj", c.name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ticket.md"), []byte("---\nkind: map\ndesign_step: "+c.step+"\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	servertest.WriteTicketWith(t, store, "proj", c.name+"-impl", "01", "first", servertest.TicketOpts{Base: c.base})
	implMD := "---\nstatus: " + c.implStatus + "\n---\n\n# " + c.name + "-impl\n"
	if err := os.WriteFile(filepath.Join(store, "proj", c.name+"-impl", "ticket.md"), []byte(implMD), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAutoQueueNotReady_OneReasonPerFailingCondition(t *testing.T) {
	t.Parallel()
	cases := []mapCase{
		{name: "ready", step: "branch", implStatus: "open"},
		{name: "based", step: "branch", implStatus: "open", base: "other", wantReason: ""},
		{name: "done-step", step: "done", implStatus: "open", wantReason: "not at the Branch step"},
		{name: "spec-step", step: "spec", implStatus: "open", wantReason: "not at the Branch step"},
		{name: "held", step: "branch", implStatus: "open", wantReason: "held",
			setup: func(t *testing.T, h *servertest.Harness, _ string) {
				if err := h.Server.Workspaces().Hold("proj:held"); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "drafty", step: "branch", implStatus: "draft", wantReason: "is a draft"},
		{name: "closed", step: "branch", implStatus: "done", wantReason: "is not open"},
		{name: "queued", step: "branch", implStatus: "open", wantReason: "already queued",
			setup: func(t *testing.T, h *servertest.Harness, _ string) {
				if res, err := h.Server.Prompt().QueueEpic("proj", "queued-impl"); err != nil || res.Refused {
					t.Fatalf("queue = %+v, %v", res, err)
				}
			}},
		{name: "ran", step: "branch", implStatus: "open", wantReason: "already run",
			setup: func(t *testing.T, _ *servertest.Harness, store string) {
				ev := runlog.Event{Time: time.Now(), Type: string(events.IterationStarted), Ticket: "01"}
				if err := runlog.AppendEvent(filepath.Join(store, "proj"), "ran-impl", ev); err != nil {
					t.Fatal(err)
				}
			}},
	}
	store := t.TempDir()
	for _, c := range cases {
		writeMapCase(t, store, c)
	}
	h := servertest.StartWithStore(t, store)
	for _, c := range cases {
		if c.setup != nil {
			c.setup(t, h, store)
		}
	}
	for _, c := range cases {
		got, err := h.Server.Prompt().AutoQueueNotReady("proj", c.name)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if (c.wantReason == "") != (got == "") || !strings.Contains(got, c.wantReason) {
			t.Errorf("%s: reason = %q, want it to contain %q", c.name, got, c.wantReason)
		}
	}
}

func TestQueueEpic_QueuesThroughTheQueueAndReturnsItsRefusal(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	writeMapCase(t, store, mapCase{name: "ok", step: "branch", implStatus: "open"})
	writeMapCase(t, store, mapCase{name: "drafty", step: "branch", implStatus: "draft"})
	h := servertest.StartWithStore(t, store)
	p := h.Server.Prompt()

	if res, err := p.QueueEpic("proj", "drafty-impl"); err != nil || !res.Refused || res.Reason != wire.ReasonEpicDraft {
		t.Errorf("queue draft = %+v, %v, want the queue's draft refusal", res, err)
	}
	if res, err := p.QueueEpic("proj", "ok-impl"); err != nil || res.Refused {
		t.Fatalf("queue ok = %+v, %v", res, err)
	}
	if got, _ := p.AutoQueueNotReady("proj", "ok"); !strings.Contains(got, "already queued") {
		t.Errorf("after queuing, reason = %q, want already queued", got)
	}
}

func TestNewestDesignSession_TheNewestOneDecidesLiveOrExited(t *testing.T) {
	t.Parallel()
	h, ctx, _, first, _, _ := startGrillingSessionIn(t, "proj:map", storeWithMapStep(t, "spec"))
	p := h.Server.Prompt()
	newest := func() string {
		t.Helper()
		s, ok, err := p.NewestDesignSession("proj", "map")
		if err != nil || !ok {
			t.Fatalf("newest = %+v, %v, %v", s, ok, err)
		}
		return s.ID
	}
	res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind), Ticket: "proj:map"})
	if err != nil || res.Session == nil {
		t.Fatalf("second create = %+v, %v", res, err)
	}
	second := res.Session.ID
	if got := newest(); got != second {
		t.Errorf("both live: newest = %s, want the second %s", got, second)
	}
	if r, err := h.Client.Sessions.Stop(ctx, second); err != nil || r.Refused {
		t.Fatalf("stop second = %+v, %v", r, err)
	}
	if got := newest(); got != first {
		t.Errorf("second exited: newest = %s, want the live first %s", got, first)
	}
	if r, err := h.Client.Sessions.Stop(ctx, first); err != nil || r.Refused {
		t.Fatalf("stop first = %+v, %v", r, err)
	}
	if got := newest(); got != first {
		t.Errorf("both exited: newest = %s, want the last to exit, %s", got, first)
	}
}

// sliceSpec is one Slice epic of a multi-Slice Design in a test store.
type sliceSpec struct {
	name, status string
	blockedBy    []string
}

// writeSlicedMap writes the Design `map` at the Branch step with the given
// Slices, in list order. A status of "missing" lists the Slice without an epic.
func writeSlicedMap(t *testing.T, store string, specs ...sliceSpec) {
	t.Helper()
	dir := filepath.Join(store, "proj", "map")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("---\nkind: map\ndesign_step: branch\nslices:\n")
	for _, s := range specs {
		fmt.Fprintf(&b, "  - epic: %s\n    branch: %s\n", s.name, s.name)
	}
	b.WriteString("---\n")
	if err := os.WriteFile(filepath.Join(dir, "ticket.md"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, s := range specs {
		if s.status == "missing" {
			continue
		}
		servertest.WriteTicketWith(t, store, "proj", s.name, "01", "first", servertest.TicketOpts{})
		md := "---\nstatus: " + s.status + "\n"
		if len(s.blockedBy) > 0 {
			md += "blocked_by: [" + strings.Join(s.blockedBy, ", ") + "]\n"
		}
		md += "---\n\n# " + s.name + "\n"
		if err := os.WriteFile(filepath.Join(store, "proj", s.name, "ticket.md"), []byte(md), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// writePlannedMap is writeSlicedMap for a Design with no Slice list, whose
// manifest plans map-impl-1 and map-impl-2.
func writePlannedMap(t *testing.T, store, secondStatus string) {
	t.Helper()
	writeSlicedMap(t, store, sliceSpec{name: "map-impl-1", status: "open"}, sliceSpec{name: "map-impl-2", status: secondStatus})
	dir := filepath.Join(store, "proj", "map")
	if err := os.WriteFile(filepath.Join(dir, "ticket.md"), []byte("---\nkind: map\ndesign_step: branch\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rigs.WritePlannedSplit(t, dir, "map")
}

func TestAutoQueueNotReady_AMissingPlannedSliceNamesItself(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	writePlannedMap(t, store, "missing")
	h := servertest.StartWithStore(t, store)
	got, err := h.Server.Prompt().AutoQueueNotReady("proj", "map")
	if err != nil {
		t.Fatal(err)
	}
	if want := "there is no map-impl-2 epic"; !strings.Contains(got, want) {
		t.Errorf("reason = %q, want it to contain %q", got, want)
	}
}

func TestAutoQueueNotReady_AnyUnreadySliceNamesItself(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		second    string // status of the second Slice
		firstDone bool   // the first Slice's ticket is done
		setup     func(t *testing.T, h *servertest.Harness, store string)
		want      string
	}{
		"ready":   {second: "open"},
		"draft":   {second: "draft", want: "two-part-2 is a draft"},
		"closed":  {second: "done", want: "two-part-2 is not open"},
		"missing": {second: "missing", want: "there is no two-part-2 epic"},
		"queued": {second: "open", want: "two-part-2 is already queued", firstDone: true,
			setup: func(t *testing.T, h *servertest.Harness, _ string) {
				if res, err := h.Server.Prompt().QueueEpic("proj", "two-part-2"); err != nil || res.Refused {
					t.Fatalf("queue = %+v, %v", res, err)
				}
			}},
		"ran": {second: "open", want: "two-part-2 has already run",
			setup: func(t *testing.T, _ *servertest.Harness, store string) {
				ev := runlog.Event{Time: time.Now(), Type: string(events.IterationStarted), Ticket: "01"}
				if err := runlog.AppendEvent(filepath.Join(store, "proj"), "two-part-2", ev); err != nil {
					t.Fatal(err)
				}
			}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			writeSlicedMap(t, store, sliceSpec{name: "two-impl", status: "open"}, sliceSpec{name: "two-part-2", status: c.second})
			if c.firstDone {
				// A later Slice can only be queued once the one before it is finished.
				servertest.WriteTicketWith(t, store, "proj", "two-impl", "01", "first", servertest.TicketOpts{Status: "done"})
			}
			h := servertest.StartWithStore(t, store)
			if c.setup != nil {
				c.setup(t, h, store)
			}
			got, err := h.Server.Prompt().AutoQueueNotReady("proj", "map")
			if err != nil {
				t.Fatal(err)
			}
			if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
				t.Errorf("reason = %q, want it to contain %q", got, c.want)
			}
		})
	}
}

func TestAutoQueueNotReady_ABlockedByCycleNamesOnlyTheSlicesOnIt(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	writeSlicedMap(t, store,
		sliceSpec{name: "a", status: "open", blockedBy: []string{"b"}},
		sliceSpec{name: "b", status: "open", blockedBy: []string{"proj:a"}},
		sliceSpec{name: "c", status: "open", blockedBy: []string{"a"}},
	)
	h := servertest.StartWithStore(t, store)
	got, err := h.Server.Prompt().AutoQueueNotReady("proj", "map")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "cycle") || !strings.HasSuffix(got, "a, b") {
		t.Errorf("reason = %q, want a cycle naming exactly a and b", got)
	}
}
