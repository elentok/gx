package config

import (
	"time"

	"github.com/elentok/gx/config/registry"
)

const (
	defaultExecutionQueueConcurrency = 2
	defaultMaxAgents                 = 4
	defaultMaxOneOffAgents           = 3
	defaultRetryStormLaunches        = 3
	defaultSpinCycles                = 3
	defaultSpinWindow                = 5 * time.Minute
	defaultWaitingSlotGrace          = 10 * time.Minute
	defaultMaxReleasedAgents         = 5
	defaultStalledNudgeDelay         = 2 * time.Minute
	defaultMaxJudges                 = 2
	defaultJudgeStartsPerHour        = 6
	defaultJudgeFiveHourStopMark     = 70
	defaultJudgeWeeklyStopMark       = 80
	defaultJudgeSpendStopMark        = 80
	defaultFixBatchFollowUps         = 4
	defaultFixBatchWorkTokens        = 77000
	defaultFixBatchEpicTickets       = 40
)

// ExecutionQueueConfig controls parallel execution from the Tickets and Queue tabs.
type ExecutionQueueConfig struct {
	MaxConcurrentTicketsPerEpic int `json:"max-agents-per-epic"`
	// MaxConcurrentEpics is only used by the legacy TUI; it has no config key.
	MaxConcurrentEpics int `json:"-"`
	// MaxAgents caps live agents across every project (the daemon's slot cap).
	MaxAgents int `json:"max-agents"`
	// MaxOneOffAgents caps live agents across one project's one-off tickets.
	MaxOneOffAgents int `json:"max-one-off-agents"`
	// MaxJudges caps live Judge agents across every project.
	MaxJudges int `json:"max-judges"`
	// The Judge pace values hold new Judges across every project: starts in
	// any 60 minutes, and the usage percent of each window at which they stop.
	JudgeStartsPerHour    int `json:"judge-starts-per-hour"`
	JudgeFiveHourStopMark int `json:"judge-five-hour-stop-mark"`
	JudgeWeeklyStopMark   int `json:"judge-weekly-stop-mark"`
	JudgeSpendStopMark    int `json:"judge-spend-stop-mark"`
	// RetryStormLaunches is how many consecutive failed launches pause a ticket
	// as retry-exhausted.
	RetryStormLaunches int `json:"retry-storm-launches"`
	// SpinCycles pause/re-claim cycles inside SpinWindow quarantine a ticket.
	// SpinWindow is read from the "spin-window" key as a Go duration string
	// (e.g. "5m"); an unparsable or non-positive value keeps the default.
	SpinCycles int           `json:"spin-cycles"`
	SpinWindow time.Duration `json:"-"`
	// WaitingSlotGrace is how long a waiting agent counts toward the slot caps
	// before it releases its slot. Read from the "waiting-slot-grace" key as a
	// Go duration string; an unparsable or non-positive value keeps the default.
	WaitingSlotGrace time.Duration `json:"-"`
	// MaxReleasedAgents caps how many waiting agents may hold a released slot at
	// once, across every project.
	MaxReleasedAgents int `json:"max-released-agents"`
	// StalledNudgeDelay is how long an idle agent with no question and no
	// finished report waits before the server types its one stall nudge. Read
	// from the "stalled-nudge-delay" key as a Go duration string; an unparsable
	// or non-positive value keeps the default.
	StalledNudgeDelay time.Duration `json:"-"`
}

// DefaultExecutionQueueConfig returns the execution queue defaults.
func DefaultExecutionQueueConfig() ExecutionQueueConfig {
	return ExecutionQueueConfig{
		MaxConcurrentTicketsPerEpic: defaultExecutionQueueConcurrency,
		MaxConcurrentEpics:          defaultExecutionQueueConcurrency,
		MaxAgents:                   defaultMaxAgents,
		MaxOneOffAgents:             defaultMaxOneOffAgents,
		MaxJudges:                   defaultMaxJudges,
		JudgeStartsPerHour:          defaultJudgeStartsPerHour,
		JudgeFiveHourStopMark:       defaultJudgeFiveHourStopMark,
		JudgeWeeklyStopMark:         defaultJudgeWeeklyStopMark,
		JudgeSpendStopMark:          defaultJudgeSpendStopMark,
		RetryStormLaunches:          defaultRetryStormLaunches,
		SpinCycles:                  defaultSpinCycles,
		SpinWindow:                  defaultSpinWindow,
		WaitingSlotGrace:            defaultWaitingSlotGrace,
		MaxReleasedAgents:           defaultMaxReleasedAgents,
		StalledNudgeDelay:           defaultStalledNudgeDelay,
	}
}

func clampExecutionQueueLimit(value int) int {
	return max(value, 1)
}

func clampJudgeStopMark(value int) int {
	return min(max(value, registry.MinJudgeStopMark), registry.MaxJudgeStopMark)
}

// FixBatchConfig sizes one Fix batch of a ready epic.
type FixBatchConfig struct {
	MaxFollowUps int `json:"max-follow-ups"`
	// MaxWorkTokens is the estimated real work one batch may hold.
	MaxWorkTokens int `json:"max-work-tokens"`
	// MaxEpicTickets is the most tickets made from follow-ups that one Ready
	// epic holds.
	MaxEpicTickets int `json:"max-epic-tickets"`
}

// overlay returns c with each limit that is set replacing its own.
func (c FixBatchConfig) overlay(maxFollowUps, maxWorkTokens, maxEpicTickets *int) FixBatchConfig {
	if maxFollowUps != nil {
		c.MaxFollowUps = clampExecutionQueueLimit(*maxFollowUps)
	}
	if maxWorkTokens != nil {
		c.MaxWorkTokens = clampExecutionQueueLimit(*maxWorkTokens)
	}
	if maxEpicTickets != nil {
		c.MaxEpicTickets = clampExecutionQueueLimit(*maxEpicTickets)
	}
	return c
}

// DefaultFixBatchConfig returns the Fix batch defaults.
func DefaultFixBatchConfig() FixBatchConfig {
	return FixBatchConfig{
		MaxFollowUps:   defaultFixBatchFollowUps,
		MaxWorkTokens:  defaultFixBatchWorkTokens,
		MaxEpicTickets: defaultFixBatchEpicTickets,
	}
}
