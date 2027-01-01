package codexsession

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/transcript"
	"github.com/elentok/gx/transcript/slidecontext"
)

// Chat is what one read of a rollout yields. Turns counts the finished turns
// (task_complete lines) and Version is the rollout's cli_version.
type Chat struct {
	Messages []transcript.ChatMessage
	Turns    int
	Version  string
}

// Unreadable reports a rollout that has turns but no message gx could read:
// the line shapes changed under it.
func (c Chat) Unreadable() bool { return c.Turns > 0 && len(c.Messages) == 0 }

// RolloutPathIn returns the plain rollout file of sessionID under the Codex
// home. A live rollout in sessions wins over a plain one in archived_sessions.
func RolloutPathIn(home, sessionID string) (path string, ok bool, err error) {
	if sessionID == "" {
		return "", false, nil
	}
	if path, ok, err = findRollout(filepath.Join(home, "sessions"), sessionID, ".jsonl"); ok || err != nil {
		return path, ok, err
	}
	return findRollout(filepath.Join(home, "archived_sessions"), sessionID, ".jsonl")
}

// ArchivedRolloutIn returns the zstd-compressed rollout of sessionID: Codex
// compresses old rollouts to .jsonl.zst. It is only the file's path; nothing is
// decoded here.
func ArchivedRolloutIn(home, sessionID string) (path string, ok bool, err error) {
	if sessionID == "" {
		return "", false, nil
	}
	if path, ok, err = findRollout(filepath.Join(home, "archived_sessions"), sessionID, ".jsonl.zst"); ok || err != nil {
		return path, ok, err
	}
	return findRollout(filepath.Join(home, "sessions"), sessionID, ".jsonl.zst")
}

// Which rollout of one id wins, best first: the folder decides before the
// suffix, or an archived plain file would beat an active compressed one.
var (
	rolloutFolders  = []string{"sessions", "archived_sessions"}
	rolloutSuffixes = []string{".jsonl", ".jsonl.zst"}
)

// RolloutByID returns the rollout of sessionID under home, plain or compressed,
// and whether it is in the archive folder. Any active rollout wins over any
// archived one.
func RolloutByID(home, sessionID string) (path string, archived, ok bool, err error) {
	if sessionID == "" {
		return "", false, false, nil
	}
	for _, folder := range rolloutFolders {
		for _, suffix := range rolloutSuffixes {
			path, ok, err = findRollout(filepath.Join(home, folder), sessionID, suffix)
			if ok || err != nil {
				return path, ok && folder == "archived_sessions", ok, err
			}
		}
	}
	return "", false, false, nil
}

// rolloutUUID picks the conversation id off the end of a rollout's name.
var rolloutUUID = regexp.MustCompile(`[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// RolloutsByID returns, for every conversation id under home, the rollout that
// RolloutByID picks. It walks each tree once. A tree that fails does not stop the
// other: the entries found come back with the error.
func RolloutsByID(home string) (map[string]string, error) {
	paths, ranks := map[string]string{}, map[string]int{}
	var errs []error
	for folderRank, folder := range rolloutFolders {
		err := filepath.WalkDir(filepath.Join(home, folder), func(p string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil || entry.IsDir() {
				return walkErr
			}
			for suffixRank, suffix := range rolloutSuffixes {
				name, ok := strings.CutSuffix(entry.Name(), suffix)
				id := rolloutUUID.FindString(name)
				if !ok || id == "" {
					continue
				}
				rank := folderRank*len(rolloutSuffixes) + suffixRank
				// Strictly better only, so the first in walk order stays.
				if best, seen := ranks[id]; !seen || rank < best {
					paths[id], ranks[id] = p, rank
				}
			}
			return nil
		})
		if !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return paths, errors.Join(errs...)
}

func findRollout(dir, sessionID, suffix string) (path string, ok bool, err error) {
	err = filepath.WalkDir(dir, func(p string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), suffix) || !strings.Contains(entry.Name(), sessionID) {
			return nil
		}
		path, ok = p, true
		return fs.SkipAll
	})
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	return path, ok, err
}

type chatRolloutLine struct {
	Timestamp string `json:"timestamp"`
	Ordinal   *int   `json:"ordinal"`
	Type      string `json:"type"`
	Payload   struct {
		Type      string          `json:"type"`
		Reason    string          `json:"reason"`
		Role      string          `json:"role"`
		Name      string          `json:"name"`
		CallID    string          `json:"call_id"`
		Arguments string          `json:"arguments"`
		Input     string          `json:"input"`
		Error     json.RawMessage `json:"error"`
		// Output is a JSON string in the real lines.
		Output     json.RawMessage `json:"output"`
		CLIVersion string          `json:"cli_version"`
		Content    []contentItem   `json:"content"`
	} `json:"payload"`
}

// contentItem is one part of a message's content.
type contentItem struct {
	Type     string          `json:"type"`
	Text     string          `json:"text"`
	ImageURL json.RawMessage `json:"image_url"`
}

// Prefixes of the lines Codex injects as user messages.
var injectedPrefixes = []string{"# AGENTS.md instructions", "<environment_context>", "<turn_aborted>"}

const gxCommandPrefix = "$gx-"

// imageOpenRE matches the wrapper text that opens a pasted image and captures
// its source path.
var imageOpenRE = regexp.MustCompile(`^<image\b[^>]*\bpath="([^"]*)"`)

