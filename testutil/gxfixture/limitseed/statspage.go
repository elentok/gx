package limitseed

import (
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tokenledger"
)

// statsPageSeed is the limit and cost data of the stats-page scenario: Claude
// limit history from 22 days ago, Codex from 3 days ago, and a ledger of the
// last 8 days.
func statsPageSeed(now time.Time) Seed {
	const week, fiveHours = 7 * 24 * time.Hour, 5 * time.Hour
	samples := map[string][]wire.LimitSample{
		wire.LimitIDClaudeWeekly: burnHistory(wire.LimitIDClaudeWeekly, now, 22, week, []int{17, 10, 3}, 3),
		wire.LimitIDClaude5h:     burnHistory(wire.LimitIDClaude5h, now, 22, fiveHours, []int{14, 6, 0}, 2),
		wire.LimitIDCodexWeekly:  burnHistory(wire.LimitIDCodexWeekly, now, 3, week, []int{1}, 5),
		wire.LimitIDCodex5h:      burnHistory(wire.LimitIDCodex5h, now, 3, fiveHours, []int{2}, 4),
	}
	return Seed{Samples: samples, Report: claudeReport(samples), Ledger: statsPageLedger(now), Claude: ClaudeSeedWithOpenings(now)}
}

// statsPageLedger has rebuilt days 7 and 6 and live days from 5 on, with no rows
// 4 days ago. Day 2 is the one expensive day.
func statsPageLedger(now time.Time) *Ledger {
	const other = "docs-site"
	combos := []tokenledger.Key{
		{Project: Project, Group: tokenledger.GroupQueue, Harness: ledgerClaude},
		{Project: other, Group: tokenledger.GroupDesign, Harness: ledgerClaude},
		{Project: Project, Group: tokenledger.GroupTriage, Harness: ledgerCodex},
		{Project: other, Group: tokenledger.GroupOneOff, Harness: ledgerCodex},
		{Project: other, Group: tokenledger.GroupOther, Harness: ledgerClaude},
	}
	rows := func(days ...int) []tokenledger.Row {
		var out []tokenledger.Row
		for _, ago := range days {
			day := LocalMidnight(now).AddDate(0, 0, -ago).Format(tokenledger.DayLayout)
			scale := 1
			if ago == 2 {
				scale = 25
			}
			for i, k := range combos {
				k.Day = day
				tokens := int64(scale * (40_000 + ago*3_100 + i*17_000))
				dollars := float64(scale) * (12.37 + float64(i)*3.11 + float64(ago)*1.03)
				if k.Harness == ledgerCodex {
					dollars = 0 // Codex reports tokens, not a price.
				}
				out = append(out, tokenledger.Row{Key: k, Tokens: tokens, Dollars: dollars})
			}
		}
		return out
	}
	return &Ledger{
		Rebuilt:   rows(7, 6),
		Live:      rows(5, 3, 2, 1, 0),
		LiveSince: LocalMidnight(now).AddDate(0, 0, -5).Add(time.Hour),
	}
}
