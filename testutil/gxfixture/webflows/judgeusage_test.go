package webflows

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
)

func TestJudgeUsage_ASeededSampleStopsClaims(t *testing.T) {
	t.Parallel()
	before := time.Now().Truncate(time.Second)
	r := startWith(t, "judge", nil, "--shape", "run", "--judge-usage", "claude-sample:weekly=99,reset=48h")
	after := time.Now()

	raw, err := os.ReadFile(filepath.Join(r.StateDir, "usage-sample.json"))
	if err != nil {
		t.Fatal(err)
	}
	var sample nativerunner.UsageRecord
	if err := json.Unmarshal(raw, &sample); err != nil {
		t.Fatal(err)
	}
	if sample.SevenDay == nil {
		t.Fatalf("sample = %s, want a weekly window", raw)
	}
	reset := time.Unix(sample.SevenDay.ResetsAt, 0)
	if reset.Before(before.Add(48*time.Hour)) || reset.After(after.Add(48*time.Hour)) {
		t.Errorf("weekly reset = %s, want 48h after the start", reset)
	}

	ticket := judgeseed.Demo + ":" + judgeseed.Fixes + "/02"
	r.Gx(t, "server", "queue", "add", ticket)
	want := wire.VerdictUsagePrefixClaude + "99% of the weekly limit, resets " + reset.UTC().Format(time.RFC3339)
	var got wire.Explanation
	testutil.Poll(judgeWait, 250*time.Millisecond, func() bool {
		if err := json.Unmarshal([]byte(r.Gx(t, "server", "tickets", "explain", ticket, "--json")), &got); err != nil {
			t.Fatal(err)
		}
		return strings.HasPrefix(got.Verdict, want)
	})
	if !strings.HasPrefix(got.Verdict, want) {
		t.Errorf("verdict = %q, want the prefix %q", got.Verdict, want)
	}
}
