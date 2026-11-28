package chat

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/fsnotify/fsnotify"

	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/transcript"
)

// The preview layout draws one option's preview and no descriptions. Claude's
// session log holds all of them, but may get the call only after the dialog is
// on screen, so a card without them watches the log.

// loggedQuestion is one question of an AskUserQuestion call in the log.
type loggedQuestion struct {
	Question string         `json:"question"`
	Options  []loggedOption `json:"options"`
}

type loggedOption struct {
	Label       string `json:"label"`
	Description string `json:"description"`
	Preview     string `json:"preview"`
}

// readOpenAsks reads the questions of the AskUserQuestion calls in the log at
// path that have no result, oldest first.
func readOpenAsks(path string) ([]loggedQuestion, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	type call struct {
		id        string
		questions []loggedQuestion
	}
	var calls []call
	err = transcript.ForEachLine(f, func(line []byte) {
		if !bytes.Contains(line, []byte("AskUserQuestion")) && !bytes.Contains(line, []byte("tool_result")) {
			return
		}
		var l struct {
			Message struct {
				Content []struct {
					Type      string          `json:"type"`
					ID        string          `json:"id"`
					Name      string          `json:"name"`
					ToolUseID string          `json:"tool_use_id"`
					Input     json.RawMessage `json:"input"`
				} `json:"content"`
			} `json:"message"`
		}
		// A half-written line fails here; its last write reads it again.
		if json.Unmarshal(line, &l) != nil {
			return
		}
		for _, b := range l.Message.Content {
			switch {
			case b.Type == "tool_use" && b.Name == "AskUserQuestion":
				var in struct {
					Questions []loggedQuestion `json:"questions"`
				}
				if json.Unmarshal(b.Input, &in) == nil {
					calls = append(calls, call{b.ID, in.Questions})
				}
			case b.Type == "tool_result":
				calls = slices.DeleteFunc(calls, func(c call) bool { return c.id == b.ToolUseID })
			}
		}
	})
	var open []loggedQuestion
	for _, c := range calls {
		open = append(open, c.questions...)
	}
	return open, err
}

// matchAsk is the logged question the dialog shows: its question and option
// labels equal the screen's. None is used when several do and their previews
// differ, as the screen cannot say which of them it is.
func matchAsk(asks []loggedQuestion, d claudeui.AskDialog) (loggedQuestion, bool) {
	same := func(a, b string) bool { return claudeui.Normalize(a) == claudeui.Normalize(b) }
	var match loggedQuestion
	found := false
	for _, q := range asks {
		if !same(q.Question, d.Question) || !slices.EqualFunc(q.Options, d.Options, func(l loggedOption, s claudeui.AskOption) bool {
			return same(l.Label, s.Label)
		}) {
			continue
		}
		if found && !slices.EqualFunc(match.Options, q.Options, func(a, b loggedOption) bool { return a.Preview == b.Preview }) {
			return loggedQuestion{}, false
		}
		match, found = q, true
	}
	return match, found
}

// loggedAsk finds the dialog in the log of the session's conversation.
func (c *Chat) loggedAsk(m Meta, d claudeui.AskDialog) (loggedQuestion, bool) {
	path, ok := c.ClaudeTranscript(m.ID, m)
	if !ok {
		return loggedQuestion{}, false
	}
	asks, err := c.askLogs.Read(path, readOpenAsks)
	if err != nil {
		if !os.IsNotExist(err) {
			c.log.Warn("read questions of transcript", "session", m.ID, "err", err)
		}
		return loggedQuestion{}, false
	}
	return matchAsk(asks, d)
}

// fillPreviews gives every option of a screen preview card its preview and
// description from the log. It runs after the card id is made, so the id, and
// with it the web draft, stays. Without a log entry it watches for one.
func (c *Chat) fillPreviews(m Meta, d claudeui.AskDialog, card wire.QuestionCard) {
	q, ok := c.loggedAsk(m, d)
	if !ok {
		c.watchPreviewLog(m)
		return
	}
	for i, o := range q.Options {
		opt := &card.Questions[0].Options[i]
		opt.Description, opt.Preview = o.Description, o.Preview
	}
}

