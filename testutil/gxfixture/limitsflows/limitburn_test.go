package limitsflows

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/statspage"
)

// Large: the server could drop or misread a seeded shape's weekly limit; the seed tests never load it through a server.
// The per-shape numbers are asserted on the seed in limitseed's TestShapes_SeedTheHistory.
func TestLimitBurnFixture_ServerLoadsSeededShape(t *testing.T) {
	r := startWith(t, "limit-burn", nil, "--shape", "menu")
	defer r.Stop(t)
	var sum wire.UsageSummary
	if err := json.Unmarshal([]byte(r.Gx(t, "usage", "summary", "--json")), &sum); err != nil {
		t.Fatal(err)
	}
	if sum.Limits.SevenDay == nil || sum.Limits.SevenDay.UsedPercentage != 81 {
		t.Errorf("want Claude weekly at 81%%: %+v", sum.Limits)
	}
}

// Large: the stats shape could seed rows the live stats endpoint drops, which only a started fixture shows.
func TestLimitBurnFixture_StatsShape(t *testing.T) {
	r := startWith(t, "limit-burn", nil, "--shape", "stats")
	defer r.Stop(t)
	st, err := apiclient.New(r.Socket).Reads.Stats(context.Background(), 30, "", false)
	if err != nil {
		t.Fatal(err)
	}

	for name, b := range map[string]statspage.StatsLimitBurn{
		"claude_5h": st.LimitBurn.Claude5h, "claude_weekly": st.LimitBurn.ClaudeWeekly,
		"codex_5h": st.LimitBurn.Codex5h, "codex_weekly": st.LimitBurn.CodexWeekly,
	} {
		if len(b.Days) != 30 {
			t.Fatalf("%s has %d days, want 30", name, len(b.Days))
		}
		head, resets := 0, 0
		for i, d := range b.Days {
			if d.NoData != (i < 7) {
				t.Errorf("%s day %d (%s) no_data = %v", name, i, d.Date, d.NoData)
			}
			if d.NoData {
				head++
			}
			if d.ResetDay {
				resets++
			}
		}
		if head != 7 || resets == 0 {
			t.Errorf("%s: %d no-data days and %d reset days, want 7 and some", name, head, resets)
		}
		if b.StartDay != b.Days[7].Date {
			t.Errorf("%s start_day = %q, want %q", name, b.StartDay, b.Days[7].Date)
		}
	}

	// Days 0-8 are stamp-only (day 4 has no ticket), 9-18 rebuilt, 19-29 live
	// (day 24 is the quiet one).
	for i, src := range st.Cost.Sources {
		want := "live"
		switch {
		case i < 9:
			want = "stamp"
		case i < 19:
			want = "rebuilt"
		}
		if src != want {
			t.Errorf("source of day %d = %q, want %q", i, src, want)
		}
	}
	groups := map[string]statspage.StatsCostGroup{}
	for _, g := range st.Cost.Groups {
		groups[g.Group] = g
	}
	harnesses := map[string]bool{}
	for _, name := range []string{"Queue", "Design", "One-off", "Other"} {
		g := groups[name]
		total := 0.0
		for i, v := range g.Tokens {
			total += v.Value
			if i >= 9 {
				for h := range g.Harness[i] {
					harnesses[h] = true
				}
			}
		}
		if total == 0 {
			t.Errorf("group %s has no tokens", name)
		}
	}
	if len(harnesses) != 2 {
		t.Errorf("harnesses in the ledger days = %v, want claude and codex", harnesses)
	}
	if q := groups["Queue"].Tokens; q[0].Value == 0 || q[0].NoData || !q[4].NoData {
		t.Errorf("stamp days: day 0 = %v (want stamped), day 4 = %v (want no data)", q[0], q[4])
	}
	for _, g := range st.Cost.Groups {
		var sum float64
		for _, v := range g.Tokens[24:25] {
			sum += v.Value
		}
		if sum != 0 {
			t.Errorf("group %s has tokens on the quiet live day", g.Group)
		}
	}
}

func TestLimitBurnFixture_UnknownShapeNamesTheValidOnes(t *testing.T) {
	out, err := exec.Command(fixturetest.FixtureBin, "--gx", fixturetest.GxBin, "--fakeclaude", fixturetest.FakeBin, "--shape", "bogus", "limit-burn").CombinedOutput()
	if err == nil {
		t.Fatal("unknown shape started")
	}
	for _, name := range []string{"menu", "few-days", "stale", "past-reset"} {
		if !strings.Contains(string(out), name) {
			t.Errorf("error does not list %q:\n%s", name, out)
		}
	}
}

// appendUsage adds one assistant line with the given input tokens to a transcript.
func appendUsage(t *testing.T, path string, tokens int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	line := fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"model":"claude-sonnet-4-5","usage":{"input_tokens":%d,"output_tokens":0}}}`+"\n",
		time.Now().Format(time.RFC3339), tokens)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(line); err != nil {
		t.Fatal(err)
	}
}

// todaysTokens is each cost group's tokens for today in /v1/stats.
func todaysTokens(t *testing.T, socket string) map[string]float64 {
	t.Helper()
	st, err := apiclient.New(socket).Reads.Stats(context.Background(), 14, "", false)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]float64{}
	for _, g := range st.Cost.Groups {
		out[g.Group] = g.Tokens[len(g.Tokens)-1].Value
	}
	return out
}

// Large: the live poll could miss or double-count usage appended to a group's transcript; only a running server polls.
func TestLimitBurnFixtureLive(t *testing.T) {
	r := startWith(t, "limit-burn", nil, "--shape", "live")
	defer r.Stop(t)
	groups := map[string]string{"queue": "Queue", "design": "Design", "one_off": "One-off", "other": "Other"}
	for key := range groups {
		if r.Transcripts[key] == "" {
			t.Fatalf("no %s transcript in the output: %v", key, r.Transcripts)
		}
	}

	// The first poll that finds a transcript only stores its total, so a baseline
	// line goes in first and the poll gets time to see it.
	for _, p := range r.Transcripts {
		appendUsage(t, p, 1000)
	}
	time.Sleep(3 * time.Second)
	before := todaysTokens(t, r.Socket)

	// waitFor polls until every group has gained want tokens since the baseline.
	waitFor := func(want float64, step string) {
		t.Helper()
		var got map[string]float64
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			got = todaysTokens(t, r.Socket)
			ok := true
			for _, name := range groups {
				ok = ok && got[name]-before[name] == want
			}
			if ok {
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Fatalf("%s: tokens today = %v from %v, want +%v in every group", step, got, before, want)
	}

	for _, p := range r.Transcripts {
		appendUsage(t, p, 250)
	}
	waitFor(250, "after the first append")
	for _, p := range r.Transcripts {
		appendUsage(t, p, 100)
	}
	waitFor(350, "after the second append")
}
