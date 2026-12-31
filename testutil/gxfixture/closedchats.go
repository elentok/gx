package main

import (
	"strings"
	"time"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/testutil/gxfixture/closedchatsseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// closeChat shapes an exited session as a stopped chat of the past: its own
// messages in its conversation file, an earlier exit and a folder that is gone.
func (f sessionSeeder) closeChat(id string, s sessionSpec) error {
	dir := f.sessionDir(id)
	meta, err := sessions.ReadMeta(dir)
	if err != nil {
		return err
	}
	if len(s.Turns) > 0 {
		now := time.Now()
		lines := closedchatsseed.ClaudeLines(meta.ConversationID, meta.Dir, now, s.Turns)
		if s.Harness == "codex" {
			lines = closedchatsseed.CodexLines(now, s.Turns)
		}
		path, err := f.chatFilePath(id, s.Harness)
		if err != nil {
			return err
		}
		if err := closedchatsseed.ReplaceMessages(path, lines); err != nil {
			return err
		}
	}
	if s.ExitedAgo > 0 {
		meta.StatusChangedAt = time.Now().Add(-s.ExitedAgo)
		if s.LinkedWorktree != "" {
			meta.LinkedWorktree = strings.ReplaceAll(s.LinkedWorktree, spec.RootToken, f.root)
		}
		if err := sessions.WriteMeta(dir, meta); err != nil {
			return err
		}
	}
	if s.DropDir {
		return f.git(meta.Dir, "worktree", "remove", "--force", meta.Dir)
	}
	return nil
}
