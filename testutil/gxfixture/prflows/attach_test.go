package prflows

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
)

// attachPR calls the route of `server epics attach-pr`.
func (r *running) attachPR(t *testing.T, address string, confirm bool) wire.QueueResult {
	t.Helper()
	res, err := r.api().Tickets.EpicAttachPR(t.Context(), address, "", confirm)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (r *running) wantAttachRefused(t *testing.T, address, message string) {
	t.Helper()
	if res := r.attachPR(t, address, false); !res.Refused || !strings.Contains(res.Message, message) {
		t.Errorf("attach-pr %s = %+v, want a refusal with %q", address, res, message)
	}
}

func (r *running) wantAttached(t *testing.T, address string, confirm bool) {
	t.Helper()
	res := r.attachPR(t, address, confirm)
	write(t, res, nil)
}

// handPR is a PR a person opened by hand: it replaces the fake gh's PRs.
func (r *running) handPR(t *testing.T, head, base, state string) {
	t.Helper()
	r.ghState(t, func(s *ghfake.State) {
		s.PRs = []ghfake.PR{{
			Number: spec.PRFlowNumber, URL: spec.PRFlowURL, Head: head, Base: base,
			State: state, HeadSHA: "sha1", Mergeable: "MERGEABLE",
		}}
	})
}

func (r *running) offersAttach(t *testing.T, address string) bool {
	t.Helper()
	return slices.Contains(kinds(r.detail(t, address).PRActions), wire.CardActionAttachPR)
}

// Large: the verb, the fake gh and the detail JSON only meet in a real server.
func TestPRFlow_AttachPRRefusesThenAdoptsAnOpenPR(t *testing.T) {
	t.Parallel()
	r := startImplemented(t, "pr-flow-awaiting")
	got := kinds(r.detail(t, stageEpic).PRActions)
	if !slices.Contains(got, wire.CardActionCreatePR) || !slices.Contains(got, wire.CardActionAttachPR) {
		t.Errorf("detail actions = %v, want Create PR and Attach PR", got)
	}
	r.wantAttachRefused(t, stageEpic, "no PR found for branch "+spec.PRFlowEpic)
	r.handPR(t, spec.PRFlowEpic, "main", "CLOSED")
	r.wantAttachRefused(t, stageEpic, "is closed")

	// Paused, so the PR text ticket is still open when the PR is attached.
	res, err := r.api().Queue.Pause(t.Context())
	write(t, res, err)
	r.createPR(t)
	r.wantTicket(t, "10", "open")
	r.handPR(t, spec.PRFlowEpic, "main", "OPEN")
	r.wantAttached(t, stageEpic, false)

	r.wantTicket(t, "10", "cancelled")
	d := r.detail(t, stageEpic)
	if d.PR == nil || d.PR.Number != spec.PRFlowNumber || d.PR.URL != spec.PRFlowURL {
		t.Errorf("detail PR = %+v, want #%d at %s", d.PR, spec.PRFlowNumber, spec.PRFlowURL)
	}
	if !slices.ContainsFunc(d.PRActivity, func(e wire.PRActivityEntry) bool { return e.Text == "Existing PR adopted" }) {
		t.Errorf("activity = %+v, want an adopted entry", d.PRActivity)
	}
	r.Stop(t)
}

// Large: only a real watcher shows that an attached PR is polled like an opened one.
func TestPRFlow_AnAttachedPRIsFollowedToMerged(t *testing.T) {
	t.Parallel()
	r := startImplemented(t, "pr-flow-awaiting")
	r.handPR(t, spec.PRFlowEpic, "main", "OPEN")
	r.wantAttached(t, stageEpic, false)

	r.ghState(t, func(s *ghfake.State) { s.PRs[0].Mergeable = "CONFLICTING" })
	r.nextPoll(t)
	r.waitFor(t, "a PR rebase ticket", func() bool {
		return slices.ContainsFunc(r.epics(t)[spec.PRFlowEpic].Tickets, func(tk tickets.Ticket) bool { return tk.Type == "merge" })
	})

	r.ghState(t, func(s *ghfake.State) { s.PRs[0].State = "MERGED" })
	r.nextPoll(t)
	r.waitFor(t, "a merged epic", func() bool { return !r.prFlowRow(t).MergedAt.IsZero() })
	r.Stop(t)
}

// Large: the delivery setting is read by the running server, not by the rule alone.
func TestPRFlow_SwitchingToMergeDeliveryKeepsAnAttachedPROpen(t *testing.T) {
	t.Parallel()
	r := startImplemented(t, "pr-flow-awaiting")
	r.handPR(t, spec.PRFlowEpic, "main", "OPEN")
	r.wantAttached(t, stageEpic, false)

	res, err := r.api().Admin.SetSettings(t.Context(), ops.SettingsWriteRequest{
		Project: "demo",
		Changes: []ops.SettingChange{{Key: "delivery", Value: json.RawMessage(`"merge"`)}},
	})
	if err != nil || res.Refused {
		t.Fatalf("set delivery = %+v, %v", res, err)
	}
	r.nextPoll(t)
	r.waitState(t, wire.EpicStatePROpen)
	row := r.prFlowRow(t)
	got := append(kinds(row.Actions), kinds(r.detail(t, stageEpic).PRActions)...)
	if row.State != wire.EpicListPROpen || slices.Contains(got, wire.CardActionMerge) {
		t.Errorf("row state = %q, actions = %v; want PR open and no Merge", row.State, got)
	}
	r.Stop(t)
}

// Large: the confirm travels through the verb's flag to the server's merge stamp.
func TestPRFlow_AttachingAMergedPRNeedsConfirmation(t *testing.T) {
	t.Parallel()
	r := startImplemented(t, "pr-flow-awaiting")
	r.handPR(t, spec.PRFlowEpic, "main", "MERGED")

	res := r.attachPR(t, stageEpic, false)
	if !res.Refused || res.Reason != wire.ReasonConfirmNeeded {
		t.Fatalf("attach-pr = %+v, want a confirmation", res)
	}
	if e := r.epics(t)[spec.PRFlowEpic]; !e.MergedAt.IsZero() || e.PRNumber != 0 {
		t.Errorf("before the confirm: merged %v, PR %d; want neither", e.MergedAt, e.PRNumber)
	}

	r.wantAttached(t, stageEpic, true)
	r.waitFor(t, "a merged epic", func() bool { return !r.prFlowRow(t).MergedAt.IsZero() })
	r.Stop(t)
}

// Large: the project's delivery reaches both the detail and the verb from config.
func TestPRFlow_AMergeProjectHasNoAttachPR(t *testing.T) {
	t.Parallel()
	r := start(t, "pr-flow-merge-project")
	address := r.prFlowRow(t).Address
	if r.offersAttach(t, address) {
		t.Error("the detail offers Attach PR in a merge project")
	}
	r.wantAttachRefused(t, address, "This project merges locally. Switch its delivery to open PRs to attach a PR.")
	r.Stop(t)
}

// Large: each epic kind is read from seeded files by the real server.
func TestPRFlow_AttachPRIsOfferedByEpicKind(t *testing.T) {
	t.Parallel()
	r := start(t, "pr-flow-attach-kinds")
	if !r.offersAttach(t, "demo:running") {
		t.Errorf("running: actions = %+v, want Attach PR", r.detail(t, "demo:running").PRActions)
	}
	for _, name := range []string{tickets.OneOffsEpic, "a-map", "a-backlog", "an-initiative", "a-draft", "a-merged", "has-pr"} {
		if r.offersAttach(t, "demo:"+name) {
			t.Errorf("%s: the detail offers Attach PR", name)
		}
	}
	for _, name := range []string{"merge-open", "merge-claimed"} {
		r.wantAttachRefused(t, "demo:"+name, "Wait for the merge to finish")
	}
	r.Stop(t)
}

// Large: the allowed base comes from the server's Slice order and real Trunk.
func TestPRFlow_ALaterSliceAttachesOnlyAnAllowedBase(t *testing.T) {
	t.Parallel()
	r := start(t, "pr-flow-later-slice")
	r.handPR(t, "search-box", "other", "OPEN")
	r.wantAttachRefused(t, "demo:search-box", `attach needs a PR into "main" or "search-index"`)

	r.handPR(t, "search-box", "search-index", "OPEN")
	r.wantAttached(t, "demo:search-box", false)
	if got := r.epics(t)["search-box"].PRNumber; got != spec.PRFlowNumber {
		t.Errorf("search-box PR = %d, want %d", got, spec.PRFlowNumber)
	}
	r.Stop(t)
}

// Large: the card data of a merged epic is assembled by the real server.
func TestPRFlow_AMergedEpicKeepsItsPRCard(t *testing.T) {
	t.Parallel()
	r := start(t, "pr-flow-merged-pr")
	d := r.detail(t, "demo:ticket-search")
	if d.PR == nil || d.PR.Number != spec.PRFlowNumber || len(d.PRActivity) != 3 {
		t.Errorf("pr = %+v, activity = %+v; want #%d with 3 entries", d.PR, d.PRActivity, spec.PRFlowNumber)
	}
	r.Stop(t)
}
