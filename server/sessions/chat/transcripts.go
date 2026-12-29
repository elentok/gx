package chat

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/sessions/chat/filecache"
	"github.com/elentok/gx/transcript"
)

// Transcript finds the conversation file of a session with a chat reader,
// and the format kind to read it with.
func (c *Chat) Transcript(id string, meta Meta) (string, agentrunner.Kind, bool) {
	if meta.Harness == string(harness.Codex) {
		path, ok := c.codexRollout(id, meta)
		return path, harness.Codex, ok
	}
	path, ok := c.ClaudeTranscript(id, meta)
	return path, harness.Claude, ok
}

// ForgetMiss drops a remembered transcript miss of conversationID.
func (c *Chat) ForgetMiss(conversationID string) { c.transcripts.ForgetMiss(conversationID) }

// conversationUUIDRe is the shape of a Codex conversation id, whatever its UUID
// version (Codex writes v7). Only the shape is checked.
var conversationUUIDRe = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// codexArchive finds the zstd rollout of a Codex session whose plain rollout is
// gone. It only looks for the file; nothing is decoded.
func (c *Chat) codexArchive(id string, meta Meta) (string, bool) {
	if meta.Harness != string(harness.Codex) || meta.ConversationID == "" {
		return "", false
	}
	// The id picks the archive by substring, so a short or malformed one could
	// match another conversation's file.
	if !conversationUUIDRe.MatchString(meta.ConversationID) {
		c.log.Warn("codex conversation id is not a uuid; not looking for its archive", "session", id, "conversation", meta.ConversationID)
		return "", false
	}
	home, err := c.src.CodexHome(meta.RunTicket)
	if err != nil {
		c.log.Warn("codex home", "session", id, "err", err)
		return "", false
	}
	path, ok, err := codexsession.ArchivedRolloutIn(home, meta.ConversationID)
	if err != nil {
		c.log.Warn("find archived rollout", "session", id, "err", err)
		return "", false
	}
	return path, ok
}

// codexRollout finds the rollout of a session's conversation, like
// ClaudeTranscript does for Claude.
func (c *Chat) codexRollout(id string, meta Meta) (string, bool) {
	if meta.ConversationID == "" {
		return "", false
	}
	return resolveExisting(&c.transcripts, meta.ConversationID, func() (string, bool) {
		return c.transcripts.Resolve(meta.ConversationID, meta.Status.State, c.clock(), c.cfg.TranscriptMissTTL, func() (string, bool) {
			path, ok, err := c.lookupRollout(meta.ConversationID, meta.RunTicket)
			if err != nil {
				c.log.Warn("find rollout", "session", id, "err", err)
				return "", false
			}
			return path, ok
		})
	})
}

// resolveExisting looks a cached path up again when its file is gone: both
// harnesses move or delete old files, and reading the stale path fails forever.
func resolveExisting(cache *filecache.TranscriptPaths, conversationID string, resolve func() (string, bool)) (string, bool) {
	path, ok := resolve()
	if ok {
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			cache.Forget(conversationID)
			return resolve()
		}
	}
	return path, ok
}

// lookupRollout walks the Codex sessions tree for the rollout of a conversation
// or child thread.
func (c *Chat) lookupRollout(conversationID, runTicket string) (string, bool, error) {
	home, err := c.src.CodexHome(runTicket)
	if err != nil {
		return "", false, fmt.Errorf("codex home: %w", err)
	}
	if c.rolloutPath != nil {
		return c.rolloutPath(home, conversationID)
	}
	return codexsession.RolloutPathIn(home, conversationID)
}

// ClaudeTranscript finds the claude transcript of a session's conversation. A
// missing transcript (a codex session, or one not written yet) stays silent;
// real errors and an ambiguous id are logged.
func (c *Chat) ClaudeTranscript(id string, meta Meta) (string, bool) {
	conversationID := meta.ConversationID
	if conversationID == "" {
		return "", false
	}
	return resolveExisting(&c.transcripts, conversationID, func() (string, bool) {
		return c.transcripts.Resolve(conversationID, meta.Status.State, time.Now(), c.cfg.TranscriptMissTTL, func() (string, bool) {
			projects, err := harness.ClaudeProjectsDirIn(c.cfg.Env)
			if err != nil {
				c.log.Warn("claude projects dir", "session", id, "err", err)
				return "", false
			}
			// One stat of the expected slug dir; the glob over every project dir
			// is only for a session launched from a different cwd.
			expected := expectedTranscript(projects, meta)
			if _, err := os.Stat(expected); err == nil {
				return expected, true
			}
			paths, err := transcript.FindByIDIn(projects, conversationID)
			if err != nil {
				c.log.Warn("find transcript", "session", id, "err", err)
				return "", false
			}
			if len(paths) > 1 {
				c.log.Warn("several transcripts", "session", id, "conversation", conversationID, "count", len(paths))
			}
			if len(paths) != 1 {
				return "", false
			}
			return paths[0], true
		})
	})
}

// expectedTranscript is where claude writes the conversation of a session
// launched in its own directory.
func expectedTranscript(projects string, meta Meta) string {
	return filepath.Join(projects, transcript.Slugify(meta.Dir), meta.ConversationID+".jsonl")
}

// claudeLogPath is the session's transcript, or where it will appear.
func (c *Chat) claudeLogPath(meta Meta) (string, bool) {
	if meta.ConversationID == "" {
		return "", false
	}
	if path, ok := c.ClaudeTranscript(meta.ID, meta); ok {
		return path, true
	}
	projects, err := harness.ClaudeProjectsDirIn(c.cfg.Env)
	if err != nil {
		return "", false // ClaudeTranscript logged it
	}
	return expectedTranscript(projects, meta), true
}
