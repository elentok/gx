package claude

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/spf13/cobra"
)

func runReport(t *testing.T, dial func() (*apiclient.Client, error), payload string, jsonOut bool) (string, error) {
	t.Helper()
	c := &cobra.Command{}
	c.SetContext(context.Background())
	var out bytes.Buffer
	c.SetOut(&out)
	err := runReportLimits(dial, c, []byte(payload), jsonOut)
	return out.String(), err
}

// shownPercents are the Claude percentages the usage summary shows.
func shownPercents(t *testing.T, h *servertest.Harness) map[string]float64 {
	t.Helper()
	u, err := h.Client.Reads.UsageSummary(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	if w := u.Limits.FiveHour; w != nil {
		got["five_hour"] = w.UsedPercentage
	}
	if w := u.Limits.SevenDay; w != nil {
		got["seven_day"] = w.UsedPercentage
	}
	return got
}

func TestLimitsReportVerb(t *testing.T) {
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	dial := func() (*apiclient.Client, error) { return h.Client, nil }
	now := time.Now().Unix()
	if err := limits.SeedState(h.StateDir, wire.LimitsReport{
		FiveHour: &wire.LimitWindow{UsedPercentage: 50, ResetsAt: 4000000000, ReceivedAt: now},
		SevenDay: &wire.LimitWindow{UsedPercentage: 20, ResetsAt: 4000100000, ReceivedAt: now},
	}); err != nil {
		t.Fatal(err)
	}
	h.Restart(t)
	before := shownPercents(t, h)

	out, err := runReport(t, dial, `{"rate_limits":{"five_hour":{"used_percentage":64,"resets_at":4000000000},"seven_day":{"used_percentage":32,"resets_at":4000100000}},"model":"x"}`, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"five_hour"`, `"seven_day"`, `"received_at"`} {
		if !strings.Contains(out, want) {
			t.Errorf("two-window output %q lacks %s", out, want)
		}
	}
	if after := shownPercents(t, h); len(before) != 2 || !reflect.DeepEqual(after, before) {
		t.Errorf("shown percents = %v, want the %v from before the report", after, before)
	}

	if out, err = runReport(t, dial, `{"model":"x"}`, true); err != nil || out != "" {
		t.Errorf("no rate_limits: out=%q err=%v, want nothing sent and exit 0", out, err)
	}
	if out, err = runReport(t, dial, `{"rate_limits":{}}`, true); err != nil || out != "" {
		t.Errorf("no usable window: out=%q err=%v, want nothing sent and exit 0", out, err)
	}
}

func TestLimitsReportVerb_OneWindow(t *testing.T) {
	h := servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
	dial := func() (*apiclient.Client, error) { return h.Client, nil }
	before := shownPercents(t, h)
	out, err := runReport(t, dial, `{"rate_limits":{"seven_day":{"used_percentage":9,"resets_at":4000100000}}}`, true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, `"seven_day"`) || strings.Contains(out, `"five_hour"`) {
		t.Errorf("output %q, want no window from an empty store", out)
	}
	if after := shownPercents(t, h); !reflect.DeepEqual(after, before) {
		t.Errorf("shown percents = %v, want the %v from before the report", after, before)
	}
}
