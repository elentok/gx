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
	// Failed is a Codex run that was interrupted or whose spawn was refused.
	// Claude's outcomes never set it.
	Failed bool
}

// SubagentRuns reads every subagent run of a session, not only those of the
// open Task group, and the main session's current call. A session of another
// harness and one with no transcript yet have neither.
func (c *Chat) SubagentRuns(id string) ([]SubagentRun, *wire.SessionInFlightTool, error) {
	dir, meta, res, err := c.src.ReadableSession(id)
	if res.Refused {
		return nil, nil, errors.New(res.Message)
	}
	if err != nil {
		return nil, nil, err
	}
	// Callers read on a transcript event, as the chat read does.
	c.transcripts.ForgetMiss(meta.ConversationID)
	path, kind, found := c.Transcript(id, meta)
	codex := kind == harness.Codex
	if !found || (!codex && kind != harness.Claude) {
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
	var records []transcript.TaskRecord
	if codex {
		records = c.codexRuns(snap.Records, meta)
	} else {
		records = c.withSubagentDetails(snap.Records, path, meta.Dir)
	}
	for _, r := range records {
		if r.Kind != transcript.TaskKindSubagent {
			continue
		}
		s := resolveTask(r, meta, now)
		// Codex gives an outcome only to a stopped child and a refused spawn.
		runs = append(runs, SubagentRun{
			Record: r, Finished: s.finished, Outcome: s.outcome, EndedAt: s.at,
			Failed: codex && s.outcome != "",
		})
	}
	open := slices.DeleteFunc(slices.Clone(snap.InFlight), func(t transcript.InFlightTool) bool {
		return t.Kind == transcript.InFlightAgent
	})
	current, _ := currentCalls(open, meta.Dir)
	return runs, current, nil
}
