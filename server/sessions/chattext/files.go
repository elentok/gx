package chattext

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/sessions/convrecord"
)

// FileIndex holds the file of each conversation id, per harness family. It is
// built once per request: looking each id up would walk the Codex tree once per
// chat.
type FileIndex struct{ claude, codex map[string]string }

// Path is the conversation's file, "" when it has none. Any non-Codex harness
// reads as Claude.
func (i FileIndex) Path(kind, id string) string {
	if agentrunner.Kind(kind) == harness.Codex {
		return i.codex[id]
	}
	return i.claude[id]
}

// Lost reports that a conversation whose harness keeps files has none left.
func (i FileIndex) Lost(kind, id string) bool {
	k := agentrunner.Kind(kind)
	return (k == harness.Claude || k == harness.Codex) && i.Path(kind, id) == ""
}

// ConversationFiles indexes the conversation files of the harness folders that
// env and conv's host name.
func ConversationFiles(conv *convrecord.Recorder, env []string, log *slog.Logger) (FileIndex, error) {
	projects, err := harness.ClaudeProjectsDirIn(env)
	if err != nil {
		return FileIndex{}, err
	}
	codexHome, err := conv.Host.CodexHome()
	if err != nil {
		return FileIndex{}, err
	}
	return indexFiles(projects, codexHome, log), nil
}

// indexFiles lists the Claude project folders and the Codex rollout trees. A
// folder that cannot be read is logged, and its conversations count as missing.
func indexFiles(claudeProjects, codexHome string, log *slog.Logger) FileIndex {
	index := FileIndex{claude: map[string]string{}}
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
	index.codex, err = codexsession.RolloutsByID(codexHome)
	warn(err)
	return index
}
