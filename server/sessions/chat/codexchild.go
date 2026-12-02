package chat

import (
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/transcript"
)

// codexChild is what a Codex subagent's own rollout shows.
type codexChild struct {
	Model string
	// Tokens is the last cumulative total, never a sum of token_count lines.
	Tokens int
	// Role is the child's agent_role; empty for a null role.
	Role string
	// CurrentCall is the newest open call of the child's own lines; zero when none.
	CurrentCall transcript.InFlightTool
	State       codexsession.ChildState
}

// codexChildInFlight lists the open calls of a child's own lines, newest first.
// The exec-cell rules follow the child's Codex version, not the parent's.
func codexChildInFlight(path string, meta codexsession.ChildMeta) ([]transcript.InFlightTool, error) {
	return codexsession.ReadChildInFlightTools(path, meta.HistoryStartOrdinal, hasExecShape(meta.CLIVersion))
}

func readCodexChild(path string) (codexChild, error) {
	meta, err := codexsession.ReadChildMeta(path)
	if err != nil {
		return codexChild{}, err
	}
	out := codexChild{Role: meta.AgentRole}
	turn, ok, err := codexsession.ReadTurnModel(path)
	if err != nil {
		return codexChild{}, err
	}
	if ok {
		out.Model = turn.Model
	}
	usage, err := codexsession.ReadContextUsage(path)
	if err != nil {
		return codexChild{}, err
	}
	out.Tokens = int(usage.Total.Total)
	open, err := codexChildInFlight(path, meta)
	if err != nil {
		return codexChild{}, err
	}
	if len(open) > 0 {
		out.CurrentCall = open[0]
	}
	out.State, err = codexsession.ReadChildState(path, meta.HistoryStartOrdinal)
	if err != nil {
		return codexChild{}, err
	}
	return out, nil
}

// applyChildTurn replaces the parent record's end with the child's own: a
// running child has none, whatever the parent said. Without a turn event the
// parent's end stands.
func applyChildTurn(r *transcript.TaskRecord, s codexsession.ChildState) {
	end := &transcript.TaskEnd{At: s.EndedAt, Source: transcript.TaskEndToolResult}
	switch s.Turn {
	case codexsession.ChildTurnRunning:
		r.End = nil
	case codexsession.ChildTurnEnded:
		r.End = end
	case codexsession.ChildTurnStopped:
		end.Outcome = transcript.TaskOutcomeKilled
		r.End = end
	}
}

// codexChildPath finds a child's rollout by its thread id, once per id.
func (c *Chat) codexChildPath(threadID string, meta Meta) (string, bool) {
	return c.transcripts.Resolve(threadID, meta.Status.State, c.clock(), c.cfg.TranscriptMissTTL, func() (string, bool) {
		path, ok, err := c.lookupRollout(threadID, meta.RunTicket)
		if err != nil {
			c.log.Warn("find child rollout", "session", meta.ID, "thread", threadID, "err", err)
			return "", false
		}
		return path, ok
	})
}

// codexRuns is withCodexChildren for a read on an event or a tick, where a
// remembered miss from before a rollout existed would hide it.
func (c *Chat) codexRuns(records []transcript.TaskRecord, meta Meta) []transcript.TaskRecord {
	for _, r := range records {
		if r.Kind == transcript.TaskKindSubagent && r.ID != "" {
			c.transcripts.ForgetMiss(r.ID)
		}
	}
	return c.withCodexChildren(records, meta)
}

// withCodexChildren returns records with each Codex subagent's model, token
// total, end, current call and last call time filled from its child rollout.Like withSubagentDetails it runs on every
// chat read and not in the snapshot: the child grows while the parent is quiet.
// A missing child leaves the started event's model and no tokens. It copies what
// it changes: the records belong to the cached snapshot.
func (c *Chat) withCodexChildren(records []transcript.TaskRecord, meta Meta) []transcript.TaskRecord {
	compute := readCodexChild
	if c.reads.codexChild != nil {
		compute = c.reads.codexChild
	}
	return enrichTasks(records, enrichSpec[codexChild]{
		cache: &c.codexChildren, compute: compute,
		path: func(r transcript.TaskRecord) (string, bool) {
			if r.Kind != transcript.TaskKindSubagent {
				return "", false
			}
			ref, ok := c.codexSubagent(r, meta)
			return ref.Path, ok
		},
		usable: func(d codexChild) bool { return d != (codexChild{}) },
		merge: func(r *transcript.TaskRecord, d codexChild) {
			r.Tokens, r.SubagentType = d.Tokens, d.Role
			if d.Model != "" {
				r.Model = d.Model
			}
			applyChildTurn(r, d.State)
			r.LastCallAt = d.State.LastCallAt
			if r.End == nil {
				r.CurrentCall, r.CurrentCallPath = d.CurrentCall.LabelIn(meta.Dir)
			}
		},
	})
}
