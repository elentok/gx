package closedchats

import (
	"cmp"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudehistory"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/wire/closedchat"
)

// countsAsChat reports whether a record from before chats had identities and
// close records was a plain chat.
func countsAsChat(r conversations.Record) bool {
	return r.ChatID == "" && r.Closed == nil && r.Kind == conversations.KindSession &&
		r.Flow == "" && !r.Design && !strings.HasPrefix(r.Name, "fix-")
}

// oldRow is the list row of such a record. folders maps each registered
// project's folders to its name.
func oldRow(r conversations.Record, path string, folders map[string]string, log *slog.Logger) closedchat.Chat {
	row := closedchat.Chat{
		Title: r.Name, Project: projectOf(r.Dir, folders), Harness: r.Harness,
		State: closedchat.ChatStateRemoved, ClosedAt: r.RecordedAt,
	}
	if path == "" {
		return row
	}
	if info, err := os.Stat(path); err != nil {
		log.Warn("stat conversation file", "err", err)
	} else {
		row.ClosedAt = info.ModTime()
	}
	title := claudehistory.Title
	if agentrunner.Kind(r.Harness) == harness.Codex {
		title = codexsession.FirstPromptLine
	}
	read, err := title(path)
	if err != nil {
		log.Warn("read conversation title", "path", path, "err", err)
	}
	row.Title = cmp.Or(read, r.Name)
	return row
}

// projectOf is the project with the deepest folder that holds dir.
func projectOf(dir string, folders map[string]string) string {
	if dir == "" {
		return ""
	}
	dir = resolve(dir)
	name, deepest := "", 0
	for folder, project := range folders {
		folder = resolve(folder)
		rel, err := filepath.Rel(folder, dir)
		if err != nil || !filepath.IsLocal(rel) || len(folder) <= deepest {
			continue
		}
		name, deepest = project, len(folder)
	}
	return name
}

// resolve follows the symlinks of the part of path that still exists, so the
// folder of a removed worktree compares equal to its project's.
func resolve(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(resolve(parent), filepath.Base(path))
}
