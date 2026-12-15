package webflows

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
)

// A Judge start spends the hourly limit, so a seeded Judge that is claimed again
// would hold a later follow-up.
// Large: a judge seeded as done must survive a real follow-up judging, which a seed-only check cannot see.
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

// Large: the limit shape's claims by other Claude sessions only count against a real server.
func TestJudgeShapes_TheLimitedTicketHoldsOtherClaudeClaims(t *testing.T) {
	t.Parallel()
	r := startWith(t, "judge", nil, "--shape", "run")
	limited := judgeseed.Demo + ":limited/01"
	other := judgeseed.Demo + ":" + judgeseed.Fixes + "/02"

	r.Gx(t, "server", "queue", "add", limited)
	// The hold starts when the worker reports the limit, so a ticket queued
	// before that is still claimed.
	testutil.WaitFor(t, judgeWait, "the rate limit of "+limited, func() bool {
		return strings.Contains(r.Gx(t, "server", "snapshot", "--json"), `"rate-limited"`)
	})
	r.Gx(t, "server", "queue", "add", other)

	var got wire.Explanation
	if !testutil.Poll(judgeWait, 250*time.Millisecond, func() bool {
		if err := json.Unmarshal([]byte(r.Gx(t, "server", "tickets", "explain", other, "--json")), &got); err != nil {
			t.Fatal(err)
		}
		// The verdict names the reset time after the reason.
		return strings.HasPrefix(got.Verdict, wire.VerdictRateLimited)
	}) {
		t.Errorf("explain %s: verdict = %q, want %q", other, got.Verdict, wire.VerdictRateLimited)
	}
}
