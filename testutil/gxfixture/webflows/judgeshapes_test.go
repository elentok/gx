package webflows

import (
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
)

// A Judge start spends the hourly limit, so a seeded Judge that is claimed again
// would hold a later follow-up.
// Large: the server could claim the seeded done Judge again after a real judging; a seed-only check never runs the queue.
func TestJudgeShapes_TheSeededJudgeStaysDoneAfterAFollowUpIsJudged(t *testing.T) {
	t.Parallel()
	r := startWith(t, "judge", nil, "--shape", "run")
	seeded := judgeseed.Demo + ":one-offs/01"

	r.fileFollowUp(t, judgeseed.Demo, "alpha", "close fixed")
	r.waitResult(t, "alpha")

	// A claim of the seeded Judge comes seconds after the first one, so one read
	// could pass before it.
	if testutil.Poll(10*time.Second, 250*time.Millisecond, func() bool { return r.TicketStatus(t, seeded) != "done" }) {
		t.Errorf("seeded judge status = %q, want done", r.TicketStatus(t, seeded))
	}
}

// Large: a rate-limit hold could cover only the limited ticket, not other Claude ones; only a real queue shows it.
func TestJudgeShapes_TheLimitedTicketHoldsOtherClaudeClaims(t *testing.T) {
	t.Parallel()
	r := startWith(t, "judge", nil, "--shape", "run")
	limited := judgeseed.Demo + ":limited/01"
	other := judgeseed.Demo + ":" + judgeseed.Fixes + "/02"

	r.Gx(t, "server", "queue", "add", limited)
	// The hold starts when the worker reports the limit, so a ticket queued
	// before that is still claimed.
	testutil.WaitFor(t, judgeWait, "the rate limit of "+limited, func() bool {
		for _, row := range r.Snapshot(t).Pending {
			if row.Address == limited {
				return strings.HasPrefix(row.Verdict, wire.VerdictRateLimited)
			}
		}
		return false
	})
	r.Gx(t, "server", "queue", "add", other)

	var got wire.Explanation
	if !testutil.Poll(judgeWait, 250*time.Millisecond, func() bool {
		got = r.Explain(t, other)
		// The verdict names the reset time after the reason.
		return strings.HasPrefix(got.Verdict, wire.VerdictRateLimited)
	}) {
		t.Errorf("explain %s: verdict = %q, want %q", other, got.Verdict, wire.VerdictRateLimited)
	}
}
