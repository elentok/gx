package chat

import (
	"net/http"
	"os"

	"github.com/elentok/gx/chatreader"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/subagent"
	"github.com/elentok/gx/transcript"
)

// codexPromptUnreadable stands in for a Codex child's prompt: it is an
// encrypted agent_message, so only a NEW_TASK header could be shown.
const codexPromptUnreadable = "Prompt not readable"

// codexSubagentRead answers a chat read with subagent=<call id> for a Codex
// session: the page of one child rollout. A call the parent does not hold is
// unknown.
func (c *Chat) codexSubagentRead(w http.ResponseWriter, id, dir string, meta Meta, rc resolvedCall, callID string) {
	if !rc.hasRecord {
		http.Error(w, noSuchSubagent, http.StatusNotFound)
		return
	}
	rec, ref, found := c.withCodexChildren([]transcript.TaskRecord{rc.rec}, meta)[0], rc.ref, rc.hasRef
	var snap Snapshot
	var err error
	if found {
		snap, err = c.subagentPages.Read(ref.Path, harness.Codex, false, c.reads.codexChildLoader(dir))
	}
	if !found || os.IsNotExist(err) {
		wire.WriteJSON(w, c.missingCodexPage(id, meta, rec))
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	state := resolveTask(rec, meta, c.clock())
	head := buildHead(id, callID, rec, state)
	head.Type, head.Prompt = rec.SubagentType, codexPromptUnreadable
	switch {
	case state.finished && rec.End != nil && rec.End.Outcome != transcript.TaskOutcomeKilled:
		head.Status = subagent.SubagentStatusDone
		head.Result = lastAgentText(snap.Msgs)
	case state.finished:
		head.Status = subagent.SubagentStatusStopped
		head.Result = lastAgentText(snap.Msgs)
	default:
		head.Status = subagent.SubagentStatusRunning
	}
	if len(snap.Msgs) > 0 && snap.Msgs[0].Role == transcript.ChatRolePerson {
		snap.Msgs = snap.Msgs[1:]
	}
	wire.WriteJSON(w, pageResponse(meta, head, snap))
}

// missingCodexPage answers a call whose child rollout cannot be found. A
// rollout Codex compressed is not read yet.
func (c *Chat) missingCodexPage(id string, meta Meta, rec transcript.TaskRecord) wire.SessionChatResponse {
	out := missingSubagentPage(c.clock(), id, meta, rec)
	out.Subagent.Prompt = codexPromptUnreadable
	if rec.ID != "" {
		if home, err := c.src.CodexHome(meta.RunTicket); err == nil {
			if _, ok, _ := codexsession.ArchivedRolloutIn(home, rec.ID); ok {
				out.Subagent.Status = subagent.SubagentStatusNotAvailable
				out.Subagent.Unavailable = subagent.SubagentUnavailableCompressed
			}
		}
	}
	return out
}

// codexChildLoader reads a child rollout as the child's own chat, without the
// copy of the parent's history that opens the file.
func (r taskReads) codexChildLoader(sessionDir string) func(string) (Snapshot, error) {
	return func(path string) (Snapshot, error) {
		if r.subagentPage != nil {
			r.subagentPage(path)
		}
		meta, err := codexsession.ReadChildMeta(path)
		if err != nil {
			return Snapshot{}, err
		}
		f, err := os.Open(path)
		if err != nil {
			return Snapshot{}, err
		}
		defer f.Close()
		chat, err := codexsession.ReadChatFromOrdinal(f, sessionDir+"/"+ImagesDir, meta.HistoryStartOrdinal)
		if err != nil {
			return Snapshot{}, err
		}
		snap := SnapshotOf(chatreader.Result{Messages: chat.Messages, CodexVersion: chat.Version}, harness.Codex, FlowRef{}, false)
		if snap.InFlight, err = codexChildInFlight(path, meta); err != nil {
			return Snapshot{}, err
		}
		return snap, nil
	}
}