// ReadChat turns a rollout into the visible messages: agent text, the person's
// prompts, folded tool runs and compactions. Reasoning, developer and injected
// lines stay hidden and unknown lines are skipped. A message's ID is its
// line's ordinal ("o20"), or "l<line>" when the line has none. imagesDir is the
// session's images folder; "" means none.
func ReadChat(r io.Reader, imagesDir string) (Chat, error) {
	return ReadChatImages(r, transcript.Images{Dir: imagesDir})
}

// ReadChatImages is ReadChat with a say in where images come from.
func ReadChatImages(r io.Reader, images transcript.Images) (Chat, error) {
	return readChat(r, images, chatOpts{})
}

// ReadChatFromOrdinal reads a Codex child's rollout as the child's own
// conversation: childGate says which lines are the child's from startOrdinal.
// The session_meta line is always read, so Version is set.
func ReadChatFromOrdinal(r io.Reader, imagesDir string, startOrdinal int) (Chat, error) {
	return readChat(r, transcript.Images{Dir: imagesDir}, chatOpts{child: true, startOrdinal: startOrdinal})
}

// chatOpts selects how readChat reads a rollout. The zero value is a root
// rollout: every line is read and spawn_agent calls get a subagent link.
type chatOpts struct {
	// child marks a child's rollout: the parent's copied history is skipped and
	// its own spawn_agent calls get no link (no Codex grandchildren).
	child bool
	// startOrdinal is where a child's own history starts. A root ignores it.
	startOrdinal int
}

func readChat(r io.Reader, images transcript.Images, opts chatOpts) (Chat, error) {
	parser := newChatParser(images, opts)
	if err := transcript.ForEachLine(r, func(raw []byte) { parser.add(raw) }); err != nil {
		return Chat{}, err
	}
	return parser.snapshot(), nil
}

// chatParser builds a Chat one rollout line at a time.
type chatParser struct {
	chat Chat
	// run is the open tool run, not yet in chat.Messages.
	run    *transcript.ChatMessage
	n      int // lines seen, for the "l<line>" ids
	gate   *childGate
	opts   chatOpts
	images transcript.Images
}

func newChatParser(images transcript.Images, opts chatOpts) *chatParser {
	p := &chatParser{opts: opts, images: images}
	if opts.child {
		p.gate = newChildGate(opts.startOrdinal)
	}
	return p
}

// messageID is the id of the message on line n.
func messageID(n int, line chatRolloutLine) string {
	if line.Ordinal != nil {
		return fmt.Sprintf("o%d", *line.Ordinal)
	}
	return fmt.Sprintf("l%d", n)
}

// add takes the next line and returns its decoding, so that a caller with a
// second reader does not decode it again. ok is false for a malformed line.
func (cp *chatParser) add(raw []byte) (line chatRolloutLine, ok bool) {
	cp.n++
	if json.Unmarshal(raw, &line) != nil {
		return line, false
	}
	cp.addLine(line)
	return line, true
}

// snapshot returns the chat so far, with the open run, which stays open. Later
// lines do not change what it returns.
func (cp *chatParser) snapshot() Chat {
	chat := cp.chat
	chat.Messages = slices.Clone(chat.Messages)
	if cp.run != nil {
		run := *cp.run
		run.Calls = slices.Clone(run.Calls)
		run.SubagentCalls = slices.Clone(run.SubagentCalls)
		chat.Messages = append(chat.Messages, run)
	}
	return chat
}

