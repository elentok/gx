package chat

import (
	"os"
	"sync"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/chatreader"
	"github.com/elentok/gx/grillround"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/sessions/chat/linkparse"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/chatlink"
	"github.com/elentok/gx/transcript"
)

// maxChatMessages caps how many of the newest visible messages the chat loads.
const maxChatMessages = 300

// Cache keeps each transcript's parsed chat until its size or mtime
// changes, so polling a quiet session never rereads the file. The design's
// final-step flag and the harness are part of the key: a step change alone
// must refresh Next, and the same path read as another harness builds a
// different Next.
type Cache struct {
	mu      sync.Mutex // guards entries only, so one slow parse delays only its own file
	entries map[string]*cacheEntry
}

type cacheEntry struct {
	mu     sync.Mutex // held over the load; guards the fields below
	loaded bool
	size   int64
	mtime  time.Time
	kind   agentrunner.Kind
	final  bool
	chat   Snapshot
}

// Snapshot is everything one read of a transcript yields.
type Snapshot struct {
	Msgs      []wire.SessionChatMessage
	Truncated bool
	Round     []wire.SessionRoundCard
	Next      *wire.SessionNext
	// Links are those of every message, not only of Msgs.
	Links []chatlink.Link
	// Records are the parsed tasks of the Task group; AssembleTasks turns them
	// into rows on every read.
	Records []transcript.TaskRecord
	// InFlight is the current turn's unanswered tool calls, newest first.
	InFlight []transcript.InFlightTool
	// Handback is the message of a subagent's SubagentHandback call; "" for
	// every other transcript. HandbackAt is that call's time, zero when its line
	// has none.
	Handback   string
	HandbackAt time.Time
	// Unreadable and CodexVersion are set for a Codex rollout gx cannot read.
	Unreadable   bool
	CodexVersion string
}

// Read returns the cached snapshot of path, or load's result when the file's
// size or mtime, the harness kind or the final flag changed.
func (c *Cache) Read(path string, kind agentrunner.Kind, final bool, load func(string) (Snapshot, error)) (Snapshot, error) {
	return c.readAs(path, path, kind, final, load)
}

// readAs is Read with its own entry key, for a load that depends on more than
// the file.
func (c *Cache) readAs(key, path string, kind agentrunner.Kind, final bool, load func(string) (Snapshot, error)) (Snapshot, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Snapshot{}, err
	}
	e := c.entry(key)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.loaded && e.size == info.Size() && e.mtime.Equal(info.ModTime()) && e.kind == kind && e.final == final {
		return e.chat, nil
	}
	chat, err := load(path)
	if err != nil {
		return Snapshot{}, err
	}
	e.loaded, e.size, e.mtime, e.kind, e.final, e.chat = true, info.Size(), info.ModTime(), kind, final, chat
	return chat, nil
}

func (c *Cache) entry(key string) *cacheEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]*cacheEntry{}
	}
	if c.entries[key] == nil {
		c.entries[key] = &cacheEntry{}
	}
	return c.entries[key]
}

// ImagesDir is the folder of a session's Prompt images, inside its state dir.
const ImagesDir = imagestore.ImagesDir

// Loader returns the load func for a session running ref's flow; final is
// whether the flow is at a step with no Continue. followers are those of the
// session's images folder.
func Loader(kind agentrunner.Kind, ref FlowRef, final bool, followers chatFollowers) func(string) (Snapshot, error) {
	return func(path string) (Snapshot, error) {
		if kind != harness.Codex {
			followed, err := followers.claude.Read(path)
			if err != nil {
				return Snapshot{}, err
			}
			snap := SnapshotOf(chatreader.Result{Messages: followed.Messages}, kind, ref, final)
			snap.Records, snap.InFlight = followed.Records, followed.InFlight
			return snap, nil
		}
		followed, err := followers.codex.Read(path)
		if os.IsNotExist(err) {
			followed.InFlight = []transcript.InFlightTool{}
		} else if err != nil {
			return Snapshot{}, err
		}
		snap := SnapshotOf(chatreader.Result{Messages: followed.Messages, Unreadable: followed.Unreadable(), CodexVersion: followed.Version}, kind, ref, final)
		snap.Records, snap.InFlight = followed.Records, followed.InFlight
		return snap, nil
	}
}

// execShapeSince is the first Codex version whose rollouts record exec cells.
const execShapeSince = "0.144.1"

// hasExecShape reports whether a rollout of this Codex version has exec cells.
// An empty version means the old shape. The gate lives here because codexsession
// cannot import nativerunner.
func hasExecShape(version string) bool {
	return version != "" && nativerunner.CompareVersions(version, execShapeSince) >= 0
}

// SnapshotOf turns one read of a conversation into what the chat serves.
func SnapshotOf(read chatreader.Result, kind agentrunner.Kind, ref FlowRef, final bool) Snapshot {
	loaded := read.Messages
	// Read before the cap and the fence strip: both cut what the parsers need.
	// An open round wins over the run-end line, as in designActionable.
	snap := Snapshot{Round: chatRound(loaded), Links: linkparse.Links(loaded), Unreadable: read.Unreadable, CodexVersion: read.CodexVersion}
	if snap.Round == nil {
		snap.Next = ChatNext(loaded, kind, ref, final)
	}
	if len(loaded) > maxChatMessages {
		loaded, snap.Truncated = loaded[len(loaded)-maxChatMessages:], true
	}
	snap.Msgs = wireMessages(loaded)
	return snap
}

// wireMessages turns parsed messages into the ones the chat serves.
func wireMessages(loaded []transcript.ChatMessage) []wire.SessionChatMessage {
	msgs := make([]wire.SessionChatMessage, 0, len(loaded))
	for _, m := range loaded {
		text := m.Text
		if m.Role == transcript.ChatRoleAgent && m.Kind == transcript.ChatKindText {
			text, _ = grillround.SplitFences(text)
		}
		var images []wire.SessionChatImage
		for _, im := range m.Images {
			images = append(images, wire.SessionChatImage{ID: im.ID, Placeholder: im.Placeholder})
		}
		var files []wire.PromptFile
		for _, f := range m.Files {
			files = append(files, wire.PromptFile{ID: f.ID, Name: f.Name, Size: f.Size})
		}
		var subagents []wire.SessionChatSubagentCall
		for _, s := range m.SubagentCalls {
			subagents = append(subagents, wire.SessionChatSubagentCall{Index: s.Index, CallID: s.CallID, Type: s.Type, Description: s.Description})
		}
		var slides []wire.SlideContext
		for _, s := range m.Slides {
			slides = append(slides, wire.SlideContext(s))
		}
		msgs = append(msgs, wire.SessionChatMessage{ID: m.ID, Role: m.Role, Kind: m.Kind, Text: text, At: m.At, ToolCount: m.ToolCount, LastTool: m.LastTool, Calls: m.Calls, SubagentCalls: subagents, Images: images, Slides: slides, Files: files})
	}
	return msgs
}
