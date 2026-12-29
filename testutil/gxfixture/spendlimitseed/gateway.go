package spendlimitseed

import (
	"fmt"
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
	wire "github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/tokenledger"
)

// GatewayShapes are the gateway-period shapes of the spend-limit scenario:
// each seeds stored samples (and, for some, Claude and Codex records) for one
// case of the gateway card on the Spend page. Their one-line descriptions are
// in webui/e2e/CATALOG.md.
var GatewayShapes = []string{
	"gateway-weekly", "gateway-daily", "gateway-euro", "gateway-used-zero",
	"gateway-past-reset-no-reading", "gateway-limit-raised",
	"gateway-early-reset", "gateway-last-sample-before-reset", "gateway-moved-reset-late-sample",
	"gateway-reset-31st", "gateway-dst-month",
	"gateway-period-no-reset", "gateway-reset-no-period", "gateway-no-limit", "gateway-mixed-symbol",
	"gateway-monthly", "gateway-monthly-past", "gateway-monthly-gap", "gateway-monthly-cut-short",
	"gateway-monthly-before-first-sample", "gateway-monthly-to-weekly", "gateway-monthly-partial-days",
	"gateway-groups", "gateway-codex",
}

// gatewayShape is one shape: the gateway's text, the samples stored before the
// server starts and the records (nil for none) under the fixture home.
type gatewayShape struct {
	text    func(now time.Time) string
	samples func(now time.Time) []spendlimit.Sample
	records func(now time.Time) limitseed.Seed
}

// HasRecords says whether the shape seeds Claude or Codex records, so the
// scenario imports them at start.
func HasRecords(shape string) bool { return gateways[shape].records != nil }

const day = 24 * time.Hour

// The fixed-date shapes read the same on every run day: the reset is a date in
// the past, so the card is the period that ended then.
var (
	reset31st = time.Date(2026, time.March, 31, 0, 0, 0, 0, time.UTC)
	resetDST  = time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)
)

func hourAt(now time.Time, d time.Duration) time.Time { return now.Add(d).Truncate(time.Hour).UTC() }

// gatewayText is the gateway's line. An empty words or zero reset leaves that part out.
func gatewayText(sym string, used, limit float64, words string, reset time.Time) string {
	s := fmt.Sprintf("Spend limit: %s%.2f / %s%.2f spent", sym, used, sym, limit)
	if words != "" {
		s += " " + words
	}
	s += fmt.Sprintf(" (%d%%)", int(used/limit*100))
	if !reset.IsZero() {
		s += " · resets " + reset.UTC().Format(resetLayout)
	}
	return s
}

// smp is one stored sample in $ unless the symbol says otherwise.
type smp struct {
	sym    string
	period wire.SpendPeriod
	reset  time.Time
	limit  float64
}

func (c smp) at(used float64, at time.Time) spendlimit.Sample {
	return spendlimit.Sample{Used: used, Limit: c.limit, Symbol: c.sym, Period: c.period, ResetsAt: c.reset.Unix(), ReceivedAt: at.Unix()}
}

func weekly(reset time.Time) smp  { return smp{"$", wire.SpendPeriodWeekly, reset, 50} }
func monthly(reset time.Time) smp { return smp{"$", wire.SpendPeriodMonthly, reset, 250} }

// monthBounds are the current monthly period's reset (12 days ahead), its
// start (the previous period's reset) and the previous period's start.
func monthBounds(now time.Time) (cur, start, prevStart time.Time) {
	cur = hourAt(now, 12*day)
	start = spendlimit.PeriodStart(wire.SpendPeriodMonthly, cur)
	return cur, start, spendlimit.PeriodStart(wire.SpendPeriodMonthly, start)
}

// monthlyShape is the current monthly period with its own samples plus the ones
// the shape adds for the previous period.
func monthlyShape(prev func(prevStart, start time.Time, c smp) []spendlimit.Sample) gatewayShape {
	return gatewayShape{
		text: func(now time.Time) string {
			cur, _, _ := monthBounds(now)
			return gatewayText("$", 215.13, 250, "this month", cur)
		},
		samples: func(now time.Time) []spendlimit.Sample {
			cur, start, prevStart := monthBounds(now)
			var out []spendlimit.Sample
			if prev != nil {
				out = prev(prevStart, start, monthly(start))
			}
			c := monthly(cur)
			return append(out, c.at(40, start.Add(2*day)), c.at(120, start.Add(8*day)), c.at(180, now.Add(-2*day)))
		},
	}
}

