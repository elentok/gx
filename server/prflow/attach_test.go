package prflow_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/git/pr"
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/schema"
)

func attach(t *testing.T, f *rigs.PRFlow, req wire.QueueRequest) wire.QueueResult {
	t.Helper()
	if req.Address == "" {
		req.Address = "proj:epic-a"
	}
	f.Rescan(t)
	res, err := f.H.Server.PR.AttachPR(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func stampEpic(t *testing.T, f *rigs.PRFlow, fields map[string]any) {
	t.Helper()
	if err := epicstamp.StampEpicFields(f.EpicDir(), fields); err != nil {
		t.Fatal(err)
	}
}

// editPR is openPR with one change to the PR.
func editPR(f *rigs.PRFlow, edit func(*ghfake.PR)) {
	openPR(f)
	f.GH.Update(func(s *ghfake.State) { edit(&s.PRs[0]) })
}

// epicFile is epic-a's ticket.md, "" when it has none.
func epicFile(t *testing.T, f *rigs.PRFlow) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.EpicDir(), "ticket.md"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(raw)
}

func wantNothingWritten(t *testing.T, f *rigs.PRFlow, before string) {
	t.Helper()
	if after := epicFile(t, f); after != before {
		t.Errorf("epic file changed:\n%s", after)
	}
	if got := kinds(t, f); len(got) != 0 {
		t.Errorf("activity = %v, want none", got)
	}
}

func TestAttachPRRoute_RefusesAStaleStateAndAdoptsThePR(t *testing.T) {
	f := openRig(t, "")
	openPR(f)
	post := func(state wire.EpicState) wire.QueueResult {
		t.Helper()
		res, err := f.H.Client.Tickets.EpicAttachPR(t.Context(), "proj:epic-a", string(state), false)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := post(wire.EpicStateRunning); !res.Refused || res.Reason != wire.ReasonStale {
		t.Errorf("stale = %+v, want the stale refusal", res)
	}
	if res := post(""); res.State != string(prflow.OutcomeAdopted) {
		t.Fatalf("result = %+v, want adopted", res)
	}
	// The answer is out, so the detail must already hold the PR.
	d, err := f.H.Client.Reads.EpicDetail(t.Context(), "proj:epic-a")
	if err != nil {
		t.Fatal(err)
	}
	if d.PR == nil || d.PR.Number != 5 {
		t.Errorf("detail PR = %+v, want #5", d.PR)
	}
	if e := tickets.LoadEpicAt(f.EpicDir()); e.PRNumber != 5 {
		t.Errorf("pr number = %d, want 5", e.PRNumber)
	}
}

func TestAttach_Refusals(t *testing.T) {
	stamp := func(fields map[string]any) func(*testing.T, *rigs.PRFlow) {
		return func(t *testing.T, f *rigs.PRFlow) { stampEpic(t, f, fields) }
	}
	mergeTicket := func(status schema.Status) func(*testing.T, *rigs.PRFlow) {
		return func(t *testing.T, f *rigs.PRFlow) {
			openPR(f)
			servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "02", "merge",
				servertest.TicketOpts{Type: string(schema.TypeMerge), Status: string(status)})
		}
	}
	cases := []struct {
		name            string
		setup           func(*testing.T, *rigs.PRFlow)
		req             wire.QueueRequest
		reason, message string
	}{
		{name: "not an epic address", req: wire.QueueRequest{Address: "proj"},
			reason: wire.ReasonInvalidAddress, message: "is not an epic address"},
		{name: "unknown epic", req: wire.QueueRequest{Address: "proj:nope"},
			reason: wire.ReasonUnknownTicket, message: "no epic proj:nope"},
		{name: "one-offs", req: wire.QueueRequest{Address: "proj:one-offs"},
			setup: func(t *testing.T, f *rigs.PRFlow) {
				servertest.WriteTicketWith(t, f.Store, "proj", "one-offs", "01", "x", servertest.TicketOpts{})
			},
			reason: wire.ReasonOneOffsEpic, message: "one-offs inbox"},
		{name: "map", setup: stamp(map[string]any{"kind": "map"}),
			reason: wire.ReasonMapEpic, message: "is a map epic"},
		{name: "backlog", setup: stamp(map[string]any{"kind": "backlog"}),
			reason: wire.ReasonBacklogEpic, message: "is a backlog"},
		{name: "initiative", setup: stamp(map[string]any{"kind": "initiative"}),
			reason: wire.ReasonInitiativeEpic, message: "is an Initiative"},
		// status is already set, and a stamp keeps an existing value.
		{name: "draft", setup: func(t *testing.T, f *rigs.PRFlow) {
			if err := epicstamp.OverwriteEpicFields(f.EpicDir(), map[string]any{"status": "draft"}); err != nil {
				t.Fatal(err)
			}
		},
			reason: wire.ReasonEpicDraft, message: "is a draft"},
		{name: "has a PR", setup: stamp(map[string]any{"pr_number": 9, "pr_url": prURL}),
			reason: wire.ReasonHasPR, message: "already has PR #9"},
		{name: "merged", setup: stamp(map[string]any{"merged_at": time.Now().UTC()}),
			reason: wire.ReasonAlreadyMerged, message: "is already merged"},
		{name: "merge delivery", setup: func(t *testing.T, f *rigs.PRFlow) { openPR(f); setProject(t, f, deliveryMerge) },
			reason:  wire.ReasonMergeProject,
			message: "This project merges locally. Switch its delivery to open PRs to attach a PR."},
		{name: "stale state", req: wire.QueueRequest{State: string(wire.EpicStatePROpen)},
			setup:  func(_ *testing.T, f *rigs.PRFlow) { openPR(f) },
			reason: wire.ReasonStale, message: "the page showed " + string(wire.EpicStatePROpen)},
		{name: "open merge ticket", setup: mergeTicket(schema.StatusOpen),
			reason: wire.ReasonMergeTicketOpen, message: "Wait for the merge to finish"},
		{name: "claimed merge ticket", setup: mergeTicket(schema.StatusClaimed),
			reason: wire.ReasonMergeTicketOpen, message: "Wait for the merge to finish"},
		{name: "gh failure", setup: func(_ *testing.T, f *rigs.PRFlow) {
			f.GH.Update(func(s *ghfake.State) { s.LoggedOut = true })
		}, reason: wire.ReasonPROpenFailed, message: "gh auth login"},
		{name: "no PR", reason: wire.ReasonNoPR,
			message: "no PR found for branch epic-a: push it and open the PR on GitHub, then try again"},
		{name: "closed PR", setup: func(_ *testing.T, f *rigs.PRFlow) {
			editPR(f, func(p *ghfake.PR) { p.State = "CLOSED" })
		}, reason: wire.ReasonPRClosed, message: "PR #5 is closed"},
		{name: "wrong base", setup: func(_ *testing.T, f *rigs.PRFlow) {
			editPR(f, func(p *ghfake.PR) { p.Base = "release" })
		}, reason: wire.ReasonWrongBase, message: `PR #5 targets "release"; attach needs a PR into "main"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := openRig(t, "")
			if c.setup != nil {
				c.setup(t, f)
			}
			before := epicFile(t, f)
			res := attach(t, f, c.req)
			if !res.Refused || res.Reason != c.reason || !strings.Contains(res.Message, c.message) {
				t.Fatalf("result = %+v, want %s %q", res, c.reason, c.message)
			}
			wantNothingWritten(t, f, before)
		})
	}
}

// slicedPR is a rig whose epic-a is the Slice after prev, listed on slice-prev,
// with an open PR 5 into base.
func slicedPR(t *testing.T, base string) *rigs.PRFlow {
	t.Helper()
	f := openRig(t, "")
	servertest.WriteTicketWith(t, f.Store, "proj", "prev", "01", "before", servertest.TicketOpts{Status: "done"})
	testutil.WriteFile(t, filepath.Join(f.Store, "proj", "map"), "ticket.md",
		"---\nkind: map\nslices:\n  - epic: prev\n    branch: slice-prev\n  - epic: epic-a\n    branch: epic-a\n---\n")
	editPR(f, func(p *ghfake.PR) { p.Base = base })
	return f
}

func TestAttach_AWrongBaseOnASliceNamesBothAllowedBranches(t *testing.T) {
	f := slicedPR(t, "release")
	res := attach(t, f, wire.QueueRequest{})
	if res.Reason != wire.ReasonWrongBase || !strings.Contains(res.Message, `"main" or "slice-prev"`) {
		t.Fatalf("result = %+v", res)
	}
}

func TestAttach_AdoptsAnOpenPR(t *testing.T) {
	cases := map[string]func(*testing.T) *rigs.PRFlow{
		"trunk base": func(t *testing.T) *rigs.PRFlow {
			f := openRig(t, "")
			openPR(f)
			return f
		},
		"previous Slice base": func(t *testing.T) *rigs.PRFlow { return slicedPR(t, "slice-prev") },
		"stored branch name": func(t *testing.T) *rigs.PRFlow {
			f := openRig(t, "")
			stampEpic(t, f, map[string]any{"branch_name": "feature-x"})
			editPR(f, func(p *ghfake.PR) { p.Head = "feature-x" })
			return f
		},
	}
	for name, rig := range cases {
		t.Run(name, func(t *testing.T) {
			f := rig(t)
			// A blocked open attempt leaves a reason that the adoption clears.
			finishText(t, f, "epic-a", goodText)
			f.Rescan(t)
			f.GH.Update(func(s *ghfake.State) { s.LoggedOut = true })
			open(t, f)
			f.GH.Update(func(s *ghfake.State) { s.LoggedOut = false })

			res := attach(t, f, wire.QueueRequest{State: string(epicState(f))})
			if res.Refused || res.State != string(prflow.OutcomeAdopted) {
				t.Fatalf("result = %+v", res)
			}
			if e := tickets.LoadEpicAt(f.EpicDir()); e.PRNumber != 5 || e.PRURL != prURL {
				t.Errorf("epic pr %d %q", e.PRNumber, e.PRURL)
			}
			es := entriesOf(t, f, prflow.KindPRAdopted)
			if len(es) != 1 || es[0].HeadSHA != "sha1" || es[0].Detail != prURL {
				t.Errorf("adopted entries = %+v", es)
			}
			if r := f.H.Server.PR.PROpenBlock(epicRoot); r != "" {
				t.Errorf("reason %q not cleared", r)
			}
			servertest.WaitFor(t, 10*time.Second, "the kicked watcher to poll the PR", func() bool {
				_, ok := f.H.Server.PR.Watcher().View("proj", "epic-a")
				return ok
			})
		})
	}
}

// writingPRText adds tickets 02 (claimed pr-text, agent running), 03 (open
// pr-text) and 04 (open, another type) to the epic, and returns a reader of the
// statuses of 01 to 04.
func writingPRText(t *testing.T, f *rigs.PRFlow) (statuses func() []string) {
	t.Helper()
	statuses = func() []string {
		byID := map[string]string{}
		for _, tk := range tickets.LoadEpicAt(f.EpicDir()).Tickets {
			byID[tk.Identifier] = tk.Status
		}
		return []string{byID["01"], byID["02"], byID["03"], byID["04"]}
	}
	prText := servertest.TicketOpts{Type: string(schema.TypePRText)}
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "02", "text", prText)
	f.Rescan(t)
	addEpic(t, f, "proj:epic-a")
	servertest.WaitFor(t, 30*time.Second, "the pr-text ticket to be claimed", func() bool {
		return statuses()[1] == string(schema.StatusClaimed)
	})
	if _, err := f.H.Client.Queue.Pause(t.Context()); err != nil {
		t.Fatal(err)
	}
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "03", "text", prText)
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "04", "other", servertest.TicketOpts{})
	return statuses
}

// A cancel without Stop refuses a live claimed ticket, so 02 cancelled means
// its agent was stopped.
var prTextCancelled = []string{"done", "cancelled", "cancelled", "open"}

func TestAttach_CancelsThePRTextTicketsAndTheirAgents(t *testing.T) {
	f := openRig(t, "")
	openPR(f)
	statuses := writingPRText(t, f)

	if res := attach(t, f, wire.QueueRequest{}); res.Refused {
		t.Fatalf("result = %+v", res)
	}
	if got := statuses(); !slices.Equal(got, prTextCancelled) {
		t.Errorf("statuses = %v, want %v", got, prTextCancelled)
	}
}

func TestAttach_AConfirmedMergedPRCancelsThePRTextTickets(t *testing.T) {
	f := openRig(t, "")
	editPR(f, func(p *ghfake.PR) { p.State, p.MergeCommit = "MERGED", "abc" })
	statuses := writingPRText(t, f)
	before := statuses()

	if res := attach(t, f, wire.QueueRequest{}); res.Reason != wire.ReasonConfirmNeeded {
		t.Fatalf("result = %+v", res)
	}
	if got := statuses(); !slices.Equal(got, before) {
		t.Fatalf("statuses = %v before the confirm, want %v", got, before)
	}

	if res := attach(t, f, wire.QueueRequest{Confirm: true}); res.State != string(prflow.OutcomeMerged) {
		t.Fatalf("result = %+v", res)
	}
	if got := statuses(); !slices.Equal(got, prTextCancelled) {
		t.Errorf("statuses = %v, want %v", got, prTextCancelled)
	}
}

func TestAttach_AMergedPRAsksFirst(t *testing.T) {
	f := openRig(t, "")
	editPR(f, func(p *ghfake.PR) { p.State, p.MergeCommit = "MERGED", "abc" })
	var got []pr.HeadPR
	f.H.Server.PR.SetPRMergedHook(func(_ queue.RootRef, p pr.HeadPR) { got = append(got, p) })
	before := epicFile(t, f)

	res := attach(t, f, wire.QueueRequest{})
	if !res.Refused || res.Reason != wire.ReasonConfirmNeeded ||
		res.Message != "This PR is already merged. Mark the epic merged?" {
		t.Fatalf("result = %+v", res)
	}
	wantNothingWritten(t, f, before)
	if len(got) != 0 {
		t.Fatalf("hook calls = %+v before the confirm", got)
	}

	res = attach(t, f, wire.QueueRequest{Confirm: true})
	if res.Refused || res.State != string(prflow.OutcomeMerged) || len(got) != 1 || got[0].Number != 5 {
		t.Fatalf("result = %+v, hook calls = %+v", res, got)
	}
}

func TestAttach_AConfirmedOpenPRIsAdopted(t *testing.T) {
	f := openRig(t, "")
	openPR(f)
	if res := attach(t, f, wire.QueueRequest{Confirm: true}); res.State != string(prflow.OutcomeAdopted) {
		t.Fatalf("result = %+v", res)
	}
}

// What the project does for a PR it opened holds for an attached one.
func TestAttach_TheAttachedPRIsFollowedThrough(t *testing.T) {
	attached := func(t *testing.T, edit func(*ghfake.PR)) *rigs.PRFlow {
		t.Helper()
		f := openRig(t, "")
		editPR(f, edit)
		if res := attach(t, f, wire.QueueRequest{}); res.State != string(prflow.OutcomeAdopted) {
			t.Fatalf("result = %+v", res)
		}
		f.Rescan(t)
		return f
	}
	t.Run("a conflict rebases the branch", func(t *testing.T) {
		f := attached(t, func(p *ghfake.PR) { p.Mergeable = "CONFLICTING" })
		servertest.RunGitIn(t, f.Origin.Local, "push", "-q", "origin", "epic-a")
		f.CommitOn(t, "main", "trunk.txt", "trunk\n")
		f.Tick(t)
		f.AssertRebased(t)
	})
	t.Run("a merge on GitHub marks the epic merged", func(t *testing.T) {
		f := attached(t, func(*ghfake.PR) {})
		f.Origin.SimulateSquashMerge("epic-a")
		f.Tick(t)
		if tickets.LoadEpicAt(f.EpicDir()).MergedAt.IsZero() {
			t.Error("epic not marked merged")
		}
	})
	t.Run("a switch to merge delivery keeps PR open", func(t *testing.T) {
		f := attached(t, func(*ghfake.PR) {})
		setProject(t, f, deliveryMerge)
		f.Tick(t)
		// Merge is offered in Awaiting merge only.
		wantState(t, f, wire.EpicStatePROpen)
	})
}
