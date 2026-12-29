package prflows

import (
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/fixturectl"
)

// Large: only a live server and its watcher show that a change is polled before the verb returns.
func TestGHVerb(t *testing.T) {
	t.Parallel()
	r := start(t, "pr-flow-draft-ci-running")
	// The first watcher poll fills the live PR; a verb before it would hide a verb that does not poll.
	var d wire.EpicDetail
	if !testutil.Poll(30*time.Second, 100*time.Millisecond, func() bool {
		d = r.stageDetail(t, stageEpic)
		return d.PR != nil && d.PR.Checks == "2 of 5 checks running"
	}) {
		t.Fatalf("pr = %+v, want two checks running", d.PR)
	}

	gh := func(action, check string) wire.EpicDetail {
		t.Helper()
		if err := fixturectl.ApplyGH(r.Output, action, check); err != nil {
			t.Fatal(err)
		}
		return r.stageDetail(t, stageEpic)
	}
	if d = gh("fail", "vet"); d.PR == nil || d.PR.Checks != "vet failed" {
		t.Errorf("after fail vet: pr = %+v, want vet failed", d.PR)
	}
	if d = gh("merge", ""); d.PR == nil || d.PR.State != wire.PRMerged {
		t.Errorf("after merge: pr = %+v, want it merged", d.PR)
	}
	r.Stop(t)
}
