package ticketops_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/mockapprove"
	"github.com/elentok/gx/tickets/ticketlog"
)

const approveTarget = "proj:epic-a/01"

type approveFix struct {
	h       *servertest.Harness
	path    string
	repo    string
	baseReq mockapprove.Request
}

func newApproveFix(t *testing.T) approveFix {
	t.Helper()
	store, repo := t.TempDir(), t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "01", "target", servertest.TicketOpts{Type: "implement", Status: "open"})
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "02", "closed", servertest.TicketOpts{Type: "implement", Status: "done"})
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "03", "open", servertest.TicketOpts{Type: "implement", Status: "open"})
	servertest.SetProjectRepo(t, store, "proj", repo)
	// ref.ProjectDir is the project's directory in the ticket store.
	if err := os.WriteFile(filepath.Join(store, "proj", "spec.md"), []byte("# Spec\n\n## Known gap\n\ntext\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return approveFix{
		h:    servertest.StartWithStore(t, store),
		path: filepath.Join(store, "proj", "epic-a", "issues", "01-target.md"),
		repo: repo,
		baseReq: mockapprove.Request{
			Address: approveTarget, Mock: "/m/a.html", State: "default", Part: "badge", Property: "color",
		},
	}
}

func (f approveFix) approve(t *testing.T, mut func(*mockapprove.Request)) wire.QueueResult {
	t.Helper()
	req := f.baseReq
	mut(&req)
	res, err := f.h.Client.Tickets.MockApprove(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// wrote reports the approval lines and mock.approval events on the target.
func (f approveFix) wrote(t *testing.T) (lines, events int) {
	t.Helper()
	raw, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if _, after, ok := strings.Cut(string(raw), "## Mock approvals"); ok {
		lines = strings.Count(after, "\n- ")
	}
	for _, e := range askLog(t, f.path) {
		if e.Type == ticketlog.EventMockApproval {
			events++
		}
	}
	return lines, events
}

func (f approveFix) wantWrote(t *testing.T, lines, events int) {
	t.Helper()
	if l, e := f.wrote(t); l != lines || e != events {
		t.Errorf("lines, events = %d, %d; want %d, %d", l, e, lines, events)
	}
}

func TestMockApprove_ResolvedCitationsWriteOneLineAndOneEvent(t *testing.T) {
	t.Parallel()
	tests := map[string]func(*mockapprove.Request){
		"closed ticket": func(r *mockapprove.Request) { r.CiteTicket = "proj:epic-a/02" },
		"spec heading":  func(r *mockapprove.Request) { r.CiteSpec, r.CiteHeading = "spec.md", "Known gap" },
	}
	for name, mut := range tests {
		t.Run(name, func(t *testing.T) {
			f := newApproveFix(t)
			if res := f.approve(t, mut); res.Refused {
				t.Fatalf("refused: %+v", res)
			}
			f.wantWrote(t, 1, 1)
		})
	}
}

func TestMockApprove_UnresolvedCitationIsRefusedAndWritesNothing(t *testing.T) {
	t.Parallel()
	tests := map[string]func(*mockapprove.Request){
		"missing ticket":  func(r *mockapprove.Request) { r.CiteTicket = "proj:epic-a/99" },
		"open ticket":     func(r *mockapprove.Request) { r.CiteTicket = "proj:epic-a/03" },
		"missing heading": func(r *mockapprove.Request) { r.CiteSpec, r.CiteHeading = "spec.md", "Nope" },
		"missing spec":    func(r *mockapprove.Request) { r.CiteSpec, r.CiteHeading = "gone.md", "Spec" },
		"no citation":     func(r *mockapprove.Request) {},
	}
	for name, mut := range tests {
		t.Run(name, func(t *testing.T) {
			f := newApproveFix(t)
			res := f.approve(t, mut)
			if !res.Refused || res.Reason != mockapprove.ReasonCitation {
				t.Fatalf("result = %+v", res)
			}
			f.wantWrote(t, 0, 0)
		})
	}
}

func TestMockApprove_MissingFieldsNameTheFirstInOrder(t *testing.T) {
	t.Parallel()
	// Each case blanks its flag and every later one.
	tests := []struct {
		flag string
		mut  func(*mockapprove.Request)
	}{
		{"--mock", func(r *mockapprove.Request) { r.Mock, r.State, r.Part, r.Property = "", "", "", "" }},
		{"--state", func(r *mockapprove.Request) { r.State, r.Part, r.Property = "", "", "" }},
		{"--part", func(r *mockapprove.Request) { r.Part, r.Property = "", "" }},
		{"--property", func(r *mockapprove.Request) { r.Property = "" }},
	}
	for _, c := range tests {
		t.Run(c.flag, func(t *testing.T) {
			t.Parallel()
			f := newApproveFix(t)
			// Repeated because a random order can name the right flag by chance.
			for range 50 {
				res := f.approve(t, c.mut)
				if want := c.flag + " is required"; !res.Refused || res.Reason != mockapprove.ReasonFields || res.Message != want {
					t.Fatalf("result = %+v, want message %q", res, want)
				}
			}
			f.wantWrote(t, 0, 0)
		})
	}
}

func TestMockApprove_TargetWithTrackedRunIsRefused(t *testing.T) {
	t.Parallel()
	f := newApproveFix(t)
	f.h.Server.Registry().PutRun("proj:epic-a", runs.Run{Address: approveTarget, Runner: "pty", Session: agentrunner.Session{ID: "p1", SessionID: "native-1"}})
	res := f.approve(t, func(r *mockapprove.Request) { r.CiteTicket = "proj:epic-a/02" })
	if !res.Refused || res.Reason != mockapprove.ReasonRunning || !strings.Contains(res.Message, "cannot tell") {
		t.Fatalf("result = %+v", res)
	}
	f.wantWrote(t, 0, 0)
}

func TestMockApprove_CallerSession(t *testing.T) {
	t.Parallel()
	f := newApproveFix(t)
	f.h.Server.Registry().PutRun("proj:epic-a", runs.Run{Address: "proj:epic-a/03", Runner: "pty", Session: agentrunner.Session{ID: "p1", SessionID: "native-3"}})
	cite := func(caller string) func(*mockapprove.Request) {
		return func(r *mockapprove.Request) { r.CiteTicket, r.CallerSession = "proj:epic-a/02", caller }
	}

	res := f.approve(t, cite("native-3"))
	if !res.Refused || res.Reason != mockapprove.ReasonCaller {
		t.Fatalf("session of another ticket's run: %+v", res)
	}
	f.wantWrote(t, 0, 0)

	if res := f.approve(t, cite("")); res.Refused {
		t.Fatalf("an unreadable caller id alone refused: %+v", res)
	}
	f.wantWrote(t, 1, 1)
}
