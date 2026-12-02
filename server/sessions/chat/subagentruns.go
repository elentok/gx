package chat

import (
	"errors"
	"io/fs"
	"slices"
	"time"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/transcript"
)

// SubagentRun is one subagent call of a session after the end rules.
type SubagentRun struct {
	Record   transcript.TaskRecord
	Finished bool
	Outcome  string
	// EndedAt is zero while it runs and when its end time is unknown.
	EndedAt time.Time
}

// SubagentRuns reads every subagent run of a Claude session, not only those of
// the open Task group, and the main session's current call. A Codex session and
// a session with no transcript yet have neither.
func (c *Chat) SubagentRuns(id string) ([]SubagentRun, *wire.SessionInFlightTool, error) {
	dir, meta, res, err := c.src.ReadableSession(id)
	if res.Refused {
		return nil, nil, errors.New(res.Message)
	}
	if err != nil || meta.Harness != string(harness.Claude) {
		return nil, nil, err
	}
	// Callers read on a transcript event, as the chat read does.
	c.transcripts.ForgetMiss(meta.ConversationID)
	path, kind, found := c.Transcript(id, meta)
	if !found {
		return nil, nil, nil
	}
	snap, err := c.ReadSnapshot(path, kind, meta.Flow, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	now := c.clock()
	var runs []SubagentRun
	for _, r := range c.withSubagentDetails(snap.Records, path, meta.Dir) {
		if r.Kind != transcript.TaskKindSubagent {
			continue
		}
		s := resolveTask(r, meta, now)
		runs = append(runs, SubagentRun{Record: r, Finished: s.finished, Outcome: s.outcome, EndedAt: s.at})
	}
	open := slices.DeleteFunc(slices.Clone(snap.InFlight), func(t transcript.InFlightTool) bool {
		return t.Kind == transcript.InFlightAgent
	})
	current, _ := currentCalls(open, meta.Dir)
	return runs, current, nil
}
