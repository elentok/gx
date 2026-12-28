package closedchats

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
)

// fileIndex holds the file of each conversation id, per harness family. It is
// built once per request: looking each id up would walk the Codex tree once per
// chat.
type fileIndex struct{ claude, codex map[string]string }

// path is the conversation's file, "" when it has none. Any non-Codex harness
// reads as Claude.
func (i fileIndex) path(kind, id string) string {
	if agentrunner.Kind(kind) == harness.Codex {
		return i.codex[id]
	}
	return i.claude[id]
}

// lost reports that a conversation whose harness keeps files has none left.
func (i fileIndex) lost(kind, id string) bool {
	k := agentrunner.Kind(kind)
	return (k == harness.Claude || k == harness.Codex) && i.path(kind, id) == ""
}

// rolloutID picks the conversation id off the end of a rollout's name.
var rolloutID = regexp.MustCompile(`[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// indexFiles lists the Claude project folders and the Codex rollout trees. A
// folder that cannot be read is logged, and its conversations count as missing.
func indexFiles(claudeProjects, codexHome string, log *slog.Logger) fileIndex {
	index := fileIndex{claude: map[string]string{}, codex: map[string]string{}}
	warn := func(err error) {
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Warn("list conversation files", "err", err)
		}
	}
	projects, err := os.ReadDir(claudeProjects)
	warn(err)
	for _, p := range projects {
		if !p.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(claudeProjects, p.Name()))
		warn(err)
		for _, f := range files {
			if id, ok := strings.CutSuffix(f.Name(), ".jsonl"); ok {
				index.claude[id] = filepath.Join(claudeProjects, p.Name(), f.Name())
			}
		}
	}
	for _, tree := range []string{"sessions", "archived_sessions"} {
		warn(filepath.WalkDir(filepath.Join(codexHome, tree), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			name, ok := strings.CutSuffix(strings.TrimSuffix(entry.Name(), ".zst"), ".jsonl")
			if id := rolloutID.FindString(name); ok && id != "" {
				index.codex[id] = path
			}
			return nil
		}))
	}
	return index
}
