package usageseed_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/gxfixture/usageseed"
)

func TestParse_Refuses(t *testing.T) {
	for _, tc := range []struct {
		name   string
		values []string
		want   string
	}{
		{"no source", []string{"weekly=50"}, "want <source>:<window>=<percent>"},
		{"no percent", []string{"claude-sample:weekly"}, "want <source>:<window>=<percent>"},
		{"unknown source", []string{"gemini:weekly=50"}, `unknown source "gemini"`},
		{"unknown window", []string{"claude-sample:daily=50"}, `unknown window "daily"`},
		{"not a number", []string{"claude-sample:weekly=lots"}, "from 0 to 100"},
		{"below 0", []string{"claude-sample:weekly=-1"}, "from 0 to 100"},
		{"above 100", []string{"claude-sample:weekly=101"}, "from 0 to 100"},
		{"NaN", []string{"claude-sample:weekly=NaN"}, "from 0 to 100"},
		{"twice", []string{"claude-sample:weekly=1", "claude-sample:weekly=2"}, "claude-sample:weekly given twice"},
		{"unknown option", []string{"claude-sample:weekly=1,until=2h"}, `unknown option "until=2h"`},
		{"bad duration", []string{"claude-sample:weekly=1,reset=soon"}, `invalid duration "soon"`},
		{"two ages", []string{"codex-sample:5h=1,age=2m", "codex-sample:weekly=2"}, "codex-sample has one observation time"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := usageseed.Parse(tc.values); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Parse(%q) err = %v, want %q", tc.values, err, tc.want)
			}
		})
	}
}

func TestWrite(t *testing.T) {
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	unix := func(d time.Duration) int64 { return now.Add(d).Unix() }
	seen := now.Add(-time.Minute)

	for _, tc := range []struct {
		name   string
		values []string
		file   string
		got    any
		want   any
	}{
		{
			name:   "claude sample, default reset and age",
			values: []string{"claude-sample:5h=12.5", "claude-sample:weekly=99"},
			file:   "usage-sample.json",
			got:    &nativerunner.UsageRecord{},
			want: &nativerunner.UsageRecord{
				SeenAt:   seen,
				FiveHour: &nativerunner.UsageWindow{UsedPercentage: 12.5, ResetsAt: unix(2 * time.Hour)},
				SevenDay: &nativerunner.UsageWindow{UsedPercentage: 99, ResetsAt: unix(72 * time.Hour)},
			},
		},
		{
			name:   "codex sample names its windows",
			values: []string{"codex-sample:5h=0,reset=-1h,age=10m", "codex-sample:weekly=100,age=10m"},
			file:   "usage-sample-codex.json",
			got:    &nativerunner.UsageRecord{},
			want: &nativerunner.UsageRecord{
				SeenAt:   now.Add(-10 * time.Minute),
				FiveHour: &nativerunner.UsageWindow{ResetsAt: unix(-time.Hour), Name: "5-hour"},
				SevenDay: &nativerunner.UsageWindow{UsedPercentage: 100, ResetsAt: unix(72 * time.Hour), Name: "weekly"},
			},
		},
		{
			name:   "claude reading, each window with its own age",
			values: []string{"claude-reading:5h=20,age=3h", "claude-reading:weekly=30,reset=48h"},
			file:   "claude-limits.json",
			got:    &wire.LimitsReport{},
			want: &wire.LimitsReport{
				FiveHour: &wire.LimitWindow{UsedPercentage: 20, ResetsAt: unix(2 * time.Hour), ReceivedAt: unix(-3 * time.Hour)},
				SevenDay: &wire.LimitWindow{UsedPercentage: 30, ResetsAt: unix(48 * time.Hour), ReceivedAt: unix(-time.Minute)},
			},
		},
		{
			name:   "codex reading",
			values: []string{"codex-reading:5h=40", "codex-reading:weekly=50,age=1h"},
			file:   "limit-history.json",
			got:    &history{},
			want: &history{Samples: map[string][]wire.LimitSample{
				wire.LimitIDCodex5h:     {{LimitID: wire.LimitIDCodex5h, UsedPercentage: 40, ResetsAt: unix(2 * time.Hour), ReceivedAt: unix(-time.Minute)}},
				wire.LimitIDCodexWeekly: {{LimitID: wire.LimitIDCodexWeekly, UsedPercentage: 50, ResetsAt: unix(72 * time.Hour), ReceivedAt: unix(-time.Hour)}},
			}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			values, err := usageseed.Parse(tc.values)
			if err != nil {
				t.Fatal(err)
			}
			if err := usageseed.Write(dir, values, now); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(dir, tc.file))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(data, tc.got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(tc.got, tc.want) {
				t.Errorf("%s = %s", tc.file, data)
			}
		})
	}
}

// history is the part of limit-history.json a flow reads.
type history struct {
	Samples map[string][]wire.LimitSample `json:"samples"`
}