func weeklyShape(samples func(now time.Time, c smp) []spendlimit.Sample) gatewayShape {
	return gatewayShape{
		text: func(now time.Time) string { return gatewayText("$", 20, 50, "this week", hourAt(now, 3*day)) },
		samples: func(now time.Time) []spendlimit.Sample {
			if samples == nil {
				return nil
			}
			return samples(now, weekly(hourAt(now, 3*day)))
		},
	}
}

func fixedMonthly(reset time.Time, used float64, samples ...func(c smp) spendlimit.Sample) gatewayShape {
	return gatewayShape{
		text: func(time.Time) string { return gatewayText("$", used, 250, "this month", reset) },
		samples: func(time.Time) []spendlimit.Sample {
			var out []spendlimit.Sample
			for _, f := range samples {
				out = append(out, f(monthly(reset)))
			}
			return out
		},
	}
}

func at(used float64, t time.Time) func(c smp) spendlimit.Sample {
	return func(c smp) spendlimit.Sample { return c.at(used, t) }
}

var gateways = map[string]gatewayShape{
	"gateway-weekly": weeklyShape(func(now time.Time, c smp) []spendlimit.Sample {
		return []spendlimit.Sample{c.at(5, now.Add(-3*day)), c.at(12, now.Add(-2*day)), c.at(18, now.Add(-time.Hour))}
	}),
	"gateway-daily": {
		text: func(now time.Time) string { return gatewayText("$", 5, 10, "today", hourAt(now, 6*time.Hour)) },
		samples: func(now time.Time) []spendlimit.Sample {
			c := smp{"$", wire.SpendPeriodDaily, hourAt(now, 6*time.Hour), 10}
			return []spendlimit.Sample{c.at(1, now.Add(-4*time.Hour)), c.at(3, now.Add(-time.Hour))}
		},
	},
	"gateway-euro": {
		text: func(now time.Time) string { return gatewayText("€", 5, 10, "today", hourAt(now, 6*time.Hour)) },
		samples: func(now time.Time) []spendlimit.Sample {
			c := smp{"€", wire.SpendPeriodDaily, hourAt(now, 6*time.Hour), 10}
			return []spendlimit.Sample{c.at(1, now.Add(-4*time.Hour)), c.at(3, now.Add(-time.Hour))}
		},
	},
	"gateway-used-zero": {
		text: func(now time.Time) string { return gatewayText("$", 0, 50, "this week", hourAt(now, 3*day)) },
		samples: func(now time.Time) []spendlimit.Sample {
			c := weekly(hourAt(now, 3*day))
			return []spendlimit.Sample{c.at(0, now.Add(-2*day)), c.at(0, now.Add(-time.Hour))}
		},
	},
	// The reset passed a day ago and no reading has come since.
	"gateway-past-reset-no-reading": {
		text: func(now time.Time) string { return gatewayText("$", 40, 50, "this week", hourAt(now, -day)) },
		samples: func(now time.Time) []spendlimit.Sample {
			c := weekly(hourAt(now, -day))
			return []spendlimit.Sample{c.at(10, now.Add(-6*day)), c.at(40, now.Add(-2*day))}
		},
	},
	// The limit went from 50 to 100 in the period.
	"gateway-limit-raised": {
		text: func(now time.Time) string { return gatewayText("$", 60, 100, "this week", hourAt(now, 3*day)) },
		samples: func(now time.Time) []spendlimit.Sample {
			c := weekly(hourAt(now, 3*day))
			raised := c
			raised.limit = 100
			return []spendlimit.Sample{c.at(10, now.Add(-3*day)), c.at(30, now.Add(-2*day)), raised.at(55, now.Add(-time.Hour))}
		},
	},
	// Used drops with the reset time unchanged.
	"gateway-early-reset": weeklyShape(func(now time.Time, c smp) []spendlimit.Sample {
		return []spendlimit.Sample{c.at(30, now.Add(-3*day)), c.at(45, now.Add(-2*day)), c.at(5, now.Add(-day))}
	}),
	// The previous period's last sample is days before its reset.
	"gateway-last-sample-before-reset": {
		text: func(now time.Time) string { return gatewayText("$", 6, 50, "this week", hourAt(now, 5*day)) },
		samples: func(now time.Time) []spendlimit.Sample {
			old, cur := weekly(hourAt(now, -2*day)), weekly(hourAt(now, 5*day))
			return []spendlimit.Sample{old.at(10, now.Add(-7*day)), old.at(30, now.Add(-5*day)), cur.at(2, now.Add(-12*time.Hour))}
		},
	},
	// The reset moved from +2d to +5d at -2d, so the new period starts at -2d and
	// cuts the old one short; a late sample of the old period came after that.
	"gateway-moved-reset-late-sample": {
		text: func(now time.Time) string { return gatewayText("$", 6, 50, "this week", hourAt(now, 5*day)) },
		samples: func(now time.Time) []spendlimit.Sample {
			old, cur := weekly(hourAt(now, 2*day)), weekly(hourAt(now, 5*day))
			return []spendlimit.Sample{old.at(20, now.Add(-5*day)), old.at(40, now.Add(-3*day)), cur.at(3, now.Add(-2*day)), old.at(45, now.Add(-day))}
		},
	},
	"gateway-reset-31st": fixedMonthly(reset31st, 100,
		at(20, time.Date(2026, time.January, 12, 12, 0, 0, 0, time.UTC)),
		at(40, time.Date(2026, time.February, 10, 12, 0, 0, 0, time.UTC)),
		at(60, time.Date(2026, time.March, 5, 12, 0, 0, 0, time.UTC)),
		at(80, time.Date(2026, time.March, 20, 12, 0, 0, 0, time.UTC))),
	"gateway-dst-month": fixedMonthly(resetDST, 90,
		at(20, time.Date(2026, time.October, 5, 12, 0, 0, 0, time.UTC)),
		at(70, time.Date(2026, time.October, 20, 12, 0, 0, 0, time.UTC))),
	"gateway-period-no-reset": {text: func(time.Time) string { return gatewayText("$", 215.13, 250, "this month", time.Time{}) }},
	"gateway-reset-no-period": {text: func(now time.Time) string { return gatewayText("$", 215.13, 250, "", hourAt(now, 12*day)) }},
	"gateway-no-limit":        {text: func(time.Time) string { return "Spend (UTC): $4.82 today · $20.00 this week · $60.00 this month" }},
	// Euro readings, then dollar ones in the same period.
	"gateway-mixed-symbol": weeklyShape(func(now time.Time, c smp) []spendlimit.Sample {
		eur := c
		eur.sym = "€"
		return []spendlimit.Sample{eur.at(8, now.Add(-3*day)), eur.at(14, now.Add(-2*day)), c.at(19, now.Add(-time.Hour))}
	}),
	"gateway-monthly":      monthlyShape(nil),
	"gateway-monthly-past": monthlyShape(previousMonth),
	// The previous period has two early readings, then 18 days of silence.
	"gateway-monthly-gap": monthlyShape(func(prevStart, start time.Time, c smp) []spendlimit.Sample {
		return []spendlimit.Sample{c.at(20, prevStart.Add(2*day)), c.at(40, prevStart.Add(4*day)), c.at(200, start.Add(-day))}
	}),
	// The previous period's reset moved from 5 days after the new period's start to
	// that start, so it is cut short; its last reading came after the cut.
	"gateway-monthly-cut-short": monthlyShape(func(prevStart, start time.Time, c smp) []spendlimit.Sample {
		c.reset = start.Add(5 * day)
		return []spendlimit.Sample{c.at(50, prevStart.Add(7*day)), c.at(150, start.Add(-3*day)), c.at(160, start.Add(day))}
	}),
	// Only the current period has a reading, taken yesterday.
	"gateway-monthly-before-first-sample": {
		text: func(now time.Time) string {
			cur, _, _ := monthBounds(now)
			return gatewayText("$", 215.13, 250, "this month", cur)
		},
		samples: func(now time.Time) []spendlimit.Sample {
			cur, _, _ := monthBounds(now)
			return []spendlimit.Sample{monthly(cur).at(200, now.Add(-day))}
		},
	},
	// Monthly readings, then the gateway switched to a weekly limit.
	"gateway-monthly-to-weekly": {
		text: func(now time.Time) string { return gatewayText("$", 20, 50, "this week", hourAt(now, 3*day)) },
		samples: func(now time.Time) []spendlimit.Sample {
			old, cur := monthly(hourAt(now, -20*day)), weekly(hourAt(now, 3*day))
			return []spendlimit.Sample{old.at(20, now.Add(-40*day)), old.at(180, now.Add(-25*day)), cur.at(10, now.Add(-3*day)), cur.at(15, now.Add(-day))}
		},
	},
}

