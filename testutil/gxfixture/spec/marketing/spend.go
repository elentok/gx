package marketing

import (
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
	wire "github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/spendlimitseed"
	"github.com/elentok/gx/tokenledger"
)

func weeklyGatewaySpend(now time.Time) spendlimitseed.Stored {
	latest := now.Truncate(time.Second)
	reset := latest.Add(72 * time.Hour)
	start := spendlimit.PeriodStart(wire.SpendPeriodWeekly, reset)
	limit := &spendlimit.Limit{
		Used: 20, Limit: 50, Symbol: "$", Percent: 40, Period: wire.SpendPeriodWeekly, ResetsAt: reset,
	}
	var samples []spendlimit.Sample
	for at := start; !at.After(latest); at = at.Add(time.Hour) {
		samples = append(samples, spendlimit.Sample{
			Used:  limit.Used * float64(at.Sub(start)) / float64(latest.Sub(start)),
			Limit: limit.Limit, Symbol: limit.Symbol, Period: limit.Period,
			ResetsAt: reset.Unix(), ReceivedAt: at.Unix(),
		})
	}

	claude := &limitseed.ClaudeUsage{
		Transcripts: []limitseed.ClaudeTranscript{
			spendTranscript("marketing-spend-design", "/gx-design", start.Add(24*time.Hour), 400_000),
			spendTranscript("marketing-spend-judge", skills.JudgeSignature+"\nsubmit_result tool.", start.Add(57*time.Hour), 240_000),
			spendTranscript("marketing-spend-other", "", latest.Add(-time.Hour), 160_000),
		},
		Observed: []tokenledger.Interval{limitseed.ObservedThrough(now, start.In(now.Location()))},
	}
	return spendlimitseed.Stored{Limit: limit, Samples: samples, Records: limitseed.Seed{Claude: claude}}
}

func spendTranscript(session, opening string, at time.Time, output int) limitseed.ClaudeTranscript {
	const cwd = "/work/marketing"
	return limitseed.ClaudeTranscript{
		Session: session, Cwd: cwd, Opening: opening, OpeningCwd: cwd,
		Turns: []limitseed.ClaudeTurn{{At: at, ID: session, Model: "claude-opus-4-6", Output: output}},
	}
}
