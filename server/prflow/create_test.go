package prflow_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/sliceorder"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
)

func createPR(t *testing.T, f *rigs.PRFlow) wire.QueueResult {
	t.Helper()
	res, err := f.H.Client.Tickets.EpicCreatePR(context.Background(), "proj:epic-a")
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func setProject(t *testing.T, f *rigs.PRFlow, extra string) {
	t.Helper()
	if err := servertest.WriteProjectRepo(f.Store, "proj", f.Origin.Local, extra); err != nil {
		t.Fatal(err)
	}
	// The project file is read as of the last store scan.
	f.Rescan(t)
}

func TestCreatePR_WithAFinishedTextOpensThePRAndQueuesNothing(t *testing.T) {
	f := openRig(t, goodText)
	if res := createPR(t, f); res.Refused || res.State != string(prflow.OutcomeOpened) {
		t.Fatalf("result = %+v", res)
	}
	if e := tickets.LoadEpicAt(f.EpicDir()); e.PRNumber == 0 || e.PRURL == "" {
		t.Errorf("epic not stamped: %d %q", e.PRNumber, e.PRURL)
	}
	if creates(f) != 1 {
		t.Errorf("pr create calls = %d", creates(f))
	}
	if n := queuedItems(t, f); n != 0 {
		t.Errorf("queue holds %d items, want none", n)
	}
}

// The watcher opens a finished text on its own, so Create PR can arrive while
// that push is still running. Two pushes of one branch lose on the ref lock.
func TestCreatePR_WaitsForAnOpenAlreadyPushing(t *testing.T) {
	f := openRig(t, goodText)
	dir := t.TempDir()
	pushes, release := filepath.Join(dir, "pushes"), filepath.Join(dir, "release")
	// Bounded, so a failed test leaves no shell behind.
	hook := "#!/bin/sh\necho x >> '" + pushes + "'\n" +
		"n=0\nwhile [ ! -f '" + release + "' ] && [ $n -lt 1500 ]; do sleep 0.02; n=$((n+1)); done\n"
	if err := os.WriteFile(filepath.Join(f.Origin.Bare, "hooks", "update"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	pushCount := func() int {
		raw, _ := os.ReadFile(pushes)
		return strings.Count(string(raw), "x")
	}
	var results [2]wire.QueueResult
	var errs [2]error
	var wg sync.WaitGroup
	create := func(i int) {
		wg.Go(func() {
			results[i], errs[i] = f.H.Client.Tickets.EpicCreatePR(context.Background(), "proj:epic-a")
		})
	}
	create(0)
	if !testutil.Poll(20*time.Second, 10*time.Millisecond, func() bool { return pushCount() == 1 }) {
		t.Fatal("the first push did not start")
	}
	create(1)
	// Nothing tells when the second call is waiting, so give its push time to show.
	testutil.Poll(2*time.Second, 10*time.Millisecond, func() bool { return pushCount() > 1 })
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	wg.Wait()

	if errs[0] != nil || errs[1] != nil {
		t.Fatal(errs)
	}
	if results[0].State != string(prflow.OutcomeOpened) || results[1].Reason != wire.ReasonHasPR {
		t.Errorf("results = %+v, want opened, then already has a PR", results)
	}
	if pushCount() != 1 || creates(f) != 1 {
		t.Errorf("pushes = %d, pr create calls = %d, want one of each", pushCount(), creates(f))
	}
}

func TestCreatePR_MergeProjectIsRefusedBeforeThePRTextStarts(t *testing.T) {
	f := openRig(t, "")
	setProject(t, f, `,"delivery":"merge"`)
	res := createPR(t, f)
	if !res.Refused || res.Reason != wire.ReasonMergeProject || !strings.Contains(res.Message, "merges locally") {
		t.Fatalf("result = %+v, want the merge-project refusal", res)
	}
	if n := len(prTextTickets(f)); n != 0 {
		t.Errorf("pr-text tickets = %d, want none", n)
	}
	if n := queuedItems(t, f); n != 0 {
		t.Errorf("queue holds %d items, want none", n)
	}
}

// writingRig has a complete epic with no PR text, so Create PR starts a pr-text
// ticket, behind a paused queue that already holds another epic.
func writingRig(t *testing.T) *rigs.PRFlow {
	t.Helper()
	f := openRig(t, "")
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-b", "01", "other", servertest.TicketOpts{})
	f.Rescan(t)
	if _, err := f.H.Client.Queue.Pause(t.Context()); err != nil {
		t.Fatal(err)
	}
	addEpic(t, f, "proj:epic-b")
	return f
}

func addEpic(t *testing.T, f *rigs.PRFlow, addr string) {
	t.Helper()
	if res, err := f.H.Client.Queue.Add(t.Context(), addr, ""); err != nil || res.Refused {
		t.Fatalf("add %s: %+v, %v", addr, res, err)
	}
}

func queuedAddresses(t *testing.T, f *rigs.PRFlow) (out []string) {
	t.Helper()
	items, err := f.H.Client.Queue.Items(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		out = append(out, it.Address)
	}
	return out
}

func TestCreatePR_StartsThePRTextWithTheEpicFirstInTheQueue(t *testing.T) {
	for name, removed := range map[string]bool{"never queued": false, "removed": true} {
		t.Run(name, func(t *testing.T) {
			f := writingRig(t)
			if removed {
				removeEpic(t, f)
			}
			if res := createPR(t, f); res.Refused || res.State != string(prflow.OutcomeWriting) {
				t.Fatalf("result = %+v", res)
			}
			if got, want := queuedAddresses(t, f), []string{"proj:epic-a", "proj:epic-b"}; !slices.Equal(got, want) {
				t.Errorf("queue = %v, want %v", got, want)
			}
			if f.H.Server.Queue().Removed(epicRoot) {
				t.Error("the removed mark stayed")
			}
			if n := len(prTextTickets(f)); n != 1 {
				t.Errorf("pr-text tickets = %d, want 1", n)
			}
		})
	}
}

func TestCreatePR_LeavesAQueuedEpicWhereItIs(t *testing.T) {
	f := writingRig(t)
	// The running text ticket is the open ticket that lets the epic be queued.
	if _, _, err := prflow.StartPRText(f.EpicDir(), prflow.TextJob{Epic: "proj:epic-a"}); err != nil {
		t.Fatal(err)
	}
	f.Rescan(t)
	addEpic(t, f, "proj:epic-a")
	if res := createPR(t, f); res.Refused {
		t.Fatalf("result = %+v", res)
	}
	if got, want := queuedAddresses(t, f), []string{"proj:epic-b", "proj:epic-a"}; !slices.Equal(got, want) {
		t.Errorf("queue = %v, want %v", got, want)
	}
}

func TestCreatePRAndTryAgain_ASliceOrderRefusalWritesNothing(t *testing.T) {
	for name, call := range map[string]func(t *testing.T, f *rigs.PRFlow) wire.QueueResult{
		"create": createPR, "try again": tryAgain,
	} {
		t.Run(name, func(t *testing.T) {
			f := openRig(t, "")
			servertest.WriteTicketWith(t, f.Store, "proj", "prev", "01", "before", servertest.TicketOpts{})
			rigs.WriteSlicedDesign(t, f.Store, "proj", "prev", "epic-a")
			if name == "try again" {
				pauseOnPRText(t, f)
			}
			f.Rescan(t)
			res := call(t, f)
			if !res.Refused || res.Reason != sliceorder.ReasonSliceOrder || !strings.Contains(res.Message, "proj:prev") {
				t.Fatalf("result = %+v, want a Slice order refusal", res)
			}
			if n := len(prTextTickets(f)); n != 0 {
				t.Errorf("pr-text tickets = %d, want none", n)
			}
			if n := len(entriesOf(t, f, prflow.KindTryAgainReset)); n != 0 {
				t.Errorf("reset entries = %d, want none", n)
			}
			if n := queuedItems(t, f); n != 0 {
				t.Errorf("queue holds %d items, want none", n)
			}
		})
	}
}

func pauseOnPRText(t *testing.T, f *rigs.PRFlow) {
	t.Helper()
	fields := map[string]any{"land_block_kind": "pr-text-failed", "land_block_reason": "no Title:"}
	if err := epicstamp.OverwriteEpicFields(f.EpicDir(), fields); err != nil {
		t.Fatal(err)
	}
}

func TestTryAgain_PRTextFailedQueuesTheEpicFirst(t *testing.T) {
	f := writingRig(t)
	pauseOnPRText(t, f)
	f.Rescan(t)
	if res := tryAgain(t, f); res.Refused {
		t.Fatalf("result = %+v", res)
	}
	if got, want := queuedAddresses(t, f), []string{"proj:epic-a", "proj:epic-b"}; !slices.Equal(got, want) {
		t.Errorf("queue = %v, want %v", got, want)
	}
}

func TestTryAgain_CIFailingOnARemovedEpicQueuesItAtTheEnd(t *testing.T) {
	f := writingRig(t)
	removeEpic(t, f)
	if err := epicstamp.OverwriteEpicFields(f.EpicDir(), map[string]any{"land_block_kind": "ci-failing", "land_block_reason": "CI failing: build"}); err != nil {
		t.Fatal(err)
	}
	f.Rescan(t)
	if res := tryAgain(t, f); res.Refused {
		t.Fatalf("result = %+v", res)
	}
	if got, want := queuedAddresses(t, f), []string{"proj:epic-b", "proj:epic-a"}; !slices.Equal(got, want) {
		t.Errorf("queue = %v, want %v", got, want)
	}
}

func TestCreatePR_RefusalsEachHaveAReason(t *testing.T) {
	cases := map[string]struct {
		reason string
		setup  func(t *testing.T, f *rigs.PRFlow)
		addr   string
	}{
		"bad address": {reason: wire.ReasonInvalidAddress, addr: "epic-a"},
		"unknown":     {reason: wire.ReasonUnknownTicket, addr: "proj:nope"},
		"one-off": {reason: wire.ReasonOneOffsEpic, addr: "proj:" + tickets.OneOffsEpic, setup: func(t *testing.T, f *rigs.PRFlow) {
			servertest.WriteTicketWith(t, f.Store, "proj", tickets.OneOffsEpic, "01", "x", servertest.TicketOpts{Status: "done"})
		}},
		"initiative": {reason: wire.ReasonInitiativeEpic, addr: "proj:ini", setup: func(t *testing.T, f *rigs.PRFlow) {
			servertest.WriteTicket(t, f.Store, "proj", "ini", "01", "stray", "")
			if err := os.WriteFile(filepath.Join(f.Store, "proj", "ini", "ticket.md"), []byte("---\nkind: initiative\nstatus: open\n---\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		"incomplete": {reason: wire.ReasonNotComplete, setup: func(t *testing.T, f *rigs.PRFlow) {
			servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "02", "more", servertest.TicketOpts{})
		}},
		"has a PR": {reason: wire.ReasonHasPR, setup: func(t *testing.T, f *rigs.PRFlow) { f.StampPR(t, 9, prURL) }},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := openRig(t, goodText)
			if tc.setup != nil {
				tc.setup(t, f)
			}
			addr := tc.addr
			if addr == "" {
				addr = "proj:epic-a"
			}
			res, err := f.H.Client.Tickets.EpicCreatePR(context.Background(), addr)
			if err != nil || !res.Refused || res.Reason != tc.reason {
				t.Fatalf("res = %+v, err %v; want refusal %s", res, err, tc.reason)
			}
			if creates(f) != 0 {
				t.Error("created a PR")
			}
		})
	}
}

func TestCreatePR_GhFailureIsTheResultNotAPause(t *testing.T) {
	f := openRig(t, goodText)
	f.GH.Update(func(s *ghfake.State) { s.LoggedOut = true })
	res := createPR(t, f)
	if !res.Refused || res.Reason != wire.ReasonPROpenFailed || res.Message == "" {
		t.Fatalf("res = %+v", res)
	}
	if e := tickets.LoadEpicAt(f.EpicDir()); e.MergeBlockKind != "" {
		t.Errorf("epic paused: %q", e.MergeBlockKind)
	}
}

func queuedItems(t *testing.T, f *rigs.PRFlow) int {
	t.Helper()
	items, err := f.H.Client.Queue.Items(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return len(items)
}

func TestCreatePR_QueuesARemovedEpicOnlyWhenTheCallIsAccepted(t *testing.T) {
	gone := map[string]func(t *testing.T, f *rigs.PRFlow){
		"removed, accepted": nil,
		"removed, refused": func(t *testing.T, f *rigs.PRFlow) {
			servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "02", "more", servertest.TicketOpts{})
			f.Rescan(t)
		},
		"removed, gh fails": func(t *testing.T, f *rigs.PRFlow) { f.GH.Update(func(s *ghfake.State) { s.LoggedOut = true }) },
		"never queued":      nil,
	}
	// The text is finished, so the accepted call opens the PR and queues nothing.
	want := map[string]int{}
	for name, setup := range gone {
		t.Run(name, func(t *testing.T) {
			f := openRig(t, goodText)
			if strings.HasPrefix(name, "removed") {
				removeEpic(t, f)
			}
			if setup != nil {
				setup(t, f)
			}
			res := createPR(t, f)
			if res.Refused != (name != "removed, accepted" && name != "never queued") {
				t.Fatalf("result = %+v", res)
			}
			if n := queuedItems(t, f); n != want[name] {
				t.Errorf("queue holds %d items, want %d", n, want[name])
			}
		})
	}
}

func TestWeb_CreatePRChecksTheShownState(t *testing.T) {
	g := rigs.StartPRFlow(t, rigs.PRFlowOpts{Server: []func(*server.Config){func(c *server.Config) { c.WebAddr = "127.0.0.1:0" }}})
	servertest.WriteTicketWith(t, g.Store, "proj", "epic-a", "01", "root", servertest.TicketOpts{Status: "done"})
	servertest.CommitOnBranch(t, g.Origin.Local, "epic-a")
	hs, err := g.H.Client.Handshake(t.Context())
	if err != nil || hs.WebURL == "" {
		t.Fatalf("web_url = %q, err %v", hs.WebURL, err)
	}
	cookie := servertest.Login(t, g.H.StateDir, hs.WebURL)
	post := func(state string) (int, string) {
		body := `{"address":"proj:epic-a","state":"` + state + `"}`
		return servertest.WebPostJSON(t, hs.WebURL+"/v1/epics/create-pr", body, cookie, "", servertest.JSONPost(hs.WebURL))
	}
	if code, body := post(string(wire.EpicStateRunning)); code != http.StatusOK || servertest.ReasonOf(t, body) != wire.ReasonStale {
		t.Errorf("stale = %d %s", code, body)
	}
	if creates(g) != 0 {
		t.Error("a stale card opened a PR")
	}
}

func autoRig(t *testing.T, extra string) *rigs.PRFlow {
	t.Helper()
	f := openRig(t, goodText)
	setProject(t, f, extra)
	f.Rescan(t)
	return f
}

const autoOn = `,"delivery":"pr","auto-pr":true`

func TestAutoPR_OpensOnTheNextTick(t *testing.T) {
	f := autoRig(t, autoOn)
	f.Tick(t)
	if creates(f) != 1 {
		t.Fatalf("pr create calls = %d", creates(f))
	}
	if e := tickets.LoadEpicAt(f.EpicDir()); e.PRNumber == 0 {
		t.Error("epic not stamped")
	}
}

func TestAutoPR_DoesNotOpen(t *testing.T) {
	cases := map[string]struct {
		extra string
		setup func(t *testing.T, f *rigs.PRFlow)
	}{
		"merge project": {extra: `,"delivery":"merge","auto-pr":true`},
		"after a close": {extra: autoOn, setup: func(t *testing.T, f *rigs.PRFlow) {
			for _, k := range []prflow.Kind{prflow.KindPROpened, prflow.KindPRClosed} {
				if err := prflow.Append(f.EpicDir(), prflow.Entry{Kind: k}); err != nil {
					t.Fatal(err)
				}
			}
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := autoRig(t, tc.extra)
			if tc.setup != nil {
				tc.setup(t, f)
			}
			f.Tick(t)
			if creates(f) != 0 {
				t.Errorf("pr create calls = %d", creates(f))
			}
		})
	}
}

func TestAutoPR_OneOffNeverOpens(t *testing.T) {
	f := openRig(t, goodText)
	servertest.WriteTicketWith(t, f.Store, "proj", tickets.OneOffsEpic, "01", "x", servertest.TicketOpts{Status: "done"})
	// Only the one-offs epic is left to consider. Written before Auto-PR is on,
	// so the watcher's own tick never sees epic-a complete.
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "02", "more", servertest.TicketOpts{})
	f.Rescan(t)
	setProject(t, f, autoOn)
	f.Rescan(t)
	f.Tick(t)
	if creates(f) != 0 {
		t.Errorf("pr create calls = %d", creates(f))
	}
}

func TestAutoPR_FlippingTheKeyAppliesOnTheNextTick(t *testing.T) {
	f := openRig(t, "")
	f.Rescan(t)
	f.Tick(t)
	if n := len(prTextTickets(f)); n != 0 {
		t.Fatalf("pr-text tickets = %d with the key off", n)
	}
	setProject(t, f, autoOn)
	f.Tick(t)
	if n := len(prTextTickets(f)); n != 1 {
		t.Errorf("pr-text tickets = %d after the key went on, want 1", n)
	}
}