// previewWatches holds the log watch of each session that has one.
type previewWatches struct {
	mu        sync.Mutex
	bySession map[string]*previewWatch
}

type previewWatch struct {
	stop, done chan struct{}
	fs         *fsnotify.Watcher
	path, at   string // the log file, and what is watched for it
}

// arm watches the log file, or until it exists the nearest directory above it
// that does.
func (w *previewWatch) arm() error {
	for at := w.path; ; at = filepath.Dir(at) {
		err := w.fs.Add(at)
		if err == nil {
			if w.at != "" && w.at != at {
				// It fails for a directory that is gone, which needs no removal.
				_ = w.fs.Remove(w.at)
			}
			w.at = at
			return nil
		}
		if filepath.Dir(at) == at {
			return err
		}
	}
}

// watchPreviewLog watches the session's log for the question on screen, unless
// a watch already does. It publishes a chat change when the entry appears, then
// ends. The watch is armed on return, so no later write is missed.
func (c *Chat) watchPreviewLog(m Meta) {
	path, ok := c.claudeLogPath(m)
	if !ok {
		return
	}
	ws := &c.previews
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if _, ok := ws.bySession[m.ID]; ok {
		return
	}
	fs, err := fsnotify.NewWatcher()
	if err != nil {
		c.log.Warn("watch transcript for previews", "session", m.ID, "err", err)
		return
	}
	w := &previewWatch{stop: make(chan struct{}), done: make(chan struct{}), fs: fs, path: path}
	if err := w.arm(); err != nil {
		_ = fs.Close()
		c.log.Warn("watch transcript for previews", "session", m.ID, "path", path, "err", err)
		return
	}
	if ws.bySession == nil {
		ws.bySession = map[string]*previewWatch{}
	}
	ws.bySession[m.ID] = w
	go c.runPreviewWatch(m.ID, w)
}

// StopPreviewWatch ends the log watch of session id, if any, and waits for it.
func (c *Chat) StopPreviewWatch(id string) {
	ws := &c.previews
	ws.mu.Lock()
	w := ws.bySession[id]
	delete(ws.bySession, id)
	ws.mu.Unlock()
	if w != nil {
		close(w.stop)
		<-w.done
	}
}

func (c *Chat) runPreviewWatch(id string, w *previewWatch) {
	defer close(w.done)
	defer func() {
		ws := &c.previews
		ws.mu.Lock()
		defer ws.mu.Unlock()
		if ws.bySession[id] == w {
			delete(ws.bySession, id)
		}
		_ = w.fs.Close()
	}()
	// The first check covers a write between the card read and the arming.
	for !c.previewSettled(id) {
		select {
		case <-w.stop:
			return
		case <-c.src.Stopped():
			return
		case ev, ok := <-w.fs.Events:
			if !ok {
				return
			}
			if w.at != w.path {
				if err := w.arm(); err != nil {
					c.log.Warn("watch transcript for previews", "session", id, "path", w.path, "err", err)
					return
				}
			} else if ev.Name != w.path {
				continue
			}
		case err, ok := <-w.fs.Errors:
			if !ok {
				return
			}
			c.log.Warn("watch transcript for previews", "session", id, "err", err)
		}
	}
}

// previewSettled rebuilds the card of session id and says whether its watch is
// over: the block ended, or the log now holds the question, which it publishes.
func (c *Chat) previewSettled(id string) bool {
	dir, m, res, err := c.src.ReadableSession(id)
	if err != nil || res.Refused || !blockedOnQuestion(m) {
		return true
	}
	d, ok := c.askScreen(dir, m)
	if !ok || d.Preview == nil {
		return false
	}
	// The write that woke the watch may be the one that created the file.
	c.ForgetMiss(m.ConversationID)
	if _, ok := c.loggedAsk(m, d); !ok {
		return false
	}
	c.src.Publish(wire.EventSessionChatChanged, id)
	return true
}
