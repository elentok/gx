package metrics

import (
	"github.com/elentok/gx/costfigures"
	"github.com/elentok/gx/transcript"
)

// TranscriptFileUsage accounts for one file, excluding adjacent subagent files.
// Callers can follow each file independently, including while the parent is idle.
type TranscriptFileUsage struct {
	First, Peak, Compactions              int
	Stale                                 bool
	Input, Cached, Written, Output, Total int64
	Cost                                  float64
	// The cost split, from the same pass as Cost. Models is shared with the
	// kept snapshot: merge into new slices, never edit it.
	Kinds       costfigures.CostKinds
	Models      []costfigures.ModelUsage
	Write1h     int64
	LongReplies int
}

// NewUsageFollower follows transcripts, reducing each file's reported request
// usage and compaction markers.
func NewUsageFollower() *transcript.Follower[TranscriptFileUsage] {
	return transcript.NewFollower(func() transcript.FollowState[TranscriptFileUsage] {
		return &usageState{}
	})
}

type usageState struct {
	transcript.MessageLines
	kept       *TranscriptFileUsage // the last Snapshot, until the next Add
	reductions int                  // how many times Snapshot reduced the lines
}

// Add keeps the line and drops the kept figures.
func (s *usageState) Add(raw []byte) {
	s.MessageLines.Add(raw)
	s.kept = nil
}

// Snapshot returns the figures of the last call until a line is added. Then it
// reduces every kept line again: a repeated message replaces a line that
// running figures such as First and Peak could not take back.
func (s *usageState) Snapshot() TranscriptFileUsage {
	if s.kept != nil {
		return *s.kept
	}
	s.reductions++
	result := s.reduce()
	s.kept = &result
	return result
}

func (s *usageState) reduce() TranscriptFileUsage {
	var result TranscriptFileUsage
	models := map[string]*costfigures.ModelUsage{}
	for line := range s.All() {
		if line.IsCompactBoundary() {
			result.Compactions++
			result.Stale = true
		}
		if line.Type != "assistant" {
			continue
		}
		u := line.Usage
		if input := u.Occupancy(); input > 0 {
			if result.First == 0 {
				result.First = input
			}
			result.Peak = max(result.Peak, input)
			result.Stale = false
		}
		result.Input += int64(u.InputTokens)
		result.Cached += int64(u.CacheReadInputTokens)
		result.Written += int64(u.CacheCreationInputTokens)
		result.Output += int64(u.OutputTokens)
		result.Total += int64(turnTokens(u))
		cost := TurnCostKinds(u)
		result.Cost += cost.Costs.Total()
		result.addReply(u, cost, models)
	}
	result.Models = sortedModels(models)
	return result
}
