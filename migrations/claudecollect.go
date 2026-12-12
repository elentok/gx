package migrations

import (
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tokenledger"
)

// claudeResponsesOf shapes the reconciled responses of one project (and, for
// noProject, those no project owns) as stored responses.
func claudeResponsesOf(attr Attributions, project string, noProject bool, rec metrics.ClaudeReconciliation, existing map[string]tokenledger.Response) []tokenledger.Response {
	var out []tokenledger.Response
	for _, r := range rec.Responses {
		if r.Day == "" {
			continue
		}
		c := claudeContributions(attr, []metrics.SessionDay{claudeResponseDay(r)})[0]
		if c.Project != project && !(noProject && c.Project == "") {
			continue
		}
		id := r.RequestID + "|" + r.MessageID
		// A pruned, partial copy must not replace a more complete saved one.
		if old, ok := existing[id]; ok && old.Output > int64(r.Usage.OutputTokens) {
			continue
		}
		u := r.Usage
		out = append(out, tokenledger.Response{
			ID: id, Day: r.Day, Project: c.Project, Group: c.Group, Reason: string(c.Reason),
			Input: int64(u.InputTokens), CacheWrite: int64(u.CacheCreationInputTokens),
			CacheRead: int64(u.CacheReadInputTokens), Output: int64(u.OutputTokens), Dollars: r.CostUSD,
		})
	}
	return out
}

// incompleteGaps turns the days that lost a response into whole-day gaps.
func incompleteGaps(rec metrics.ClaudeReconciliation) ([]tokenledger.Interval, error) {
	var gaps []tokenledger.Interval
	for _, d := range rec.Coverage.IncompleteDays {
		start, err := time.ParseInLocation(tokenledger.DayLayout, d, time.Local)
		if err != nil {
			return nil, err
		}
		gaps = append(gaps, tokenledger.Interval{Start: start, End: start.AddDate(0, 0, 1)})
	}
	return gaps, nil
}

// ClaudeCollectedKey is the checkpoint holding the end of the last interval
// the collector observed.
const ClaudeCollectedKey = "collected-at"

// ClaudeCollect is one collection tick.
type ClaudeCollect struct {
	Dirs     config.Dirs
	Roots    []string // ticket-store project roots
	StateDir string
	Now      time.Time
	// Interval is the poll cadence. A checkpoint older than three intervals
	// means the collector was not running: that span is a gap.
	Interval time.Duration
	// Rescan reads the transcripts. Without it the tick only extends coverage.
	Rescan bool
}

// CollectClaude adds the responses new since the last tick to the corrected
// store, with the same reconciliation and attribution as the backfill. The
// span since the checkpoint is observed when it is within three intervals and a
// gap otherwise; a rescan still recovers the usage of a gap, but the gap stays
// until a later observation covers it.
func CollectClaude(c ClaudeCollect) error {
	store := tokenledger.OpenClaude(c.StateDir)
	home, err := c.Dirs.Home()
	if err != nil {
		return err
	}
	cm := tokenledger.ClaudeCommit{Store: home, Progress: map[string]string{ClaudeCollectedKey: c.Now.Format(time.RFC3339Nano)}}
	last, ok, err := store.Progress(ClaudeCollectedKey)
	if err != nil {
		return err
	}
	if t, perr := time.Parse(time.RFC3339Nano, last); ok && perr == nil && c.Now.After(t) {
		span := tokenledger.Interval{Start: t, End: c.Now}
		if c.Now.Sub(t) <= 3*c.Interval {
			cm.Observed = []tokenledger.Interval{span}
		} else {
			cm.Gaps = []tokenledger.Interval{span}
		}
	}
	if c.Rescan {
		rec, err := (*Pass)(nil).claudeReconciled(home)
		if err != nil {
			return err
		}
		existing, err := store.Responses()
		if err != nil {
			return err
		}
		first := true
		for _, root := range c.Roots {
			if _, err := config.ReadProjectFile(root); err != nil {
				continue
			}
			attr, err := Attribute(c.Dirs, root)
			if err != nil {
				return err
			}
			cm.Responses = append(cm.Responses, claudeResponsesOf(attr, tickets.ProjectName(root), first, rec, existing)...)
			first = false
		}
		gaps, err := incompleteGaps(rec)
		if err != nil {
			return err
		}
		cm.Gaps = append(cm.Gaps, gaps...)
	}
	return store.Commit(cm)
}
