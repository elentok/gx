package chat

import (
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/chatreader"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/chatlink"
	"github.com/elentok/gx/server/wire/subagent"
	"github.com/elentok/gx/transcript"
)

const noSuchSubagent = "no such subagent"

// subagentRead answers a chat read with subagent=<call id>: the page of one
// subagent.
func (c *Chat) subagentRead(w http.ResponseWriter, id, dir string, meta Meta, callID string) {
	path, kind, found := c.Transcript(id, meta)
	if !found {
		c.writeParentGone(w, id, meta, callID)
		return
	}
	parent, err := c.ReadSnapshot(path, kind, meta.Flow, dir)
	if os.IsNotExist(err) {
		c.writeParentGone(w, id, meta, callID)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rc := resolveCall(c, kind, path, meta, parent.Records, callID)
	switch kind {
	case harness.Claude:
		c.claudeSubagentRead(w, id, dir, path, meta, rc, callID)
	case harness.Codex:
		c.codexSubagentRead(w, id, dir, meta, rc, callID)
	default:
		http.Error(w, noSuchSubagent, http.StatusNotFound)
	}
}

// claudeSubagentRead answers the page of one Claude subagent. A call the parent
// does not hold is served when a nested file or a sidecar names it.
func (c *Chat) claudeSubagentRead(w http.ResponseWriter, id, dir, parentPath string, meta Meta, rc resolvedCall, callID string) {
	if !rc.known() {
		http.Error(w, noSuchSubagent, http.StatusNotFound)
		return
	}
	rec, ref := rc.rec, rc.ref
	var snap Snapshot
	var err error
	if rc.hasRef {
		// The transcript path is the parent's for a nested call too.
		rec = c.withSubagentDetails([]transcript.TaskRecord{rec}, parentPath, meta.Dir)[0]
		snap, err = c.subagentPages.Read(ref.Path, harness.Claude, false, c.reads.subagentLoader(dir))
	}
	if !rc.hasRef || os.IsNotExist(err) {
		if !rc.hasRecord {
			// Only the sidecar is left, so there is no title or prompt to show.
			head := notAvailableHead(id, callID)
			head.Type = ref.AgentType
			wire.WriteJSON(w, pageResponse(meta, head, noMessages()))
			return
		}
		page := missingSubagentPage(c.clock(), id, meta, rec)
		setChain(page.Subagent, rc.above)
		wire.WriteJSON(w, page)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// resolveTask is the one rule set of the task row. A call no file holds
	// has no record to resolve, and nothing shows that it still runs.
	var state taskState
	if rc.hasRecord {
		state = resolveTask(rec, meta, c.clock())
	}
	head := buildHead(id, callID, rec, state)
	head.Type, head.ToolCalls, head.Result = ref.AgentType, rec.ToolCalls, snap.Handback
	head.ResultIsReport = snap.Handback != ""
	setChain(head, rc.above)
	// With no end from the parent, the handback is when the subagent ended.
	if head.EndedAt == "" && head.StartedAt != "" && !snap.HandbackAt.IsZero() {
		head.EndedAt = snap.HandbackAt.Format(time.RFC3339)
	}
	switch {
	case snap.Handback != "":
		head.Status = subagent.SubagentStatusDone
	case !rc.hasRecord || state.finished || ref.Finished:
		head.Status = subagent.SubagentStatusStopped
		if ref.Finished {
			head.Result = lastAgentText(snap.Msgs)
		}
	default:
		head.Status = subagent.SubagentStatusRunning
	}
	if len(snap.Msgs) > 0 && snap.Msgs[0].Role == transcript.ChatRolePerson {
		head.Prompt, snap.Msgs = snap.Msgs[0].Text, snap.Msgs[1:]
	}
	wire.WriteJSON(w, pageResponse(meta, head, snap))
}

// buildHead fills the header fields that every harness reads the same way from
// the call's record and its task state.
func buildHead(id, callID string, rec transcript.TaskRecord, state taskState) *subagent.SessionSubagent {
	head := &subagent.SessionSubagent{
		CallID: callID, RootSessionID: id, Title: rec.Label,
		Model: rec.Model, Tokens: rec.Tokens,
	}
	if !rec.StartedAt.IsZero() {
		head.StartedAt = rec.StartedAt.Format(time.RFC3339)
	}
	if state.finished && !state.noDuration {
		head.EndedAt = state.at.Format(time.RFC3339)
	}
	return head
}

// setChain names the calls above a nested call, outermost first.
func setChain(head *subagent.SessionSubagent, above []subagent.SessionSubagentLink) {
	head.Chain = above
	if n := len(above); n > 0 {
		head.ParentCallID = above[n-1].CallID
	}
}

// notAvailableHead is the header of a page with no record of its call.
func notAvailableHead(id, callID string) *subagent.SessionSubagent {
	return &subagent.SessionSubagent{
		CallID: callID, RootSessionID: id,
		Status: subagent.SubagentStatusNotAvailable, Unavailable: subagent.SubagentUnavailableGone,
	}
}

// pageResponse is the chat response of a subagent page. Only a running call
// shows its open calls.
func pageResponse(meta Meta, head *subagent.SessionSubagent, snap Snapshot) wire.SessionChatResponse {
	out := wire.SessionChatResponse{
		ConversationID: meta.ConversationID, Questions: []wire.QuestionCard{},
		Messages: snap.Msgs, Truncated: snap.Truncated, Subagent: head,
		Links: []chatlink.Link{}, // a subagent's addresses are not the chat's
	}
	if head.Status == subagent.SubagentStatusRunning {
		out.Current, out.Others = currentCalls(snap.InFlight, meta.Dir)
	}
	return out
}

// noMessages is the snapshot of a page with no file to read: the wire shows an
// empty list, not null.
func noMessages() Snapshot { return Snapshot{Msgs: []wire.SessionChatMessage{}} }

// resolvedCall is what the parent transcript and the files beside it say about
// one subagent call. The page read and the watch both start from it, so they
// judge the call the same way.
type resolvedCall struct {
	rec       transcript.TaskRecord
	ref       subagentRef // the file lookup; its path may not exist yet
	hasRef    bool        // the lookup found a file path
	above     []subagent.SessionSubagentLink
	hasRecord bool // rec is a real record, from the parent or a nested file
}

// known reports whether anything names the call: a record, or a sidecar, which
// alone gives a call without a record its file path.
func (rc resolvedCall) known() bool { return rc.hasRecord || rc.hasRef }

// resolveCall finds the record, the file and the calls above for callID. It
// fills no subagent details: the watch ticks through here, so only a page read
// fills them. A Codex miss is forgotten first: the lookup runs on an event or a
// tick, and a remembered miss from before the rollout existed would hide it.
func resolveCall(c *Chat, kind agentrunner.Kind, path string, meta Meta, parentRecords []transcript.TaskRecord, callID string) resolvedCall {
	rec, inParent := recordOfCall(parentRecords, callID)
	switch kind {
	case harness.Codex:
		// The call links to the child through the record's thread id, so a call
		// the parent does not hold is unknown: the server never looks inside a
		// child for more calls.
		if !inParent {
			return resolvedCall{}
		}
		c.transcripts.ForgetMiss(rec.ID)
		ref, ok := c.codexSubagent(rec, meta)
		return resolvedCall{rec: rec, ref: ref, hasRef: ok, hasRecord: true}
	case harness.Claude:
		if !inParent {
			rec = transcript.TaskRecord{Kind: transcript.TaskKindSubagent, CallID: callID}
		}
		ref, ok := c.claudeSubagent(rec, path)
		hasRecord := inParent
		var above []subagent.SessionSubagentLink
		// A call the parent does not hold is a nested one: its record is in the
		// file of the subagent that made it. The sidecar names that subagent;
		// without a sidecar, every file is searched.
		switch {
		case inParent:
		case ok:
			rec, above, hasRecord = nestedCall(c, parentRecords, path, rec, ref)
		default:
			if maker, held := holderOfCall(c, path, callID); held {
				rec, above, hasRecord = nestedCall(c, parentRecords, path, rec, subagentRef{ParentAgentID: maker})
				ref, ok = c.claudeSubagent(rec, path)
			}
		}
		return resolvedCall{rec: rec, ref: ref, hasRef: ok, above: above, hasRecord: hasRecord}
	}
	return resolvedCall{}
}

// live reports whether the call still runs. A call no record holds is not live.
func (rc resolvedCall) live(c *Chat, meta Meta) bool {
	return rc.hasRecord && !resolveTask(rc.rec, meta, c.clock()).finished && !rc.ref.Finished
}

// writeParentGone answers a known session whose parent transcript cannot be
// read. The parent's call cannot be read either, so the header holds no title
// or prompt, and an unknown call id looks the same as a known one.
func (c *Chat) writeParentGone(w http.ResponseWriter, id string, meta Meta, callID string) {
	head := notAvailableHead(id, callID)
	// Archived tells a compressed parent from a compressed child, which share
	// the reason.
	_, archived := c.codexArchive(id, meta)
	if archived {
		head.Unavailable = subagent.SubagentUnavailableCompressed
	}
	out := pageResponse(meta, head, noMessages())
	out.Archived = archived
	wire.WriteJSON(w, out)
}

// nestedCall finds the record of a nested call in the file that holds it and
// the calls above it, outermost first. Each level's sidecar names the call that
// started it and the agent that made that call, up to the parent transcript.
// A level whose sidecar or record is missing ends the chain there.
func nestedCall(c *Chat, parentRecords []transcript.TaskRecord, parentPath string, stub transcript.TaskRecord, ref subagentRef) (transcript.TaskRecord, []subagent.SessionSubagentLink, bool) {
	dir := subagentsDir(parentPath)
	holder := func(maker string) []transcript.TaskRecord {
		if maker == "" {
			return parentRecords
		}
		return agentRecords(c, dir, maker)
	}
	rec, found := recordOfCall(holder(ref.ParentAgentID), stub.CallID)
	if !found {
		return stub, nil, false
	}
	var above []subagent.SessionSubagentLink
	seen := map[string]bool{}
	for maker := ref.ParentAgentID; maker != "" && !seen[maker]; {
		seen[maker] = true
		m, err := c.subagentMetas.Read(dir+"/agent-"+maker+".meta.json", readSubagentMeta)
		if err != nil || m.ToolUseID == "" {
			break
		}
		up, ok := recordOfCall(holder(m.ParentAgentID), m.ToolUseID)
		if !ok {
			break
		}
		above = append(above, subagent.SessionSubagentLink{CallID: up.CallID, Title: up.Label})
		maker = m.ParentAgentID
	}
	slices.Reverse(above)
	return rec, above, true
}

// missingSubagentPage answers a call with a record but whose file is
// missing: the header comes from that record alone. resolveTask decides
// whether the call still counts as running, so the file is only late.
func missingSubagentPage(now time.Time, id string, meta Meta, rec transcript.TaskRecord) wire.SessionChatResponse {
	head := &subagent.SessionSubagent{
		CallID: rec.CallID, RootSessionID: id, Title: rec.Label, Type: rec.SubagentType,
		Prompt: rec.Prompt, Status: subagent.SubagentStatusRunning,
		Unavailable: subagent.SubagentUnavailableStarting,
	}
	if resolveTask(rec, meta, now).finished {
		head.Status, head.Unavailable = subagent.SubagentStatusNotAvailable, subagent.SubagentUnavailableGone
	}
	return pageResponse(meta, head, noMessages())
}

func recordOfCall(records []transcript.TaskRecord, callID string) (transcript.TaskRecord, bool) {
	for _, r := range records {
		if r.Kind == transcript.TaskKindSubagent && r.CallID == callID {
			return r, true
		}
	}
	return transcript.TaskRecord{}, false
}

func lastAgentText(msgs []wire.SessionChatMessage) string {
	for _, m := range slices.Backward(msgs) {
		if m.Role == transcript.ChatRoleAgent && m.Kind == transcript.ChatKindText {
			return m.Text
		}
	}
	return ""
}

// subagentLoader reads a subagent file for its page: the chat, the handback
// and the calls still open. sessionDir holds the images folder.
func (r taskReads) subagentLoader(sessionDir string) func(string) (Snapshot, error) {
	return func(path string) (Snapshot, error) {
		if r.subagentPage != nil {
			r.subagentPage(path)
		}
		f, err := os.Open(path)
		if err != nil {
			return Snapshot{}, err
		}
		defer f.Close()
		msgs, handback, handbackAt, err := transcript.ReadSubagentChatFrom(f, sessionDir+"/"+ImagesDir)
		if err != nil {
			return Snapshot{}, err
		}
		snap := SnapshotOf(chatreader.Result{Messages: msgs}, harness.Claude, FlowRef{}, false)
		snap.Handback, snap.HandbackAt = handback, handbackAt
		if snap.InFlight, err = transcript.ReadSubagentInFlightTools(path); err != nil {
			return Snapshot{}, err
		}
		return snap, nil
	}
}

// currentCalls splits the open calls into the newest and the older ones, as a
// session working in workDir shows them.
func currentCalls(open []transcript.InFlightTool, workDir string) (current *wire.SessionInFlightTool, others []wire.SessionInFlightTool) {
	for _, t := range open {
		label, path := t.LabelIn(workDir)
		tool := wire.SessionInFlightTool{Kind: t.Kind, Label: label, Path: path}
		if current == nil {
			current = &tool
		} else {
			others = append(others, tool)
		}
	}
	return current, others
}
