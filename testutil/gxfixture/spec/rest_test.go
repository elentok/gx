package spec

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDesignAt_StampsKeepTheirOffsetsFromTheTime(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 3, 4, 20, 30, 0, 0, time.UTC)
	sc := DesignAt(now)
	meta := sc.EpicMeta[project+":design-epic"]
	impl := sc.EpicMeta[project+":design-epic-impl"]
	if !strings.Contains(meta, "design_started_at: 2027-03-04T19:30:00Z\n") {
		t.Errorf("map meta = %q", meta)
	}
	if !strings.Contains(impl, "created_at: 2027-03-04T20:00:00Z\n") || !strings.Contains(impl, "started_at: 2027-03-04T20:15:00Z\n") {
		t.Errorf("impl meta = %q", impl)
	}
	opts := sc.Epics[0].Tickets[2].Opts
	if opts.ClaimedAt != "2027-03-04T20:30:00Z" || opts.DoneAt != "2027-03-04T20:32:30Z" {
		t.Errorf("ticket 03 stamps = %q, %q", opts.ClaimedAt, opts.DoneAt)
	}
}

func TestRestScenario_OverridesComeFromTheShapeConfig(t *testing.T) {
	t.Parallel()
	breakKeys := []string{
		"mental-health.enabled=true",
		"mental-health.break.enabled=true",
		"mental-health.break.work-minutes=55",
		"mental-health.break.break-minutes=5",
	}
	for _, shape := range []string{"break", "break-warning"} {
		sc, ok := RestScenario(shape)
		if !ok || !slices.Equal(sc.Config, breakKeys) {
			t.Errorf("%s: Config = %q, want %q", shape, sc.Config, breakKeys)
		}
	}
	bedtime := []*regexp.Regexp{
		regexp.MustCompile(`^mental-health\.enabled=true$`),
		regexp.MustCompile(`^mental-health\.bedtime\.enabled=true$`),
		regexp.MustCompile(`^mental-health\.bedtime\.start="\d\d:\d\d"$`),
		regexp.MustCompile(`^mental-health\.bedtime\.end="\d\d:\d\d"$`),
	}
	for _, shape := range []string{"bedtime", "bedtime-warning"} {
		sc, ok := RestScenario(shape)
		if !ok || len(sc.Config) != len(bedtime) {
			t.Fatalf("%s: Config = %q, want %d keys", shape, sc.Config, len(bedtime))
		}
		for i, re := range bedtime {
			if !re.MatchString(sc.Config[i]) {
				t.Errorf("%s: Config[%d] = %q, want match %s", shape, i, sc.Config[i], re)
			}
		}
	}
}