func (cp *chatParser) flush() {
	if cp.run != nil {
		cp.chat.Messages = append(cp.chat.Messages, *cp.run)
		cp.run = nil
	}
}

func (cp *chatParser) addLine(line chatRolloutLine) {
	id := messageID(cp.n, line)
	// The gate sees every line first: a session_meta line can reach the start.
	if !cp.gate.admit(line.Ordinal) && line.Type != "session_meta" {
		return
	}
	at, _ := time.Parse(time.RFC3339Nano, line.Timestamp)
	p := line.Payload
	switch {
	case line.Type == "session_meta":
		cp.chat.Version = p.CLIVersion
	case line.Type == "event_msg" && p.Type == "task_complete":
		cp.chat.Turns++
	case line.Type == "event_msg" && p.Type == "turn_aborted":
		if p.Reason == "interrupted" {
			cp.flush()
			cp.chat.Messages = append(cp.chat.Messages, transcript.ChatMessage{ID: id, Kind: transcript.ChatKindInterrupted, At: at})
		}
	case line.Type == "compacted":
		cp.flush()
		cp.chat.Messages = append(cp.chat.Messages, transcript.ChatMessage{ID: id, Kind: transcript.ChatKindCompacted, At: at})
	case line.Type != "response_item":
	case p.Type == "custom_tool_call" || p.Type == "function_call":
		if cp.run == nil {
			cp.run = &transcript.ChatMessage{ID: id, Role: transcript.ChatRoleAgent, Kind: transcript.ChatKindTools, At: at}
		}
		run := cp.run
		run.ToolCount++
		run.LastTool = p.Name
		args := map[string]any{}
		if json.Unmarshal([]byte(p.Arguments), &args) != nil {
			// A custom tool call's input is free text, such as a patch.
			args = map[string]any{"command": firstLine(p.Input)}
		}
		if p.Name == "spawn_agent" && p.CallID != "" && !cp.opts.child {
			desc, _ := args["task_name"].(string)
			run.SubagentCalls = append(run.SubagentCalls, transcript.SubagentCall{Index: len(run.Calls), CallID: p.CallID, Description: desc})
		}
		run.Calls = append(run.Calls, transcript.SummarizeCall(p.Name, args))
	case p.Type == "message" && (p.Role == "assistant" || p.Role == "user"):
		raw, items := splitContent(p.Role, p.Content)
		var images []transcript.ChatImage
		for i, it := range items {
			var saved transcript.ChatImage
			if it.wrapped {
				saved = transcript.SavedImage(it.path, cp.images.Dir)
			} else {
				saved = inlineImage(it.url, cp.images.Dir)
			}
			_, hasData := decodeDataURL(it.url)
			images = append(images, cp.images.Resolve(id, i, saved, hasData))
		}
		// A prompt carries images exactly when the loop collected one.
		var texts []string
		for _, t := range raw {
			if len(images) > 0 {
				t = transcript.StripImageChips(t)
			}
			// A loaded skill's text is a user message the person did not type. It
			// is not in IsInjected: FirstPrompt needs to see it.
			if t = strings.TrimSpace(t); t != "" && (p.Role == "assistant" || !IsInjected(t) && !strings.HasPrefix(t, skillRecordPrefix+"\n<name>")) {
				texts = append(texts, t)
			}
		}
		if len(texts) == 0 && len(images) == 0 {
			return
		}
		cp.flush()
		msg := transcript.ChatMessage{ID: id, Text: strings.Join(texts, "\n\n"), Images: images, At: at}
		if p.Role != "assistant" {
			msg.Text, msg.Slides = slidecontext.Strip(msg.Text)
		}
		switch {
		case p.Role == "assistant":
			msg.Role, msg.Kind = transcript.ChatRoleAgent, transcript.ChatKindText
		case strings.HasPrefix(msg.Text, gxCommandPrefix), strings.HasPrefix(msg.Text, "/"):
			msg.Role, msg.Kind = transcript.ChatRolePerson, transcript.ChatKindCommand
		default:
			msg.Role, msg.Kind = transcript.ChatRolePerson, transcript.ChatKindPrompt
		}
		msg.SplitFiles(cp.images.Dir)
		cp.chat.Messages = append(cp.chat.Messages, msg)
	}
}

// IsInjected reports a user message Codex injected (AGENTS.md, environment),
// which no reader shows.
func IsInjected(text string) bool {
	for _, p := range injectedPrefixes {
		if strings.HasPrefix(text, p) {
			return true
		}
	}
	return false
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}
