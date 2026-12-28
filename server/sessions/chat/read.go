package chat

import (
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/chatreader"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/chatlink"
	"github.com/elentok/gx/transcript"
)

// Readable resolves a read's session id, or answers the refusal or error and
// returns ok false.
func (c *Chat) Readable(w http.ResponseWriter, id string) (dir string, meta Meta, ok bool) {
	dir, meta, res, err := c.src.ReadableSession(id)
	if res.Refused {
		status := http.StatusBadRequest
		if res.Reason == wire.ReasonSessionUnknown {
			status = http.StatusNotFound
		}
		http.Error(w, res.Message, status)
		return "", Meta{}, false
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return "", Meta{}, false
	}
	return dir, meta, true
}

// transcriptRead names the conversation file of a session, by the same lookup
// the chat uses, so the CLI and the web chat agree.
func (c *Chat) transcriptRead(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("session")
	_, meta, ok := c.Readable(w, id)
	if !ok {
		return
	}
	out := wire.SessionTranscriptResponse{Harness: meta.Harness, ConversationID: meta.ConversationID}
	if c.src.HasChatReader(meta.Harness) {
		out.Path, _, out.Found = c.Transcript(id, meta)
	}
	wire.WriteJSON(w, out)
}

// archiveRead decodes a session's archived rollout on demand and answers like
// a plain chat read would.
func (c *Chat) archiveRead(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("session")
	dir, meta, ok := c.Readable(w, id)
	if !ok {
		return
	}
	path, ok := c.codexArchive(id, meta)
	if !ok {
		http.Error(w, "no archived rollout for this session", http.StatusNotFound)
		return
	}
	snap, err := c.archiveSnapshot(path, dir, meta)
	if err != nil {
		http.Error(w, "cannot decode the archived rollout: "+err.Error(), http.StatusUnprocessableEntity)
		return
	}
	wire.WriteJSON(w, wire.SessionChatResponse{
		// A decoded archive has no task records.
		ConversationID: meta.ConversationID, Messages: withCallStates(snap.Msgs, nil, meta, c.clock()), Truncated: snap.Truncated,
		Questions: SessionCards(meta, snap.Round), Next: snap.Next,
		Links:      sessionLinks(meta, snap),
		Failure:    c.Failure(meta),
		Unreadable: snap.Unreadable, CodexVersion: snap.CodexVersion,
	})
}

func (c *Chat) read(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("session")
	dir, meta, ok := c.Readable(w, id)
	if !ok {
		return
	}
	out := wire.SessionChatResponse{ConversationID: meta.ConversationID, Messages: []wire.SessionChatMessage{}, Questions: c.Cards(dir, meta, Snapshot{}), Failure: c.Failure(meta), Links: sessionLinks(meta, Snapshot{})}
	if !c.src.HasChatReader(meta.Harness) {
		out.Unsupported = true
		wire.WriteJSON(w, out)
		return
	}
	if call := r.URL.Query().Get("subagent"); call != "" {
		c.subagentRead(w, id, dir, meta, call)
		return
	}
	// The page reads only on an event, so a remembered miss from before the
	// transcript existed would hide the message the event announces.
	c.transcripts.ForgetMiss(meta.ConversationID)
	path, kind, found := c.Transcript(id, meta)
	if !found {
		_, out.Archived = c.codexArchive(id, meta)
	} else {
		snap, err := readSnapshot(c, path, kind, meta.Flow, sessionImages(dir, meta))
		switch {
		case os.IsNotExist(err): // vanished since the lookup: no chat yet
		case err != nil:
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		default:
			// One clock reading, so a call leaves the running rows and reads as
			// finished in the same response.
			now := c.clock()
			out.Messages, out.Truncated = withCallStates(snap.Msgs, snap.Records, meta, now), snap.Truncated
			out.Next, out.Links = snap.Next, sessionLinks(meta, snap)
			var open []transcript.InFlightTool
			out.Tasks, open = c.tasksFor(snap, kind, meta, path, now)
			out.Questions = c.Cards(dir, meta, snap)
			out.Unreadable, out.CodexVersion = snap.Unreadable, snap.CodexVersion
			out.Current, out.Others = currentCalls(open, meta.Dir)
		}
	}
	wire.WriteJSON(w, out)
}

// ClosedTranscript is every message of the conversations, in their order, as one
// read-only list with a break between each two. A conversation whose file is
// gone is left out; found is false when none has a file.
func (c *Chat) ClosedTranscript(held []conversations.Record, imagesDir string) (res wire.SessionChatResponse, found bool, err error) {
	res.Messages = []wire.SessionChatMessage{}
	res.Questions = []wire.QuestionCard{}
	res.Links = sessionLinks(Meta{}, Snapshot{})
	for _, r := range held {
		meta := Meta{ConversationID: r.ID, Harness: r.Harness, Dir: r.Dir}
		read, ok, err := readWhole(c, meta, transcript.Images{Dir: imagesDir, Conversation: r.ID})
		if err != nil {
			return wire.SessionChatResponse{}, false, err
		}
		if !ok {
			continue
		}
		found = true
		res.ConversationID = r.ID
		if read.Unreadable {
			res.Unreadable, res.CodexVersion = true, read.CodexVersion
		}
		msgs := wireMessages(read.Messages)
		if len(msgs) == 0 {
			continue
		}
		// Codex numbers its messages per rollout, so two conversations repeat ids.
		for i := range msgs {
			msgs[i].ID = r.ID + ":" + msgs[i].ID
		}
		if len(res.Messages) > 0 {
			res.Messages = append(res.Messages, wire.SessionChatMessage{ID: "conversation:" + r.ID, Kind: transcript.ChatKindConversation, Text: "New conversation"})
		}
		// No task records: no subagent of a closed chat runs or links.
		res.Messages = append(res.Messages, withCallStates(msgs, nil, meta, c.clock())...)
	}
	return res, found, nil
}

