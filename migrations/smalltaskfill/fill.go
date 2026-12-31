// Package smalltaskfill stores the Small task runs that were called before gx
// recorded them live, as the harness's chat files show them.
package smalltaskfill

import (
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/smalltaskpass/smalltaskmeasure"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tokenledger"
)

// doneFile marks the machine-wide fill in the state dir.
const doneFile = "small-task-claude-fill-done"

// firstDay is the first local day whose calls are filled.
const firstDay = "2026-12-24"

// Options is what the fill takes from the migration that runs it.
type Options struct {
	Dirs     config.Dirs
	StateDir string
	DryRun   bool
	// Log is told about each chat file that is skipped; nil means no logging.
	Log *slog.Logger
	// Project names the project that holds a chat's folder; "" for none.
	Project func(cwd string) string
}

// Fill stores one run for each past call whose end is clear. The
// marker is written only after the fill ends, and a kept run is never changed,
// so it is safe to repeat.
func Fill(o Options) ([]tickets.MigrationChange, error) {
	if o.DryRun || o.StateDir == "" {
		return nil, nil
	}
	marker := filepath.Join(o.StateDir, doneFile)
	if _, err := os.Stat(marker); err == nil {
		return nil, nil
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	chats, err := chatFiles(o)
	if err != nil {
		return nil, err
	}
	records, err := conversations.DirIn(o.Dirs)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(o.StateDir, 0o755); err != nil {
		return nil, err
	}
	db := filepath.Join(o.StateDir, spendstore.FileName)
	store, err := spendstore.Open(db)
	if err != nil {
		return nil, err
	}
	defer store.Close()

	since, err := time.ParseInLocation(tokenledger.DayLayout, firstDay, time.Local)
	if err != nil {
		return nil, err
	}
	filled := 0
	for _, chat := range chats {
		// A file written before the first day holds no call of it.
		if info, err := os.Stat(chat.path); err == nil && info.ModTime().Before(since) {
			continue
		}
		n, err := fillFile(o, spendstore.SmallTasksOf(store), records, chat)
		// Without the marker, a retry fills the runs that are still missing.
		if errors.Is(err, errStore) {
			return nil, err
		}
		if err != nil {
			o.Log.Warn("small task fill skipped a chat file", "path", chat.path, "err", err)
		}
		filled += n
	}
	if err := os.WriteFile(marker, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644); err != nil {
		return nil, err
	}
	if filled == 0 {
		return nil, nil
	}
	return []tickets.MigrationChange{{Path: db, Notes: []string{fmt.Sprintf("%d past Small task runs filled", filled)}}}, nil
}

// chatFile is one harness's file of one conversation.
type chatFile struct {
	path, conversation string
	harness            agentrunner.Kind
	read               func(path string) ([]*call, error)
	transcripts        smalltaskmeasure.Transcripts
}

func chatFiles(o Options) ([]chatFile, error) {
	projects, err := harness.ClaudeProjectsDirIn(o.Dirs.Environ())
	if err != nil {
		return nil, err
	}
	// One level deep: subagent files are further down.
	paths, err := filepath.Glob(filepath.Join(projects, "*", "*.jsonl"))
	if err != nil {
		return nil, err
	}
	var chats []chatFile
	for _, path := range paths {
		chats = append(chats, chatFile{
			path: path, conversation: strings.TrimSuffix(filepath.Base(path), ".jsonl"),
			harness: harness.Claude, read: readCalls,
			transcripts: smalltaskmeasure.Transcripts{Claude: []string{path}},
		})
	}
	home := harness.CodexHomeIn(o.Dirs.Environ())
	if home == "" {
		return chats, nil
	}
	rollouts, err := codexsession.RolloutsByID(home)
	if err != nil {
		o.Log.Warn("small task fill could not list every rollout", "home", home, "err", err)
	}
	for _, id := range slices.Sorted(maps.Keys(rollouts)) {
		chats = append(chats, chatFile{
			path: rollouts[id], conversation: id,
			harness: harness.Codex, read: readCodexCalls,
			transcripts: smalltaskmeasure.Transcripts{Codex: []string{rollouts[id]}, CodexHome: home},
		})
	}
	return chats, nil
}

// errStore marks a failed write, apart from a chat file that cannot be read.
var errStore = errors.New("storing a past Small task run failed")

// fillFile stores the runs of chat and counts the new ones.
func fillFile(o Options, store *spendstore.SmallTasks, records string, chat chatFile) (added int, err error) {
	calls, err := chat.read(chat.path)
	if err != nil {
		return 0, err
	}
	if len(calls) == 0 {
		return 0, nil
	}
	log, err := smalltaskmeasure.ReadChatLog(chat.transcripts)
	if err != nil {
		return 0, err
	}
	conversation := chat.conversation
	for i, c := range calls {
		if c.start.Local().Format(tokenledger.DayLayout) < firstDay {
			continue
		}
		part := log
		if i+1 < len(calls) {
			part = log.Before(calls[i+1].start)
		}
		run, stretches, ok := c.run(string(chat.harness), part)
		if !ok {
			continue
		}
		run.ID = fmt.Sprintf("fill-%s-%d", conversation, run.Start.UnixNano())
		run.Harness = string(chat.harness)
		run.Project = o.Project(c.cwd)
		// A chat with no record has no gx chat id.
		if rec, err := conversations.Read(records, conversation); err == nil {
			run.ChatID = rec.ChatID
		}
		run.AgentSeconds, run.Questions, err = smalltaskmeasure.Measure(chat.transcripts, run.Start, run.End)
		if err != nil {
			return added, err
		}
		isNew, err := store.AddFilledSmallTaskRun(run, stretches, []string{conversation})
		if err != nil {
			return added, fmt.Errorf("%w: %w", errStore, err)
		}
		if isNew {
			added++
		}
	}
	return added, nil
}
