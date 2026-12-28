package serverapi

import (
	"bytes"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire/statsdesigns"
	"github.com/elentok/gx/server/wire/statspage"
)

func TestServerStats_TextShowsTheDesignSection(t *testing.T) {
	values := statsdesigns.StatsDesignValues{
		PublishedTickets: f64(2),
		SecondsPerTicket: f64(100),
		CostPerTicket:    f64(3),
		Spec:             statsdesigns.StatsDesignStep{Seconds: f64(110), Cost: f64(1.5), Tokens: f64(12000)},
		ClaimCheck:       statsdesigns.StatsDesignStep{Seconds: f64(21), Cost: f64(0.5), Tokens: f64(500)},
		Review:           statsdesigns.StatsDesignStep{Seconds: f64(31), Cost: f64(2.5), Tokens: f64(1500)},
		TicketWriting:    statsdesigns.StatsDesignStep{Cost: f64(3.25), Tokens: f64(3000)},
		Faults:           statsdesigns.StatsDesignFaults{RestartedWriters: f64(1), WrongClaims: f64(0)},
		Quality:          statsdesigns.StatsDesignQuality{PausedShare: f64(0), DeviationShare: f64(0.5), FixesPerTicket: f64(0.5)},
	}
	writer := statsdesigns.StatsDesignWriter{Writer: 2, Tickets: f64(3), Seconds: f64(40), PeakContext: f64(90000), ToolCalls: f64(17)}
	s := statspage.Stats{Range: 7, Designs: statsdesigns.StatsDesigns{
		Rows: []statsdesigns.StatsDesignRow{
			{Project: "demo", Map: "alpha", GxVersion: "v1.2.3", Values: values, Writers: []statsdesigns.StatsDesignWriter{writer}},
			{Project: "demo", Map: "bare", BeforeChange: true},
		},
		Medians:       values,
		WriterMedians: statsdesigns.StatsDesignWriter{Tickets: f64(4)},
		BeforeChange: statsdesigns.StatsDesignBaseline{
			Designs:       5,
			Medians:       statsdesigns.StatsDesignValues{CostPerTicket: f64(9)},
			WriterMedians: statsdesigns.StatsDesignWriter{Tickets: f64(6)},
		},
	}}
	var buf bytes.Buffer
	if err := printStats(&buf, s, false); err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(buf.String(), "web performance: no samples\n")
	if !found {
		t.Fatalf("output lacks the lines before the section: %s", buf.String())
	}
	alpha, rest, _ := strings.Cut(section, "demo:bare")
	bare, med, _ := strings.Cut(rest, "medians")
	med, baseline, _ := strings.Cut(med, "before the change")
	for name, tt := range map[string]struct {
		got   string
		wants []string
	}{
		"alpha": {alpha, []string{
			"designs (7 days)", "demo:alpha (gx v1.2.3)",
			"published tickets 2, per ticket: time 100s, cost $3.00",
			"spec: time 110s, cost $1.50, tokens 12000",
			"claim check: time 21s, cost $0.50, tokens 500",
			"review: time 31s, cost $2.50, tokens 1500",
			"ticket writing: time not available, cost $3.25, tokens 3000",
			"writer 2: tickets 3, time 40s, cost not available, peak context 90000, tool calls 17",
			"failed writers not available, restarted writers 1,", "wrong claims 0",
			"paused 0%, deviations 50%, overrun not available, fix tickets per ticket 0.5, build cost per ticket not available",
		}},
		"bare": {bare, []string{
			"(before the change)",
			"published tickets not available, per ticket: time not available, cost not available",
			"spec: time not available, cost not available, tokens not available",
			"writers: not available",
		}},
		"medians": {med, []string{
			"per ticket: time 100s, cost $3.00",
			"writer median: tickets 4, time not available",
		}},
		"baseline": {baseline, []string{
			"medians of 5 Designs that ran writer subagents, any day",
			"per ticket: time not available, cost $9.00",
			"writer median: tickets 6,",
		}},
	} {
		for _, want := range tt.wants {
			if !strings.Contains(tt.got, want) {
				t.Errorf("%s lacks %q: %s", name, want, tt.got)
			}
		}
	}
}

func TestServerStats_TextSaysOneDesignForABaselineOfOne(t *testing.T) {
	s := statspage.Stats{Range: 7, Designs: statsdesigns.StatsDesigns{
		BeforeChange: statsdesigns.StatsDesignBaseline{Designs: 1},
	}}
	var buf bytes.Buffer
	if err := printStats(&buf, s, false); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); !strings.Contains(got, "medians of 1 Design that ran") {
		t.Errorf("want the singular for one Design: %s", got)
	}
}

func TestServerStats_TextShowsBeforeTheChangeWhenTheRangeHasNoDesign(t *testing.T) {
	s := statspage.Stats{Range: 7, Designs: statsdesigns.StatsDesigns{
		BeforeChange: statsdesigns.StatsDesignBaseline{Designs: 2},
	}}
	var buf bytes.Buffer
	if err := printStats(&buf, s, false); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if !strings.Contains(got, "before the change: medians of 2 Designs") || strings.Contains(got, "  medians\n") {
		t.Errorf("want the baseline and no medians of the range: %s", got)
	}
}