// readWhole reads a conversation's file, plain or compressed. ok is false when
// it has none. It is no method: Chat is at its method limit.
func readWhole(c *Chat, meta Meta, images transcript.Images) (chatreader.Result, bool, error) {
	path, kind, archived, ok := conversationFile(c, meta)
	if !ok {
		return chatreader.Result{}, false, nil
	}
	if !archived {
		return chatreader.ReadFile(kind, path, images)
	}
	read, err := chatreader.ReadZstdFile(kind, path, images)
	return read, err == nil, err
}

// ConversationImage is the bytes of an image inside the file of meta's
// conversation; ok is false when there is no such file or image.
func ConversationImage(c *Chat, meta Meta, messageID string, pos int) (data []byte, ok bool, err error) {
	path, kind, _, ok := conversationFile(c, meta)
	if !ok {
		return nil, false, nil
	}
	return chatreader.ConversationImage(kind, path, messageID, pos)
}

// conversationFile finds meta's conversation file: the transcript, else the
// compressed rollout, which archived reports.
func conversationFile(c *Chat, meta Meta) (path string, kind agentrunner.Kind, archived, ok bool) {
	c.ForgetMiss(meta.ConversationID)
	if path, kind, ok := c.Transcript(meta.ConversationID, meta); ok {
		return path, kind, false, true
	}
	path, ok = c.codexArchive(meta.ConversationID, meta)
	return path, harness.Codex, true, ok
}

func (c *Chat) archiveSnapshot(path, dir string, meta Meta) (Snapshot, error) {
	read, err := chatreader.ReadZstdFile(harness.Codex, path, sessionImages(dir, meta))
	if err != nil {
		return Snapshot{}, err
	}
	return SnapshotOf(read, harness.Codex, meta.Flow, c.src.StepFinal(meta.Flow)), nil
}

// ListedLinks is the link list a read of the session answers now: the chat read
// of its transcript, else the archive read.
func (c *Chat) ListedLinks(id, dir string, meta Meta) ([]chatlink.Link, error) {
	var snap Snapshot
	var err error
	if c.src.HasChatReader(meta.Harness) {
		c.transcripts.ForgetMiss(meta.ConversationID)
		if path, kind, found := c.Transcript(id, meta); found {
			snap, err = c.ReadSnapshot(path, kind, meta.Flow, dir)
		} else if path, ok := c.codexArchive(id, meta); ok {
			snap, err = c.archiveSnapshot(path, dir, meta)
		}
	}
	if err != nil && !os.IsNotExist(err) { // vanished: the stars are what is left
		return nil, err
	}
	return sessionLinks(meta, snap), nil
}

// sessionLinks is the chat read's list: the stars, then the other addresses.
// Only a Chat session has links.
func sessionLinks(meta Meta, snap Snapshot) []chatlink.Link {
	out := []chatlink.Link{}
	if !meta.PlainChat {
		return out
	}
	out = append(out, meta.LinkStars...)
	for _, l := range snap.Links {
		if !slices.ContainsFunc(meta.LinkStars, func(s chatlink.Link) bool { return s.URL == l.URL }) {
			out = append(out, l)
		}
	}
	return out
}

// tasksFor assembles the task list of a snapshot and returns the open calls
// that are not in it. Shell and Agent calls are tasks for harnesses that get
// the list.
func (c *Chat) tasksFor(snap Snapshot, kind agentrunner.Kind, meta Meta, path string, now time.Time) ([]wire.SessionTask, []transcript.InFlightTool) {
	records := snap.Records
	if kind == harness.Codex {
		records = c.withCodexChildren(records, meta)
	} else {
		records = c.withSubagentDetails(c.withShellOutputs(records), path, meta.Dir)
	}
	hasList := kind != harness.Codex || hasExecShape(snap.CodexVersion)
	var open []transcript.InFlightTool
	for _, t := range snap.InFlight {
		if hasList && (t.Kind == transcript.InFlightShell || t.Kind == transcript.InFlightAgent) {
			continue
		}
		open = append(open, t)
	}
	return AssembleTasks(records, meta, now), open
}

// withCallStates says for each subagent call of msgs whether its subagent runs,
// has finished or has no record. It decides from records and not from the task
// rows, which hold only the open Task group. msgs and their SubagentCalls share
// memory with the cache, which must hold no verdict, so both are copied.
func withCallStates(msgs []wire.SessionChatMessage, records []transcript.TaskRecord, meta Meta, now time.Time) []wire.SessionChatMessage {
	out := slices.Clone(msgs)
	for i := range out {
		calls := slices.Clone(out[i].SubagentCalls)
		for j := range calls {
			state := wire.SubagentCallNoRecord
			if rec, ok := recordOfCall(records, calls[j].CallID); ok {
				state = wire.SubagentCallRunning
				if resolveTask(rec, meta, now).finished {
					state = wire.SubagentCallFinished
				}
			}
			calls[j].State = state
		}
		out[i].SubagentCalls = calls
	}
	return out
}