// previousMonth gives the previous monthly period three readings.
func previousMonth(prevStart, start time.Time, c smp) []spendlimit.Sample {
	return []spendlimit.Sample{c.at(30, prevStart.Add(3*day)), c.at(150, prevStart.Add(15*day)), c.at(240, start.Add(-2*day))}
}

func init() {
	monthly := gateways["gateway-monthly"]
	// Partial and unavailable days come from the Claude records of the gaps shape.
	monthly.records = func(now time.Time) limitseed.Seed { return limitseed.Shapes["gaps"](now) }
	gateways["gateway-monthly-partial-days"] = monthly
	groups := weeklyShape(func(now time.Time, c smp) []spendlimit.Sample {
		return []spendlimit.Sample{c.at(5, now.Add(-3*day)), c.at(18, now.Add(-time.Hour))}
	})
	groups.records = func(now time.Time) limitseed.Seed {
		return limitseed.Seed{Claude: limitseed.SpendPageClaudeSeed(now)}
	}
	gateways["gateway-groups"] = groups
	codex := groups
	// The Codex rollouts sit beside the Claude records and must not count.
	codex.records = func(now time.Time) limitseed.Seed {
		return limitseed.Seed{Claude: limitseed.SpendPageClaudeSeed(now), Codex: limitseed.CodexSeed(now)}
	}
	gateways["gateway-codex"] = codex

	for _, name := range []string{"gateway-early-reset", "gateway-last-sample-before-reset", "gateway-moved-reset-late-sample"} {
		s := gateways[name]
		s.records = groups.records
		gateways[name] = s
	}
	for name, reset := range map[string]time.Time{"gateway-reset-31st": reset31st, "gateway-dst-month": resetDST} {
		s := gateways[name]
		s.records = fixedSpan(reset)
		gateways[name] = s
	}
}

// fixedSpan seeds Claude turns on fixed UTC dates around the monthly period that
// ends at reset: one 15 days before it starts, one inside and one after the reset.
func fixedSpan(reset time.Time) func(time.Time) limitseed.Seed {
	start := spendlimit.PeriodStart(wire.SpendPeriodMonthly, reset)
	const cwd = "/work/fixture"
	return func(time.Time) limitseed.Seed {
		var turns []limitseed.ClaudeTurn
		for i, at := range []time.Time{start.AddDate(0, 0, -15), start.AddDate(0, 0, 15), reset.AddDate(0, 0, 10)} {
			turns = append(turns, limitseed.ClaudeTurn{
				At: at.Add(12 * time.Hour), ID: fmt.Sprintf("span%d", i), Model: "claude-sonnet-4-5",
				Input: 900, CacheWrite: 6_000, CacheRead: 30_000, Output: 800,
			})
		}
		tr := limitseed.ClaudeTranscript{Session: "seed-span", Cwd: cwd, OpeningCwd: cwd, Project: limitseed.Project, Group: tokenledger.GroupOther, Turns: turns}
		return limitseed.Seed{Claude: &limitseed.ClaudeUsage{Transcripts: []limitseed.ClaudeTranscript{tr}}}
	}
}
