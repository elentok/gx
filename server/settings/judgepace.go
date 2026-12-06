package settings

import (
	"cmp"

	"github.com/elentok/gx/config"
)

// JudgePace limits when new Judges start.
type JudgePace struct {
	StartsPerHour    int
	FiveHourStopMark int
	WeeklyStopMark   int
	SpendStopMark    int
}

// JudgePace returns the live pace values; a zero value gives the config
// default, so hand-built Settings are paced like a default install.
func (s *Settings) JudgePace() JudgePace {
	def := config.DefaultExecutionQueueConfig()
	return JudgePace{
		StartsPerHour:    cmp.Or(s.JudgeStartsPerHour, def.JudgeStartsPerHour),
		FiveHourStopMark: cmp.Or(s.JudgeFiveHourStopMark, def.JudgeFiveHourStopMark),
		WeeklyStopMark:   cmp.Or(s.JudgeWeeklyStopMark, def.JudgeWeeklyStopMark),
		SpendStopMark:    cmp.Or(s.JudgeSpendStopMark, def.JudgeSpendStopMark),
	}
}
